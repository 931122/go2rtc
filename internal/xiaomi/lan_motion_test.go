package xiaomi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestParsePeopleNumberResp(t *testing.T) {
	n, err := parsePeopleNumberResp([]byte(`{"id":1,"result":[{"did":"200000002","siid":8,"piid":14,"value":2,"code":0}]}`))
	if err != nil || n != 2 {
		t.Fatalf("got n=%d err=%v, want 2 nil", n, err)
	}
	if _, err = parsePeopleNumberResp([]byte(`{"id":1,"result":[{"did":"200000002","siid":8,"piid":14,"code":-4004}]}`)); err == nil {
		t.Fatal("expected error for code -4004")
	}
	if _, err = parsePeopleNumberResp([]byte(`{"id":1,"result":[]}`)); err == nil {
		t.Fatal("expected error for empty result")
	}
}

func TestLANMotionDebounceAndAPI(t *testing.T) {
	dev := &lanMotionDevice{
		did:      "200000002",
		ip:       "192.0.2.20",
		model:    "xiaomi.camera.pc02",
		tokenHex: "0123456789abcdef0123456789abcdef",
		streams:  []string{"pc02_miss_hd"},
	}

	t0 := time.Now().UTC()
	dev.updatePeopleNumber(0, t0)
	if dev.status().Motion {
		t.Fatal("expected Motion=false")
	}

	dev.updatePeopleNumber(1, t0.Add(time.Second))
	if st := dev.status(); !st.Motion || st.PeopleNumber != 1 {
		t.Fatalf("unexpected status after human appeared: %+v", st)
	}

	dev.updatePeopleNumber(0, t0.Add(3*time.Second))
	if !dev.status().Motion {
		t.Fatal("expected Motion=true during debounce window")
	}

	dev.updatePeopleNumber(0, t0.Add(8*time.Second))
	if dev.status().Motion {
		t.Fatal("expected Motion=false after hold window")
	}

	lanMotionMu.Lock()
	lanMotionDevices[dev.did] = dev
	lanMotionMu.Unlock()
	t.Cleanup(func() {
		lanMotionMu.Lock()
		delete(lanMotionDevices, dev.did)
		lanMotionMu.Unlock()
	})

	r := httptest.NewRequest(http.MethodGet, "/api/xiaomi/events?did=200000002", nil)
	w := httptest.NewRecorder()
	apiXiaomiEvents(w, r)
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), "0123456789abcdef") {
		t.Fatalf("unexpected GET /api/xiaomi/events: code=%d body=%s", w.Code, w.Body.String())
	}

	r = httptest.NewRequest(http.MethodPost, "/api/xiaomi/events?did=200000002&motion=true&event=pet_appeared&hold=15", nil)
	w = httptest.NewRecorder()
	apiXiaomiEvents(w, r)
	if st := dev.status(); w.Code != http.StatusOK || !st.Motion || st.LastEvent != "pet_appeared" || st.LanPoll {
		t.Fatalf("unexpected POST status: code=%d st=%+v", w.Code, st)
	}

	dev.setExternalMotion(true, "someone_appeared", 60*time.Millisecond)
	if !dev.status().Motion {
		t.Fatal("expected Motion=true immediately after setExternalMotion")
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if !dev.status().Motion {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatal("expected external motion to auto-expire back to false")
}

func TestShouldPollLANMotion(t *testing.T) {
	if shouldPollLANMotion(nil) || shouldPollLANMotion(map[string][]string{"lan_motion": {"0"}}) {
		t.Fatal("expected false by default")
	}
	if !shouldPollLANMotion(map[string][]string{"lan_motion": {"1"}}) || !shouldPollLANMotion(map[string][]string{"lan_motion": {"true"}}) {
		t.Fatal("expected true for lan_motion=1/true")
	}
}
