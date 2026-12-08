package onvif

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AlexxIT/go2rtc/pkg/core"
	"github.com/stretchr/testify/require"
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

	// 1. Device / Media / PTZ GetServiceCapabilities even when envelope declares all namespaces
	allNS := `xmlns:s="http://www.w3.org/2003/05/soap-envelope" xmlns:tds="http://www.onvif.org/ver10/device/wsdl" xmlns:trt="http://www.onvif.org/ver10/media/wsdl" xmlns:tptz="http://www.onvif.org/ver20/ptz/wsdl"`
	w := call("/onvif/device_service", `<s:Envelope `+allNS+`><s:Body><tds:GetServiceCapabilities/></s:Body></s:Envelope>`)
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), "tds:GetServiceCapabilitiesResponse")

	w = call("/onvif/media_service", `<s:Envelope `+allNS+`><s:Body><trt:GetServiceCapabilities/></s:Body></s:Envelope>`)
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), "trt:GetServiceCapabilitiesResponse")

	w = call("/onvif/ptz_service", `<s:Envelope `+allNS+`><s:Body><tptz:GetServiceCapabilities/></s:Body></s:Envelope>`)
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), "tptz:GetServiceCapabilitiesResponse")

	// 2. GetNodes & GetConfigurationOptions & GetStatus
	w = call("/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:GetNodes/></s:Body></s:Envelope>`)
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), "ContinuousPanTiltVelocitySpace")

	w = call("/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:GetConfigurationOptions/></s:Body></s:Envelope>`)
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), "PTZConfigurationOptions")

	w = call("/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:GetStatus><tptz:ProfileToken>cam_miss</tptz:ProfileToken></tptz:GetStatus></s:Body></s:Envelope>`)
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), `x="-0.2500" y="0.5000"`)

	// 3. ContinuousMove directions + zero-velocity stop + explicit Stop
	call("/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:ContinuousMove><tptz:ProfileToken>cam_miss</tptz:ProfileToken><tptz:Velocity><tt:PanTilt x="-0.8" y="0.1"/></tptz:Velocity></tptz:ContinuousMove></s:Body></s:Envelope>`)
	call("/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:ContinuousMove><tptz:ProfileToken>cam_miss</tptz:ProfileToken><tptz:Velocity><tt:PanTilt x="0.8" y="0"/></tptz:Velocity></tptz:ContinuousMove></s:Body></s:Envelope>`)
	call("/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:ContinuousMove><tptz:ProfileToken>cam_miss</tptz:ProfileToken><tptz:Velocity><tt:PanTilt x="0" y="0.6"/></tptz:Velocity></tptz:ContinuousMove></s:Body></s:Envelope>`)
	call("/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:ContinuousMove><tptz:ProfileToken>cam_miss</tptz:ProfileToken><tptz:Velocity><tt:PanTilt x="0" y="-0.6"/></tptz:Velocity></tptz:ContinuousMove></s:Body></s:Envelope>`)
	call("/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:ContinuousMove><tptz:ProfileToken>cam_miss</tptz:ProfileToken><tptz:Velocity><tt:PanTilt x="0" y="0"/></tptz:Velocity></tptz:ContinuousMove></s:Body></s:Envelope>`)
	call("/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:Stop><tptz:ProfileToken>cam_miss</tptz:ProfileToken></tptz:Stop></s:Body></s:Envelope>`)

	require.Equal(t, []string{
		"cam_miss:left",
		"cam_miss:right",
		"cam_miss:up",
		"cam_miss:down",
		"cam_miss:stop",
		"cam_miss:stop",
	}, mock.getMoves())

	// 4. ContinuousMove with short Timeout auto-stops
	call("/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:ContinuousMove><tptz:ProfileToken>cam_miss</tptz:ProfileToken><tptz:Velocity><tt:PanTilt x="0.5" y="0"/></tptz:Velocity><tptz:Timeout>PT0.05S</tptz:Timeout></tptz:ContinuousMove></s:Body></s:Envelope>`)
	require.Eventually(t, func() bool {
		moves := mock.getMoves()
		return len(moves) == 8 && moves[6] == "cam_miss:right" && moves[7] == "cam_miss:stop"
	}, time.Second, 15*time.Millisecond)
}

func TestExtractCodecResolution(t *testing.T) {
	// Real H265 2304x1296 SPS from MJSXJ06CM main stream
	w, h := extractCodecResolution(&core.Codec{
		Name:     core.CodecH265,
		FmtpLine: "sprop-vps=QAEMAf//AWAAAAMAAAMAAAMAAAMAlqwJ;sprop-sps=QgEBAWAAAAMAAAMAAAMAAAMAlqABICAFEWNrkkya5ZwCAAAH0gAAnGgQ;sprop-pps=RAHgdrAmQA==",
	})
	require.Equal(t, 2304, w)
	require.Equal(t, 1296, h)

	// Real H265 640x360 SPS from MJSXJ06CM sub stream
	w, h = extractCodecResolution(&core.Codec{
		Name:     core.CodecH265,
		FmtpLine: "sprop-vps=QAEMAf//AWAAAAMAAAMAAAMAAAMAlqwJ;sprop-sps=QgEBAWAAAAMAAAMAAAMAAAMAlqAFAgFpY2uSTJrlnAIAAAfSAACcaBA=;sprop-pps=RAHgdrAmQA==",
	})
	require.Equal(t, 640, w)
	require.Equal(t, 360, h)
}

type mockPTZZoomHandler struct {
	mockPTZHandler
	zoomOps []string
	zoomPos float64
}

func (m *mockPTZZoomHandler) SupportsZoom(streamName string) bool {
	return streamName == "cam_zoom"
}

func (m *mockPTZZoomHandler) SupportsPTZ(streamName string) bool {
	return streamName == "cam_zoom"
}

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

	w := call("/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:GetNodes/></s:Body></s:Envelope>`)
	require.Contains(t, w.Body.String(), "ContinuousZoomVelocitySpace")

	w = call("/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:GetConfigurations/></s:Body></s:Envelope>`)
	require.Contains(t, w.Body.String(), "ZoomLimits")
	require.Contains(t, w.Body.String(), "DefaultContinuousZoomVelocitySpace")

	w = call("/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:GetStatus><tptz:ProfileToken>cam_zoom</tptz:ProfileToken></tptz:GetStatus></s:Body></s:Envelope>`)
	require.Contains(t, w.Body.String(), `<tt:Zoom x="0.2500"`)

	call("/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:ContinuousMove><tptz:ProfileToken>cam_zoom</tptz:ProfileToken><tptz:Velocity><tt:Zoom x="0.5"/></tptz:Velocity></tptz:ContinuousMove></s:Body></s:Envelope>`)
	call("/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:Stop><tptz:ProfileToken>cam_zoom</tptz:ProfileToken><tptz:PanTilt>false</tptz:PanTilt><tptz:Zoom>true</tptz:Zoom></tptz:Stop></s:Body></s:Envelope>`)
	call("/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:RelativeMove><tptz:ProfileToken>cam_zoom</tptz:ProfileToken><tptz:Translation><tt:Zoom x="-0.2"/></tptz:Translation></tptz:RelativeMove></s:Body></s:Envelope>`)
	call("/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:AbsoluteMove><tptz:ProfileToken>cam_zoom</tptz:ProfileToken><tptz:Position><tt:Zoom x="0.8"/></tptz:Position></tptz:AbsoluteMove></s:Body></s:Envelope>`)

	require.Equal(t, []string{"cont:+", "cont:0", "rel", "abs"}, mock.zoomOps)
	require.InDelta(t, 0.8, mock.zoomPos, 1e-6)
}
