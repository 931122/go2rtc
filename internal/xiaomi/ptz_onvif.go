package xiaomi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	ionvif "github.com/AlexxIT/go2rtc/internal/onvif"
	"github.com/AlexxIT/go2rtc/internal/streams"
)

type xiaomiPTZTarget struct {
	did   string
	model string
	ops   [5]int // [left, right, up, down, stop]
}

var (
	reLocalRTSPRef = regexp.MustCompile(`rtsp://(?:127\.0\.0\.1|localhost):\d+/([^\s?#]+)`)
)

func defaultPTZOps(model string) [5]int {
	switch model {
	case "xiaomi.camera.pc02":
		return [5]int{1, 3, 4, 4, -1001}
	default:
		return [5]int{1, 2, 3, 4, 5}
	}
}

func parsePTZOps(raw string, fallback [5]int) [5]int {
	if raw == "" {
		return fallback
	}
	parts := strings.Split(raw, ",")
	if len(parts) != 5 {
		return fallback
	}
	var out [5]int
	for i, p := range parts {
		v, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil {
			return fallback
		}
		out[i] = v
	}
	return out
}

func resolveXiaomiPTZTarget(streamName string) (xiaomiPTZTarget, bool) {
	visited := map[string]bool{}
	return resolveXiaomiPTZTargetRec(streamName, visited, 0)
}

func resolveXiaomiPTZTargetRec(streamName string, visited map[string]bool, depth int) (xiaomiPTZTarget, bool) {
	if streamName == "" || depth > 4 || visited[streamName] {
		return xiaomiPTZTarget{}, false
	}
	visited[streamName] = true

	st := streams.Get(streamName)
	if st == nil {
		return xiaomiPTZTarget{}, false
	}

	sources := st.Sources()
	for _, src := range sources {
		if target, ok := parseXiaomiSource(src); ok {
			return target, true
		}
	}

	for _, src := range sources {
		if m := reLocalRTSPRef.FindStringSubmatch(src); len(m) == 2 {
			if target, ok := resolveXiaomiPTZTargetRec(m[1], visited, depth+1); ok {
				return target, true
			}
		}
		if rest, ok := strings.CutPrefix(src, "ffmpeg:"); ok {
			ref, _, _ := strings.Cut(rest, "#")
			if target, ok := resolveXiaomiPTZTargetRec(ref, visited, depth+1); ok {
				return target, true
			}
		}
	}

	return xiaomiPTZTarget{}, false
}

func parseXiaomiSource(rawURL string) (xiaomiPTZTarget, bool) {
	if !strings.HasPrefix(rawURL, "xiaomi://") {
		return xiaomiPTZTarget{}, false
	}
	rawURL, _, _ = strings.Cut(rawURL, "#")
	u, err := url.Parse(rawURL)
	if err != nil {
		return xiaomiPTZTarget{}, false
	}
	q := u.Query()
	did := q.Get("did")
	if did == "" {
		return xiaomiPTZTarget{}, false
	}
	model := q.Get("model")
	ops := parsePTZOps(q.Get("ptz_ops"), defaultPTZOps(model))
	return xiaomiPTZTarget{
		did:   did,
		model: model,
		ops:   ops,
	}, true
}

type onvifPTZBridge struct{}

func (onvifPTZBridge) SupportsPTZ(streamName string) bool {
	_, ok := resolveXiaomiPTZTarget(streamName)
	return ok
}

func (onvifPTZBridge) MovePTZ(streamName string, dir ionvif.PTZDirection) error {
	target, ok := resolveXiaomiPTZTarget(streamName)
	if !ok {
		return errors.New("xiaomi: stream has no xiaomi did")
	}

	missProducersMu.RLock()
	mp := missProducers[target.did]
	missProducersMu.RUnlock()
	if mp == nil || mp.Client() == nil {
		return fmt.Errorf("xiaomi: miss stream not active for did=%s", target.did)
	}

	var op int
	switch dir {
	case ionvif.PTZLeft:
		op = target.ops[0]
	case ionvif.PTZRight:
		op = target.ops[1]
	case ionvif.PTZUp:
		op = target.ops[2]
	case ionvif.PTZDown:
		op = target.ops[3]
	case ionvif.PTZStop:
		op = target.ops[4]
	default:
		return fmt.Errorf("xiaomi: unsupported ptz direction: %s", dir)
	}

	payload := fmt.Appendf(nil, `{"operation":%d}`, op)
	log.Debug().Str("stream", streamName).Str("did", target.did).Str("dir", string(dir)).Int("op", op).Msg("[xiaomi] onvif ptz")
	return mp.Client().MotorControl(payload)
}

func (onvifPTZBridge) PTZPosition(streamName string) (float64, float64, bool) {
	target, ok := resolveXiaomiPTZTarget(streamName)
	if !ok {
		return 0, 0, false
	}

	missProducersMu.RLock()
	mp := missProducers[target.did]
	missProducersMu.RUnlock()
	if mp == nil {
		return 0, 0, false
	}

	resp := mp.LastMotorResp()
	if len(resp) == 0 {
		return 0, 0, false
	}

	var pos struct {
		Angle     *float64 `json:"angle"`
		Elevation *float64 `json:"elevation"`
	}
	if err := json.Unmarshal(resp, &pos); err != nil || (pos.Angle == nil && pos.Elevation == nil) {
		return 0, 0, false
	}

	var x, y float64
	if pos.Angle != nil {
		x = clampUnit((*pos.Angle - 180.0) / 180.0)
	}
	if pos.Elevation != nil {
		y = clampUnit((*pos.Elevation - 90.0) / 90.0)
	}
	return x, y, true
}

func clampUnit(v float64) float64 {
	if v < -1 {
		return -1
	}
	if v > 1 {
		return 1
	}
	return v
}
