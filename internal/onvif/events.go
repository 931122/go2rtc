package onvif

import (
	"bytes"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/AlexxIT/go2rtc/pkg/core"
	"github.com/AlexxIT/go2rtc/pkg/onvif"
)

type pullPointSub struct {
	id          string
	termination time.Time
	allowed     map[string]bool
	mu          sync.Mutex
	queue       []onvif.MotionEvent
	notify      chan struct{}
	closed      bool
}

func (s *pullPointSub) allows(stream string) bool {
	if len(s.allowed) == 0 {
		return true
	}
	return s.allowed[stream]
}

func (s *pullPointSub) push(ev onvif.MotionEvent) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	if len(s.queue) >= 64 {
		s.queue = s.queue[1:]
	}
	s.queue = append(s.queue, ev)
	select {
	case s.notify <- struct{}{}:
	default:
	}
	s.mu.Unlock()
}

func (s *pullPointSub) drain(limit int) []onvif.MotionEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.queue) == 0 {
		if !s.closed {
			select {
			case <-s.notify:
			default:
			}
		}
		return nil
	}
	if limit <= 0 || limit > len(s.queue) {
		limit = len(s.queue)
	}
	out := make([]onvif.MotionEvent, limit)
	copy(out, s.queue[:limit])
	s.queue = s.queue[limit:]
	if len(s.queue) == 0 && !s.closed {
		select {
		case <-s.notify:
		default:
		}
	}
	return out
}

func (s *pullPointSub) close() {
	s.mu.Lock()
	if !s.closed {
		s.closed = true
		close(s.notify)
	}
	s.mu.Unlock()
}

var (
	eventMu          sync.Mutex
	eventSubs        = map[string]*pullPointSub{}
	streamMotionStat = map[string]bool{}
)

// PublishMotionEvent broadcasts a motion state change for the given stream names
// to all active ONVIF PullPoint subscribers.
func PublishMotionEvent(streamNames []string, motion bool) {
	now := time.Now().UTC()
	eventMu.Lock()
	cleanupExpiredSubsLocked(now)
	var events []onvif.MotionEvent
	for _, name := range streamNames {
		if name == "" {
			continue
		}
		prev, existed := streamMotionStat[name]
		streamMotionStat[name] = motion
		if !existed || prev != motion {
			events = append(events, onvif.MotionEvent{
				Stream:    name,
				Motion:    motion,
				Operation: "Changed",
				Time:      now,
			})
		}
	}
	if len(events) > 0 {
		for _, sub := range eventSubs {
			for _, ev := range events {
				if sub.allows(ev.Stream) {
					sub.push(ev)
				}
			}
		}
	}
	eventMu.Unlock()
}

func cleanupExpiredSubsLocked(now time.Time) {
	for id, sub := range eventSubs {
		sub.mu.Lock()
		expired := now.After(sub.termination)
		sub.mu.Unlock()
		if expired {
			sub.close()
			delete(eventSubs, id)
		}
	}
}

func enqueueInitialStatesLocked(sub *pullPointSub, now time.Time) {
	seen := map[string]bool{}
	for _, name := range sortedStreamNames() {
		if !sub.allows(name) {
			continue
		}
		seen[name] = true
		sub.push(onvif.MotionEvent{
			Stream:    name,
			Motion:    streamMotionStat[name],
			Operation: "Initialized",
			Time:      now,
		})
	}
	for name, active := range streamMotionStat {
		if seen[name] || !sub.allows(name) {
			continue
		}
		sub.push(onvif.MotionEvent{
			Stream:    name,
			Motion:    active,
			Operation: "Initialized",
			Time:      now,
		})
	}
}

func isEventsCapabilitiesRequest(r *http.Request, body []byte) bool {
	p := strings.ToLower(r.URL.Path)
	if strings.Contains(p, "event") {
		return true
	}
	if strings.Contains(p, "device") || strings.Contains(p, "media") || strings.Contains(p, "ptz") {
		return false
	}
	if i := bytes.Index(body, []byte("Body")); i >= 0 {
		b := body[i:]
		return bytes.Contains(b, []byte("ver10/events")) || bytes.Contains(b, []byte("<tev:GetServiceCapabilities"))
	}
	return false
}

func parseTerminationDuration(raw string, def time.Duration) time.Duration {
	if d := onvif.ParseISODuration(strings.TrimSpace(raw)); d > 0 {
		if d < 10*time.Second {
			return 10 * time.Second
		}
		if d > 10*time.Minute {
			return 10 * time.Minute
		}
		return d
	}
	return def
}

