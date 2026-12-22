package onvif

import (
	"bytes"
	"encoding/base64"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/AlexxIT/go2rtc/internal/streams"
	"github.com/AlexxIT/go2rtc/pkg/core"
	"github.com/AlexxIT/go2rtc/pkg/h264"
	"github.com/AlexxIT/go2rtc/pkg/h264/annexb"
	"github.com/AlexxIT/go2rtc/pkg/h265"
	"github.com/AlexxIT/go2rtc/pkg/onvif"
)

type PTZDirection string

const (
	PTZLeft  PTZDirection = "left"
	PTZRight PTZDirection = "right"
	PTZUp    PTZDirection = "up"
	PTZDown  PTZDirection = "down"
	PTZStop  PTZDirection = "stop"
)

type PTZHandler interface {
	SupportsPTZ(streamName string) bool
	MovePTZ(streamName string, dir PTZDirection) error
	PTZPosition(streamName string) (x, y float64, ok bool)
}

// ZoomHandler is an optional interface that a PTZHandler may implement to expose ONVIF Zoom.
type ZoomHandler interface {
	SupportsZoom(streamName string) bool
	ContinuousZoom(streamName string, velocity float64) error
	RelativeZoom(streamName string, delta float64) error
	AbsoluteZoom(streamName string, position float64) error
	ZoomPosition(streamName string) (z float64, ok bool)
}

type cachedResolution struct {
	width   int
	height  int
	expires time.Time
}

type probeFlight struct {
	done   chan struct{}
	width  int
	height int
}

var (
	ptzHandlersMu sync.RWMutex
	ptzHandlers   []PTZHandler

	ptzTimerMu    sync.Mutex
	ptzStopTimers = map[string]*time.Timer{}

	resCacheMu  sync.Mutex
	resCache    = map[string]cachedResolution{}
	resFlights  = map[string]*probeFlight{}
	xiaomiProbe sync.Mutex

	reLoopbackRTSP = regexp.MustCompile(`rtsp://(?:127\.0\.0\.1|localhost):\d+/([^\s?#]+)`)
)

func canonicalStreamName(name string) string {
	visited := map[string]bool{}
	cur := name
	for i := 0; i < 4 && cur != "" && !visited[cur]; i++ {
		visited[cur] = true
		st := streams.Get(cur)
		if st == nil {
			break
		}
		next := ""
		for _, src := range st.Sources() {
			if m := reLoopbackRTSP.FindStringSubmatch(src); len(m) == 2 && streams.Get(m[1]) != nil {
				next = m[1]
				break
			}
			if rest, ok := strings.CutPrefix(src, "ffmpeg:"); ok {
				ref, _, _ := strings.Cut(rest, "#")
				if ref != "" && streams.Get(ref) != nil {
					next = ref
					break
				}
			}
		}
		if next == "" {
			break
		}
		cur = next
	}
	return cur
}

func extractCodecResolution(codec *core.Codec) (int, int) {
	if codec == nil {
		return 0, 0
	}
	switch codec.Name {
	case core.CodecH265:
		_, sps, _ := h265.GetParameterSet(codec.FmtpLine)
		if len(sps) == 0 {
			sps = extractH265SPSFromSpropParameterSets(codec.FmtpLine)
		}
		if len(sps) > 0 {
			if s := h265.DecodeSPS(sps); s != nil {
				if w, h := s.Size(); w > 0 && h > 0 {
					return int(w), int(h)
				}
			}
		}
	case core.CodecH264:
		sps, _ := h264.GetParameterSet(codec.FmtpLine)
		if len(sps) > 0 {
			if s := h264.DecodeSPS(sps); s != nil {
				if w, h := s.Size(); w > 0 && h > 0 {
					return int(w), int(h)
				}
			}
		}
	}
	return 0, 0
}

// extractH265SPSFromSpropParameterSets handles cameras (e.g. EZVIZ/Hikvision)
// that advertise H.265 in SDP rtpmap but place HEVC SPS/PPS in H.264-style
// sprop-parameter-sets instead of sprop-vps/sprop-sps/sprop-pps.
func extractH265SPSFromSpropParameterSets(fmtp string) []byte {
	raw := core.Between(fmtp, "sprop-parameter-sets=", ";")
	if raw == "" {
		return nil
	}
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		b, err := base64.StdEncoding.DecodeString(part)
		if err != nil || len(b) < 2 {
			continue
		}
		if ((b[0] >> 1) & 0x3F) == h265.NALUTypeSPS {
			return b
		}
	}
	return nil
}

