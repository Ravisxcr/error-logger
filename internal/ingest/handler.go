// Package ingest implements the Sentry-compatible ingestion endpoints (the
// envelope endpoint and the legacy store endpoint), so any official Sentry
// SDK can report here just by pointing its DSN at this server.
package ingest

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ravisxcr/error-logger/internal/sentry"
	"github.com/ravisxcr/error-logger/internal/store"
)

// MaxBodyBytes bounds both the raw and the decompressed request body.
const MaxBodyBytes = 32 << 20

// Printer renders an occurrence as it arrives (see console.Print).
type Printer func(issue store.Issue, ev *sentry.Event, isNew bool)

type Handler struct {
	Store  *store.Store
	Print  Printer // optional
	Logger *slog.Logger
}

// Envelope handles POST /api/{projectId}/envelope/.
func (h *Handler) Envelope(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	body, ok := h.readBody(w, r, projectID)
	if !ok {
		return
	}
	env, err := sentry.ParseEnvelope(body)
	if err != nil {
		h.Logger.Warn("bad envelope", "project", projectID, "err", err)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	now := time.Now()
	key := publicKey(r, env.Header.DSN)
	batch := store.Batch{ProjectID: projectID, ReceivedAt: now}
	outcome := func(o int, itemType, reason string, qty int64) {
		batch.Outcomes = append(batch.Outcomes, store.Outcome{Outcome: o, Category: store.DataCategory(itemType), Reason: reason, Quantity: qty})
	}
	invalid := func(itemType, reason string, err error) {
		h.Logger.Warn("skip malformed item", "kind", itemType, "project", projectID, "err", err)
		outcome(store.OutcomeInvalid, itemType, reason, 1)
	}

	// Like Relay, each item type goes to its own feature: only events and
	// transactions become issues. Events go first so that attachments and
	// user reports in the same envelope can be linked to them.
	for _, item := range env.Items {
		kind := item.Header.Type
		if kind == "" {
			kind = "event"
		}
		if kind != "event" && kind != "transaction" {
			continue
		}
		var ev sentry.Event
		if err := json.Unmarshal(item.Payload, &ev); err != nil {
			invalid(kind, "invalid_json", err)
			continue
		}
		ev.EventID = firstNonEmpty(ev.EventID, env.Header.EventID, newID())
		h.record(r, store.Occurrence{ProjectID: projectID, PublicKey: key, Kind: kind, EventID: ev.EventID, ReceivedAt: now, Event: &ev})
		outcome(store.OutcomeAccepted, kind, "", 1)
	}

	for _, item := range env.Items {
		kind := item.Header.Type
		switch kind {
		case "", "event", "transaction":
			// handled above

		case "attachment":
			if env.Header.EventID == "" {
				invalid(kind, "missing_event_id", errors.New("attachment without an envelope event_id"))
				continue
			}
			batch.Attachments = append(batch.Attachments, store.Attachment{
				EventID: env.Header.EventID, Type: item.Header.AttachmentType, Name: item.Header.Filename,
				ContentType: item.Header.ContentType, Data: item.Payload,
			})
			outcome(store.OutcomeAccepted, kind, "", int64(len(item.Payload)))

		case "user_report":
			var rep sentry.UserReport
			if err := json.Unmarshal(item.Payload, &rep); err != nil {
				invalid(kind, "invalid_json", err)
				continue
			}
			rep.EventID = firstNonEmpty(rep.EventID, env.Header.EventID)
			batch.UserReports = append(batch.UserReports, rep)
			outcome(store.OutcomeAccepted, kind, "", 1)

		case "feedback":
			var ev sentry.Event
			if err := json.Unmarshal(item.Payload, &ev); err != nil {
				invalid(kind, "invalid_json", err)
				continue
			}
			rep, ok := sentry.FeedbackReport(&ev)
			if !ok {
				invalid(kind, "missing_feedback", errors.New("feedback item without a message"))
				continue
			}
			batch.UserReports = append(batch.UserReports, rep)
			outcome(store.OutcomeAccepted, kind, "", 1)

		case "session":
			var u sentry.SessionUpdate
			if err := json.Unmarshal(item.Payload, &u); err != nil {
				invalid(kind, "invalid_json", err)
				continue
			}
			if err := store.ValidateSession(u); err != nil {
				invalid(kind, "invalid_session", err)
				continue
			}
			batch.Sessions = append(batch.Sessions, u)
			outcome(store.OutcomeAccepted, kind, "", 1)

		case "sessions":
			var agg sentry.SessionAggregates
			if err := json.Unmarshal(item.Payload, &agg); err != nil {
				invalid(kind, "invalid_json", err)
				continue
			}
			if agg.Attrs.Release == "" {
				invalid(kind, "invalid_session", errors.New("session aggregates without a release"))
				continue
			}
			batch.SessionAggregates = append(batch.SessionAggregates, agg)
			var n int64
			for _, a := range agg.Aggregates {
				n += a.Total()
			}
			outcome(store.OutcomeAccepted, kind, "", n)

		case "client_report":
			var rep sentry.ClientReport
			if err := json.Unmarshal(item.Payload, &rep); err != nil {
				h.Logger.Warn("skip malformed item", "kind", kind, "project", projectID, "err", err)
				continue
			}
			batch.Outcomes = append(batch.Outcomes, clientReportOutcomes(rep)...)

		default:
			// profile, replay, check_in, span, log, statsd...: Sentry features
			// this server doesn't implement. Acknowledged, counted as filtered.
			outcome(store.OutcomeFiltered, kind, "feature_disabled", 1)
		}
	}
	if err := h.Store.RecordBatch(r.Context(), batch); err != nil {
		h.Logger.Error("store items", "project", projectID, "err", err)
	}
	writeAck(w, env.Header.EventID)
}

// clientReportOutcomes turns an SDK's client report into outcomes, the way
// Relay does: discarded events are client_discard, the rest keep their kind.
func clientReportOutcomes(rep sentry.ClientReport) []store.Outcome {
	ts := sentry.ParseTime(rep.Timestamp)
	var out []store.Outcome
	add := func(o int, events []sentry.DiscardedEvent, defaultReason string) {
		for _, e := range events {
			if e.Quantity <= 0 || e.Category == "" {
				continue
			}
			out = append(out, store.Outcome{Outcome: o, Category: e.Category, Reason: firstNonEmpty(e.Reason, defaultReason),
				Quantity: e.Quantity, Timestamp: ts})
		}
	}
	add(store.OutcomeClientDiscard, rep.DiscardedEvents, "")
	add(store.OutcomeRateLimited, rep.RateLimitedEvents, "")
	add(store.OutcomeFiltered, rep.FilteredEvents, "")
	add(store.OutcomeFiltered, rep.FilteredSamplingEvents, "Sampled")
	return out
}

// LegacyStore handles the legacy POST /api/{projectId}/store/ endpoint.
func (h *Handler) LegacyStore(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	body, ok := h.readBody(w, r, projectID)
	if !ok {
		return
	}
	now := time.Now()
	countOutcome := func(o int, reason string) {
		err := h.Store.RecordBatch(r.Context(), store.Batch{ProjectID: projectID, ReceivedAt: now,
			Outcomes: []store.Outcome{{Outcome: o, Category: "error", Reason: reason, Quantity: 1}}})
		if err != nil {
			h.Logger.Error("store outcome", "project", projectID, "err", err)
		}
	}
	var ev sentry.Event
	if err := json.Unmarshal(body, &ev); err != nil {
		h.Logger.Warn("bad store payload", "project", projectID, "err", err)
		countOutcome(store.OutcomeInvalid, "invalid_json")
		writeError(w, http.StatusBadRequest, "invalid event payload")
		return
	}
	if ev.EventID == "" {
		ev.EventID = newID()
	}
	h.record(r, store.Occurrence{ProjectID: projectID, PublicKey: publicKey(r, ""), Kind: "event", EventID: ev.EventID, ReceivedAt: now, Event: &ev})
	countOutcome(store.OutcomeAccepted, "")
	writeAck(w, ev.EventID)
}

// UserFeedback handles POST /api/{projectId}/user-feedback/ with
// {"event_id", "name", "email", "comments"}, stored like a user_report item.
func (h *Handler) UserFeedback(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	body, ok := h.readBody(w, r, projectID)
	if !ok {
		return
	}
	var rep sentry.UserReport
	if err := json.Unmarshal(body, &rep); err != nil || strings.TrimSpace(rep.Comments) == "" {
		writeError(w, http.StatusBadRequest, "expected {\"event_id\", \"name\", \"email\", \"comments\"}")
		return
	}
	err := h.Store.RecordBatch(r.Context(), store.Batch{ProjectID: projectID, ReceivedAt: time.Now(),
		UserReports: []sentry.UserReport{rep},
		Outcomes:    []store.Outcome{{Outcome: store.OutcomeAccepted, Category: store.DataCategory("user_report"), Quantity: 1}}})
	if err != nil {
		h.Logger.Error("store user feedback", "project", projectID, "err", err)
		writeError(w, http.StatusInternalServerError, "could not store feedback")
		return
	}
	writeAck(w, rep.EventID)
}

// Ignore acknowledges endpoints that are intentionally not processed
// (security reports, minidumps) so SDKs don't retry them.
func (h *Handler) Ignore(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)
	_, _ = sentry.ReadBody(r.Body, false, MaxBodyBytes)
	writeAck(w, "")
}

