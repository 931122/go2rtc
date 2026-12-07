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

	// Closing p1 must not delete newer p2.
	_ = p1.Stop()
	missProducersMu.RLock()
	got := missProducers["did_test"]
	missProducersMu.RUnlock()
	if got != p2 {
		t.Fatalf("expected p2 to remain registered, got %v", got)
	}

	// Closing p2 deletes the entry.
	_ = p2.Stop()
	missProducersMu.RLock()
	got = missProducers["did_test"]
	missProducersMu.RUnlock()
	if got != nil {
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
