package xiaomi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/AlexxIT/go2rtc/internal/api"
)

const (
	pc02ZoomSIID          = 2
	pc02ZoomPIID          = 20
	pc02ZoomMin           = 10  // 1.0x
	pc02ZoomMax           = 120 // 12.0x
	pc02ZoomStepInterval  = 700 * time.Millisecond
	pc02ZoomMaxContinuous = 10 * time.Second
	pc02ZoomLANTimeout    = 600 * time.Millisecond
	pc02ZoomLANCooldown   = 2 * time.Minute
)

type zoomDeviceState struct {
	mu           sync.Mutex
	opMu         sync.Mutex // serializes hardware SetZoomRatio/GetZoomRatio calls per device
	ratio        int
	synced       bool
	lastSync     time.Time
	lastVia      string
	lanFailUntil time.Time
	stopCh       chan struct{}
	gen          uint64
	reqID        atomic.Int32
}

type zoomTransport interface {
	GetZoomRatio(did, ip, userID, region string) (ratio int, via string, err error)
	SetZoomRatio(did, ip, userID, region string, ratio int) (via string, err error)
}

var (
	zoomStatesMu sync.Mutex
	zoomStates   = map[string]*zoomDeviceState{}

	activeZoomTransport zoomTransport = defaultZoomTransport{}
)

func supportsZoomModel(model string) bool {
	return model == "xiaomi.camera.pc02"
}

func getZoomState(did string) *zoomDeviceState {
	zoomStatesMu.Lock()
	defer zoomStatesMu.Unlock()
	st := zoomStates[did]
	if st == nil {
		st = &zoomDeviceState{ratio: pc02ZoomMin}
		// Seed reqID from timestamp so restarted processes don't collide with miio dedup window.
		st.reqID.Store(int32(time.Now().Unix()%900000) + 1000)
		zoomStates[did] = st
	}
	return st
}

func clampZoomRatio(v int) int {
	if v < pc02ZoomMin {
		return pc02ZoomMin
	}
	if v > pc02ZoomMax {
		return pc02ZoomMax
	}
	return v
}

func zoomRatioToUnit(ratio int) float64 {
	r := clampZoomRatio(ratio)
	return float64(r-pc02ZoomMin) / float64(pc02ZoomMax-pc02ZoomMin)
}

func unitToZoomRatio(pos float64) int {
	if pos < 0 {
		pos = 0
	}
	if pos > 1 {
		pos = 1
	}
	return clampZoomRatio(pc02ZoomMin + int(math.Round(pos*float64(pc02ZoomMax-pc02ZoomMin))))
}

func zoomStepForVelocity(v float64) int {
	mag := math.Abs(v)
	if mag < 1e-6 {
		return 0
	}
	step := int(math.Round(mag * 10.0))
	if step < 5 {
		step = 5
	}
	if step > 20 {
		step = 20
	}
	if v < 0 {
		return -step
	}
	return step
}

type zoomEndpoint struct {
	did     string
	ip      string
	model   string
	userID  string
	region  string
	lanZoom bool
}

func shouldUseLANZoom(q url.Values) bool {
	v := strings.ToLower(strings.TrimSpace(q.Get("lan_zoom")))
	return v == "1" || v == "true"
}

func resolveZoomEndpointByStream(streamName string) (zoomEndpoint, bool) {
	rawURL, ok := findUnderlyingXiaomiURL(streamName, map[string]bool{}, 0)
	if !ok {
		return zoomEndpoint{}, false
	}
	rawURL, _, _ = strings.Cut(rawURL, "#")
	u, err := url.Parse(rawURL)
	if err != nil {
		return zoomEndpoint{}, false
	}
	q := u.Query()
	did := q.Get("did")
	model := q.Get("model")
	if did == "" || !supportsZoomModel(model) {
		return zoomEndpoint{}, false
	}
	var userID, region string
	if u.User != nil {
		userID = u.User.Username()
		region, _ = u.User.Password()
	}
	return zoomEndpoint{
		did:     did,
		ip:      u.Hostname(),
		model:   model,
		userID:  userID,
		region:  region,
		lanZoom: shouldUseLANZoom(q),
	}, true
}

func resolveZoomEndpointByDID(did string) (zoomEndpoint, bool) {
	lanMotionMu.RLock()
	dev := lanMotionDevices[did]
	lanMotionMu.RUnlock()
	if dev != nil {
		return zoomEndpoint{
			did:    dev.did,
			ip:     dev.ip,
			model:  dev.model,
			userID: dev.userID,
			region: dev.region,
		}, supportsZoomModel(dev.model)
	}
	for _, d := range discoverLANMotionDevices() {
		if d.did == did {
			return zoomEndpoint{
				did:    d.did,
				ip:     d.ip,
				model:  d.model,
				userID: d.userID,
				region: d.region,
			}, supportsZoomModel(d.model)
		}
	}
	return zoomEndpoint{}, false
}

