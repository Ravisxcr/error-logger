package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/ravisxcr/error-logger/internal/sentry"
)

// importLegacy moves data from the v2.0 schema (issues/events/meta tables)
// into the Sentry-style tables by replaying every stored occurrence, then
// drops the old tables. Counts are rebuilt from the retained history.
func (s *Store) importLegacy() error {
	var rows []struct {
		EventID    string
		ReceivedAt int64
		Payload    *string
		ProjectID  string
		Kind       string
	}
	err := s.db.Raw(`SELECT e.id AS event_id, e.received_at, e.payload, i.project_id, i.kind
		FROM events e JOIN issues i ON i.id = e.issue_id ORDER BY e.received_at, e.id`).Scan(&rows).Error
	if err != nil {
		return fmt.Errorf("read legacy events: %w", err)
	}
	for _, r := range rows {
		// Only events and transactions carried a payload; the other item
		// types (sessions, client reports...) aren't issues and are dropped.
		if r.Payload == nil || (r.Kind != "event" && r.Kind != "transaction") {
			continue
		}
		var ev sentry.Event
		if err := json.Unmarshal([]byte(*r.Payload), &ev); err != nil {
			continue
		}
		occ := Occurrence{ProjectID: r.ProjectID, Kind: r.Kind, EventID: r.EventID, ReceivedAt: time.UnixMilli(r.ReceivedAt), Event: &ev}
		if _, _, err := s.Record(context.Background(), occ); err != nil {
			return fmt.Errorf("import legacy event %s: %w", r.EventID, err)
		}
	}
	for _, table := range []string{"events", "issues", "meta"} {
		if err := s.db.Migrator().DropTable(table); err != nil {
			return fmt.Errorf("drop legacy %s: %w", table, err)
		}
	}
	return nil
}
