package onvif

import (
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/AlexxIT/go2rtc/pkg/onvif"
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
	if len(cams) != 2 {
		t.Fatalf("expected 2 cameras, got %d", len(cams))
	}
	camA, camB := cams[0], cams[1]

	if !reflect.DeepEqual(camA.Streams, []string{"cam_a_hd", "cam_a_sd"}) {
		t.Fatalf("camA.Streams = %v", camA.Streams)
	}
	if !reflect.DeepEqual(camB.Streams, []string{"cam_b_hd", "cam_b_sd"}) {
		t.Fatalf("camB.Streams = %v", camB.Streams)
	}
	if camA.MAC == camB.MAC || camB.MAC != "02:AA:BB:CC:DD:02" {
		t.Fatalf("unexpected MACs: A=%s B=%s", camA.MAC, camB.MAC)
	}
	if camA.deviceUUID("192.0.2.10") == camB.deviceUUID("192.0.2.10") {
		t.Fatal("device UUIDs must differ")
	}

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
	if len(targets) != 2 || targets[0].Port != 1985 || targets[1].Port != 1986 || targets[0].UUID == targets[1].UUID {
		t.Fatalf("unexpected targets: %+v", targets)
	}

	var v any
	for _, tgt := range targets {
		pm := buildProbeMatchWithMeta("urn:uuid:probe-1", tgt.UUID, "192.0.2.10", tgt.Port, tgt.Name, tgt.Model)
		if err := xml.Unmarshal(pm, &v); err != nil {
			t.Fatalf("invalid ProbeMatch XML: %v", err)
		}
		if !strings.Contains(string(pm), tgt.UUID) {
			t.Fatalf("missing UUID %s", tgt.UUID)
		}
	}

	virtualCamMu.Lock()
	advertiseMainPort = true
	virtualCamMu.Unlock()
	if got := len(getDiscoveryTargets("192.0.2.10", nil, 1984)); got != 3 {
		t.Fatalf("expected 3 targets with advertiseMainPort=true, got %d", got)
	}

	callCam := func(cam *virtualCamera, host, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		r.Host = host
		w := httptest.NewRecorder()
		cam.httpHandler().ServeHTTP(w, r)
		return w
	}

	w := callCam(camA, "192.0.2.10:1985", "/onvif/device_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tds:GetDeviceInformation/></s:Body></s:Envelope>`)
	if w.Code != http.StatusOK || xml.Unmarshal(w.Body.Bytes(), &v) != nil ||
		!strings.Contains(w.Body.String(), "<tds:Manufacturer>VendorA</tds:Manufacturer>") ||
		!strings.Contains(w.Body.String(), "<tds:Model>Model A &lt;4K&gt;</tds:Model>") ||
		!strings.Contains(w.Body.String(), "<tds:SerialNumber>SER-A-001</tds:SerialNumber>") {
		t.Fatalf("unexpected GetDeviceInformation: %s", w.Body.String())
	}

	wA := callCam(camA, "192.0.2.10:1985", "/onvif/device_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tds:GetNetworkInterfaces/></s:Body></s:Envelope>`)
	wB := callCam(camB, "192.0.2.10:1986", "/onvif/device_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tds:GetNetworkInterfaces/></s:Body></s:Envelope>`)
	if !strings.Contains(wA.Body.String(), camA.MAC) || !strings.Contains(wB.Body.String(), "02:AA:BB:CC:DD:02") {
		t.Fatal("network interfaces MAC mismatch")
	}

	wP := callCam(camB, "192.0.2.10:1986", "/onvif/device_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tds:GetNetworkProtocols/></s:Body></s:Envelope>`)
	if !strings.Contains(wP.Body.String(), "<tt:Port>1986</tt:Port>") {
		t.Fatalf("missing port 1986: %s", wP.Body.String())
	}

	wS := callCam(camB, "192.0.2.10:1986", "/onvif/device_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tds:GetScopes/></s:Body></s:Envelope>`)
	if xml.Unmarshal(wS.Body.Bytes(), &v) != nil || !strings.Contains(wS.Body.String(), "onvif://www.onvif.org/name/Cam_B") {
		t.Fatalf("unexpected GetScopes: %s", wS.Body.String())
	}

	wProfA := callCam(camA, "192.0.2.10:1985", "/onvif/media_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><trt:GetProfiles/></s:Body></s:Envelope>`)
	if !strings.Contains(wProfA.Body.String(), `token="cam_a_hd"`) || !strings.Contains(wProfA.Body.String(), `token="cam_a_sd"`) || strings.Contains(wProfA.Body.String(), `token="cam_b_hd"`) {
		t.Fatalf("unexpected profiles A: %s", wProfA.Body.String())
	}

	wProfB := callCam(camB, "192.0.2.10:1986", "/onvif/media_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><trt:GetProfiles/></s:Body></s:Envelope>`)
	if !strings.Contains(wProfB.Body.String(), `token="cam_b_hd"`) || strings.Contains(wProfB.Body.String(), `token="cam_a_hd"`) {
		t.Fatalf("unexpected profiles B: %s", wProfB.Body.String())
	}

	rSnap := httptest.NewRequest(http.MethodGet, "/api/frame.jpeg?src=cam_b_hd", nil)
	wSnap := httptest.NewRecorder()
	camA.httpHandler().ServeHTTP(wSnap, rSnap)
	if wSnap.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for foreign stream snapshot, got %d", wSnap.Code)
	}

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
	if err != nil {
		t.Fatalf("parse subA: %v", err)
	}
	uB, err := url.Parse(onvif.FindTagValue(wSubB.Body.Bytes(), "Address"))
	if err != nil {
		t.Fatalf("parse subB: %v", err)
	}

	pullFast := `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tev:PullMessages xmlns:tev="http://www.onvif.org/ver10/events/wsdl"><tev:Timeout>PT0.1S</tev:Timeout><tev:MessageLimit>10</tev:MessageLimit></tev:PullMessages></s:Body></s:Envelope>`
	initA := callCam(camA, "192.0.2.10:1985", uA.RequestURI(), pullFast).Body.String()
	initB := callCam(camB, "192.0.2.10:1986", uB.RequestURI(), pullFast).Body.String()
	if !strings.Contains(initA, `Value="cam_a_hd"`) || strings.Contains(initA, `Value="cam_b_hd"`) {
		t.Fatalf("initA leak: %s", initA)
	}
	if !strings.Contains(initB, `Value="cam_b_hd"`) || strings.Contains(initB, `Value="cam_a_hd"`) {
		t.Fatalf("initB leak: %s", initB)
	}

	PublishMotionEvent([]string{"cam_a_hd"}, true)
	time.Sleep(20 * time.Millisecond)

	evA := callCam(camA, "192.0.2.10:1985", uA.RequestURI(), pullFast).Body.String()
	evB := callCam(camB, "192.0.2.10:1986", uB.RequestURI(), pullFast).Body.String()
	if !strings.Contains(evA, `Value="cam_a_hd"`) || !strings.Contains(evA, `Name="IsMotion" Value="true"`) {
		t.Fatalf("expected motion on camA: %s", evA)
	}
	if strings.Contains(evB, `Value="cam_a_hd"`) || strings.Contains(evB, `Name="IsMotion"`) {
		t.Fatalf("unexpected motion leak on camB: %s", evB)
	}
}
