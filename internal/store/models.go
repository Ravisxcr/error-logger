package store

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"
)

// GORM models mirroring Sentry's relational schema (getsentry/sentry,
// src/sentry/models). Table names, column names and enum values follow
// Sentry's so the data model reads the same way; columns Sentry needs only
// for multi-tenant SaaS (organizations, teams, owners) are left out.

// Sentry log levels (sentry.constants.LOG_LEVELS, Python logging values).
const (
	LevelDebug   = 10
	LevelInfo    = 20
	LevelWarning = 30
	LevelError   = 40
	LevelFatal   = 50
)

// GroupStatus (sentry.models.group.GroupStatus).
const (
	StatusUnresolved = 0
	StatusResolved   = 1
	StatusIgnored    = 2
)

// GroupSubStatus (sentry.types.group.GroupSubStatus).
const (
	SubstatusUntilEscalating = 1
	SubstatusEscalating      = 2
	SubstatusOngoing         = 3
	SubstatusForever         = 5
	SubstatusRegressed       = 6
	SubstatusNew             = 7
)

// Group.type. Sentry uses 1 for errors; transactions aren't issues in Sentry
// (they feed Performance), so they get a local value. Other envelope item
// types never become issues: see EventAttachment, UserReport, SessionState,
// SessionBucket and OutcomeBucket.
const (
	GroupTypeError       = 1
	GroupTypeTransaction = 2 // local extension
	groupTypeLegacyOther = 3 // older versions grouped sessions, client reports... here; removed on migrate
)

// Outcome (sentry.utils.outcomes.Outcome): what happened to an item.
const (
	OutcomeAccepted      = 0
	OutcomeFiltered      = 1
	OutcomeRateLimited   = 2
	OutcomeInvalid       = 3
	OutcomeAbuse         = 4
	OutcomeClientDiscard = 5
)

// ActivityType (sentry.types.activity.ActivityType).
const (
	ActivitySetResolved   = 1
	ActivitySetUnresolved = 2
	ActivitySetIgnored    = 3
	ActivitySetRegression = 6
	ActivityFirstSeen     = 9
)

// Project is sentry_project. Slug holds the project ID from the DSN path.
type Project struct {
	ID         int64  `gorm:"primaryKey"`
	Slug       string `gorm:"size:100;not null;uniqueIndex"`
	Name       string `gorm:"size:200;not null"`
	Platform   string `gorm:"size:64"`
	Status     int    `gorm:"not null;default:0"`
	FirstEvent *time.Time
	DateAdded  time.Time `gorm:"not null"`
}

func (Project) TableName() string { return "sentry_project" }

// ProjectKey is sentry_projectkey: the public keys SDKs have used in DSNs.
type ProjectKey struct {
	ID        int64     `gorm:"primaryKey"`
	ProjectID int64     `gorm:"not null;uniqueIndex:idx_projectkey_project_key,priority:1"`
	Project   *Project  `gorm:"constraint:OnDelete:CASCADE"`
	Label     string    `gorm:"size:64"`
	PublicKey string    `gorm:"size:64;not null;uniqueIndex:idx_projectkey_project_key,priority:2"`
	Status    int       `gorm:"not null;default:0"`
	DateAdded time.Time `gorm:"not null"`
}

func (ProjectKey) TableName() string { return "sentry_projectkey" }

// ProjectCounter is sentry_projectcounter: the source of Group.ShortID.
type ProjectCounter struct {
	ID        int64    `gorm:"primaryKey"`
	ProjectID int64    `gorm:"not null;uniqueIndex"`
	Project   *Project `gorm:"constraint:OnDelete:CASCADE"`
	Value     int64    `gorm:"not null"`
}

func (ProjectCounter) TableName() string { return "sentry_projectcounter" }

