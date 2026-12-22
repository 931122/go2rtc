package onvif

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type webhookPTZConfig struct {
	URL         string            `yaml:"url"`
	StopURL     string            `yaml:"stop_url"`
	Method      string            `yaml:"method"`
	Headers     map[string]string `yaml:"headers"`
	Body        string            `yaml:"body"`
	StopBody    string            `yaml:"stop_body"`
	Timeout     string            `yaml:"timeout"`
	MinInterval string            `yaml:"min_interval"`
	SkipStop    bool              `yaml:"skip_stop"`
	Directions  map[string]string `yaml:"directions"`
}

type webhookPTZHandler struct {
	cameraName  string
	streams     map[string]bool
	urlTpl      string
	stopURLTpl  string
	method      string
	headers     map[string]string
	bodyTpl     string
	stopBodyTpl string
	skipStop    bool
	minInterval time.Duration
	directions  map[PTZDirection]string
	client      *http.Client

	mu       sync.Mutex
	lastMove time.Time
}

func newWebhookPTZHandler(cameraName string, streamNames []string, cfg *webhookPTZConfig) *webhookPTZHandler {
	if cfg == nil {
		return nil
	}
	rawURL := strings.TrimSpace(cfg.URL)
	if rawURL == "" {
		return nil
	}

	method := strings.ToUpper(strings.TrimSpace(cfg.Method))
	if method == "" {
		method = http.MethodPost
	}

	timeout := 5 * time.Second
	if s := strings.TrimSpace(cfg.Timeout); s != "" {
		if d, err := time.ParseDuration(s); err == nil && d > 0 {
			timeout = d
		}
	}

	var minInterval time.Duration
	if s := strings.TrimSpace(cfg.MinInterval); s != "" {
		if d, err := time.ParseDuration(s); err == nil && d > 0 {
			minInterval = d
		}
	}

	streamSet := make(map[string]bool, len(streamNames))
	for _, name := range streamNames {
		if name != "" {
			streamSet[name] = true
		}
	}

	headers := make(map[string]string, len(cfg.Headers))
	for k, v := range cfg.Headers {
		k = strings.TrimSpace(k)
		if k != "" {
			headers[k] = v
		}
	}

	dirs := make(map[PTZDirection]string, len(cfg.Directions))
	for k, v := range cfg.Directions {
		k = strings.ToLower(strings.TrimSpace(k))
		if k != "" {
			dirs[PTZDirection(k)] = v
		}
	}

	return &webhookPTZHandler{
		cameraName:  cameraName,
		streams:     streamSet,
		urlTpl:      rawURL,
		stopURLTpl:  strings.TrimSpace(cfg.StopURL),
		method:      method,
		headers:     headers,
		bodyTpl:     cfg.Body,
		stopBodyTpl: cfg.StopBody,
		skipStop:    cfg.SkipStop,
		minInterval: minInterval,
		directions:  dirs,
		client:      &http.Client{Timeout: timeout},
	}
}

func (h *webhookPTZHandler) SupportsPTZ(streamName string) bool {
	return h != nil && h.streams[streamName]
}

func (h *webhookPTZHandler) PTZPosition(streamName string) (float64, float64, bool) {
	if !h.SupportsPTZ(streamName) {
		return 0, 0, false
	}
	return 0, 0, true
}

func (h *webhookPTZHandler) mapDirection(dir PTZDirection) string {
	if mapped, ok := h.directions[dir]; ok {
		return mapped
	}
	return string(dir)
}

func (h *webhookPTZHandler) headerValue(name string) string {
	for k, v := range h.headers {
		if strings.EqualFold(k, name) {
			return v
		}
	}
	return ""
}

func (h *webhookPTZHandler) MovePTZ(streamName string, dir PTZDirection) error {
	if !h.SupportsPTZ(streamName) {
		return fmt.Errorf("webhook ptz: stream %q not managed", streamName)
	}
	if dir == PTZStop && h.skipStop {
		return nil
	}

	if dir != PTZStop && h.minInterval > 0 {
		h.mu.Lock()
		now := time.Now()
		if !h.lastMove.IsZero() && now.Sub(h.lastMove) < h.minInterval {
			h.mu.Unlock()
			log.Debug().Str("camera", h.cameraName).Str("stream", streamName).Str("dir", string(dir)).Msg("[onvif] webhook PTZ throttled")
			return nil
		}
		h.lastMove = now
		h.mu.Unlock()
	}

	mappedDir := h.mapDirection(dir)

	targetURL := h.urlTpl
	if dir == PTZStop && h.stopURLTpl != "" {
		targetURL = h.stopURLTpl
	}
	targetURL = renderWebhookURL(targetURL, streamName, mappedDir)

	bodyTpl := h.bodyTpl
	if dir == PTZStop && h.stopBodyTpl != "" {
		bodyTpl = h.stopBodyTpl
	}

	var bodyReader io.Reader
	defaultJSON := false
	if bodyTpl != "" {
		ct := strings.ToLower(h.headerValue("Content-Type"))
		isJSON := strings.Contains(ct, "json") || (ct == "" && strings.HasPrefix(strings.TrimSpace(bodyTpl), "{"))
		rendered := renderWebhookBody(bodyTpl, streamName, mappedDir, isJSON)
		bodyReader = strings.NewReader(rendered)
		if isJSON && ct == "" {
			defaultJSON = true
		}
	} else if h.method == http.MethodPost || h.method == http.MethodPut || h.method == http.MethodPatch {
		payload, err := json.Marshal(struct {
			Stream string `json:"stream"`
			Dir    string `json:"dir"`
		}{
			Stream: streamName,
			Dir:    mappedDir,
		})
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(payload)
		if h.headerValue("Content-Type") == "" {
			defaultJSON = true
		}
	}

	req, err := http.NewRequest(h.method, targetURL, bodyReader)
	if err != nil {
		return fmt.Errorf("webhook ptz request: %w", err)
	}
	if defaultJSON {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range h.headers {
		req.Header.Set(k, v)
	}

	resp, err := h.client.Do(req)
	if err != nil {
		return fmt.Errorf("webhook ptz call: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(respBody))
		if msg != "" {
			return fmt.Errorf("webhook ptz status %d: %s", resp.StatusCode, msg)
		}
		return fmt.Errorf("webhook ptz status %d", resp.StatusCode)
	}

	log.Debug().
		Str("camera", h.cameraName).
		Str("stream", streamName).
		Str("dir", mappedDir).
		Int("status", resp.StatusCode).
		Msg("[onvif] webhook PTZ sent")
	return nil
}

func renderWebhookURL(tpl, streamName, dir string) string {
	r := strings.NewReplacer(
		"{stream}", url.QueryEscape(streamName),
		"{dir}", url.QueryEscape(dir),
	)
	return r.Replace(tpl)
}

func jsonEscapeString(s string) string {
	b, err := json.Marshal(s)
	if err != nil || len(b) < 2 {
		return s
	}
	return string(b[1 : len(b)-1])
}

func renderWebhookBody(tpl, streamName, dir string, jsonSafe bool) string {
	if jsonSafe {
		streamName = jsonEscapeString(streamName)
		dir = jsonEscapeString(dir)
	}
	r := strings.NewReplacer(
		"{stream}", streamName,
		"{dir}", dir,
	)
	return r.Replace(tpl)
}
