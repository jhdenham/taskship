package core

import (
	"errors"
	"regexp"
	"testing"

	"github.com/google/uuid"
)

func TestParseTaskHandle(t *testing.T) {
	good := []struct {
		in      string
		prefix  string
		seq     int
		shortID string
	}{
		{"PROJ-42", "PROJ", 42, ""},
		{"proj-1", "PROJ", 1, ""},
		{"A1-7", "A1", 7, ""},
		{"k7f2m9q4", "", 0, "k7f2m9q4"},
		{"K7F2M9Q4", "", 0, "k7f2m9q4"},
		{"PROJ-k7f2m9q4", "PROJ", 0, "k7f2m9q4"},
		{"proj-K7F2m9q4", "PROJ", 0, "k7f2m9q4"},
	}
	for _, tt := range good {
		prefix, seq, shortID, err := ParseTaskHandle(tt.in)
		if err != nil || prefix != tt.prefix || seq != tt.seq || shortID != tt.shortID {
			t.Errorf("ParseTaskHandle(%q) = %q, %d, %q, %v; want %q, %d, %q", tt.in, prefix, seq, shortID, err, tt.prefix, tt.seq, tt.shortID)
		}
	}
	for _, in := range []string{"", "PROJ", "PROJ-", "PROJ-0", "PROJ-01", "-1", "1-1", "PROJ-1a", "PR J-1", "ABCDEFGHIJK-1", "PROJ-99999999999", "taks",
		"a7f2m9q4", "k7f2m9qa", "k7f2m9q", "k7f2m9q44", "k7i2m9q4", "k7l2m9q4", "k7o2m9q4", "-k7f2m9q4", "1A-k7f2m9q4", "PROJ--k7f2m9q4"} {
		if _, _, _, err := ParseTaskHandle(in); !errors.Is(err, ErrInvalid) {
			t.Errorf("ParseTaskHandle(%q) err = %v, want ErrInvalid", in, err)
		}
	}
	if got := FormatTaskRef("PROJ", 42); got != "PROJ-42" {
		t.Errorf("FormatTaskRef = %q", got)
	}
}

func TestShortID(t *testing.T) {
	// Computed by hand from ADR-058, not with ShortID, so every device and
	// every release computes the same short IDs.
	for id, want := range map[string]string{
		"01a1f064-e248-715f-880e-5211e3e9d2d2": "y78at459",
		"00000000-0000-7000-8000-000000000000": "g0000000",
		"ffffffff-ffff-7fff-bfff-ffffffffffff": "vfm9vh19",
		"01900000-0000-7000-8000-000000000001": "h0000000",
		// Only rand_b counts: the timestamp and rand_a don't change it.
		"01900000-0000-7abc-8000-000000000001": "h0000000",
		"02000000-1234-7fff-8000-000000000001": "h0000000",
	} {
		if got := ShortID(uuid.MustParse(id)); got != want {
			t.Errorf("ShortID(%s) = %q, want %q", id, got, want)
		}
	}
}

func TestShortIDFormat(t *testing.T) {
	format := regexp.MustCompile(`^[g-hj-km-np-z][0-9a-hj-km-np-z]{6}[0-9]$`)
	for range 100_000 {
		id := uuid.Must(uuid.NewV7())
		s := ShortID(id)
		if !format.MatchString(s) {
			t.Fatalf("ShortID(%s) = %q, want a letter from g to z, six characters without i, l or o, and a digit", id, s)
		}
		if _, _, got, err := ParseTaskHandle(s); err != nil || got != s {
			t.Fatalf("ParseTaskHandle(%q) = %q, %v", s, got, err)
		}
	}
}

func TestValidateTask(t *testing.T) {
	valid := Task{Title: "Fix bug", Status: StatusTodo, Priority: PriorityNone}
	if err := ValidateTask(valid); err != nil {
		t.Fatalf("valid task: %v", err)
	}
	tests := map[string]func(*Task){
		"empty title":      func(t *Task) { t.Title = "  " },
		"multiline title":  func(t *Task) { t.Title = "a\nb" },
		"unknown status":   func(t *Task) { t.Status = "open" },
		"empty status":     func(t *Task) { t.Status = "" },
		"unknown priority": func(t *Task) { t.Priority = "p1" },
		"comments marker":  func(t *Task) { t.Description = "Body\n  " + CommentsMarker + "\n## Comments" },
	}
	mentioned := valid
	mentioned.Description = "The marker is " + CommentsMarker + " on its own line."
	if err := ValidateTask(mentioned); err != nil {
		t.Errorf("marker inside a line: %v", err)
	}
	for name, mutate := range tests {
		task := valid
		mutate(&task)
		if err := ValidateTask(task); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
}