// Group is sentry_groupedmessage: an issue.
type Group struct {
	ID             int64     `gorm:"primaryKey"`
	ProjectID      int64     `gorm:"not null;index:idx_group_project_status_seen,priority:1;uniqueIndex:idx_group_project_shortid,priority:1"`
	Project        *Project  `gorm:"constraint:OnDelete:CASCADE"`
	Logger         string    `gorm:"size:64;not null;default:''"`
	Level          int       `gorm:"not null;default:40"`
	Message        string    `gorm:"not null"` // searchable title text
	Culprit        string    `gorm:"size:200"`
	Platform       string    `gorm:"size:64"`
	Status         int       `gorm:"not null;default:0;index:idx_group_project_status_seen,priority:2"`
	Substatus      int       `gorm:"not null;default:7"`
	TimesSeen      int       `gorm:"not null;default:1"`
	LastSeen       time.Time `gorm:"not null;index;index:idx_group_project_status_seen,priority:3"`
	FirstSeen      time.Time `gorm:"not null"`
	FirstReleaseID *int64
	FirstRelease   *Release `gorm:"constraint:OnDelete:SET NULL"`
	ResolvedAt     *time.Time
	ActiveAt       *time.Time
	ShortID        int64     `gorm:"not null;uniqueIndex:idx_group_project_shortid,priority:2"`
	Type           int       `gorm:"not null;default:1"`
	Data           GroupData `gorm:"type:text;not null"`
}

func (Group) TableName() string { return "sentry_groupedmessage" }

// GroupData is the Group.data JSON blob; Sentry keeps the event metadata used
// to render titles here.
type GroupData struct {
	Metadata GroupMetadata `json:"metadata"`
}

type GroupMetadata struct {
	Type          string `json:"type,omitempty"`
	Value         string `json:"value,omitempty"`
	Title         string `json:"title,omitempty"`
	Filename      string `json:"filename,omitempty"`
	Function      string `json:"function,omitempty"`
	Handled       *bool  `json:"handled,omitempty"`
	Kind          string `json:"kind,omitempty"` // envelope item type
	Environment   string `json:"environment,omitempty"`
	Release       string `json:"release,omitempty"`
	LatestEventID string `json:"latest_event_id,omitempty"`
}

// GroupHash is sentry_grouphash: grouping hash -> issue.
type GroupHash struct {
	ID        int64    `gorm:"primaryKey"`
	ProjectID int64    `gorm:"not null;uniqueIndex:idx_grouphash_project_hash,priority:1"`
	Project   *Project `gorm:"constraint:OnDelete:CASCADE"`
	Hash      string   `gorm:"size:32;not null;uniqueIndex:idx_grouphash_project_hash,priority:2"`
	GroupID   int64    `gorm:"not null;index"`
	Group     *Group   `gorm:"constraint:OnDelete:CASCADE"`
	DateAdded time.Time
}

func (GroupHash) TableName() string { return "sentry_grouphash" }

// Event is sentry_message, Sentry's original Event table: one row per
// occurrence, with the full payload (Sentry now keeps that in nodestore).
type Event struct {
	ID          int64      `gorm:"primaryKey"`
	GroupID     int64      `gorm:"not null;index:idx_message_group_datetime,priority:1"`
	Group       *Group     `gorm:"constraint:OnDelete:CASCADE"`
	EventID     string     `gorm:"size:32;not null;uniqueIndex:idx_message_project_event,priority:2"`
	ProjectID   int64      `gorm:"not null;uniqueIndex:idx_message_project_event,priority:1"`
	Message     string     `gorm:"not null;default:''"`
	Platform    string     `gorm:"size:64"`
	Datetime    time.Time  `gorm:"not null;index:idx_message_group_datetime,priority:2"` // when received
	EventUserID *int64     `gorm:"index"`
	EventUser   *EventUser `gorm:"constraint:OnDelete:SET NULL"`
	Data        *string    // JSON payload; NULL for unmodelled item types
}

func (Event) TableName() string { return "sentry_message" }

