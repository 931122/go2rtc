package xiaomi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/AlexxIT/go2rtc/internal/api"
	ionvif "github.com/AlexxIT/go2rtc/internal/onvif"
	"github.com/AlexxIT/go2rtc/pkg/core"
	"github.com/AlexxIT/go2rtc/pkg/xiaomi"
	"github.com/AlexxIT/go2rtc/pkg/xiaomi/miss"
)

var (
	missProducersMu sync.RWMutex
	missProducers   = map[string]*miss.Producer{}
)

func initExt() {
	api.HandleFunc("api/xiaomi/ptz", apiXiaomiPTZ)
	api.HandleFunc("api/xiaomi/zoom", apiXiaomiZoom)
	api.HandleFunc("api/xiaomi/events", apiXiaomiEvents)
	ionvif.RegisterPTZHandler(onvifPTZBridge{})

	time.AfterFunc(3*time.Second, startLANMotionMonitors)
}

func dialXiaomiExt(u *url.URL, rawURL string) (core.Producer, error) {
	prod, err := xiaomi.Dial(rawURL)
	if err != nil {
		return nil, err
	}
	if mp, ok := prod.(*miss.Producer); ok {
		registerMissProducer(u.Query().Get("did"), mp)
	}
	return prod, nil
}

func missSupportVendors(query url.Values) string {
	if query.Get("vendor") == "cs2" || query.Get("model") == "xiaomi.camera.pc02" {
		return "TUTK_CS2"
	}
	return "TUTK_CS2_MTP"
}

func registerMissProducer(did string, mp *miss.Producer) {
	if did == "" || mp == nil {
		return
	}
	missProducersMu.Lock()
	missProducers[did] = mp
	missProducersMu.Unlock()

	mp.OnClose(func() {
		missProducersMu.Lock()
		if missProducers[did] == mp {
			delete(missProducers, did)
		}
		missProducersMu.Unlock()
	})
}

func apiXiaomiPTZ(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	did := query.Get("did")
	if did == "" {
		http.Error(w, "missing did", http.StatusBadRequest)
		return
	}

	missProducersMu.RLock()
	mp := missProducers[did]
	missProducersMu.RUnlock()
	if mp == nil || mp.Client() == nil {
		http.Error(w, "stream not active for did", http.StatusNotFound)
		return
	}

	switch r.Method {
	case http.MethodGet:
		api.ResponseJSON(w, map[string]any{
			"status":    "active",
			"did":       did,
			"last_resp": string(mp.LastMotorResp()),
		})
		return
	case http.MethodPost:
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var payload []byte
	if raw := query.Get("payload"); raw != "" {
		if !json.Valid([]byte(raw)) {
			http.Error(w, "invalid json payload", http.StatusBadRequest)
			return
		}
		payload = []byte(raw)
	} else if op := query.Get("op"); op != "" {
		opInt, err := strconv.Atoi(op)
		if err != nil {
			http.Error(w, "invalid op integer", http.StatusBadRequest)
			return
		}
		payload = []byte(fmt.Sprintf(`{"operation":%d}`, opInt))
	} else if r.Body != nil {
		rawBody, err := io.ReadAll(io.LimitReader(r.Body, 4096))
		if err == nil && len(bytes.TrimSpace(rawBody)) > 0 {
			if !json.Valid(rawBody) {
				http.Error(w, "invalid json body", http.StatusBadRequest)
				return
			}
			payload = bytes.TrimSpace(rawBody)
		}
	}

	if len(payload) == 0 {
		http.Error(w, "missing op, payload, or json body", http.StatusBadRequest)
		return
	}

	if err := mp.Client().MotorControl(payload); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	api.ResponseJSON(w, map[string]any{
		"status":    "ok",
		"did":       did,
		"payload":   string(payload),
		"last_resp": string(mp.LastMotorResp()),
	})
}