func probeStreamResolution(name string) (int, int) {
	canon := canonicalStreamName(name)
	if canon == "" {
		return 1920, 1080
	}

	now := time.Now()
	resCacheMu.Lock()
	if item, ok := resCache[canon]; ok && now.Before(item.expires) {
		resCacheMu.Unlock()
		return item.width, item.height
	}
	if fl, ok := resFlights[canon]; ok {
		resCacheMu.Unlock()
		<-fl.done
		return fl.width, fl.height
	}
	fl := &probeFlight{done: make(chan struct{})}
	resFlights[canon] = fl
	resCacheMu.Unlock()

	w, h := doProbeStreamResolution(canon)
	ttl := 2 * time.Hour
	if w <= 0 || h <= 0 {
		w, h = 1920, 1080
		ttl = 30 * time.Second
	} else {
		log.Debug().Str("stream", canon).Int("width", w).Int("height", h).Msg("[onvif] auto-probed resolution")
	}

	fl.width, fl.height = w, h
	resCacheMu.Lock()
	resCache[canon] = cachedResolution{width: w, height: h, expires: time.Now().Add(ttl)}
	delete(resFlights, canon)
	resCacheMu.Unlock()
	close(fl.done)

	return w, h
}

func doProbeStreamResolution(name string) (int, int) {
	st := streams.Get(name)
	if st == nil {
		return 0, 0
	}
	// Serialize probes against xiaomi:// streams so two CS2 handshakes to the same camera don't collide.
	isXiaomi := false
	for _, src := range st.Sources() {
		if strings.HasPrefix(src, "xiaomi://") {
			isXiaomi = true
			break
		}
	}
	if isXiaomi {
		xiaomiProbe.Lock()
		defer xiaomiProbe.Unlock()
	}

	cons := newResolutionProbe()
	if err := st.AddConsumer(cons); err != nil {
		log.Debug().Err(err).Str("stream", name).Msg("[onvif] auto-probe resolution failed")
		return 0, 0
	}
	defer st.RemoveConsumer(cons)

	if w, h := cons.result(); w > 0 && h > 0 {
		return w, h
	}

	// Wait briefly for an in-band SPS packet when SDP lacks valid sprop-sps (e.g. EZVIZ H.265).
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	select {
	case <-cons.done:
	case <-timer.C:
	}

	return cons.result()
}

type resolutionProbe struct {
	core.Connection
	once   sync.Once
	done   chan struct{}
	width  int
	height int
}

func newResolutionProbe() *resolutionProbe {
	return &resolutionProbe{
		Connection: core.Connection{
			ID:         core.NewID(),
			FormatName: "onvif",
			Medias:     core.ParseQuery(url.Values{"video": {"all"}}),
		},
		done: make(chan struct{}),
	}
}

func (p *resolutionProbe) record(w, h int) {
	if w <= 0 || h <= 0 {
		return
	}
	p.once.Do(func() {
		p.width = w
		p.height = h
		close(p.done)
	})
}

func (p *resolutionProbe) result() (int, int) {
	select {
	case <-p.done:
		return p.width, p.height
	default:
		return 0, 0
	}
}

func (p *resolutionProbe) AddTrack(media *core.Media, codec *core.Codec, track *core.Receiver) error {
	if w, h := extractCodecResolution(track.Codec); w > 0 && h > 0 {
		p.record(w, h)
		return nil
	}

	name := track.Codec.Name
	if name != core.CodecH265 && name != core.CodecH264 {
		return nil
	}

	sender := core.NewSender(media, track.Codec)
	inspectAVCC := func(pkt *core.Packet) {
		if w, h := extractAVCCResolution(name, pkt.Payload); w > 0 && h > 0 {
			p.record(w, h)
		}
	}

	if track.Codec.IsRTP() {
		switch name {
		case core.CodecH265:
			depay := h265.RTPDepay(track.Codec, inspectAVCC)
			sender.Handler = func(pkt *core.Packet) {
				if len(pkt.Payload) >= 2 && ((pkt.Payload[0]>>1)&0x3F) == h265.NALUTypeSPS {
					if s := h265.DecodeSPS(pkt.Payload); s != nil {
						if w, h := s.Size(); w > 0 && h > 0 {
							p.record(int(w), int(h))
							return
						}
					}
				}
				depay(pkt)
			}
		case core.CodecH264:
			depay := h264.RTPDepay(track.Codec, inspectAVCC)
			sender.Handler = func(pkt *core.Packet) {
				if len(pkt.Payload) >= 2 && (pkt.Payload[0]&0x1F) == h264.NALUTypeSPS {
					if s := h264.DecodeSPS(pkt.Payload); s != nil {
						if w, h := s.Size(); w > 0 && h > 0 {
							p.record(int(w), int(h))
							return
						}
					}
				}
				depay(pkt)
			}
		}
	} else {
		sender.Handler = inspectAVCC
	}

	sender.HandleRTP(track)
	p.Senders = append(p.Senders, sender)
	return nil
}

