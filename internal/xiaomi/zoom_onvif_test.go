package xiaomi

import (
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AlexxIT/go2rtc/internal/streams"
	"github.com/AlexxIT/go2rtc/pkg/core"
)

type mockZoomTransport struct {
	mu      sync.Mutex
	ratio   int
	history []int
}

func (m *mockZoomTransport) GetZoomRatio(did, ip, userID, region string) (int, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.ratio, "lan", nil
}

func (m *mockZoomTransport) SetZoomRatio(did, ip, userID, region string, ratio int) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ratio = ratio
	m.history = append(m.history, ratio)
	return "lan", nil
}

func (m *mockZoomTransport) getHistory() []int {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]int, len(m.history))
	copy(out, m.history)
	return out
}

func TestPC02ZoomBridgeAndAPI(t *testing.T) {
	noop := func(string) (core.Producer, error) { return nil, nil }
	streams.HandleFunc("xiaomi", noop)

	if _, err := streams.New("zoom_pc02", "xiaomi://1000001:cn@192.0.2.20?did=200000002&model=xiaomi.camera.pc02&subtype=2"); err != nil {
		t.Fatal(err)
	}
	if _, err := streams.New("zoom_old", "xiaomi://1000001:cn@192.0.2.10?did=100000001&model=chuangmi.camera.021a04&subtype=2"); err != nil {
		t.Fatal(err)
	}

	mock := &mockZoomTransport{ratio: 10}
	origTransport := activeZoomTransport
	activeZoomTransport = mock
	zoomStatesMu.Lock()
	delete(zoomStates, "200000002")
	zoomStatesMu.Unlock()
	t.Cleanup(func() {
		st := getZoomState("200000002")
		st.mu.Lock()
		stopContinuousZoomLocked(st)
		st.mu.Unlock()
		activeZoomTransport = origTransport
		zoomStatesMu.Lock()
		delete(zoomStates, "200000002")
		zoomStatesMu.Unlock()
	})

	var bridge onvifPTZBridge
	if !bridge.SupportsZoom("zoom_pc02") || bridge.SupportsZoom("zoom_old") {
		t.Fatal("unexpected SupportsZoom results")
	}

	if err := bridge.AbsoluteZoom("zoom_pc02", 0.5); err != nil {
		t.Fatal(err)
	}
	pos, ok := bridge.ZoomPosition("zoom_pc02")
	if !ok || math.Abs(pos-0.5) > 0.01 {
		t.Fatalf("unexpected zoom position: %v ok=%v", pos, ok)
	}

	if err := bridge.RelativeZoom("zoom_pc02", -0.1); err != nil {
		t.Fatal(err)
	}
	if got := mock.getHistory(); !reflect.DeepEqual(got, []int{65, 54}) {
		t.Fatalf("history = %v, want [65 54]", got)
	}

	if err := bridge.ContinuousZoom("zoom_pc02", 1.0); err != nil {
		t.Fatal(err)
	}
	if got := mock.getHistory(); !reflect.DeepEqual(got, []int{65, 54, 64}) {
		t.Fatalf("history = %v, want [65 54 64]", got)
	}
	if err := bridge.ContinuousZoom("zoom_pc02", 0); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)

	lanMotionMu.Lock()
	lanMotionDevices["200000002"] = &lanMotionDevice{
		did:    "200000002",
		ip:     "192.0.2.20",
		model:  "xiaomi.camera.pc02",
		userID: "1000001",
		region: "cn",
	}
	lanMotionMu.Unlock()
	t.Cleanup(func() {
		lanMotionMu.Lock()
		delete(lanMotionDevices, "200000002")
		lanMotionMu.Unlock()
	})

	r := httptest.NewRequest(http.MethodPost, "/api/xiaomi/zoom?did=200000002&x=3.5", nil)
	w := httptest.NewRecorder()
	apiXiaomiZoom(w, r)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"ratio":35`) || !strings.Contains(w.Body.String(), `"via":"lan"`) {
		t.Fatalf("unexpected POST /api/xiaomi/zoom: %d %s", w.Code, w.Body.String())
	}

	r = httptest.NewRequest(http.MethodGet, "/api/xiaomi/zoom?did=200000002", nil)
	w = httptest.NewRecorder()
	apiXiaomiZoom(w, r)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"zoom":3.5`) {
		t.Fatalf("unexpected GET /api/xiaomi/zoom: %d %s", w.Code, w.Body.String())
	}
}