// Options answers CORS preflight requests from browser SDKs.
func (h *Handler) Options(w http.ResponseWriter, r *http.Request) {
	setCORS(w)
	w.Header().Set("Access-Control-Max-Age", "86400")
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) readBody(w http.ResponseWriter, r *http.Request, projectID string) ([]byte, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)
	gzipped := strings.EqualFold(r.Header.Get("Content-Encoding"), "gzip")
	body, err := sentry.ReadBody(r.Body, gzipped, MaxBodyBytes)
	if err != nil {
		status := http.StatusBadRequest
		var maxErr *http.MaxBytesError
		if errors.Is(err, sentry.ErrTooLarge) || errors.As(err, &maxErr) {
			status = http.StatusRequestEntityTooLarge
		}
		h.Logger.Warn("unreadable body", "project", projectID, "err", err)
		writeError(w, status, err.Error())
		return nil, false
	}
	return body, true
}

func (h *Handler) record(r *http.Request, occ store.Occurrence) {
	issue, isNew, err := h.Store.Record(r.Context(), occ)
	if err != nil {
		h.Logger.Error("store occurrence", "project", occ.ProjectID, "kind", occ.Kind, "err", err)
		return
	}
	if h.Print != nil {
		h.Print(issue, occ.Event, isNew)
	}
}