func (p *resolutionProbe) Start() error {
	return nil
}

func extractAVCCResolution(codecName string, avcc []byte) (int, int) {
	for len(avcc) > 0 {
		size := annexb.AVCCNALUSize(avcc)
		if size == 0 || size > len(avcc) {
			break
		}
		nalu := avcc[4:size]
		switch codecName {
		case core.CodecH265:
			if h265.NALUType(avcc[:size]) == h265.NALUTypeSPS {
				if s := h265.DecodeSPS(nalu); s != nil {
					if w, h := s.Size(); w > 0 && h > 0 {
						return int(w), int(h)
					}
				}
			}
		case core.CodecH264:
			if h264.NALUType(avcc[:size]) == h264.NALUTypeSPS {
				if s := h264.DecodeSPS(nalu); s != nil {
					if w, h := s.Size(); w > 0 && h > 0 {
						return int(w), int(h)
					}
				}
			}
		}
		avcc = avcc[size:]
	}
	return 0, 0
}

func streamConfigFor(name string) onvif.StreamConfig {
	w, h := probeStreamResolution(name)
	return onvif.StreamConfig{
		Name:    name,
		Width:   w,
		Height:  h,
		FPS:     20,
		HasPTZ:  hasPTZ(name),
		HasZoom: hasZoom(name),
	}
}

func allStreamConfigs() []onvif.StreamConfig {
	return streamConfigsForNames(sortedStreamNames())
}

func streamConfigsForNames(names []string) []onvif.StreamConfig {
	cfgs := make([]onvif.StreamConfig, len(names))
	var wg sync.WaitGroup
	for i, name := range names {
		wg.Add(1)
		go func(idx int, streamName string) {
			defer wg.Done()
			cfgs[idx] = streamConfigFor(streamName)
		}(i, name)
	}
	wg.Wait()
	return cfgs
}

func RegisterPTZHandler(h PTZHandler) {
	if h == nil {
		return
	}
	ptzHandlersMu.Lock()
	ptzHandlers = append(ptzHandlers, h)
	ptzHandlersMu.Unlock()
}

func findPTZHandler(streamName string) PTZHandler {
	ptzHandlersMu.RLock()
	defer ptzHandlersMu.RUnlock()
	for _, h := range ptzHandlers {
		if h.SupportsPTZ(streamName) {
			return h
		}
	}
	return nil
}

func hasPTZ(streamName string) bool {
	return findPTZHandler(streamName) != nil
}

func findZoomHandler(streamName string) ZoomHandler {
	ptzHandlersMu.RLock()
	defer ptzHandlersMu.RUnlock()
	for _, h := range ptzHandlers {
		if zh, ok := h.(ZoomHandler); ok && zh.SupportsZoom(streamName) {
			return zh
		}
	}
	return nil
}

func hasZoom(streamName string) bool {
	return findZoomHandler(streamName) != nil
}

func zoomTokensFor(names []string) (map[string]bool, bool) {
	var m map[string]bool
	anyZoom := false
	for _, name := range names {
		if hasZoom(name) {
			if m == nil {
				m = make(map[string]bool)
			}
			m[name] = true
			anyZoom = true
		}
	}
	return m, anyZoom
}

func ptzStreamNames() []string {
	var res []string
	for _, name := range sortedStreamNames() {
		if hasPTZ(name) {
			res = append(res, name)
		}
	}
	return res
}

func sortedStreamNames() []string {
	names := streams.GetAllNames()
	slices.SortFunc(names, func(a, b string) int {
		aRaw := strings.HasSuffix(a, "_raw")
		bRaw := strings.HasSuffix(b, "_raw")
		if aRaw != bRaw {
			if aRaw {
				return 1
			}
			return -1
		}
		return strings.Compare(a, b)
	})
	return names
}