// EventUser is sentry_eventuser: a distinct user seen in a project.
type EventUser struct {
	ID        int64    `gorm:"primaryKey"`
	ProjectID int64    `gorm:"not null;uniqueIndex:idx_eventuser_project_hash,priority:1"`
	Project   *Project `gorm:"constraint:OnDelete:CASCADE"`
	Hash      string   `gorm:"size:32;not null;uniqueIndex:idx_eventuser_project_hash,priority:2"`
	Ident     string   `gorm:"size:128"`
	Email     string   `gorm:"size:75"`
	Username  string   `gorm:"size:128"`
	Name      string   `gorm:"size:128"`
	IPAddress string   `gorm:"size:45"`
	DateAdded time.Time
}

func (EventUser) TableName() string { return "sentry_eventuser" }

// GroupTagValue is sentry_messagefiltervalue (Sentry's legacy tagstore
// GroupTagValue): how often each tag value occurred within an issue.
type GroupTagValue struct {
	ID        int64  `gorm:"primaryKey"`
	ProjectID int64  `gorm:"not null"`
	GroupID   int64  `gorm:"not null;uniqueIndex:idx_gtv_group_key_value,priority:1"`
	Group     *Group `gorm:"constraint:OnDelete:CASCADE"`
	Key       string `gorm:"size:32;not null;uniqueIndex:idx_gtv_group_key_value,priority:2"`
	Value     string `gorm:"size:200;not null;uniqueIndex:idx_gtv_group_key_value,priority:3"`
	TimesSeen int    `gorm:"not null;default:0"`
	FirstSeen time.Time
	LastSeen  time.Time
}

func (GroupTagValue) TableName() string { return "sentry_messagefiltervalue" }

// Release is sentry_release.
type Release struct {
	ID        int64     `gorm:"primaryKey"`
	Version   string    `gorm:"size:250;not null;uniqueIndex"`
	DateAdded time.Time `gorm:"not null"`
}

func (Release) TableName() string { return "sentry_release" }

// ReleaseProject is sentry_release_project.
type ReleaseProject struct {
	ID        int64    `gorm:"primaryKey"`
	ProjectID int64    `gorm:"not null;uniqueIndex:idx_releaseproject,priority:1"`
	Project   *Project `gorm:"constraint:OnDelete:CASCADE"`
	ReleaseID int64    `gorm:"not null;uniqueIndex:idx_releaseproject,priority:2"`
	Release   *Release `gorm:"constraint:OnDelete:CASCADE"`
	NewGroups int      `gorm:"not null;default:0"`
}

func (ReleaseProject) TableName() string { return "sentry_release_project" }

// Environment is sentry_environment.
type Environment struct {
	ID        int64     `gorm:"primaryKey"`
	Name      string    `gorm:"size:64;not null;uniqueIndex"`
	DateAdded time.Time `gorm:"not null"`
}

func (Environment) TableName() string { return "sentry_environment" }

// EnvironmentProject is sentry_environmentproject.
type EnvironmentProject struct {
	ID            int64        `gorm:"primaryKey"`
	ProjectID     int64        `gorm:"not null;uniqueIndex:idx_envproject,priority:1"`
	Project       *Project     `gorm:"constraint:OnDelete:CASCADE"`
	EnvironmentID int64        `gorm:"not null;uniqueIndex:idx_envproject,priority:2"`
	Environment   *Environment `gorm:"constraint:OnDelete:CASCADE"`
	IsHidden      bool
}

func (EnvironmentProject) TableName() string { return "sentry_environmentproject" }

// GroupRelease is sentry_grouprelease: which releases an issue appeared in.
type GroupRelease struct {
	ID          int64    `gorm:"primaryKey"`
	ProjectID   int64    `gorm:"not null;index"`
	GroupID     int64    `gorm:"not null;uniqueIndex:idx_grouprelease,priority:1"`
	Group       *Group   `gorm:"constraint:OnDelete:CASCADE"`
	ReleaseID   int64    `gorm:"not null;uniqueIndex:idx_grouprelease,priority:2"`
	Release     *Release `gorm:"constraint:OnDelete:CASCADE"`
	Environment string   `gorm:"size:64;not null;default:'';uniqueIndex:idx_grouprelease,priority:3"`
	FirstSeen   time.Time
	LastSeen    time.Time
}

