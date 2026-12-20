package store

import (
	"crypto/md5"
	"encoding/hex"
	"net/url"
	"strings"
	"time"

	"github.com/ravisxcr/error-logger/internal/sentry"
)

// description is what an occurrence contributes to its issue row.
type description struct {
	groupKey    string
	groupType   int
	kind        string
	level       int
	title       string
	culprit     string
	platform    string
	logger      string
	environment string
	release     string
	excType     string
	excValue    string
	filename    string
	function    string
	handled     *bool
}

func describe(occ Occurrence) description {
	d := description{kind: occ.Kind, level: LevelInfo, title: occ.Kind, groupType: GroupTypeError}
	ev := occ.Event
	if occ.Kind == "transaction" {
		d.groupType = GroupTypeTransaction
	}
	d.groupKey = ev.GroupKey()
	switch {
	case ev.Level != "":
		d.level = levelValue(ev.Level)
	case occ.Kind == "event":
		d.level = LevelError
	}
	if t := ev.Title(); t != "" {
		d.title = t
	}
	d.platform = ev.Platform
	d.logger = ev.Logger
	d.environment = ev.Environment
	d.release = ev.Release
	if exc := ev.LastException(); exc != nil {
		d.excType, d.excValue = exc.Type, exc.Value
		if exc.Mechanism != nil {
			d.handled = exc.Mechanism.Handled
		}
		if f := crashFrame(exc); f != nil {
			d.filename, d.function = f.Filename, f.Function
		}
	}
	d.culprit = culprit(ev)
	return d
}

func (d description) metadata(eventID string) GroupMetadata {
	return GroupMetadata{
		Type: d.excType, Value: d.excValue, Title: d.title, Filename: d.filename, Function: d.function,
		Handled: d.handled, Kind: d.kind, Environment: d.environment, Release: d.release, LatestEventID: eventID,
	}
}

// groupHash is the sentry_grouphash value: an MD5 of the grouping key, like
// Sentry's hashes. Events without enough information to group get a hash of
// their own, so each becomes its own issue.
func groupHash(d description, occ Occurrence) string {
	key := d.groupKey
	if key == "" {
		key = "event:" + occ.EventID
	}
	sum := md5.Sum([]byte(key))
	return hex.EncodeToString(sum[:])
}

func crashFrame(exc *sentry.Exception) *sentry.Frame {
	if exc.Stacktrace == nil || len(exc.Stacktrace.Frames) == 0 {
		return nil
	}
	frames := exc.Stacktrace.Frames
	for i := len(frames) - 1; i >= 0; i-- {
		if frames[i].InApp {
			return &frames[i]
		}
	}
	return &frames[len(frames)-1]
}

// culprit is a short "where did it happen" string: the innermost in-app
// frame of the outermost exception, else the transaction or logger.
func culprit(ev *sentry.Event) string {
	if exc := ev.LastException(); exc != nil {
		if f := crashFrame(exc); f != nil {
			where := f.Module
			if where == "" {
				where = f.Filename
			}
			if where == "" {
				where = f.AbsPath
			}
			switch {
			case where != "" && f.Function != "":
				return where + " in " + f.Function
			case f.Function != "":
				return f.Function
			default:
				return where
			}
		}
	}
	if ev.Transaction != "" && ev.Transaction != ev.Title() {
		return ev.Transaction
	}
	if ev.Culprit != "" {
		return ev.Culprit
	}
	return ev.Logger
}

// newEventUser builds the sentry_eventuser row for an event's user, keyed by
// the first identifying attribute (as Sentry's EventUser.tag_value is).
func newEventUser(projectID int64, ev *sentry.Event, now time.Time) *EventUser {
	if ev == nil || ev.User == nil {
		return nil
	}
	u := ev.User
	ident := strings.Trim(string(u.ID), `"`)
	tag := userTag(ident, u.Username, u.Email, u.IPAddress)
	if tag == "" {
		return nil
	}
	sum := md5.Sum([]byte(tag))
	return &EventUser{
		ProjectID: projectID, Hash: hex.EncodeToString(sum[:]), Ident: ident, Email: u.Email,
		Username: u.Username, IPAddress: u.IPAddress, DateAdded: now,
	}
}

func userTag(ident, username, email, ip string) string {
	switch {
	case ident != "":
		return "id:" + ident
	case username != "":
		return "username:" + username
	case email != "":
		return "email:" + email
	case ip != "":
		return "ip:" + ip
	}
	return ""
}

// eventTags are the tags indexed for an occurrence: the SDK's own tags plus
// the ones Sentry derives from the event (level, environment, release, user,
// runtime, os, browser, server, url).
func eventTags(ev *sentry.Event, d description, user *EventUser) map[string]string {
	tags := map[string]string{}
	if ev == nil {
		return tags
	}
	for k, v := range ev.Tags {
		tags[k] = v
	}
	tags["level"] = levelName(d.level)
	tags["environment"] = ev.Environment
	tags["release"] = ev.Release
	tags["server_name"] = ev.ServerName
	if user != nil {
		tags["user"] = userTag(user.Ident, user.Username, user.Email, user.IPAddress)
	}
	for _, key := range []string{"runtime", "os", "browser", "device"} {
		if v := contextName(ev.Contexts, key); v != "" {
			tags[key] = v
		}
	}
	if ev.Request != nil && ev.Request.URL != "" {
		if u, err := url.Parse(ev.Request.URL); err == nil {
			u.RawQuery, u.Fragment = "", ""
			tags["url"] = u.String()
		}
	}
	return tags
}

func contextName(contexts map[string]any, key string) string {
	m, ok := contexts[key].(map[string]any)
	if !ok {
		return ""
	}
	name, _ := m["name"].(string)
	if name == "" {
		name, _ = m["family"].(string)
	}
	if name == "" {
		name, _ = m["model"].(string)
	}
	if v, _ := m["version"].(string); v != "" && name != "" && !strings.HasPrefix(strings.ToLower(v), strings.ToLower(name)) {
		return name + " " + v
	} else if v != "" && name != "" {
		return v
	}
	return name
}

var levelValues = map[string]int{
	"debug": LevelDebug, "info": LevelInfo, "log": LevelInfo, "warning": LevelWarning, "warn": LevelWarning,
	"error": LevelError, "fatal": LevelFatal, "critical": LevelFatal,
}

func levelValue(name string) int {
	if v, ok := levelValues[strings.ToLower(name)]; ok {
		return v
	}
	return LevelError
}

func levelName(v int) string {
	switch {
	case v >= LevelFatal:
		return "fatal"
	case v >= LevelError:
		return "error"
	case v >= LevelWarning:
		return "warning"
	case v >= LevelInfo:
		return "info"
	default:
		return "debug"
	}
}

func statusName(s int) string {
	switch s {
	case StatusResolved:
		return "resolved"
	case StatusIgnored:
		return "ignored"
	default:
		return "unresolved"
	}
}

func substatusName(s int) string {
	return map[int]string{
		SubstatusUntilEscalating: "archived_until_escalating", SubstatusEscalating: "escalating",
		SubstatusOngoing: "ongoing", SubstatusForever: "archived_forever", SubstatusRegressed: "regressed",
		SubstatusNew: "new",
	}[s]
}

// base32Encode renders a short ID with Sentry's alphabet (sentry.utils.numbers).
func base32Encode(n int64) string {
	const alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
	if n <= 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{alphabet[n%32]}, b...)
		n /= 32
	}
	return string(b)
}