func panTiltToDirection(x, y float64) PTZDirection {
	const eps = 1e-6
	ax, ay := math.Abs(x), math.Abs(y)
	if ax < eps && ay < eps {
		return PTZStop
	}
	if ax >= ay {
		if x < 0 {
			return PTZLeft
		}
		return PTZRight
	}
	if y > 0 {
		return PTZUp
	}
	return PTZDown
}

func cancelPTZStopTimer(streamName string) {
	ptzTimerMu.Lock()
	if t, ok := ptzStopTimers[streamName]; ok {
		t.Stop()
		delete(ptzStopTimers, streamName)
	}
	ptzTimerMu.Unlock()
}

func schedulePTZStop(streamName string, h PTZHandler, after time.Duration) {
	ptzTimerMu.Lock()
	if t, ok := ptzStopTimers[streamName]; ok {
		t.Stop()
	}
	var timer *time.Timer
	timer = time.AfterFunc(after, func() {
		ptzTimerMu.Lock()
		if ptzStopTimers[streamName] == timer {
			delete(ptzStopTimers, streamName)
		}
		ptzTimerMu.Unlock()
		if err := h.MovePTZ(streamName, PTZStop); err != nil {
			log.Debug().Err(err).Str("stream", streamName).Msg("[onvif] auto PTZ stop failed")
		}
	})
	ptzStopTimers[streamName] = timer
	ptzTimerMu.Unlock()
}

func isDeviceCapabilitiesRequest(r *http.Request, body []byte) bool {
	p := strings.ToLower(r.URL.Path)
	if strings.Contains(p, "device") {
		return true
	}
	if strings.Contains(p, "media") || strings.Contains(p, "ptz") || strings.Contains(p, "event") {
		return false
	}
	if i := bytes.Index(body, []byte("Body")); i >= 0 {
		b := body[i:]
		return bytes.Contains(b, []byte("ver10/device")) || bytes.Contains(b, []byte("<tds:GetServiceCapabilities"))
	}
	return false
}

func isPTZCapabilitiesRequest(r *http.Request, body []byte) bool {
	p := strings.ToLower(r.URL.Path)
	if strings.Contains(p, "ptz") {
		return true
	}
	if strings.Contains(p, "device") || strings.Contains(p, "media") || strings.Contains(p, "event") {
		return false
	}
	if i := bytes.Index(body, []byte("Body")); i >= 0 {
		b := body[i:]
		return bytes.Contains(b, []byte("ver20/ptz")) || bytes.Contains(b, []byte("<tptz:GetServiceCapabilities"))
	}
	return false
}