func handleEvents(r *http.Request, operation string, body []byte, cam *virtualCamera) ([]byte, bool) {
	now := time.Now().UTC()

	switch operation {
	case onvif.EventsGetEventProperties:
		return onvif.GetEventPropertiesResponse(), true

	case onvif.EventsCreatePullPointSubscription:
		ttl := parseTerminationDuration(onvif.FindTagValue(body, "InitialTerminationTime"), 5*time.Minute)
		term := now.Add(ttl)
		sub := &pullPointSub{
			id:          core.RandString(16, 16),
			termination: term,
			allowed:     cam.allowedStreamMap(),
			notify:      make(chan struct{}, 1),
		}
		eventMu.Lock()
		cleanupExpiredSubsLocked(now)
		// Cap maximum concurrent subscriptions to prevent unbounded growth.
		if len(eventSubs) >= 32 {
			var oldestID string
			var oldestTerm time.Time
			for id, s := range eventSubs {
				s.mu.Lock()
				t := s.termination
				s.mu.Unlock()
				if oldestID == "" || t.Before(oldestTerm) {
					oldestID = id
					oldestTerm = t
				}
			}
			if oldestID != "" {
				eventSubs[oldestID].close()
				delete(eventSubs, oldestID)
			}
		}
		enqueueInitialStatesLocked(sub, now)
		eventSubs[sub.id] = sub
		eventMu.Unlock()

		addr := onvif.FormatSubAddress(r.Host, sub.id)
		log.Debug().Str("sub", sub.id).Str("remote", r.RemoteAddr).Msg("[onvif] PullPoint subscription created")
		return onvif.CreatePullPointSubscriptionResponse(addr, now, term), true

	case onvif.EventsPullMessages:
		subID := r.URL.Query().Get("sub")
		timeout := onvif.ParseISODuration(strings.TrimSpace(onvif.FindTagValue(body, "Timeout")))
		if timeout <= 0 {
			timeout = 5 * time.Second
		}
		if timeout > 30*time.Second {
			timeout = 30 * time.Second
		}
		limit, _ := strconv.Atoi(strings.TrimSpace(onvif.FindTagValue(body, "MessageLimit")))
		if limit <= 0 {
			limit = 16
		}

		eventMu.Lock()
		sub := eventSubs[subID]
		if sub == nil && subID == "" {
			for _, s := range eventSubs {
				sub = s
				break
			}
		}
		eventMu.Unlock()

		if sub == nil {
			return onvif.PullMessagesResponse(now, now.Add(time.Minute), nil), true
		}

		// Extend subscription lease while client actively pulls.
		sub.mu.Lock()
		if sub.termination.Before(now.Add(2 * time.Minute)) {
			sub.termination = now.Add(5 * time.Minute)
		}
		term := sub.termination
		sub.mu.Unlock()

		events := sub.drain(limit)
		if len(events) == 0 {
			timer := time.NewTimer(timeout)
			select {
			case _, ok := <-sub.notify:
				if ok {
					events = sub.drain(limit)
				}
			case <-timer.C:
			case <-r.Context().Done():
			}
			timer.Stop()
		}
		return onvif.PullMessagesResponse(time.Now().UTC(), term, events), true

	case onvif.EventsSetSynchronizationPoint:
		subID := r.URL.Query().Get("sub")
		eventMu.Lock()
		if sub := eventSubs[subID]; sub != nil {
			enqueueInitialStatesLocked(sub, now)
		}
		eventMu.Unlock()
		return onvif.SetSynchronizationPointResponse(), true

	case onvif.EventsRenew:
		subID := r.URL.Query().Get("sub")
		ttl := parseTerminationDuration(onvif.FindTagValue(body, "TerminationTime"), 5*time.Minute)
		term := now.Add(ttl)
		eventMu.Lock()
		if sub := eventSubs[subID]; sub != nil {
			sub.mu.Lock()
			sub.termination = term
			sub.mu.Unlock()
		}
		eventMu.Unlock()
		return onvif.RenewResponse(now, term), true

	case onvif.EventsUnsubscribe:
		subID := r.URL.Query().Get("sub")
		eventMu.Lock()
		if sub := eventSubs[subID]; sub != nil {
			sub.close()
			delete(eventSubs, subID)
		}
		eventMu.Unlock()
		return onvif.UnsubscribeResponse(), true

	default:
		return nil, false
	}
}
