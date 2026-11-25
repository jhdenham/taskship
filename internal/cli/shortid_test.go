package cli

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jhdenham/taskship/internal/store"
)

func TestShortIDs(t *testing.T) {
	seedCLIProjects(t)
	mustRun(t, "add", "Fix export", "-p", "myproject")
	mustRun(t, "add", "Elsewhere", "-p", "other")
	mustRun(t, "workspace", "add", "myproject", "--path", t.TempDir())

	var task struct {
		Ref     string `json:"ref"`
		ShortID string `json:"short_id"`
		ID      string `json:"id"`
	}
	if err := json.Unmarshal([]byte(mustRun(t, "show", "PROJ-1", "--json")), &task); err != nil {
		t.Fatal(err)
	}
	if len(task.ShortID) != 8 {
		t.Fatalf("show --json short_id = %q", task.ShortID)
	}
	if out := mustRun(t, "show", "PROJ-1"); !strings.Contains(out, "Short ID:  "+task.ShortID+"\nID:        "+task.ID+"\n") {
		t.Errorf("show has no Short ID line just above ID:\n%s", out)
	}

	short, prefixed := task.ShortID, "PROJ-"+strings.ToUpper(task.ShortID)
	for _, handle := range []string{short, prefixed} {
		if out := mustRun(t, "show", handle); !strings.HasPrefix(out, "PROJ-1: Fix export\n") {
			t.Errorf("show %s:\n%s", handle, out)
		}
		if out := mustRun(t, "task", "edit", handle, "--priority", "high"); out != "✓ Updated PROJ-1: Fix export\n" {
			t.Errorf("task edit %s = %q", handle, out)
		}
		if out := mustRun(t, "comment", "add", handle, "Noted."); !strings.Contains(out, "PROJ-1") {
			t.Errorf("comment add %s = %q", handle, out)
		}
	}
	want := mustRun(t, "run", "PROJ-1", "--dry-run")
	for _, args := range [][]string{{"run", short, "--dry-run"}, {"run", prefixed, "--dry-run"}, {short, "--dry-run"}, {prefixed, "--dry-run"}} {
		if got := mustRun(t, args...); got != want {
			t.Errorf("%v output differs from run PROJ-1:\n%s", args, got)
		}
	}
	if r := run(t, "", "show", "OTH-"+short); r.code != exitNotFound {
		t.Errorf("show with another project's prefix: exit %d, stderr %q", r.code, r.stderr)
	}

	// Two tasks sharing a short ID: the command names both and exits 4.
	db, err := sql.Open("sqlite", filepath.Join(os.Getenv("TASKSHIP_HOME"), store.DBFile))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE tasks SET short_id = ?", short); err != nil {
		t.Fatal(err)
	}
	db.Close()
	r := run(t, "", "show", short)
	if r.code != exitAmbiguous || !strings.Contains(r.stderr, "PROJ-1, OTH-1") {
		t.Errorf("shared short ID: exit %d, stderr %q", r.code, r.stderr)
	}
}