func handlePTZ(operation string, body []byte, cam *virtualCamera) ([]byte, bool) {
	switch operation {
	case onvif.PTZGetNodes:
		_, anyZoom := zoomTokensFor(cam.ptzStreamNames())
		return onvif.GetPTZNodesResponseWithZoom(anyZoom), true
	case onvif.PTZGetNode:
		_, anyZoom := zoomTokensFor(cam.ptzStreamNames())
		return onvif.GetPTZNodeResponseWithZoom(anyZoom), true
	case onvif.PTZGetConfigurations:
		names := cam.ptzStreamNames()
		zm, _ := zoomTokensFor(names)
		return onvif.GetPTZConfigurationsResponseWithZoom(names, zm), true
	case onvif.PTZGetConfiguration:
		token := onvif.FindTagValue(body, "PTZConfigurationToken")
		streamName := strings.TrimPrefix(token, "ptz_")
		return onvif.GetPTZConfigurationResponseWithZoom(token, hasZoom(streamName)), true
	case onvif.PTZGetConfigurationOptions:
		token := onvif.FindTagValue(body, "ConfigurationToken")
		var z bool
		if token != "" {
			z = hasZoom(strings.TrimPrefix(token, "ptz_"))
		} else {
			_, z = zoomTokensFor(cam.ptzStreamNames())
		}
		return onvif.GetPTZConfigurationOptionsResponseWithZoom(z), true
	case onvif.PTZGetPresets:
		return onvif.GetPTZPresetsResponse(), true
	case onvif.PTZGetStatus:
		token := onvif.FindTagValue(body, "ProfileToken")
		var x, y, z float64
		if h := findPTZHandler(token); h != nil {
			if px, py, ok := h.PTZPosition(token); ok {
				x, y = px, py
			}
		}
		zh := findZoomHandler(token)
		if zh != nil {
			if pz, ok := zh.ZoomPosition(token); ok {
				z = pz
			}
		}
		return onvif.GetPTZStatusResponseWithZoom(x, y, z, zh != nil), true
	case onvif.PTZContinuousMove:
		token := onvif.FindTagValue(body, "ProfileToken")
		if h := findPTZHandler(token); h != nil {
			if x, y, ok := onvif.FindPanTilt(body); ok {
				cancelPTZStopTimer(token)
				dir := panTiltToDirection(x, y)
				if err := h.MovePTZ(token, dir); err != nil {
					log.Warn().Err(err).Str("stream", token).Str("dir", string(dir)).Msg("[onvif] PTZ ContinuousMove failed")
				} else if dir != PTZStop {
					if timeoutStr := onvif.FindTagValue(body, "Timeout"); timeoutStr != "" {
						if dur := onvif.ParseISODuration(timeoutStr); dur > 0 {
							if dur > 10*time.Second {
								dur = 10 * time.Second
							}
							schedulePTZStop(token, h, dur)
						}
					}
				}
			}
		}
		if zh := findZoomHandler(token); zh != nil {
			if zv, ok := onvif.FindZoom(body); ok {
				if err := zh.ContinuousZoom(token, zv); err != nil {
					log.Warn().Err(err).Str("stream", token).Float64("zoom", zv).Msg("[onvif] PTZ ContinuousZoom failed")
				}
			}
		}
		return onvif.PTZEmptyResponse(operation), true
	case onvif.PTZRelativeMove:
		token := onvif.FindTagValue(body, "ProfileToken")
		if h := findPTZHandler(token); h != nil {
			if x, y, ok := onvif.FindPanTilt(body); ok {
				cancelPTZStopTimer(token)
				dir := panTiltToDirection(x, y)
				if err := h.MovePTZ(token, dir); err != nil {
					log.Warn().Err(err).Str("stream", token).Str("dir", string(dir)).Msg("[onvif] PTZ RelativeMove failed")
				} else if dir != PTZStop {
					mag := math.Max(math.Abs(x), math.Abs(y))
					dur := time.Duration(250+mag*500) * time.Millisecond
					if dur > 800*time.Millisecond {
						dur = 800 * time.Millisecond
					}
					schedulePTZStop(token, h, dur)
				}
			}
		}
		if zh := findZoomHandler(token); zh != nil {
			if dz, ok := onvif.FindZoom(body); ok {
				if err := zh.RelativeZoom(token, dz); err != nil {
					log.Warn().Err(err).Str("stream", token).Float64("delta", dz).Msg("[onvif] PTZ RelativeZoom failed")
				}
			}
		}
		return onvif.PTZEmptyResponse(operation), true
	case onvif.PTZStop:
		token := onvif.FindTagValue(body, "ProfileToken")
		ptVal := strings.ToLower(strings.TrimSpace(onvif.FindTagValue(body, "PanTilt")))
		zoomVal := strings.ToLower(strings.TrimSpace(onvif.FindTagValue(body, "Zoom")))
		var stopPT, stopZoom bool
		switch {
		case ptVal == "" && zoomVal == "":
			stopPT, stopZoom = true, true
		case ptVal == "" && zoomVal != "":
			stopZoom = zoomVal != "false"
		case ptVal != "" && zoomVal == "":
			stopPT = ptVal != "false"
		default:
			stopPT = ptVal != "false"
			stopZoom = zoomVal != "false"
		}
		if stopPT {
			if h := findPTZHandler(token); h != nil {
				cancelPTZStopTimer(token)
				if err := h.MovePTZ(token, PTZStop); err != nil {
					log.Warn().Err(err).Str("stream", token).Msg("[onvif] PTZ Stop failed")
				}
			}
		}
		if stopZoom {
			if zh := findZoomHandler(token); zh != nil {
				if err := zh.ContinuousZoom(token, 0); err != nil {
					log.Warn().Err(err).Str("stream", token).Msg("[onvif] PTZ Zoom Stop failed")
				}
			}
		}
		return onvif.PTZEmptyResponse(operation), true
	case onvif.PTZAbsoluteMove:
		token := onvif.FindTagValue(body, "ProfileToken")
		if zh := findZoomHandler(token); zh != nil {
			if zp, ok := onvif.FindZoom(body); ok {
				if err := zh.AbsoluteZoom(token, zp); err != nil {
					log.Warn().Err(err).Str("stream", token).Float64("pos", zp).Msg("[onvif] PTZ AbsoluteZoom failed")
				}
			}
		}
		return onvif.PTZEmptyResponse(operation), true
	case onvif.PTZGotoHomePosition:
		return onvif.PTZEmptyResponse(operation), true
	case "GetCompatibleConfigurations":
		names := cam.ptzStreamNames()
		zm, _ := zoomTokensFor(names)
		return onvif.GetPTZConfigurationsResponseWithZoom(names, zm), true
	case "GetUsers", "GetZeroConfiguration", "GetRelayOutputs":
		e := onvif.NewEnvelope()
		e.Appendf(`<tds:%sResponse />`, operation)
		return e.Bytes(), true
	case "GetVideoSourceConfigurationOptions":
		return onvif.GetVideoSourceConfigurationOptionsResponse(cam.streamConfigs()), true
	case "CreateProfile", "DeleteProfile":
		e := onvif.NewEnvelope()
		e.Appendf(`<trt:%sResponse />`, operation)
		return e.Bytes(), true
	case "GetAudioOutputs", "GetAudioOutputConfigurations", "GetAudioDecoderConfigurations",
		"GetAudioDecoderConfigurationOptions", "GetVideoSourceModes", "GetOSDs",
		"SetVideoEncoderConfiguration", "SetAudioEncoderConfiguration",
		"GetCompatibleVideoEncoderConfigurations", "GetCompatibleAudioEncoderConfigurations":
		e := onvif.NewEnvelope()
		e.Appendf(`<trt:%sResponse />`, operation)
		return e.Bytes(), true
	case "GetAudioEncoderConfiguration":
		e := onvif.NewEnvelope()
		e.Append(`<trt:GetAudioEncoderConfigurationResponse>
	<trt:Configuration token="aec">
		<tt:Name>AudioEncoderCfg</tt:Name>
		<tt:UseCount>1</tt:UseCount>
		<tt:Encoding>G711</tt:Encoding>
		<tt:Bitrate>64</tt:Bitrate>
		<tt:SampleRate>8</tt:SampleRate>
		<tt:Multicast>
			<tt:Address><tt:Type>IPv4</tt:Type><tt:IPv4Address>0.0.0.0</tt:IPv4Address></tt:Address>
			<tt:Port>0</tt:Port>
			<tt:TTL>0</tt:TTL>
			<tt:AutoStart>false</tt:AutoStart>
		</tt:Multicast>
		<tt:SessionTimeout>PT10S</tt:SessionTimeout>
	</trt:Configuration>
</trt:GetAudioEncoderConfigurationResponse>`)
		return e.Bytes(), true
	case "GetAudioEncoderConfigurationOptions":
		e := onvif.NewEnvelope()
		e.Append(`<trt:GetAudioEncoderConfigurationOptionsResponse>
	<trt:Options>
		<tt:Options>
			<tt:Encoding>G711</tt:Encoding>
			<tt:BitrateList><tt:Items>64</tt:Items></tt:BitrateList>
			<tt:SampleRateList><tt:Items>8</tt:Items></tt:SampleRateList>
		</tt:Options>
	</trt:Options>
</trt:GetAudioEncoderConfigurationOptionsResponse>`)
		return e.Bytes(), true
	case "GetAudioSourceConfiguration":
		e := onvif.NewEnvelope()
		e.Append(`<trt:GetAudioSourceConfigurationResponse>
	<trt:Configuration token="asc">
		<tt:Name>AudioSourceCfg</tt:Name>
		<tt:UseCount>1</tt:UseCount>
		<tt:SourceToken>audio_source_0</tt:SourceToken>
	</trt:Configuration>
</trt:GetAudioSourceConfigurationResponse>`)
		return e.Bytes(), true
	case "GetGuaranteedNumberOfVideoEncoderInstances":
		e := onvif.NewEnvelope()
		e.Append(`<trt:GetGuaranteedNumberOfVideoEncoderInstancesResponse><trt:TotalNumber>2</trt:TotalNumber><trt:H264>2</trt:H264></trt:GetGuaranteedNumberOfVideoEncoderInstancesResponse>`)
		return e.Bytes(), true
	default:
		return nil, false
	}
}
