package store

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
)

// ErrInvalidStatus is returned for an unknown status name.
var ErrInvalidStatus = errors.New("status must be unresolved, resolved or ignored")

// UpdateStatus resolves, ignores or reopens issues, recording an activity
// entry for each one that changes (like Sentry's bulk issue mutation).
func (s *Store) UpdateStatus(ctx context.Context, ids []string, status string) (int, error) {
	var newStatus, newSub, activity int
	switch status {
	case "resolved":
		newStatus, newSub, activity = StatusResolved, 0, ActivitySetResolved
	case "ignored":
		newStatus, newSub, activity = StatusIgnored, SubstatusForever, ActivitySetIgnored
	case "unresolved":
		newStatus, newSub, activity = StatusUnresolved, SubstatusOngoing, ActivitySetUnresolved
	default:
		return 0, ErrInvalidStatus
	}
	changed := 0
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var groups []Group
		if err := tx.Where("id IN ? AND status <> ?", parseIDs(ids), newStatus).Find(&groups).Error; err != nil {
			return err
		}
		now := time.Now().UTC()
		for _, g := range groups {
			updates := map[string]any{"status": newStatus, "substatus": newSub, "resolved_at": nil}
			if newStatus == StatusResolved {
				updates["resolved_at"] = now
			}
			if newStatus == StatusUnresolved {
				updates["active_at"] = now
			}
			if err := tx.Model(&g).Updates(updates).Error; err != nil {
				return err
			}
			if err := tx.Create(&Activity{ProjectID: g.ProjectID, GroupID: g.ID, Type: activity, Datetime: now}).Error; err != nil {
				return err
			}
		}
		changed = len(groups)
		if changed > 0 {
			return bumpRevision(tx)
		}
		return nil
	})
	return changed, err
}

// DeleteIssues removes issues; their events, hashes, tags and activity cascade.
func (s *Store) DeleteIssues(ctx context.Context, ids []string) (int, error) {
	return s.deleteWhere(ctx, &Group{}, "id IN ?", parseIDs(ids))
}

// DeleteProjects removes projects (by DSN project ID) and everything in them.
func (s *Store) DeleteProjects(ctx context.Context, slugs []string) (int, error) {
	if len(slugs) == 0 {
		return 0, nil
	}
	var n int64
	err := s.db.WithContext(ctx).Model(&Group{}).
		Where("project_id IN (?)", s.db.Model(&Project{}).Select("id").Where("slug IN ?", slugs)).Count(&n).Error
	if err != nil {
		return 0, err
	}
	if _, err := s.deleteWhere(ctx, &Project{}, "slug IN ?", slugs); err != nil {
		return 0, err
	}
	return int(n), nil
}

func (s *Store) deleteWhere(ctx context.Context, model any, query string, arg any) (int, error) {
	var n int64
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Where(query, arg).Delete(model)
		if res.Error != nil {
			return res.Error
		}
		n = res.RowsAffected
		if n > 0 {
			return bumpRevision(tx)
		}
		return nil
	})
	return int(n), err
}

func parseIDs(ids []string) []int64 {
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		out = append(out, parseID(id))
	}
	return out
}
