package onvif

import (
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/AlexxIT/go2rtc/pkg/onvif"
	"github.com/stretchr/testify/require"
)

func TestVirtualCamerasDiscoveryAndIsolation(t *testing.T) {
	cams := buildVirtualCameras([]virtualCameraConfig{
		{
			Name:         "Cam A & Front",
			Listen:       ":1985",
			Manufacturer: "VendorA",
			Model:        "Model A <4K>",
			Serial:       "SER-A-001",
			Streams:      []string{"cam_a_hd", "cam_a_sd", "cam_a_hd"},
		},
		{
			Name:    "Cam_B",
			Listen:  ":1986",
			Model:   "Model_B",
			Serial:  "SER-B-002",
			MAC:     "02:aa:bb:cc:dd:02",
			Streams: []string{"cam_b_hd", "cam_b_sd"},
		},
	})
	require.Len(t, cams, 2)
	camA, camB := cams[0], cams[1]

	// Streams deduplicated and order preserved.
	require.Equal(t, []string{"cam_a_hd", "cam_a_sd"}, camA.Streams)
	require.Equal(t, []string{"cam_b_hd", "cam_b_sd"}, camB.Streams)

	// Distinct MACs and UUIDs.
	require.NotEqual(t, camA.MAC, camB.MAC)
	require.Equal(t, "02:AA:BB:CC:DD:02", camB.MAC)
	require.NotEqual(t, camA.deviceUUID("192.0.2.10"), camB.deviceUUID("192.0.2.10"))

	// Discovery targets: only virtual cameras when advertiseMainPort is false.
	virtualCamMu.Lock()
	origCams := virtualCameras
	origAdv := advertiseMainPort
	virtualCameras = cams
	advertiseMainPort = false
	virtualCamMu.Unlock()
	t.Cleanup(func() {
		virtualCamMu.Lock()
		virtualCameras = origCams
		advertiseMainPort = origAdv
		virtualCamMu.Unlock()
	})

	targets := getDiscoveryTargets("192.0.2.10", nil, 1984)
	require.Len(t, targets, 2)
	require.Equal(t, 1985, targets[0].Port)
	require.Equal(t, 1986, targets[1].Port)
	require.NotEqual(t, targets[0].UUID, targets[1].UUID)

	var v any
	for _, tgt := range targets {
		pm := buildProbeMatchWithMeta("urn:uuid:probe-1", tgt.UUID, "192.0.2.10", tgt.Port, tgt.Name, tgt.Model)
		require.NoError(t, xml.Unmarshal(pm, &v))
		require.Contains(t, string(pm), tgt.UUID)
	}

	virtualCamMu.Lock()
	advertiseMainPort = true
	virtualCamMu.Unlock()
	require.Len(t, getDiscoveryTargets("192.0.2.10", nil, 1984), 3)

	// HTTP SOAP endpoints for Cam A and Cam B.
	callCam := func(cam *virtualCamera, host, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		r.Host = host
		w := httptest.NewRecorder()
		cam.httpHandler().ServeHTTP(w, r)
		return w
	}

	// DeviceInformation & XML escaping.
	w := callCam(camA, "192.0.2.10:1985", "/onvif/device_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tds:GetDeviceInformation/></s:Body></s:Envelope>`)
	require.Equal(t, http.StatusOK, w.Code)
	require.NoError(t, xml.Unmarshal(w.Body.Bytes(), &v))
	require.Contains(t, w.Body.String(), "<tds:Manufacturer>VendorA</tds:Manufacturer>")
	require.Contains(t, w.Body.String(), "<tds:Model>Model A &lt;4K&gt;</tds:Model>")
	require.Contains(t, w.Body.String(), "<tds:SerialNumber>SER-A-001</tds:SerialNumber>")

	// NetworkInterfaces returns each camera's distinct MAC.
	wA := callCam(camA, "192.0.2.10:1985", "/onvif/device_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tds:GetNetworkInterfaces/></s:Body></s:Envelope>`)
	wB := callCam(camB, "192.0.2.10:1986", "/onvif/device_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tds:GetNetworkInterfaces/></s:Body></s:Envelope>`)
	require.Contains(t, wA.Body.String(), camA.MAC)
	require.Contains(t, wB.Body.String(), "02:AA:BB:CC:DD:02")

	// NetworkProtocols returns each camera's HTTP port.
	wP := callCam(camB, "192.0.2.10:1986", "/onvif/device_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tds:GetNetworkProtocols/></s:Body></s:Envelope>`)
	require.Contains(t, wP.Body.String(), "<tt:Port>1986</tt:Port>")

	// Scopes reflect camera identity.
	wS := callCam(camB, "192.0.2.10:1986", "/onvif/device_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tds:GetScopes/></s:Body></s:Envelope>`)
	require.NoError(t, xml.Unmarshal(wS.Body.Bytes(), &v))
	require.Contains(t, wS.Body.String(), "onvif://www.onvif.org/name/Cam_B")

	// GetProfiles only exposes each camera's own streams.
	wProfA := callCam(camA, "192.0.2.10:1985", "/onvif/media_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><trt:GetProfiles/></s:Body></s:Envelope>`)
	require.Contains(t, wProfA.Body.String(), `token="cam_a_hd"`)
	require.Contains(t, wProfA.Body.String(), `token="cam_a_sd"`)
	require.NotContains(t, wProfA.Body.String(), `token="cam_b_hd"`)

	wProfB := callCam(camB, "192.0.2.10:1986", "/onvif/media_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><trt:GetProfiles/></s:Body></s:Envelope>`)
	require.Contains(t, wProfB.Body.String(), `token="cam_b_hd"`)
	require.NotContains(t, wProfB.Body.String(), `token="cam_a_hd"`)

	// Snapshot endpoint rejects foreign stream.
	rSnap := httptest.NewRequest(http.MethodGet, "/api/frame.jpeg?src=cam_b_hd", nil)
	wSnap := httptest.NewRecorder()
	camA.httpHandler().ServeHTTP(wSnap, rSnap)
	require.Equal(t, http.StatusNotFound, wSnap.Code)

	// PullPoint events strictly isolated between Cam A and Cam B.
	eventMu.Lock()
	for id, s := range eventSubs {
		s.close()
		delete(eventSubs, id)
	}
	streamMotionStat = map[string]bool{
		"cam_a_hd": false,
		"cam_b_hd": false,
	}
	eventMu.Unlock()

	subBody := `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tev:CreatePullPointSubscription xmlns:tev="http://www.onvif.org/ver10/events/wsdl"><tev:InitialTerminationTime>PT60S</tev:InitialTerminationTime></tev:CreatePullPointSubscription></s:Body></s:Envelope>`
	wSubA := callCam(camA, "192.0.2.10:1985", "/onvif/event_service", subBody)
	wSubB := callCam(camB, "192.0.2.10:1986", "/onvif/event_service", subBody)
	uA, err := url.Parse(onvif.FindTagValue(wSubA.Body.Bytes(), "Address"))
	require.NoError(t, err)
	uB, err := url.Parse(onvif.FindTagValue(wSubB.Body.Bytes(), "Address"))
	require.NoError(t, err)

	pullFast := `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tev:PullMessages xmlns:tev="http://www.onvif.org/ver10/events/wsdl"><tev:Timeout>PT0.1S</tev:Timeout><tev:MessageLimit>10</tev:MessageLimit></tev:PullMessages></s:Body></s:Envelope>`
	// Drain initial states: Cam A only sees cam_a_hd, Cam B only sees cam_b_hd.
	initA := callCam(camA, "192.0.2.10:1985", uA.RequestURI(), pullFast).Body.String()
	initB := callCam(camB, "192.0.2.10:1986", uB.RequestURI(), pullFast).Body.String()
	require.Contains(t, initA, `Value="cam_a_hd"`)
	require.NotContains(t, initA, `Value="cam_b_hd"`)
	require.Contains(t, initB, `Value="cam_b_hd"`)
	require.NotContains(t, initB, `Value="cam_a_hd"`)

	// Publish motion only on cam_a_hd: Cam A receives it, Cam B does NOT.
	PublishMotionEvent([]string{"cam_a_hd"}, true)
	time.Sleep(20 * time.Millisecond)

	evA := callCam(camA, "192.0.2.10:1985", uA.RequestURI(), pullFast).Body.String()
	evB := callCam(camB, "192.0.2.10:1986", uB.RequestURI(), pullFast).Body.String()
	require.Contains(t, evA, `Value="cam_a_hd"`)
	require.Contains(t, evA, `Name="IsMotion" Value="true"`)
	require.NotContains(t, evB, `Value="cam_a_hd"`)
	require.NotContains(t, evB, `Name="IsMotion"`)
}