type defaultZoomTransport struct{}

type miotZoomPropItem struct {
	SIID  int     `json:"siid"`
	PIID  int     `json:"piid"`
	Value float64 `json:"value"`
	Code  int     `json:"code"`
}

func parseMIoTZoomPropResp(respJSON []byte, expectValue bool) (int, error) {
	trimmed := bytes.TrimSpace(respJSON)
	if len(trimmed) == 0 {
		return 0, errors.New("miot zoom response empty")
	}

	var items []miotZoomPropItem
	if trimmed[0] == '[' {
		// Xiaomi cloudRequest unwraps {"code":0,"result":[...]} and returns the top-level JSON array.
		if err := json.Unmarshal(trimmed, &items); err != nil {
			return 0, err
		}
	} else {
		// Local miio UDP returns {"id":N,"result":[...]}.
		var resp struct {
			Result []miotZoomPropItem `json:"result"`
		}
		if err := json.Unmarshal(trimmed, &resp); err != nil {
			return 0, err
		}
		items = resp.Result
	}

	for _, r := range items {
		if r.SIID == pc02ZoomSIID && r.PIID == pc02ZoomPIID {
			if r.Code != 0 {
				return 0, fmt.Errorf("miot zoom prop 2.20 code=%d", r.Code)
			}
			if expectValue {
				return clampZoomRatio(int(math.Round(r.Value))), nil
			}
			return 0, nil
		}
	}
	if len(items) > 0 && items[0].Code == 0 {
		if expectValue {
			return clampZoomRatio(int(math.Round(items[0].Value))), nil
		}
		return 0, nil
	}
	return 0, errors.New("miot zoom prop 2.20 missing in response")
}

func getDeviceLANToken(did, ip, userID, region string) (string, *lanMotionDevice, error) {
	lanMotionMu.RLock()
	dev := lanMotionDevices[did]
	lanMotionMu.RUnlock()
	if dev == nil {
		dev = &lanMotionDevice{
			did:    did,
			ip:     ip,
			userID: userID,
			region: region,
		}
	}
	tok, err := dev.ensureToken()
	return tok, dev, err
}

func (st *zoomDeviceState) shouldTryLAN() bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	return time.Now().After(st.lanFailUntil)
}

func (st *zoomDeviceState) markLANResult(ok bool) {
	st.mu.Lock()
	if ok {
		st.lanFailUntil = time.Time{}
	} else {
		st.lanFailUntil = time.Now().Add(pc02ZoomLANCooldown)
	}
	st.mu.Unlock()
}

func (defaultZoomTransport) GetZoomRatio(did, ip, userID, region string) (int, string, error) {
	return getZoomRatioWithLAN(did, ip, userID, region, false)
}

func getZoomRatioWithLAN(did, ip, userID, region string, tryLAN bool) (int, string, error) {
	st := getZoomState(did)
	id := st.reqID.Add(1)
	if id <= 0 || id > 1000000 {
		st.reqID.Store(1)
		id = 1
	}

	var lanErr error
	// Local UDP 54321 on newer PC02 firmware can crash/restart miio_client or stall 2s+;
	// use cloud MIoT directly by default unless lan_zoom=1 is explicitly opted in.
	if tryLAN && ip != "" && userID != "" && st.shouldTryLAN() {
		if tok, _, err := getDeviceLANToken(did, ip, userID, region); err == nil && tok != "" {
			reqJSON := fmt.Sprintf(`{"id":%d,"method":"get_properties","params":[{"did":"%s","siid":%d,"piid":%d}]}`, id, did, pc02ZoomSIID, pc02ZoomPIID)
			if resp, err := miioLANCallTimeout(ip, tok, reqJSON, pc02ZoomLANTimeout); err == nil {
				if val, err := parseMIoTZoomPropResp(resp, true); err == nil {
					st.markLANResult(true)
					return val, "lan", nil
				} else {
					lanErr = err
				}
			} else {
				lanErr = err
				st.markLANResult(false)
			}
		} else {
			lanErr = err
		}
	}

	if userID != "" {
		params := fmt.Sprintf(`{"params":[{"did":"%s","siid":%d,"piid":%d}]}`, did, pc02ZoomSIID, pc02ZoomPIID)
		if resp, err := cloudRequest(userID, region, "/miotspec/prop/get", params); err == nil {
			if val, err := parseMIoTZoomPropResp(resp, true); err == nil {
				return val, "cloud", nil
			} else {
				return 0, "", fmt.Errorf("zoom get failed (lan=%v, cloud=%v)", lanErr, err)
			}
		} else {
			return 0, "", fmt.Errorf("zoom get failed (lan=%v, cloud=%v)", lanErr, err)
		}
	}

	return 0, "", fmt.Errorf("zoom get failed: %v", lanErr)
}

