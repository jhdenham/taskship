package core

import (
	"encoding/binary"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Status is a task's workflow status. Archiving is separate (Task.ArchivedAt).
type Status string

const (
	StatusBacklog    Status = "backlog"
	StatusTodo       Status = "todo"
	StatusInProgress Status = "in_progress"
	StatusDone       Status = "done"
	StatusCanceled   Status = "canceled"
)

// Statuses lists all statuses in workflow order.
var Statuses = []Status{StatusBacklog, StatusTodo, StatusInProgress, StatusDone, StatusCanceled}

// Priority is a task's priority; PriorityNone means unset.
type Priority string

const (
	PriorityNone   Priority = "none"
	PriorityLow    Priority = "low"
	PriorityMedium Priority = "medium"
	PriorityHigh   Priority = "high"
	PriorityUrgent Priority = "urgent"
)

// Priorities lists all priorities from lowest to highest.
var Priorities = []Priority{PriorityNone, PriorityLow, PriorityMedium, PriorityHigh, PriorityUrgent}

// Task is a Taskship-owned task. Ref (e.g. PROJ-42) is derived from the
// project's task prefix and the task's sequence number.
type Task struct {
	ID          string     `json:"id"`
	Ref         string     `json:"ref"`
	ShortID     string     `json:"short_id"` // permanent, from the ID (see ShortID)
	ProjectID   string     `json:"project_id"`
	Project     string     `json:"project"` // project name, for display
	Sequence    int        `json:"sequence_number"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Status      Status     `json:"status"`
	Priority    Priority   `json:"priority"`
	Labels      []string   `json:"labels"` // normalized (see NormalizeLabels), never nil from the store
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	ArchivedAt  *time.Time `json:"archived_at,omitempty"`
	// CompletedAt is when the task last moved to done; it is cleared when the
	// task leaves done. CompletedRunID is the agent run that did it, if any.
	CompletedAt    *time.Time `json:"completed_at,omitempty"`
	CompletedRunID string     `json:"completed_run_id,omitempty"`
	CompletedBy    *RunRef    `json:"-"` // names CompletedRunID for display
}

// ParseStatus validates a status name.
func ParseStatus(s string) (Status, error) {
	for _, st := range Statuses {
		if string(st) == s {
			return st, nil
		}
	}
	return "", fmt.Errorf("%w: unknown status %q (valid: %s)", ErrInvalid, s, join(Statuses))
}

// ParsePriority validates a priority name.
func ParsePriority(s string) (Priority, error) {
	for _, p := range Priorities {
		if string(p) == s {
			return p, nil
		}
	}
	return "", fmt.Errorf("%w: unknown priority %q (valid: %s)", ErrInvalid, s, join(Priorities))
}

// ValidateTask checks the user-supplied fields of a new or edited task.
func ValidateTask(t Task) error {
	if strings.TrimSpace(t.Title) == "" {
		return fmt.Errorf("%w: title must not be empty", ErrInvalid)
	}
	if strings.ContainsAny(t.Title, "\r\n") {
		return fmt.Errorf("%w: title must be a single line", ErrInvalid)
	}
	// The marker starts the read-only comments section of a task document,
	// so in a description it would cut the description short when parsed.
	for _, line := range strings.Split(t.Description, "\n") {
		if strings.TrimSpace(line) == CommentsMarker {
			return fmt.Errorf("%w: description must not contain the line %s", ErrInvalid, CommentsMarker)
		}
	}
	if _, err := ParseStatus(string(t.Status)); err != nil {
		return err
	}
	_, err := ParsePriority(string(t.Priority))
	return err
}

var (
	taskRefRE = regexp.MustCompile(`^([A-Z][A-Z0-9]{0,9})-([1-9][0-9]{0,9})$`)
	shortIDRE = regexp.MustCompile(`^(?:([A-Z][A-Z0-9]{0,9})-)?([G-HJ-KM-NP-Z][0-9A-HJ-KM-NP-Z]{6}[0-9])$`)
)

// ParseTaskHandle parses a task ref such as PROJ-42, a short ID such as
// k7f2m9q4, or a short ID with the project prefix such as PROJ-k7f2m9q4, all
// case-insensitive. For a ref it returns the upper-cased prefix and sequence
// number; for a short ID it returns the lower-cased short ID and the
// upper-cased prefix, if given.
func ParseTaskHandle(s string) (prefix string, seq int, shortID string, err error) {
	up := strings.ToUpper(s)
	if m := shortIDRE.FindStringSubmatch(up); m != nil {
		return m[1], 0, strings.ToLower(m[2]), nil
	}
	m := taskRefRE.FindStringSubmatch(up)
	if m == nil {
		return "", 0, "", fmt.Errorf("%w: %q is not a task reference (expected PREFIX-NUMBER, a short ID, or PREFIX-SHORTID, e.g. PROJ-42, k7f2m9q4 or PROJ-k7f2m9q4)", ErrInvalid, s)
	}
	seq, err = strconv.Atoi(m[2])
	if err != nil {
		return "", 0, "", fmt.Errorf("%w: task number in %q is too large", ErrInvalid, s)
	}
	return m[1], seq, "", nil
}

const (
	shortIDFirst = "ghjkmnpqrstuvwxyz"
	shortIDMid   = "0123456789abcdefghjkmnpqrstuvwxyz"
	shortIDLast  = "0123456789"
)

// ShortID returns a task's permanent short ID (ADR-058), computed from the
// 62 random bits after the variant of its UUIDv7 (rand_b), never from the
// timestamp or rand_a, so every device computes the same one: a letter from
// g to z, six characters without i, l or o, and a digit, e.g. k7f2m9q4.
func ShortID(id uuid.UUID) string {
	r := binary.BigEndian.Uint64(id[8:]) &^ (3 << 62)
	b := make([]byte, 0, 8)
	b = append(b, shortIDFirst[r%17])
	r /= 17
	for range 6 {
		b = append(b, shortIDMid[r%33])
		r /= 33
	}
	b = append(b, shortIDLast[r%10])
	return string(b)
}

// FormatTaskRef returns the display ref for a task, e.g. PROJ-42.
func FormatTaskRef(prefix string, seq int) string {
	return fmt.Sprintf("%s-%d", prefix, seq)
}

func join[T ~string](values []T) string {
	s := make([]string, len(values))
	for i, v := range values {
		s[i] = string(v)
	}
	return strings.Join(s, ", ")
}
