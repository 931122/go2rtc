package xiaomi

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/AlexxIT/go2rtc/internal/streams"
	"github.com/AlexxIT/go2rtc/pkg/core"
	"github.com/stretchr/testify/require"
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

	_, err := streams.New("zoom_pc02", "xiaomi://1000001:cn@192.0.2.20?did=200000002&model=xiaomi.camera.pc02&subtype=2")
	require.NoError(t, err)
	_, err = streams.New("zoom_old", "xiaomi://1000001:cn@192.0.2.10?did=100000001&model=chuangmi.camera.021a04&subtype=2")
	require.NoError(t, err)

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
	require.True(t, bridge.SupportsZoom("zoom_pc02"))
	require.False(t, bridge.SupportsZoom("zoom_old"))

	// AbsoluteZoom 0.5 -> ratio 65 (6.5x)
	require.NoError(t, bridge.AbsoluteZoom("zoom_pc02", 0.5))
	pos, ok := bridge.ZoomPosition("zoom_pc02")
	require.True(t, ok)
	require.InDelta(t, 0.5, pos, 0.01)

	// RelativeZoom -0.1 -> ratio 54
	require.NoError(t, bridge.RelativeZoom("zoom_pc02", -0.1))
	require.Equal(t, []int{65, 54}, mock.getHistory())

	// ContinuousZoom in (+) immediately steps +10 -> 64, then Stop cancels ticker
	require.NoError(t, bridge.ContinuousZoom("zoom_pc02", 1.0))
	require.Equal(t, []int{65, 54, 64}, mock.getHistory())
	require.NoError(t, bridge.ContinuousZoom("zoom_pc02", 0))
	time.Sleep(50 * time.Millisecond)

	// HTTP /api/xiaomi/zoom GET & POST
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
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), `"ratio":35`)
	require.Contains(t, w.Body.String(), `"via":"lan"`)

	r = httptest.NewRequest(http.MethodGet, "/api/xiaomi/zoom?did=200000002", nil)
	w = httptest.NewRecorder()
	apiXiaomiZoom(w, r)
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), `"zoom":3.5`)
}

func TestParseMIoTZoomPropResp(t *testing.T) {
	v, err := parseMIoTZoomPropResp([]byte(`{"id":1,"result":[{"did":"200000002","siid":2,"piid":20,"value":35,"code":0}]}`), true)
	require.NoError(t, err)
	require.Equal(t, 35, v)

	_, err = parseMIoTZoomPropResp([]byte(`{"id":2,"result":[{"did":"200000002","siid":2,"piid":20,"code":0}]}`), false)
	require.NoError(t, err)

	_, err = parseMIoTZoomPropResp([]byte(`{"id":3,"result":[{"did":"200000002","siid":2,"piid":20,"code":-4004}]}`), false)
	require.Error(t, err)
}