func (GroupRelease) TableName() string { return "sentry_grouprelease" }

// GroupEnvironment is sentry_groupenvironment.
type GroupEnvironment struct {
	ID             int64        `gorm:"primaryKey"`
	GroupID        int64        `gorm:"not null;uniqueIndex:idx_groupenvironment,priority:1"`
	Group          *Group       `gorm:"constraint:OnDelete:CASCADE"`
	EnvironmentID  int64        `gorm:"not null;uniqueIndex:idx_groupenvironment,priority:2"`
	Environment    *Environment `gorm:"constraint:OnDelete:CASCADE"`
	FirstReleaseID *int64
}

func (GroupEnvironment) TableName() string { return "sentry_groupenvironment" }

// Activity is sentry_activity: the issue timeline.
type Activity struct {
	ID        int64          `gorm:"primaryKey"`
	ProjectID int64          `gorm:"not null"`
	GroupID   int64          `gorm:"not null;index"`
	Group     *Group         `gorm:"constraint:OnDelete:CASCADE"`
	Type      int            `gorm:"not null"`
	Ident     string         `gorm:"size:64"`
	Datetime  time.Time      `gorm:"not null"`
	Data      map[string]any `gorm:"serializer:json"`
}

func (Activity) TableName() string { return "sentry_activity" }

// EventAttachment is sentry_eventattachment: a file sent with an event
// (Sentry keeps the bytes in its file store; they're inline here). GroupID is
// set once the event it belongs to has been stored.
type EventAttachment struct {
	ID          int64    `gorm:"primaryKey"`
	ProjectID   int64    `gorm:"not null;index:idx_eventattachment_project_event,priority:1"`
	Project     *Project `gorm:"constraint:OnDelete:CASCADE"`
	GroupID     *int64   `gorm:"index"`
	Group       *Group   `gorm:"constraint:OnDelete:CASCADE"`
	EventID     string   `gorm:"size:32;not null;index:idx_eventattachment_project_event,priority:2"`
	Type        string   `gorm:"size:64;not null"` // event.attachment, event.minidump, ...
	Name        string   `gorm:"not null"`
	ContentType string   `gorm:"size:128"`
	Size        int64    `gorm:"not null"`
	Data        []byte
	DateAdded   time.Time `gorm:"not null"`
}

func (EventAttachment) TableName() string { return "sentry_eventattachment" }

// UserReport is sentry_userreport: feedback a user left, usually about an event.
type UserReport struct {
	ID        int64     `gorm:"primaryKey"`
	ProjectID int64     `gorm:"not null;index:idx_userreport_project_event,priority:1"`
	Project   *Project  `gorm:"constraint:OnDelete:CASCADE"`
	GroupID   *int64    `gorm:"index"`
	Group     *Group    `gorm:"constraint:OnDelete:SET NULL"`
	EventID   string    `gorm:"size:32;not null;index:idx_userreport_project_event,priority:2"`
	Name      string    `gorm:"size:128"`
	Email     string    `gorm:"size:75"`
	Comments  string    `gorm:"not null"`
	DateAdded time.Time `gorm:"not null;index"`
}

func (UserReport) TableName() string { return "sentry_userreport" }

// SessionState is the latest state of one release-health session, keyed by
// its sid. Sentry turns sessions into metrics; keeping one row per session
// lets repeated updates (ok -> exited/crashed) be counted once.
type SessionState struct {
	ID          int64     `gorm:"primaryKey"`
	ProjectID   int64     `gorm:"not null;uniqueIndex:idx_session_project_sid,priority:1;index:idx_session_project_release,priority:1"`
	Project     *Project  `gorm:"constraint:OnDelete:CASCADE"`
	SID         string    `gorm:"column:sid;size:64;not null;uniqueIndex:idx_session_project_sid,priority:2"`
	DistinctID  string    `gorm:"size:128"`
	Release     string    `gorm:"size:250;not null;index:idx_session_project_release,priority:2"`
	Environment string    `gorm:"size:64;not null;default:''"`
	Status      string    `gorm:"size:16;not null"`
	Errors      int       `gorm:"not null;default:0"`
	Started     time.Time `gorm:"not null;index"`
	Updated     time.Time `gorm:"not null"`
}