func (defaultZoomTransport) SetZoomRatio(did, ip, userID, region string, ratio int) (string, error) {
	return setZoomRatioWithLAN(did, ip, userID, region, ratio, false)
}

func setZoomRatioWithLAN(did, ip, userID, region string, ratio int, tryLAN bool) (string, error) {
	ratio = clampZoomRatio(ratio)
	st := getZoomState(did)
	id := st.reqID.Add(1)
	if id <= 0 || id > 1000000 {
		st.reqID.Store(1)
		id = 1
	}

	var lanErr error
	if tryLAN && ip != "" && userID != "" && st.shouldTryLAN() {
		if tok, _, err := getDeviceLANToken(did, ip, userID, region); err == nil && tok != "" {
			reqJSON := fmt.Sprintf(`{"id":%d,"method":"set_properties","params":[{"did":"%s","siid":%d,"piid":%d,"value":%d}]}`, id, did, pc02ZoomSIID, pc02ZoomPIID, ratio)
			if resp, err := miioLANCallTimeout(ip, tok, reqJSON, pc02ZoomLANTimeout); err == nil {
				if _, err := parseMIoTZoomPropResp(resp, false); err == nil {
					st.markLANResult(true)
					return "lan", nil
				} else {
					lanErr = err
				}
			} else {
				lanErr = err
				st.markLANResult(false)
			}
		} else {
			lanErr = err
		}
	}

	if userID != "" {
		params := fmt.Sprintf(`{"params":[{"did":"%s","siid":%d,"piid":%d,"value":%d}]}`, did, pc02ZoomSIID, pc02ZoomPIID, ratio)
		if resp, err := cloudRequest(userID, region, "/miotspec/prop/set", params); err == nil {
			if _, err := parseMIoTZoomPropResp(resp, false); err == nil {
				return "cloud", nil
			} else {
				return "", fmt.Errorf("zoom set failed (lan=%v, cloud=%v)", lanErr, err)
			}
		} else {
			return "", fmt.Errorf("zoom set failed (lan=%v, cloud=%v)", lanErr, err)
		}
	}

	return "", fmt.Errorf("zoom set failed: %v", lanErr)
}

func warmupZoomStates() {
	for _, dev := range discoverLANMotionDevices() {
		if !supportsZoomModel(dev.model) {
			continue
		}
		ep := zoomEndpoint{
			did:    dev.did,
			ip:     dev.ip,
			model:  dev.model,
			userID: dev.userID,
			region: dev.region,
		}
		go func(e zoomEndpoint) {
			r := ensureZoomSynced(e)
			log.Debug().Str("did", e.did).Int("ratio", r).Msg("[xiaomi] zoom state warmed up")
		}(ep)
	}
}

