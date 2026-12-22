package onvif

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

type capturedWebhookReq struct {
	Method      string
	URL         string
	ContentType string
	Auth        string
	Body        string
}

func TestWebhookPTZDefaultJSONAndSkipStop(t *testing.T) {
	var (
		mu   sync.Mutex
		reqs []capturedWebhookReq
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		reqs = append(reqs, capturedWebhookReq{
			Method:      r.Method,
			URL:         r.URL.String(),
			ContentType: r.Header.Get("Content-Type"),
			Auth:        r.Header.Get("X-Token"),
			Body:        string(b),
		})
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	cams := buildVirtualCameras([]virtualCameraConfig{
		{
			Name:    "EZVIZ_4K",
			Listen:  ":1987",
			Streams: []string{"ezviz_hd", "ezviz_sd"},
			PTZ: &webhookPTZConfig{
				URL:      srv.URL + "/api/webhook/ezviz_ptz",
				SkipStop: true,
				Headers:  map[string]string{"X-Token": "abc"},
				Directions: map[string]string{
					"left": "LEFT",
				},
			},
		},
	})
	if len(cams) != 1 || cams[0].ptzHandler == nil {
		t.Fatalf("expected virtual camera with webhook ptz handler, got %+v", cams)
	}
	cam := cams[0]

	ptzHandlersMu.Lock()
	orig := ptzHandlers
	ptzHandlers = []PTZHandler{cam.ptzHandler}
	ptzHandlersMu.Unlock()
	t.Cleanup(func() {
		cancelPTZStopTimer("ezviz_hd")
		ptzHandlersMu.Lock()
		ptzHandlers = orig
		ptzHandlersMu.Unlock()
	})

	callCam := func(path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		r.Host = "192.0.2.10:1987"
		w := httptest.NewRecorder()
		cam.httpHandler().ServeHTTP(w, r)
		return w
	}

	wProf := callCam("/onvif/media_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><trt:GetProfiles/></s:Body></s:Envelope>`)
	if !strings.Contains(wProf.Body.String(), `<tt:PTZConfiguration token="ptz_ezviz_hd"`) {
		t.Fatalf("expected PTZConfiguration in GetProfiles: %s", wProf.Body.String())
	}

	callCam("/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:ContinuousMove><tptz:ProfileToken>ezviz_hd</tptz:ProfileToken><tptz:Velocity><tt:PanTilt x="-0.7" y="0"/></tptz:Velocity><tptz:Timeout>PT0.05S</tptz:Timeout></tptz:ContinuousMove></s:Body></s:Envelope>`)
	callCam("/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:ContinuousMove><tptz:ProfileToken>ezviz_sd</tptz:ProfileToken><tptz:Velocity><tt:PanTilt x="0" y="0.9"/></tptz:Velocity></tptz:ContinuousMove></s:Body></s:Envelope>`)
	callCam("/onvif/ptz_service", `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tptz:Stop><tptz:ProfileToken>ezviz_hd</tptz:ProfileToken></tptz:Stop></s:Body></s:Envelope>`)
	time.Sleep(80 * time.Millisecond)

	mu.Lock()
	got := append([]capturedWebhookReq(nil), reqs...)
	mu.Unlock()

	if len(got) != 2 {
		t.Fatalf("expected 2 webhook calls (stop skipped), got %d: %+v", len(got), got)
	}
	if got[0].Method != http.MethodPost || got[0].ContentType != "application/json" || got[0].Auth != "abc" {
		t.Fatalf("unexpected req[0] metadata: %+v", got[0])
	}
	var p0, p1 map[string]string
	if err := json.Unmarshal([]byte(got[0].Body), &p0); err != nil {
		t.Fatalf("unmarshal req[0]: %v", err)
	}
	if err := json.Unmarshal([]byte(got[1].Body), &p1); err != nil {
		t.Fatalf("unmarshal req[1]: %v", err)
	}
	if !reflect.DeepEqual(p0, map[string]string{"stream": "ezviz_hd", "dir": "LEFT"}) {
		t.Fatalf("req[0] payload = %v", p0)
	}
	if !reflect.DeepEqual(p1, map[string]string{"stream": "ezviz_sd", "dir": "up"}) {
		t.Fatalf("req[1] payload = %v", p1)
	}
}

func TestWebhookPTZTemplatesStopOverrideAndThrottle(t *testing.T) {
	var (
		mu   sync.Mutex
		reqs []capturedWebhookReq
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		reqs = append(reqs, capturedWebhookReq{
			Method: r.Method,
			URL:    r.URL.String(),
			Body:   string(b),
		})
		mu.Unlock()
		if strings.Contains(r.URL.String(), "fail") {
			http.Error(w, "boom", http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	h := newWebhookPTZHandler("HCNetCam", []string{"cam1", "fail"}, &webhookPTZConfig{
		URL:         srv.URL + "/ptz/start?stream={stream}&dir={dir}",
		StopURL:     srv.URL + "/ptz/stop?stream={stream}",
		Method:      "POST",
		Body:        `{"action":"move","d":"{dir}"}`,
		StopBody:    `{"action":"stop"}`,
		MinInterval: "80ms",
	})

	if err := h.MovePTZ("cam1", PTZRight); err != nil {
		t.Fatalf("first move failed: %v", err)
	}
	// Immediate second non-stop move is throttled
	if err := h.MovePTZ("cam1", PTZLeft); err != nil {
		t.Fatalf("throttled move should return nil, got: %v", err)
	}
	// Stop must NEVER be throttled
	if err := h.MovePTZ("cam1", PTZStop); err != nil {
		t.Fatalf("stop failed: %v", err)
	}
	time.Sleep(90 * time.Millisecond)
	if err := h.MovePTZ("fail", PTZDown); err == nil || !strings.Contains(err.Error(), "502") {
		t.Fatalf("expected 502 error on failing endpoint, got: %v", err)
	}

	mu.Lock()
	got := append([]capturedWebhookReq(nil), reqs...)
	mu.Unlock()

	if len(got) != 3 {
		t.Fatalf("expected 3 HTTP calls, got %d: %+v", len(got), got)
	}
	if got[0].URL != "/ptz/start?stream=cam1&dir=right" || got[0].Body != `{"action":"move","d":"right"}` {
		t.Fatalf("unexpected req[0]: %+v", got[0])
	}
	if got[1].URL != "/ptz/stop?stream=cam1" || got[1].Body != `{"action":"stop"}` {
		t.Fatalf("unexpected req[1]: %+v", got[1])
	}
	if got[2].URL != "/ptz/start?stream=fail&dir=down" {
		t.Fatalf("unexpected req[2]: %+v", got[2])
	}
}