func (SessionState) TableName() string { return "sessions_raw" }

// SessionBucket holds pre-aggregated session counts ("sessions" items) per
// project, release, environment and hour.
type SessionBucket struct {
	ID          int64     `gorm:"primaryKey"`
	ProjectID   int64     `gorm:"not null;uniqueIndex:idx_sessionbucket,priority:1"`
	Project     *Project  `gorm:"constraint:OnDelete:CASCADE"`
	Release     string    `gorm:"size:250;not null;uniqueIndex:idx_sessionbucket,priority:2"`
	Environment string    `gorm:"size:64;not null;default:'';uniqueIndex:idx_sessionbucket,priority:3"`
	Bucket      time.Time `gorm:"not null;uniqueIndex:idx_sessionbucket,priority:4"`
	Exited      int64     `gorm:"not null;default:0"`
	Errored     int64     `gorm:"not null;default:0"`
	Abnormal    int64     `gorm:"not null;default:0"`
	Crashed     int64     `gorm:"not null;default:0"`
}

func (SessionBucket) TableName() string { return "sessions_hourly" }

// OutcomeBucket mirrors Sentry's outcomes_hourly: how many items of each
// data category were accepted, filtered, rate limited, invalid or discarded
// by the client, per project and hour. This is what Sentry's Stats page shows.
type OutcomeBucket struct {
	ID        int64     `gorm:"primaryKey"`
	ProjectID int64     `gorm:"not null;uniqueIndex:idx_outcome,priority:1"`
	Project   *Project  `gorm:"constraint:OnDelete:CASCADE"`
	Bucket    time.Time `gorm:"not null;uniqueIndex:idx_outcome,priority:2"`
	Outcome   int       `gorm:"not null;uniqueIndex:idx_outcome,priority:3"`
	Category  string    `gorm:"size:32;not null;uniqueIndex:idx_outcome,priority:4"`
	Reason    string    `gorm:"size:64;not null;default:'';uniqueIndex:idx_outcome,priority:5"`
	Quantity  int64     `gorm:"not null;default:0"`
	TimesSeen int64     `gorm:"not null;default:0"`
}

func (OutcomeBucket) TableName() string { return "outcomes_hourly" }

// Option is sentry_option, used here for the live-update revision counter.
type Option struct {
	ID          int64  `gorm:"primaryKey"`
	Key         string `gorm:"size:128;not null;uniqueIndex"`
	Value       int64  `gorm:"not null"`
	LastUpdated time.Time
}

func (Option) TableName() string { return "sentry_option" }

const revisionKey = "errorlogger.revision"

func allModels() []any {
	return []any{
		&Project{}, &ProjectKey{}, &ProjectCounter{}, &Release{}, &ReleaseProject{},
		&Environment{}, &EnvironmentProject{}, &Group{}, &GroupHash{}, &EventUser{}, &Event{},
		&GroupTagValue{}, &GroupRelease{}, &GroupEnvironment{}, &Activity{}, &Option{},
		&EventAttachment{}, &UserReport{}, &SessionState{}, &SessionBucket{}, &OutcomeBucket{},
	}
}

// Value and Scan store GroupData as JSON text however it is written
// (Create, Save or a map-based Updates, which skips GORM serializers).
func (d GroupData) Value() (driver.Value, error) {
	b, err := json.Marshal(d)
	return string(b), err
}

func (d *GroupData) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*d = GroupData{}
		return nil
	case string:
		return json.Unmarshal([]byte(v), d)
	case []byte:
		return json.Unmarshal(v, d)
	default:
		return fmt.Errorf("GroupData: cannot scan %T", src)
	}
}