func ensureZoomSynced(ep zoomEndpoint) int {
	st := getZoomState(ep.did)
	st.mu.Lock()
	if st.synced {
		r := st.ratio
		st.mu.Unlock()
		return r
	}
	st.mu.Unlock()

	st.opMu.Lock()
	defer st.opMu.Unlock()

	st.mu.Lock()
	if st.synced {
		r := st.ratio
		st.mu.Unlock()
		return r
	}
	st.mu.Unlock()

	var val int
	var via string
	var err error
	if ep.lanZoom {
		if _, isDefault := activeZoomTransport.(defaultZoomTransport); isDefault {
			val, via, err = getZoomRatioWithLAN(ep.did, ep.ip, ep.userID, ep.region, true)
		} else {
			val, via, err = activeZoomTransport.GetZoomRatio(ep.did, ep.ip, ep.userID, ep.region)
		}
	} else {
		val, via, err = activeZoomTransport.GetZoomRatio(ep.did, ep.ip, ep.userID, ep.region)
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if err == nil {
		st.ratio = clampZoomRatio(val)
		st.lastVia = via
		st.synced = true
		st.lastSync = time.Now()
	} else if !st.synced {
		// Keep synced=false so subsequent commands re-attempt sync rather than trusting a stale 1.0x assumption.
		st.ratio = pc02ZoomMin
	}
	return st.ratio
}

func applyZoomRatio(ep zoomEndpoint, target int) (int, string, error) {
	target = clampZoomRatio(target)
	st := getZoomState(ep.did)
	st.opMu.Lock()
	defer st.opMu.Unlock()

	var via string
	var err error
	if ep.lanZoom {
		if _, isDefault := activeZoomTransport.(defaultZoomTransport); isDefault {
			via, err = setZoomRatioWithLAN(ep.did, ep.ip, ep.userID, ep.region, target, true)
		} else {
			via, err = activeZoomTransport.SetZoomRatio(ep.did, ep.ip, ep.userID, ep.region, target)
		}
	} else {
		via, err = activeZoomTransport.SetZoomRatio(ep.did, ep.ip, ep.userID, ep.region, target)
	}
	if err != nil {
		// Invalidate cached sync state because hardware may have changed even if response parsing/network failed.
		st.mu.Lock()
		st.synced = false
		st.mu.Unlock()
		return 0, "", err
	}
	st.mu.Lock()
	st.ratio = target
	st.synced = true
	st.lastSync = time.Now()
	st.lastVia = via
	st.mu.Unlock()

	log.Debug().Str("did", ep.did).Int("ratio", target).Float64("zoom", float64(target)/10.0).Str("via", via).Msg("[xiaomi] zoom updated")
	return target, via, nil
}

func stopContinuousZoomLocked(st *zoomDeviceState) {
	st.gen++
	if st.stopCh != nil {
		close(st.stopCh)
		st.stopCh = nil
	}
}

func (onvifPTZBridge) SupportsZoom(streamName string) bool {
	_, ok := resolveZoomEndpointByStream(streamName)
	return ok
}

func (onvifPTZBridge) ZoomPosition(streamName string) (float64, bool) {
	ep, ok := resolveZoomEndpointByStream(streamName)
	if !ok {
		return 0, false
	}
	st := getZoomState(ep.did)
	st.mu.Lock()
	r := st.ratio
	st.mu.Unlock()
	return zoomRatioToUnit(r), true
}

func (onvifPTZBridge) AbsoluteZoom(streamName string, position float64) error {
	ep, ok := resolveZoomEndpointByStream(streamName)
	if !ok {
		return errors.New("xiaomi: stream does not support zoom")
	}
	st := getZoomState(ep.did)
	st.mu.Lock()
	stopContinuousZoomLocked(st)
	st.mu.Unlock()

	_, _, err := applyZoomRatio(ep, unitToZoomRatio(position))
	return err
}

func (onvifPTZBridge) RelativeZoom(streamName string, delta float64) error {
	ep, ok := resolveZoomEndpointByStream(streamName)
	if !ok {
		return errors.New("xiaomi: stream does not support zoom")
	}
	st := getZoomState(ep.did)
	st.mu.Lock()
	stopContinuousZoomLocked(st)
	st.mu.Unlock()

	cur := ensureZoomSynced(ep)
	step := int(math.Round(delta * float64(pc02ZoomMax-pc02ZoomMin)))
	if step == 0 && math.Abs(delta) >= 1e-6 {
		if delta > 0 {
			step = 10
		} else {
			step = -10
		}
	}
	next := clampZoomRatio(cur + step)
	if next == cur && !(step < 0 && cur == pc02ZoomMin) {
		return nil
	}
	_, _, err := applyZoomRatio(ep, next)
	return err
}

func (onvifPTZBridge) ContinuousZoom(streamName string, velocity float64) error {
	ep, ok := resolveZoomEndpointByStream(streamName)
	if !ok {
		return errors.New("xiaomi: stream does not support zoom")
	}

	st := getZoomState(ep.did)
	st.mu.Lock()
	stopContinuousZoomLocked(st)
	step := zoomStepForVelocity(velocity)
	if step == 0 {
		st.mu.Unlock()
		return nil
	}
	stopCh := make(chan struct{})
	st.stopCh = stopCh
	gen := st.gen
	st.mu.Unlock()

	// Immediate first step so a quick click on '+' / '-' responds instantly.
	cur := ensureZoomSynced(ep)
	next := clampZoomRatio(cur + step)
	// Always dispatch when zooming out at min boundary so an out-of-sync camera can never get stuck zoomed in.
	if next != cur || (step < 0 && cur == pc02ZoomMin) {
		if _, _, err := applyZoomRatio(ep, next); err != nil {
			st.mu.Lock()
			if st.stopCh == stopCh {
				stopContinuousZoomLocked(st)
			}
			st.mu.Unlock()
			return err
		}
	}
	if (step > 0 && next >= pc02ZoomMax) || (step < 0 && next <= pc02ZoomMin) {
		st.mu.Lock()
		if st.stopCh == stopCh {
			stopContinuousZoomLocked(st)
		}
		st.mu.Unlock()
		return nil
	}

	go func() {
		deadline := time.NewTimer(pc02ZoomMaxContinuous)
		defer deadline.Stop()

		for {
			wait := time.NewTimer(pc02ZoomStepInterval)
			select {
			case <-stopCh:
				wait.Stop()
				return
			case <-deadline.C:
				wait.Stop()
				st.mu.Lock()
				if st.stopCh == stopCh {
					stopContinuousZoomLocked(st)
				}
				st.mu.Unlock()
				return
			case <-wait.C:
			}

			st.mu.Lock()
			if st.gen != gen {
				st.mu.Unlock()
				return
			}
			cur := st.ratio
			st.mu.Unlock()

			next := clampZoomRatio(cur + step)
			if next == cur {
				st.mu.Lock()
				if st.stopCh == stopCh {
					stopContinuousZoomLocked(st)
				}
				st.mu.Unlock()
				return
			}
			if _, _, err := applyZoomRatio(ep, next); err != nil {
				log.Warn().Err(err).Str("did", ep.did).Msg("[xiaomi] continuous zoom step failed")
				st.mu.Lock()
				if st.stopCh == stopCh {
					stopContinuousZoomLocked(st)
				}
				st.mu.Unlock()
				return
			}
		}
	}()

	return nil
}

func apiXiaomiZoom(w http.ResponseWriter, r *http.Request) {
	did := strings.TrimSpace(r.URL.Query().Get("did"))
	if did == "" {
		http.Error(w, "missing did", http.StatusBadRequest)
		return
	}
	ep, ok := resolveZoomEndpointByDID(did)
	if !ok {
		http.Error(w, "device not found or does not support zoom", http.StatusNotFound)
		return
	}

	switch r.Method {
	case http.MethodGet:
		if r.URL.Query().Get("refresh") == "1" {
			var val int
	var via string
	var err error
	if ep.lanZoom {
		if _, isDefault := activeZoomTransport.(defaultZoomTransport); isDefault {
			val, via, err = getZoomRatioWithLAN(ep.did, ep.ip, ep.userID, ep.region, true)
		} else {
			val, via, err = activeZoomTransport.GetZoomRatio(ep.did, ep.ip, ep.userID, ep.region)
		}
	} else {
		val, via, err = activeZoomTransport.GetZoomRatio(ep.did, ep.ip, ep.userID, ep.region)
	}
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
			st := getZoomState(ep.did)
			st.mu.Lock()
			st.ratio = clampZoomRatio(val)
			st.synced = true
			st.lastVia = via
			st.mu.Unlock()
		}
		ratio := ensureZoomSynced(ep)
		st := getZoomState(ep.did)
		st.mu.Lock()
		via := st.lastVia
		st.mu.Unlock()
		api.ResponseJSON(w, map[string]any{
			"did":   ep.did,
			"model": ep.model,
			"ratio": ratio,
			"zoom":  float64(ratio) / 10.0,
			"min":   pc02ZoomMin,
			"max":   pc02ZoomMax,
			"via":   via,
		})

	case http.MethodPost:
		var target int
		if raw := r.URL.Query().Get("ratio"); raw != "" {
			v, err := strconv.Atoi(raw)
			if err != nil {
				http.Error(w, "invalid ratio integer (10..120)", http.StatusBadRequest)
				return
			}
			target = clampZoomRatio(v)
		} else if raw := r.URL.Query().Get("x"); raw != "" {
			v, err := strconv.ParseFloat(raw, 64)
			if err != nil {
				http.Error(w, "invalid zoom multiplier x (1.0..12.0)", http.StatusBadRequest)
				return
			}
			target = clampZoomRatio(int(math.Round(v * 10.0)))
		} else {
			http.Error(w, "missing ratio (10..120) or x (1.0..12.0)", http.StatusBadRequest)
			return
		}

		st := getZoomState(ep.did)
		st.mu.Lock()
		stopContinuousZoomLocked(st)
		st.mu.Unlock()

		ratio, via, err := applyZoomRatio(ep, target)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		api.ResponseJSON(w, map[string]any{
			"did":   ep.did,
			"model": ep.model,
			"ratio": ratio,
			"zoom":  float64(ratio) / 10.0,
			"via":   via,
		})

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}
