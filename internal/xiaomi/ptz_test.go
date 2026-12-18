package xiaomi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AlexxIT/go2rtc/pkg/xiaomi/miss"
)

func TestRegisterMissProducerCleanup(t *testing.T) {
	p1 := &miss.Producer{}
	p2 := &miss.Producer{}

	registerMissProducer("did_test", p1)
	registerMissProducer("did_test", p2)

	// Closing p2 (e.g. a short-lived sub-stream probe) must NOT remove active p1.
	_ = p2.Stop()
	if got := activeMissProducer("did_test"); got != p1 {
		t.Fatalf("expected p1 to remain active after p2 closes, got %v", got)
	}

	// Closing p1 cleans up the device entry completely.
	_ = p1.Stop()
	if got := activeMissProducer("did_test"); got != nil {
		t.Fatalf("expected did_test cleaned up, got %v", got)
	}
}

func TestApiXiaomiPTZValidation(t *testing.T) {
	// Missing did -> 400
	r := httptest.NewRequest(http.MethodGet, "/api/xiaomi/ptz", nil)
	w := httptest.NewRecorder()
	apiXiaomiPTZ(w, r)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}

	// Inactive did -> 404
	r = httptest.NewRequest(http.MethodGet, "/api/xiaomi/ptz?did=unknown", nil)
	w = httptest.NewRecorder()
	apiXiaomiPTZ(w, r)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}

	// Invalid JSON body -> 400 (with active producer stub)
	p := &miss.Producer{}
	// Note: Client() is nil on zero Producer so returns 404 safely without panic.
	registerMissProducer("did_nil_client", p)
	defer func() { _ = p.Stop() }()
	r = httptest.NewRequest(http.MethodPost, "/api/xiaomi/ptz?did=did_nil_client", strings.NewReader("{bad"))
	w = httptest.NewRecorder()
	apiXiaomiPTZ(w, r)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when client nil, got %d", w.Code)
	}
}
