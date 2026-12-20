package sentry

import (
	"encoding/json"
	"time"
)

// Payloads of the envelope item types other than event and transaction
// (https://develop.sentry.dev/sdk/envelopes/#data-model).

// SessionAttrs are a session's immutable attributes.
type SessionAttrs struct {
	Release     string `json:"release,omitempty"`
	Environment string `json:"environment,omitempty"`
	IPAddress   string `json:"ip_address,omitempty"`
	UserAgent   string `json:"user_agent,omitempty"`
}

// SessionUpdate is a "session" item: the current state of one user session
// (https://develop.sentry.dev/sdk/sessions/#session-update-payload).
type SessionUpdate struct {
	SID       string          `json:"sid"`
	DID       string          `json:"did,omitempty"`
	Seq       int64           `json:"seq,omitempty"`
	Init      bool            `json:"init,omitempty"`
	Started   json.RawMessage `json:"started,omitempty"`
	Timestamp json.RawMessage `json:"timestamp,omitempty"`
	Status    string          `json:"status,omitempty"` // ok, exited, crashed, abnormal (errored in some SDKs)
	Errors    int             `json:"errors,omitempty"`
	Duration  *float64        `json:"duration,omitempty"`
	Attrs     SessionAttrs    `json:"attrs"`
}

// UnmarshalJSON accepts did as a string or a number.
func (s *SessionUpdate) UnmarshalJSON(data []byte) error {
	type alias SessionUpdate
	var a struct {
		alias
		DID json.RawMessage `json:"did,omitempty"`
	}
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	*s = SessionUpdate(a.alias)
	s.DID = rawString(a.DID)
	return nil
}

// StartedAt is when the session began.
func (s *SessionUpdate) StartedAt() time.Time { return ParseTime(s.Started) }

// UpdatedAt is when this update was produced.
func (s *SessionUpdate) UpdatedAt() time.Time { return ParseTime(s.Timestamp) }

// SessionAggregates is a "sessions" item: pre-aggregated counts that
// server-mode SDKs send instead of one update per request
// (https://develop.sentry.dev/sdk/sessions/#session-aggregates-payload).
type SessionAggregates struct {
	Aggregates []SessionAggregate `json:"aggregates"`
	Attrs      SessionAttrs       `json:"attrs"`
}

type SessionAggregate struct {
	Started  json.RawMessage `json:"started"`
	DID      string          `json:"did,omitempty"`
	Exited   int64           `json:"exited,omitempty"`
	Errored  int64           `json:"errored,omitempty"`
	Abnormal int64           `json:"abnormal,omitempty"`
	Crashed  int64           `json:"crashed,omitempty"`
}

// Total is the number of sessions the bucket describes.
func (a SessionAggregate) Total() int64 { return a.Exited + a.Errored + a.Abnormal + a.Crashed }

// ClientReport is a "client_report" item: what the SDK itself dropped
// (https://develop.sentry.dev/sdk/client-reports/).
type ClientReport struct {
	Timestamp              json.RawMessage  `json:"timestamp,omitempty"`
	DiscardedEvents        []DiscardedEvent `json:"discarded_events,omitempty"`
	RateLimitedEvents      []DiscardedEvent `json:"rate_limited_events,omitempty"`
	FilteredEvents         []DiscardedEvent `json:"filtered_events,omitempty"`
	FilteredSamplingEvents []DiscardedEvent `json:"filtered_sampling_events,omitempty"`
}

type DiscardedEvent struct {
	Reason   string `json:"reason"`
	Category string `json:"category"`
	Quantity int64  `json:"quantity"`
}

// UserReport is a "user_report" item: feedback a user left about an event.
type UserReport struct {
	EventID  string `json:"event_id"`
	Name     string `json:"name,omitempty"`
	Email    string `json:"email,omitempty"`
	Comments string `json:"comments,omitempty"`
}

// FeedbackReport extracts user feedback from a "feedback" item, which is an
// event carrying a "feedback" context (the newer User Feedback API).
func FeedbackReport(ev *Event) (UserReport, bool) {
	if ev == nil {
		return UserReport{}, false
	}
	fb, ok := ev.Contexts["feedback"].(map[string]any)
	if !ok {
		return UserReport{}, false
	}
	str := func(k string) string { s, _ := fb[k].(string); return s }
	r := UserReport{
		EventID:  str("associated_event_id"),
		Name:     str("name"),
		Email:    str("contact_email"),
		Comments: str("message"),
	}
	if r.Name == "" && ev.User != nil {
		r.Name = ev.User.Username
	}
	if r.Email == "" && ev.User != nil {
		r.Email = ev.User.Email
	}
	return r, r.Comments != ""
}

// ParseTime parses a Sentry timestamp: float seconds or RFC3339.
func ParseTime(raw json.RawMessage) time.Time { return parseTimestamp(raw) }

func rawString(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	return string(raw)
}
