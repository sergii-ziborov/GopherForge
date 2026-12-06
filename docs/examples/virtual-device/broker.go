package main

import (
	"errors"
	"regexp"
	"slices"
)

var (
	idPattern    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
	ErrForbidden = errors.New("identity does not have access to that topic")
	ErrFull      = errors.New("delivery queue is full")
	ErrExpired   = errors.New("event has expired")
)

// Event carries one telemetry value. AtMS and ExpiresMS use the same model clock.
type Event struct {
	ID        string
	Device    string
	AtMS      int
	ExpiresMS int
	TempC     float64
}

func (e Event) valid() bool {
	return idPattern.MatchString(e.ID) && idPattern.MatchString(e.Device) && e.AtMS >= 0 &&
		e.ExpiresMS > e.AtMS && e.TempC >= -40 && e.TempC <= 125
}

type delivery struct {
	Event
	Duplicate bool
}

type session struct {
	devices     map[string]bool
	pending     []Event
	sent        bool
	connected   bool
	resumeUntil int
}

// Broker models a small subset of MQTT delivery using exact device topic names
// and fixed identities. The caller runs it serially on a virtual clock.
type Broker struct {
	publishers map[string]bool
	allowed    map[string]map[string]bool
	sessions   map[string]*session
	retained   map[string]Event
	limit      int
}

func newBroker(devices []string, readers map[string][]string, limit int) *Broker {
	publishers := make(map[string]bool, len(devices))
	for _, name := range devices {
		publishers[name] = true
	}
	allowed := make(map[string]map[string]bool, len(readers))
	for reader, permitted := range readers {
		allowed[reader] = make(map[string]bool, len(permitted))
		for _, name := range permitted {
			allowed[reader][name] = publishers[name]
		}
	}
	return &Broker{publishers: publishers, allowed: allowed, sessions: map[string]*session{}, retained: map[string]Event{}, limit: max(1, limit)}
}

func (b *Broker) prune(now int) {
	for device, event := range b.retained {
		if now >= event.ExpiresMS {
			delete(b.retained, device)
		}
	}
	for id, session := range b.sessions {
		if !session.connected && now >= session.resumeUntil {
			delete(b.sessions, id)
			continue
		}
		if len(session.pending) != 0 && now >= session.pending[0].ExpiresMS {
			session.sent = false
		}
		session.pending = slices.DeleteFunc(session.pending, func(e Event) bool { return now >= e.ExpiresMS })
	}
}

func (b *Broker) connect(reader string, now int) (resumed bool, err error) {
	if _, exists := b.allowed[reader]; !exists {
		return false, ErrForbidden
	}
	b.prune(now)
	if existing := b.sessions[reader]; existing != nil {
		existing.connected = true
		return true, nil
	}
	b.sessions[reader] = &session{devices: map[string]bool{}, connected: true}
	return false, nil
}

func (b *Broker) disconnect(reader string, now, lifespan int) {
	if s := b.sessions[reader]; s != nil {
		s.connected, s.resumeUntil = false, now+max(0, lifespan)
	}
}

func (b *Broker) subscribe(reader, device string, now int) error {
	b.prune(now)
	s := b.sessions[reader]
	if s == nil || !s.connected || !b.allowed[reader][device] {
		return ErrForbidden
	}
	if s.devices[device] {
		return nil
	}
	if sample, retained := b.retained[device]; retained {
		if len(s.pending) == b.limit {
			return ErrFull
		}
		s.pending = append(s.pending, sample)
	}
	s.devices[device] = true
	return nil
}

func (b *Broker) publish(publisher string, e Event, now int, retain bool) error {
	if !b.publishers[publisher] || publisher != e.Device {
		return ErrForbidden
	}
	if !e.valid() || e.AtMS > now {
		return errors.New("invalid telemetry")
	}
	if now >= e.ExpiresMS {
		return ErrExpired
	}
	b.prune(now)
	for _, s := range b.sessions {
		if s.devices[e.Device] && len(s.pending) == b.limit {
			return ErrFull
		}
	}
	for _, s := range b.sessions {
		if s.devices[e.Device] {
			s.pending = append(s.pending, e)
		}
	}
	if retain {
		b.retained[e.Device] = e
	}
	return nil
}

// The demo processes one unacknowledged message at a time per session.
// A second delivery of the same in-flight message carries Duplicate.
func (b *Broker) next(reader string, now int) (delivery, bool) {
	b.prune(now)
	s := b.sessions[reader]
	if s == nil || !s.connected || len(s.pending) == 0 {
		return delivery{}, false
	}
	msg := delivery{Event: s.pending[0], Duplicate: s.sent}
	s.sent = true
	return msg, true
}

func (b *Broker) ack(reader, device, id string) {
	s := b.sessions[reader]
	if s != nil && s.connected && len(s.pending) != 0 && s.pending[0].Device == device && s.pending[0].ID == id {
		s.pending = slices.Delete(s.pending, 0, 1)
		s.sent = false
	}
}
