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
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), `WSPullPointSupport="true"`)

	w = call("/onvif/event_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tev:GetEventProperties xmlns:tev="http://www.onvif.org/ver10/events/wsdl"/></s:Body></s:Envelope>`)
	require.Equal(t, http.StatusOK, w.Code)
	var v any
	require.NoError(t, xml.Unmarshal(w.Body.Bytes(), &v))
	require.Contains(t, w.Body.String(), "CellMotionDetector")
	require.Contains(t, w.Body.String(), `Name="IsMotion"`)

	// 2. CreatePullPointSubscription
	w = call("/onvif/event_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tev:CreatePullPointSubscription xmlns:tev="http://www.onvif.org/ver10/events/wsdl"><tev:InitialTerminationTime>PT60S</tev:InitialTerminationTime></tev:CreatePullPointSubscription></s:Body></s:Envelope>`)
	require.Equal(t, http.StatusOK, w.Code)
	require.NoError(t, xml.Unmarshal(w.Body.Bytes(), &v))
	subAddr := onvif.FindTagValue(w.Body.Bytes(), "Address")
	require.Contains(t, subAddr, "/onvif/event_service?sub=")
	u, err := url.Parse(subAddr)
	require.NoError(t, err)
	subPath := u.RequestURI()

	// 3. First PullMessages immediately returns Initialized state
	w = call(subPath, `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tev:PullMessages xmlns:tev="http://www.onvif.org/ver10/events/wsdl"><tev:Timeout>PT2S</tev:Timeout><tev:MessageLimit>10</tev:MessageLimit></tev:PullMessages></s:Body></s:Envelope>`)
	require.Equal(t, http.StatusOK, w.Code)
	require.NoError(t, xml.Unmarshal(w.Body.Bytes(), &v))
	require.Contains(t, w.Body.String(), `PropertyOperation="Initialized"`)
	require.Contains(t, w.Body.String(), `Value="pc02_miss_hd"`)
	require.Contains(t, w.Body.String(), `Value="false"`)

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
		require.NoError(t, xml.Unmarshal([]byte(respBody), &v))
		require.Contains(t, respBody, `PropertyOperation="Changed"`)
		require.Contains(t, respBody, `Name="IsMotion" Value="true"`)
	case <-time.After(2 * time.Second):
		t.Fatal("PullMessages did not wake up on motion event")
	}

	// 5. Renew & Unsubscribe
	w = call(subPath, `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><wsnt:Renew xmlns:wsnt="http://docs.oasis-open.org/wsn/b-2"><wsnt:TerminationTime>PT120S</wsnt:TerminationTime></wsnt:Renew></s:Body></s:Envelope>`)
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), "RenewResponse")

	w = call(subPath, `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><wsnt:Unsubscribe xmlns:wsnt="http://docs.oasis-open.org/wsn/b-2"/></s:Body></s:Envelope>`)
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), "UnsubscribeResponse")
}