func TestParseMIoTZoomPropResp(t *testing.T) {
	// Local miio UDP response: {"id":...,"result":[...]}
	v, err := parseMIoTZoomPropResp([]byte(`{"id":1,"result":[{"did":"200000002","siid":2,"piid":20,"value":35,"code":0}]}`), true)
	if err != nil || v != 35 {
		t.Fatalf("lan get: got v=%d err=%v, want 35 nil", v, err)
	}
	if _, err = parseMIoTZoomPropResp([]byte(`{"id":2,"result":[{"did":"200000002","siid":2,"piid":20,"code":0}]}`), false); err != nil {
		t.Fatalf("lan set: unexpected err: %v", err)
	}
	if _, err = parseMIoTZoomPropResp([]byte(`{"id":3,"result":[{"did":"200000002","siid":2,"piid":20,"code":-4004}]}`), false); err == nil {
		t.Fatal("lan error code: expected error for code -4004")
	}

	// Xiaomi cloudRequest response: unwrapped top-level JSON array [...]
	v, err = parseMIoTZoomPropResp([]byte(`[{"did":"200000002","siid":2,"piid":20,"value":45,"code":0,"updateTime":1766000000}]`), true)
	if err != nil || v != 45 {
		t.Fatalf("cloud get: got v=%d err=%v, want 45 nil", v, err)
	}
	if _, err = parseMIoTZoomPropResp([]byte(`[{"did":"200000002","siid":2,"piid":20,"code":0}]`), false); err != nil {
		t.Fatalf("cloud set: unexpected err: %v", err)
	}
	if _, err = parseMIoTZoomPropResp([]byte(`[{"did":"200000002","siid":2,"piid":20,"code":-704042011}]`), false); err == nil {
		t.Fatal("cloud error code: expected error")
	}
}

func TestZoomOutAtMinStillDispatchesAndLANCooldown(t *testing.T) {
	noop := func(string) (core.Producer, error) { return nil, nil }
	streams.HandleFunc("xiaomi", noop)
	if _, err := streams.New("zoom_pc02_min", "xiaomi://1000001:cn@192.0.2.21?did=200000003&model=xiaomi.camera.pc02&subtype=2"); err != nil {
		t.Fatal(err)
	}

	mock := &mockZoomTransport{ratio: pc02ZoomMin}
	origTransport := activeZoomTransport
	activeZoomTransport = mock
	zoomStatesMu.Lock()
	delete(zoomStates, "200000003")
	zoomStatesMu.Unlock()
	t.Cleanup(func() {
		st := getZoomState("200000003")
		st.mu.Lock()
		stopContinuousZoomLocked(st)
		st.mu.Unlock()
		activeZoomTransport = origTransport
		zoomStatesMu.Lock()
		delete(zoomStates, "200000003")
		zoomStatesMu.Unlock()
	})

	var bridge onvifPTZBridge
	if err := bridge.ContinuousZoom("zoom_pc02_min", -0.5); err != nil {
		t.Fatal(err)
	}
	if got := mock.getHistory(); !reflect.DeepEqual(got, []int{pc02ZoomMin}) {
		t.Fatalf("expected zoom-out at min to still dispatch reset 10, got %v", got)
	}

	st := getZoomState("200000003")
	if !st.shouldTryLAN() {
		t.Fatal("expected LAN enabled initially")
	}
	st.markLANResult(false)
	if st.shouldTryLAN() {
		t.Fatal("expected LAN in cooldown after failure")
	}
	st.markLANResult(true)
	if !st.shouldTryLAN() {
		t.Fatal("expected LAN re-enabled after success")
	}
}
