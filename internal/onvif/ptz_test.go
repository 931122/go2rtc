package onvif

import (
	"encoding/base64"
	"encoding/binary"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AlexxIT/go2rtc/pkg/core"
)

type mockPTZHandler struct {
	mu    sync.Mutex
	moves []string
}

func (m *mockPTZHandler) SupportsPTZ(streamName string) bool {
	return streamName == "cam_miss"
}

func (m *mockPTZHandler) MovePTZ(streamName string, dir PTZDirection) error {
	m.mu.Lock()
	m.moves = append(m.moves, streamName+":"+string(dir))
	m.mu.Unlock()
	return nil
}

func (m *mockPTZHandler) PTZPosition(streamName string) (float64, float64, bool) {
	if streamName == "cam_miss" {
		return -0.25, 0.5, true
	}
	return 0, 0, false
}

func (m *mockPTZHandler) getMoves() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, len(m.moves))
	copy(out, m.moves)
	return out
}

func TestONVIFPTZDispatch(t *testing.T) {
	mock := &mockPTZHandler{}
	ptzHandlersMu.Lock()
	orig := ptzHandlers
	ptzHandlers = []PTZHandler{mock}
	ptzHandlersMu.Unlock()
	t.Cleanup(func() {
		cancelPTZStopTimer("cam_miss")
		ptzHandlersMu.Lock()
		ptzHandlers = orig
		ptzHandlersMu.Unlock()
	})

	call := func(path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		r.Host = "192.0.2.5:1984"
		w := httptest.NewRecorder()
		onvifDeviceService(w, r)
		return w
	}

	allNS := `xmlns:s="http://www.w3.org/2003/05/soap-envelope" xmlns:tds="http://www.onvif.org/ver10/device/wsdl" xmlns:trt="http://www.onvif.org/ver10/media/wsdl" xmlns:tptz="http://www.onvif.org/ver20/ptz/wsdl"`
	for _, tc := range []struct {
		path string
		body string
		want string
	}{
		{"/onvif/device_service", `<s:Envelope ` + allNS + `><s:Body><tds:GetServiceCapabilities/></s:Body></s:Envelope>`, "tds:GetServiceCapabilitiesResponse"},
		{"/onvif/media_service", `<s:Envelope ` + allNS + `><s:Body><trt:GetServiceCapabilities/></s:Body></s:Envelope>`, "trt:GetServiceCapabilitiesResponse"},
		{"/onvif/ptz_service", `<s:Envelope ` + allNS + `><s:Body><tptz:GetServiceCapabilities/></s:Body></s:Envelope>`, "tptz:GetServiceCapabilitiesResponse"},
		{"/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:GetNodes/></s:Body></s:Envelope>`, "ContinuousPanTiltVelocitySpace"},
		{"/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:GetConfigurationOptions/></s:Body></s:Envelope>`, "PTZConfigurationOptions"},
		{"/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:GetStatus><tptz:ProfileToken>cam_miss</tptz:ProfileToken></tptz:GetStatus></s:Body></s:Envelope>`, `x="-0.2500" y="0.5000"`},
	} {
		w := call(tc.path, tc.body)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), tc.want) {
			t.Fatalf("%s: code=%d want %q in %s", tc.path, w.Code, tc.want, w.Body.String())
		}
	}

	call("/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:ContinuousMove><tptz:ProfileToken>cam_miss</tptz:ProfileToken><tptz:Velocity><tt:PanTilt x="-0.8" y="0.1"/></tptz:Velocity></tptz:ContinuousMove></s:Body></s:Envelope>`)
	call("/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:ContinuousMove><tptz:ProfileToken>cam_miss</tptz:ProfileToken><tptz:Velocity><tt:PanTilt x="0.8" y="0"/></tptz:Velocity></tptz:ContinuousMove></s:Body></s:Envelope>`)
	call("/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:ContinuousMove><tptz:ProfileToken>cam_miss</tptz:ProfileToken><tptz:Velocity><tt:PanTilt x="0" y="0.6"/></tptz:Velocity></tptz:ContinuousMove></s:Body></s:Envelope>`)
	call("/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:ContinuousMove><tptz:ProfileToken>cam_miss</tptz:ProfileToken><tptz:Velocity><tt:PanTilt x="0" y="-0.6"/></tptz:Velocity></tptz:ContinuousMove></s:Body></s:Envelope>`)
	call("/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:ContinuousMove><tptz:ProfileToken>cam_miss</tptz:ProfileToken><tptz:Velocity><tt:PanTilt x="0" y="0"/></tptz:Velocity></tptz:ContinuousMove></s:Body></s:Envelope>`)
	call("/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:Stop><tptz:ProfileToken>cam_miss</tptz:ProfileToken></tptz:Stop></s:Body></s:Envelope>`)

	want := []string{"cam_miss:left", "cam_miss:right", "cam_miss:up", "cam_miss:down", "cam_miss:stop", "cam_miss:stop"}
	if got := mock.getMoves(); !reflect.DeepEqual(got, want) {
		t.Fatalf("moves = %v, want %v", got, want)
	}

	call("/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:ContinuousMove><tptz:ProfileToken>cam_miss</tptz:ProfileToken><tptz:Velocity><tt:PanTilt x="0.5" y="0"/></tptz:Velocity><tptz:Timeout>PT0.05S</tptz:Timeout></tptz:ContinuousMove></s:Body></s:Envelope>`)
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		moves := mock.getMoves()
		if len(moves) == 8 && moves[6] == "cam_miss:right" && moves[7] == "cam_miss:stop" {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("auto-stop did not fire; moves=%v", mock.getMoves())
}

func TestExtractCodecResolution(t *testing.T) {
	w, h := extractCodecResolution(&core.Codec{
		Name:     core.CodecH265,
		FmtpLine: "sprop-vps=QAEMAf//AWAAAAMAAAMAAAMAAAMAlqwJ;sprop-sps=QgEBAWAAAAMAAAMAAAMAAAMAlqABICAFEWNrkkya5ZwCAAAH0gAAnGgQ;sprop-pps=RAHgdrAmQA==",
	})
	if w != 2304 || h != 1296 {
		t.Fatalf("got %dx%d, want 2304x1296", w, h)
	}

	w, h = extractCodecResolution(&core.Codec{
		Name:     core.CodecH265,
		FmtpLine: "sprop-vps=QAEMAf//AWAAAAMAAAMAAAMAAAMAlqwJ;sprop-sps=QgEBAWAAAAMAAAMAAAMAAAMAlqAFAgFpY2uSTJrlnAIAAAfSAACcaBA=;sprop-pps=RAHgdrAmQA==",
	})
	if w != 640 || h != 360 {
		t.Fatalf("got %dx%d, want 640x360", w, h)
	}

	// EZVIZ/Hikvision H.265 streams placing HEVC SPS/PPS in H.264-style sprop-parameter-sets
	w, h = extractCodecResolution(&core.Codec{
		Name:     core.CodecH265,
		FmtpLine: "profile-level-id=420029; packetization-mode=1; sprop-parameter-sets=QgEBAWAAAAMAAAMAAAMAAAMAlqAB4CACHFja5JMmuWdEMyIRAAAAAHAA,RAHgdrAmQA==",
	})
	if w != 3840 || h != 2160 {
		t.Fatalf("got %dx%d, want 3840x2160", w, h)
	}

	w, h = extractCodecResolution(&core.Codec{
		Name:     core.CodecH265,
		FmtpLine: "profile-level-id=420029; packetization-mode=1; sprop-parameter-sets=QgEBAWAAAAMAAAMAAAMAAAMAXaACgIAtFja5JMmuWcBEMyIRAQAAAHA=,RAHgdrAmQA==",
	})
	if w != 1280 || h != 720 {
		t.Fatalf("got %dx%d, want 1280x720", w, h)
	}

	// VPS + SPS + PPS inside sprop-parameter-sets must still pick the HEVC SPS (NALU type 33)
	w, h = extractCodecResolution(&core.Codec{
		Name:     core.CodecH265,
		FmtpLine: "sprop-parameter-sets=QAEMAf//AWAAAAMAAAMAAAMAAAMAlqwJ,QgEBAWAAAAMAAAMAAAMAAAMAlqAB4CACHFja5JMmuWdEMyIRAAAAAHAA,RAHgdrAmQA==; packetization-mode=1",
	})
	if w != 3840 || h != 2160 {
		t.Fatalf("got %dx%d, want 3840x2160 with leading VPS", w, h)
	}

	// In-band AVCC SPS extraction when SDP FmtpLine is stripped/empty
	sps4k, err := base64.StdEncoding.DecodeString("QgEBAWAAAAMAAAMAAAMAAAMAlqAB4CACHFja5JMmuWdEMyIRAAAAAHAA")
	if err != nil {
		t.Fatalf("decode sps4k: %v", err)
	}
	avcc := binary.BigEndian.AppendUint32(nil, uint32(len(sps4k)))
	avcc = append(avcc, sps4k...)
	w, h = extractAVCCResolution(core.CodecH265, avcc)
	if w != 3840 || h != 2160 {
		t.Fatalf("extractAVCCResolution got %dx%d, want 3840x2160", w, h)
	}
}

type mockPTZZoomHandler struct {
	mockPTZHandler
	zoomOps []string
	zoomPos float64
}

func (m *mockPTZZoomHandler) SupportsZoom(streamName string) bool { return streamName == "cam_zoom" }
func (m *mockPTZZoomHandler) SupportsPTZ(streamName string) bool  { return streamName == "cam_zoom" }

func (m *mockPTZZoomHandler) ContinuousZoom(streamName string, velocity float64) error {
	m.mu.Lock()
	if velocity > 0 {
		m.zoomOps = append(m.zoomOps, "cont:+")
	} else if velocity < 0 {
		m.zoomOps = append(m.zoomOps, "cont:-")
	} else {
		m.zoomOps = append(m.zoomOps, "cont:0")
	}
	m.mu.Unlock()
	return nil
}

func (m *mockPTZZoomHandler) RelativeZoom(streamName string, delta float64) error {
	m.mu.Lock()
	m.zoomOps = append(m.zoomOps, "rel")
	m.mu.Unlock()
	return nil
}

func (m *mockPTZZoomHandler) AbsoluteZoom(streamName string, position float64) error {
	m.mu.Lock()
	m.zoomPos = position
	m.zoomOps = append(m.zoomOps, "abs")
	m.mu.Unlock()
	return nil
}

func (m *mockPTZZoomHandler) ZoomPosition(streamName string) (float64, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.zoomPos, true
}

func TestONVIFZoomDispatchAndSpaces(t *testing.T) {
	mock := &mockPTZZoomHandler{zoomPos: 0.25}
	ptzHandlersMu.Lock()
	orig := ptzHandlers
	ptzHandlers = []PTZHandler{mock}
	ptzHandlersMu.Unlock()
	t.Cleanup(func() {
		ptzHandlersMu.Lock()
		ptzHandlers = orig
		ptzHandlersMu.Unlock()
	})

	cam := &virtualCamera{
		Name:      "ZoomCam",
		Port:      1985,
		Streams:   []string{"cam_zoom"},
		streamSet: map[string]bool{"cam_zoom": true},
	}

	call := func(path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		r.Host = "192.0.2.10:1985"
		w := httptest.NewRecorder()
		cam.httpHandler().ServeHTTP(w, r)
		return w
	}

	if w := call("/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:GetNodes/></s:Body></s:Envelope>`); !strings.Contains(w.Body.String(), "ContinuousZoomVelocitySpace") {
		t.Fatalf("missing ContinuousZoomVelocitySpace: %s", w.Body.String())
	}
	if w := call("/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:GetConfigurations/></s:Body></s:Envelope>`); !strings.Contains(w.Body.String(), "ZoomLimits") || !strings.Contains(w.Body.String(), "DefaultContinuousZoomVelocitySpace") {
		t.Fatalf("missing ZoomLimits in GetConfigurations: %s", w.Body.String())
	}
	if w := call("/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:GetStatus><tptz:ProfileToken>cam_zoom</tptz:ProfileToken></tptz:GetStatus></s:Body></s:Envelope>`); !strings.Contains(w.Body.String(), `<tt:Zoom x="0.2500"`) {
		t.Fatalf("missing Zoom status: %s", w.Body.String())
	}

	call("/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:ContinuousMove><tptz:ProfileToken>cam_zoom</tptz:ProfileToken><tptz:Velocity><tt:Zoom x="0.5"/></tptz:Velocity></tptz:ContinuousMove></s:Body></s:Envelope>`)
	call("/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:Stop><tptz:ProfileToken>cam_zoom</tptz:ProfileToken><tptz:PanTilt>false</tptz:PanTilt><tptz:Zoom>true</tptz:Zoom></tptz:Stop></s:Body></s:Envelope>`)
	call("/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:Stop><tptz:ProfileToken>cam_zoom</tptz:ProfileToken><tptz:Zoom>true</tptz:Zoom></tptz:Stop></s:Body></s:Envelope>`)
	call("/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:RelativeMove><tptz:ProfileToken>cam_zoom</tptz:ProfileToken><tptz:Translation><tt:Zoom x="-0.2"/></tptz:Translation></tptz:RelativeMove></s:Body></s:Envelope>`)
	call("/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:AbsoluteMove><tptz:ProfileToken>cam_zoom</tptz:ProfileToken><tptz:Position><tt:Zoom x="0.8"/></tptz:Position></tptz:AbsoluteMove></s:Body></s:Envelope>`)

	wantOps := []string{"cont:+", "cont:0", "cont:0", "rel", "abs"}
	if !reflect.DeepEqual(mock.zoomOps, wantOps) {
		t.Fatalf("zoomOps = %v, want %v", mock.zoomOps, wantOps)
	}
	if len(mock.getMoves()) != 0 {
		t.Fatalf("zoom-only Stop must not emit PanTilt stop, got moves=%v", mock.getMoves())
	}
	if math.Abs(mock.zoomPos-0.8) > 1e-6 {
		t.Fatalf("zoomPos = %v, want 0.8", mock.zoomPos)
	}
}