func setCORS(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("Access-Control-Allow-Methods", "POST, OPTIONS")
	h.Set("Access-Control-Allow-Headers", "*")
	h.Set("Access-Control-Expose-Headers", "X-Sentry-Error, X-Sentry-Rate-Limits, Retry-After")
}

func writeAck(w http.ResponseWriter, eventID string) {
	setCORS(w)
	w.Header().Set("Content-Type", "application/json")
	resp := map[string]string{}
	if eventID != "" {
		resp["id"] = eventID
	}
	_ = json.NewEncoder(w).Encode(resp)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	setCORS(w)
	w.Header().Set("X-Sentry-Error", msg)
	http.Error(w, msg, status)
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func newID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// publicKey finds the DSN public key an SDK authenticated with: the
// X-Sentry-Auth header, the sentry_key query parameter, or the envelope's DSN.
func publicKey(r *http.Request, dsn string) string {
	for _, part := range strings.Split(strings.TrimPrefix(r.Header.Get("X-Sentry-Auth"), "Sentry "), ",") {
		if k, v, ok := strings.Cut(strings.TrimSpace(part), "="); ok && k == "sentry_key" {
			return v
		}
	}
	if k := r.URL.Query().Get("sentry_key"); k != "" {
		return k
	}
	if u, err := url.Parse(dsn); err == nil && u.User != nil {
		return u.User.Username()
	}
	return ""
}
