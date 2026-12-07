package xiaomi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestParsePeopleNumberResp(t *testing.T) {
	n, err := parsePeopleNumberResp([]byte(`{"id":1,"result":[{"did":"200000002","siid":8,"piid":14,"value":2,"code":0}]}`))
	require.NoError(t, err)
	require.Equal(t, 2, n)

	_, err = parsePeopleNumberResp([]byte(`{"id":1,"result":[{"did":"200000002","siid":8,"piid":14,"code":-4004}]}`))
	require.Error(t, err)

	_, err = parsePeopleNumberResp([]byte(`{"id":1,"result":[]}`))
	require.Error(t, err)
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
	require.False(t, dev.status().Motion)

	// Human appears -> immediate true
	dev.updatePeopleNumber(1, t0.Add(time.Second))
	require.True(t, dev.status().Motion)
	require.Equal(t, 1, dev.status().PeopleNumber)

	// Human disappears for 2s -> still held true (debounce)
	dev.updatePeopleNumber(0, t0.Add(3*time.Second))
	require.True(t, dev.status().Motion)

	// Still 0 after hold window -> transitions back to false
	dev.updatePeopleNumber(0, t0.Add(8*time.Second))
	require.False(t, dev.status().Motion)

	// API must never leak tokenHex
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
	require.Equal(t, http.StatusOK, w.Code)
	require.False(t, strings.Contains(w.Body.String(), "0123456789abcdef"))

	// Manual trigger POST with event name & hold
	r = httptest.NewRequest(http.MethodPost, "/api/xiaomi/events?did=200000002&motion=true&event=pet_appeared&hold=15", nil)
	w = httptest.NewRecorder()
	apiXiaomiEvents(w, r)
	require.Equal(t, http.StatusOK, w.Code)
	require.True(t, dev.status().Motion)
	require.Equal(t, "pet_appeared", dev.status().LastEvent)
	require.False(t, dev.status().LanPoll)

	// External motion auto-expires back to false even without LAN polling
	dev.setExternalMotion(true, "someone_appeared", 60*time.Millisecond)
	require.True(t, dev.status().Motion)
	require.Eventually(t, func() bool {
		return !dev.status().Motion
	}, time.Second, 15*time.Millisecond)
}

func TestShouldPollLANMotion(t *testing.T) {
	require.False(t, shouldPollLANMotion(nil))
	require.False(t, shouldPollLANMotion(map[string][]string{"lan_motion": {"0"}}))
	require.True(t, shouldPollLANMotion(map[string][]string{"lan_motion": {"1"}}))
	require.True(t, shouldPollLANMotion(map[string][]string{"lan_motion": {"true"}}))
}
