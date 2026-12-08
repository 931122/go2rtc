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
)

func TestONVIFEventsPullPointLifecycle(t *testing.T) {
	eventMu.Lock()
	for id, s := range eventSubs {
		s.close()
		delete(eventSubs, id)
	}
	streamMotionStat = map[string]bool{"pc02_miss_hd": false}
	eventMu.Unlock()

	call := func(path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		r.Host = "192.0.2.5:1984"
		w := httptest.NewRecorder()
		onvifDeviceService(w, r)
		return w
	}

	// 1. Capabilities & EventProperties & ServiceCapabilities
	w := call("/onvif/event_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tev:GetServiceCapabilities xmlns:tev="http://www.onvif.org/ver10/events/wsdl"/></s:Body></s:Envelope>`)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `WSPullPointSupport="true"`) {
		t.Fatalf("unexpected GetServiceCapabilities: code=%d body=%s", w.Code, w.Body.String())
	}

	w = call("/onvif/event_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tev:GetEventProperties xmlns:tev="http://www.onvif.org/ver10/events/wsdl"/></s:Body></s:Envelope>`)
	var v any
	if w.Code != http.StatusOK || xml.Unmarshal(w.Body.Bytes(), &v) != nil || !strings.Contains(w.Body.String(), "CellMotionDetector") || !strings.Contains(w.Body.String(), `Name="IsMotion"`) {
		t.Fatalf("unexpected GetEventProperties: code=%d body=%s", w.Code, w.Body.String())
	}

	// 2. CreatePullPointSubscription
	w = call("/onvif/event_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tev:CreatePullPointSubscription xmlns:tev="http://www.onvif.org/ver10/events/wsdl"><tev:InitialTerminationTime>PT60S</tev:InitialTerminationTime></tev:CreatePullPointSubscription></s:Body></s:Envelope>`)
	if w.Code != http.StatusOK || xml.Unmarshal(w.Body.Bytes(), &v) != nil {
		t.Fatalf("unexpected CreatePullPointSubscription: code=%d", w.Code)
	}
	subAddr := onvif.FindTagValue(w.Body.Bytes(), "Address")
	if !strings.Contains(subAddr, "/onvif/event_service?sub=") {
		t.Fatalf("unexpected subAddr: %q", subAddr)
	}
	u, err := url.Parse(subAddr)
	if err != nil {
		t.Fatalf("url.Parse: %v", err)
	}
	subPath := u.RequestURI()

	// 3. First PullMessages immediately returns Initialized state
	w = call(subPath, `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tev:PullMessages xmlns:tev="http://www.onvif.org/ver10/events/wsdl"><tev:Timeout>PT2S</tev:Timeout><tev:MessageLimit>10</tev:MessageLimit></tev:PullMessages></s:Body></s:Envelope>`)
	if w.Code != http.StatusOK || xml.Unmarshal(w.Body.Bytes(), &v) != nil ||
		!strings.Contains(w.Body.String(), `PropertyOperation="Initialized"`) ||
		!strings.Contains(w.Body.String(), `Value="pc02_miss_hd"`) ||
		!strings.Contains(w.Body.String(), `Value="false"`) {
		t.Fatalf("unexpected initial PullMessages: %s", w.Body.String())
	}

	// 4. Blocking PullMessages wakes up immediately when motion event is published
	done := make(chan string, 1)
	go func() {
		rw := call(subPath, `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tev:PullMessages xmlns:tev="http://www.onvif.org/ver10/events/wsdl"><tev:Timeout>PT5S</tev:Timeout><tev:MessageLimit>10</tev:MessageLimit></tev:PullMessages></s:Body></s:Envelope>`)
		done <- rw.Body.String()
	}()
	time.Sleep(40 * time.Millisecond)
	PublishMotionEvent([]string{"pc02_miss_hd"}, true)

	select {
	case respBody := <-done:
		if xml.Unmarshal([]byte(respBody), &v) != nil ||
			!strings.Contains(respBody, `PropertyOperation="Changed"`) ||
			!strings.Contains(respBody, `Name="IsMotion" Value="true"`) {
			t.Fatalf("unexpected changed PullMessages: %s", respBody)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("PullMessages did not wake up on motion event")
	}

	// 5. Renew & Unsubscribe
	w = call(subPath, `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><wsnt:Renew xmlns:wsnt="http://docs.oasis-open.org/wsn/b-2"><wsnt:TerminationTime>PT120S</wsnt:TerminationTime></wsnt:Renew></s:Body></s:Envelope>`)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "RenewResponse") {
		t.Fatalf("unexpected Renew: %d %s", w.Code, w.Body.String())
	}

	w = call(subPath, `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><wsnt:Unsubscribe xmlns:wsnt="http://docs.oasis-open.org/wsn/b-2"/></s:Body></s:Envelope>`)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "UnsubscribeResponse") {
		t.Fatalf("unexpected Unsubscribe: %d %s", w.Code, w.Body.String())
	}
}
