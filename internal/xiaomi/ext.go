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
	missProducers   = map[string][]*miss.Producer{}
)

func initExt() {
	api.HandleFunc("api/xiaomi/ptz", apiXiaomiPTZ)
	api.HandleFunc("api/xiaomi/zoom", apiXiaomiZoom)
	api.HandleFunc("api/xiaomi/events", apiXiaomiEvents)
	ionvif.RegisterPTZHandler(onvifPTZBridge{})

	time.AfterFunc(3*time.Second, startLANMotionMonitors)
	time.AfterFunc(5*time.Second, warmupZoomStates)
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
	list := missProducers[did]
	exists := false
	for _, item := range list {
		if item == mp {
			exists = true
			break
		}
	}
	if !exists {
		missProducers[did] = append(list, mp)
	}
	missProducersMu.Unlock()

	mp.OnClose(func() {
		missProducersMu.Lock()
		cur := missProducers[did]
		for i, item := range cur {
			if item == mp {
				cur = append(cur[:i], cur[i+1:]...)
				break
			}
		}
		if len(cur) == 0 {
			delete(missProducers, did)
		} else {
			missProducers[did] = cur
		}
		missProducersMu.Unlock()
	})
}

func activeMissProducer(did string) *miss.Producer {
	missProducersMu.RLock()
	defer missProducersMu.RUnlock()
	list := missProducers[did]
	for i := len(list) - 1; i >= 0; i-- {
		if list[i] != nil && list[i].Client() != nil {
			return list[i]
		}
	}
	if len(list) > 0 {
		return list[len(list)-1]
	}
	return nil
}

func apiXiaomiPTZ(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	did := query.Get("did")
	if did == "" {
		http.Error(w, "missing did", http.StatusBadRequest)
		return
	}

	mp := activeMissProducer(did)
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
