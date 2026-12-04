package tui

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/jhdenham/taskship/internal/core"
	"github.com/jhdenham/taskship/internal/store"
)

var update = flag.Bool("update", false, "rewrite golden files")

func init() {
	formatTime = func(time.Time) string { return "Nov 11, 09:20" }
	// Screens name the editor; keep them the same everywhere.
	os.Setenv("VISUAL", "")
	os.Setenv("EDITOR", "vi")
}

const habitDescription = `Show each habit as a row and the days of the current week as columns.
Clicking a cell toggles it.

## Acceptance criteria

- [x] Weekly view shows each habit
- [ ] Data persists across restarts
- [ ] Works at 80 columns`

// sample is the design brief's sample data, numbered PROJ-1 to PROJ-9.
var sample = []core.Task{
	{Title: "Upgrade to Postgres 16", Status: core.StatusDone, Priority: core.PriorityHigh, Labels: []string{"infra"}},
	{Title: "Keyboard help overlay", Status: core.StatusDone, Priority: core.PriorityLow, Labels: []string{"cli"}},
	{Title: "Document the export format", Status: core.StatusBacklog, Priority: core.PriorityLow, Labels: []string{"docs"}},
	{Title: "Try a compact board layout", Status: core.StatusBacklog, Priority: core.PriorityNone},
	{Title: "Rate-limit webhook retries", Status: core.StatusTodo, Priority: core.PriorityHigh, Labels: []string{"api", "bug"}},
	{Title: "Add --json to the status command", Status: core.StatusTodo, Priority: core.PriorityMedium, Labels: []string{"cli"}},
	{Title: "Rename the sync settings", Status: core.StatusTodo, Priority: core.PriorityLow},
	{Title: "Fix flaky login test", Status: core.StatusInProgress, Priority: core.PriorityUrgent, Labels: []string{"bug"}},
	{Title: "Weekly habit tracker view", Status: core.StatusInProgress, Priority: core.PriorityMedium, Labels: []string{"web"}, Description: habitDescription},
}

func newStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// seeded returns a store with myproject and the sample tasks, and two
// comments on PROJ-9, the second one edited.
func seeded(t *testing.T) *store.Store {
	t.Helper()
	ctx := context.Background()
	s := newStore(t)
	if _, err := s.CreateProject(ctx, core.Project{Name: "myproject", TaskPrefix: "PROJ"}); err != nil {
		t.Fatal(err)
	}
	for _, task := range sample {
		if _, err := s.CreateTask(ctx, "myproject", task); err != nil {
			t.Fatal(err)
		}
	}
	for _, body := range []string{"Started with a plain table; a grid component felt like overkill.", "Persistence blocked."} {
		if _, err := s.AddComment(ctx, "PROJ-9", body, ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.UpdateComment(ctx, "PROJ-9", 2, "Persistence blocked on the storage refactor in PROJ-6."); err != nil {
		t.Fatal(err)
	}
	return s
}

func open(t *testing.T, s *store.Store, opts Options, w, h int) *model {
	t.Helper()
	m := newModel(context.Background(), s, opts)
	m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return m
}

func myproject(t *testing.T, w, h int) (*model, *store.Store) {
	s := seeded(t)
	return open(t, s, Options{Project: "myproject", Folder: "~/code/myproject", CanSetUp: true}, w, h), s
}

// press sends keys by name: "j", "enter", "ctrl+s"; "text:abc" types abc.
func press(m *model, keys ...string) {
	for _, k := range keys {
		if text, ok := strings.CutPrefix(k, "text:"); ok {
			for _, r := range text {
				m.Update(keyMsg(string(r)))
			}
			continue
		}
		m.Update(keyMsg(k))
	}
}

// screen renders m as plain text without trailing spaces.
func screen(m *model) string {
	lines := strings.Split(ansi.Strip(m.render()), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n") + "\n"
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name+".golden")
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test -update to create it)", err)
	}
	if got != string(want) {
		g, w := strings.Split(got, "\n"), strings.Split(string(want), "\n")
		i := 0
		for i < len(g) && i < len(w) && g[i] == w[i] {
			i++
		}
		line := func(l []string) string {
			if i < len(l) {
				return l[i]
			}
			return "(end of screen)"
		}
		t.Errorf("screen %s differs from %s at line %d (go test -update, then git diff, shows every change)\nwant: %s\n got: %s", name, path, i+1, line(w), line(g))
	}
}

func task(t *testing.T, s *store.Store, ref string) core.Task {
	t.Helper()
	got, err := s.GetTask(context.Background(), ref)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// The golden screens correspond to the mockups' artboards.
func TestScreens(t *testing.T) {
	for _, tt := range []struct {
		name string
		w, h int
		keys []string
	}{
		{"board-80", 80, 24, nil},
		{"board-180", 180, 44, nil},
		{"list-80", 80, 24, []string{"2", "j", "j", "j"}},
		{"list-180", 180, 44, []string{"2"}},
		{"detail-80", 80, 24, []string{"l", "l", "j", "enter"}},
		{"detail-completed-80", 80, 24, []string{"l", "l", "l", "enter"}},
		{"detail-scrolled-80", 80, 24, []string{"l", "l", "j", "enter", "G"}},
		{"board-detail-180", 180, 44, []string{"l", "l", "j", "enter"}},
		{"list-detail-180", 180, 44, []string{"2", "j", "j", "enter"}},
		{"help-80", 80, 24, []string{"?"}},
		{"help-180", 180, 44, []string{"?"}},
		{"filter-typing-80", 80, 24, []string{"/", "text:habit"}},
		{"filter-label-180", 180, 44, []string{"/", "text:#bug", "enter"}},
		{"filter-label-menu-180", 180, 44, []string{"/", "text:#bug", "enter", "l", "s"}},
		{"filter-none-80", 80, 24, []string{"/", "text:habits", "enter"}},
		{"status-menu-80", 80, 24, []string{"l", "s"}},
		{"labels-input-80", 80, 24, []string{"l", "#"}},
		{"priority-menu-detail-80", 80, 24, []string{"l", "l", "j", "enter", "p"}},
		{"status-menu-detail-180", 180, 44, []string{"l", "l", "j", "enter", "s"}},
		{"status-menu-list-80", 80, 24, []string{"2", "g", "s"}},
		{"priority-menu-list-bottom-80", 80, 24, []string{"2", "G", "p"}},
		{"labels-detail-80", 80, 24, []string{"l", "enter", "#"}},
		{"quick-add-80", 80, 24, []string{"l", "n", "text:Update README"}},
		{"quick-add-list-80", 80, 24, []string{"2", "n", "text:Update README"}},
		{"list-hide-done-80", 80, 24, []string{"2", "D"}},
		{"archive-confirm-80", 80, 24, []string{"l", "j", "j", "a"}},
		{"archived-80", 80, 24, []string{"l", "j", "j", "a", "y", "2"}},
		{"archived-empty-80", 80, 24, []string{"A"}},
		{"comment-new-80", 80, 24, []string{"l", "l", "j", "enter", "c", "text:Picking it back up."}},
		{"comment-delete-80", 80, 24, []string{"l", "l", "j", "enter", "]", "]", "d"}},
		{"edit-task-80", 80, 24, []string{"l", "l", "j", "e"}},
		{"edit-task-180", 180, 44, []string{"l", "l", "j", "e", "tab"}},
		{"edit-task-board-180", 180, 44, []string{"l", "e"}},
		{"comment-board-80", 80, 24, []string{"l", "c", "text:Looks fine."}},
		{"comment-new-180", 180, 44, []string{"l", "l", "j", "c", "ctrl+r"}},
		{"comment-new-shown-80", 80, 24, []string{"l", "l", "j", "enter", "c", "ctrl+r", "text:Picking it back up."}},
		{"comment-edit-80", 80, 24, []string{"l", "l", "j", "enter", "]", "]", "e"}},
		{"edit-task-discard-80", 80, 24, []string{"l", "l", "j", "e", "text:!", "esc"}},
		{"comment-discard-80", 80, 24, []string{"l", "c", "text:Half a thought", "esc"}},
		{"too-small", 64, 18, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m, _ := myproject(t, tt.w, tt.h)
			press(m, tt.keys...)
			golden(t, tt.name, screen(m))
		})
	}
}

func TestEmptyScreens(t *testing.T) {
	ctx := context.Background()

	s := newStore(t)
	golden(t, "no-projects-80", screen(open(t, s, Options{Folder: "~/code/myproject", CanSetUp: true}, 80, 24)))
	golden(t, "no-projects-home-80", screen(open(t, s, Options{Folder: "~"}, 80, 24)))

	if _, err := s.CreateProject(ctx, core.Project{Name: "myproject", TaskPrefix: "PROJ"}); err != nil {
		t.Fatal(err)
	}
	golden(t, "no-tasks-80", screen(open(t, s, Options{Project: "myproject", Folder: "~/code/myproject"}, 80, 24)))

	if _, err := s.CreateProject(ctx, core.Project{Name: "habits", TaskPrefix: "HAB"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateTask(ctx, "habits", core.Task{Title: "Track water", Status: core.StatusTodo, Priority: core.PriorityNone}); err != nil {
		t.Fatal(err)
	}
	golden(t, "picker-80", screen(open(t, s, Options{Folder: "~/code/website", CanSetUp: true}, 80, 24)))
}

func TestMoveCard(t *testing.T) {
	m, s := myproject(t, 80, 24)
	press(m, "l") // todo: PROJ-5 high is first
	press(m, "L")
	if got := task(t, s, "PROJ-5").Status; got != core.StatusInProgress {
		t.Fatalf("after L, status = %s", got)
	}
	if sel, _ := m.selected(); sel.Ref != "PROJ-5" || m.col != 2 {
		t.Errorf("selection = %s in column %d, want PROJ-5 in 2", sel.Ref, m.col)
	}
	press(m, "H", "H")
	if got := task(t, s, "PROJ-5").Status; got != core.StatusBacklog {
		t.Errorf("after H H, status = %s", got)
	}
}

func TestQuickChanges(t *testing.T) {
	m, s := myproject(t, 80, 24)
	press(m, "l", "s", "d", "enter")
	if got := task(t, s, "PROJ-5").Status; got != core.StatusDone {
		t.Errorf("status menu: %s", got)
	}
	press(m, "p", "u", "enter")
	if got := task(t, s, "PROJ-5").Priority; got != core.PriorityUrgent {
		t.Errorf("priority menu: %s", got)
	}
	press(m, "#", "ctrl+u", "text:#Web, cli ops", "enter")
	if got := task(t, s, "PROJ-5").Labels; strings.Join(got, ",") != "cli,ops,web" {
		t.Errorf("labels: %v", got)
	}
	press(m, "#", "ctrl+u", "enter")
	if got := task(t, s, "PROJ-5").Labels; len(got) != 0 {
		t.Errorf("cleared labels: %v", got)
	}
	press(m, "#", "text:"+strings.Repeat("x", 51), "enter")
	if !strings.Contains(screen(m), "✗") {
		t.Errorf("invalid labels show no error:\n%s", screen(m))
	}
}

func TestArchiveAndRestore(t *testing.T) {
	m, s := myproject(t, 80, 24)
	press(m, "l", "j", "j", "a", "n")
	if task(t, s, "PROJ-7").ArchivedAt != nil {
		t.Fatal("n archived the task")
	}
	press(m, "a", "y")
	if task(t, s, "PROJ-7").ArchivedAt == nil {
		t.Fatal("y didn't archive the task")
	}
	press(m, "A", "a", "y")
	if task(t, s, "PROJ-7").ArchivedAt != nil {
		t.Error("restore didn't restore the task")
	}
}

func TestQuickAdd(t *testing.T) {
	m, s := myproject(t, 80, 24)
	press(m, "l", "l", "n", "text:Write the docs", "enter")
	got := task(t, s, "PROJ-10")
	if got.Title != "Write the docs" || got.Status != core.StatusInProgress {
		t.Errorf("added %+v", got)
	}
	if sel, _ := m.selected(); sel.Ref != "PROJ-10" {
		t.Errorf("selected %s after adding", sel.Ref)
	}
	press(m, "n", "esc")
	if _, err := s.GetTask(context.Background(), "PROJ-11"); err == nil {
		t.Error("esc added a task")
	}
}

// In the list, quick add opens a box at the top and always adds to todo.
func TestQuickAddList(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir()) // the draft ctrl-g would open
	m, s := myproject(t, 80, 24)
	press(m, "2", "j", "j", "n")
	if lines := m.statusLines(); len(lines) != 0 {
		t.Errorf("quick add in the list shows status lines %q", lines)
	}
	press(m, "text:Write the docs", "enter")
	got := task(t, s, "PROJ-10")
	if got.Title != "Write the docs" || got.Status != core.StatusTodo {
		t.Errorf("added %+v", got)
	}
	if sel, _ := m.selected(); sel.Ref != "PROJ-10" {
		t.Errorf("selected %s after adding", sel.Ref)
	}
	press(m, "n", "esc")
	if _, err := s.GetTask(context.Background(), "PROJ-11"); err == nil {
		t.Error("esc added a task")
	}
	press(m, "n", "text:Open me")
	if _, cmd := m.Update(keyMsg("ctrl+g")); cmd == nil {
		t.Error("ctrl-g in the list's quick add returned no command")
	}
	if got := task(t, s, "PROJ-11"); got.Title != "Open me" || got.Status != core.StatusTodo {
		t.Errorf("ctrl-g added %+v", got)
	}
}

func TestComments(t *testing.T) {
	m, s := myproject(t, 80, 24)
	ctx := context.Background()
	press(m, "l", "l", "j", "enter", "c", "text:Unblocked", "enter", "text:today.", "ctrl+s")
	cs, _ := s.ListComments(ctx, task(t, s, "PROJ-9").ID)
	if len(cs) != 3 || cs[2].Body != "Unblocked\ntoday." {
		t.Fatalf("comments after add: %+v", cs)
	}
	press(m, "[", "e", "ctrl+u", "text:Done.", "ctrl+s")
	cs, _ = s.ListComments(ctx, task(t, s, "PROJ-9").ID)
	if cs[2].Body != "Unblocked\nDone." {
		t.Errorf("edited comment: %q", cs[2].Body)
	}
	press(m, "]", "d", "y")
	cs, _ = s.ListComments(ctx, task(t, s, "PROJ-9").ID)
	if len(cs) != 2 {
		t.Errorf("comments after delete: %+v", cs)
	}
	press(m, "c", "ctrl+s")
	if !strings.Contains(screen(m), "The comment is empty") {
		t.Errorf("empty comment saved without a message:\n%s", screen(m))
	}
}

// ctrl-e reaches the text fields and moves to the end of the line.
func TestCtrlELineEnd(t *testing.T) {
	m, _ := myproject(t, 80, 24)
	lineEnd := "ctrl+a text:X ctrl+e text:Y"
	check := func(name, value string) {
		t.Helper()
		line, _, _ := strings.Cut(value, "\n")
		if !strings.HasPrefix(line, "X") || !strings.HasSuffix(line, "Y") {
			t.Errorf("%s: ctrl-a X ctrl-e Y gave %q", name, line)
		}
	}
	press(m, "l", "l", "j", "e")
	press(m, strings.Fields(lineEnd)...)
	check("description", m.area.Value())
	press(m, "tab")
	press(m, strings.Fields(lineEnd)...)
	check("title", m.titleIn.Value())
	press(m, "esc", "y", "c", "text:ab")
	press(m, strings.Fields(lineEnd)...)
	check("comment", m.area.Value())
	press(m, "esc", "y", "n", "text:ab")
	press(m, strings.Fields(lineEnd)...)
	check("quick add", m.input.Value())
	press(m, "esc", "/", "text:ab")
	press(m, strings.Fields(lineEnd)...)
	check("filter", m.input.Value())
}

// ctrl-g opens $EDITOR from the boxes. The returned command, which would
// start the editor, isn't run.
func TestCtrlGOpensEditor(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir()) // the drafts the editor would open
	m, s := myproject(t, 80, 24)
	press(m, "l", "l", "j", "e")
	if _, cmd := m.Update(keyMsg("ctrl+g")); cmd == nil || m.editingTask() {
		t.Errorf("ctrl-g in the edit box: cmd %v, still editing %v", cmd, m.editingTask())
	}
	press(m, "c", "text:Later.")
	if _, cmd := m.Update(keyMsg("ctrl+g")); cmd == nil {
		t.Error("ctrl-g in the comment box returned no command")
	}
	press(m, "esc", "y", "n", "text:Write the docs")
	if _, cmd := m.Update(keyMsg("ctrl+g")); cmd == nil {
		t.Error("ctrl-g in quick add returned no command")
	}
	if got := task(t, s, "PROJ-10"); got.Title != "Write the docs" {
		t.Errorf("ctrl-g in quick add added %+v", got)
	}
}

func TestFilter(t *testing.T) {
	m, _ := myproject(t, 80, 24)
	for _, tt := range []struct {
		text string
		want int
	}{
		{"habit", 1},
		{"proj-9", 1},
		{"#bug", 2},
		{"status:in-progress", 2},
		{"prio:low #cli", 1},
		{"status:todo prio:high", 1},
	} {
		f, err := parseFilter(tt.text)
		if err != nil {
			t.Fatalf("%q: %v", tt.text, err)
		}
		m.filter = f
		if got, _ := m.counts(); got != tt.want {
			t.Errorf("%q matches %d tasks, want %d", tt.text, got, tt.want)
		}
	}
	if _, err := parseFilter("status:nope"); err == nil {
		t.Error("an unknown status parsed")
	}
}

func TestListSort(t *testing.T) {
	m, _ := myproject(t, 80, 24)
	press(m, "2")
	refs := func() string {
		var r []string
		for _, t := range m.listTasks() {
			r = append(r, t.Ref)
		}
		return strings.Join(r, " ")
	}
	if got := refs(); got != "PROJ-8 PROJ-1 PROJ-5 PROJ-6 PROJ-9 PROJ-2 PROJ-3 PROJ-7 PROJ-4" {
		t.Errorf("by priority: %s", got)
	}
	press(m, "o")
	if got := refs(); got != "PROJ-3 PROJ-4 PROJ-5 PROJ-6 PROJ-7 PROJ-8 PROJ-9 PROJ-1 PROJ-2" {
		t.Errorf("by status: %s", got)
	}
	press(m, "o")
	if got := refs(); got != "PROJ-1 PROJ-2 PROJ-3 PROJ-4 PROJ-5 PROJ-6 PROJ-7 PROJ-8 PROJ-9" {
		t.Errorf("by ref: %s", got)
	}
}

func TestLaunchWithoutFolder(t *testing.T) {
	m, _ := myproject(t, 80, 24)
	press(m, "enter", "r")
	if m.outcome.Launch != nil {
		t.Fatal("launched without a folder")
	}
	if got := screen(m); !strings.Contains(got, "✗ myproject has no folder on this machine.") ||
		!strings.Contains(got, "Run taskship init in its repository, then press r again.") {
		t.Errorf("launch error:\n%s", got)
	}
}

func TestLaunchMenu(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	// PROJ-3, selected first, is in backlog, so the menu starts on refine;
	// PROJ-5 is in todo, so it starts on run.
	for _, tc := range []struct {
		ref  string
		keys []string
		want core.RunMode
	}{
		{"PROJ-3", nil, core.RunModeRefine},
		{"PROJ-3", []string{"k"}, core.RunModeRun},
		{"PROJ-5", nil, core.RunModeRun},
		{"PROJ-5", []string{"j"}, core.RunModeRefine},
	} {
		m, s := myproject(t, 80, 24)
		if _, err := s.AddWorkspace(context.Background(), "myproject", core.Workspace{Path: t.TempDir()}); err != nil {
			t.Fatal(err)
		}
		m.openDetail(tc.ref)
		press(m, "r")
		if got := screen(m); m.mode != modeMenu || !strings.Contains(got, "Launch an agent on "+tc.ref) ||
			!strings.Contains(got, "refine") || !strings.Contains(got, "make it ready") || !strings.Contains(got, "enter launch") {
			t.Fatalf("launch menu:\n%s", got)
		}
		press(m, tc.keys...)
		press(m, "enter")
		if m.outcome.Launch == nil || m.outcome.Launch.Mode != tc.want {
			t.Errorf("%s after %v: launch %+v, want mode %s", tc.ref, tc.keys, m.outcome.Launch, tc.want)
		}
	}
}

// n in the launch menu opens a note box: enter starts a new line, esc goes
// back to the menu and keeps the note, and ctrl-s launches the picked mode
// with the note at the end of the prompt.
func TestLaunchWithNote(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	m, s := myproject(t, 80, 24)
	if _, err := s.AddWorkspace(context.Background(), "myproject", core.Workspace{Path: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	m.openDetail("PROJ-3")
	press(m, "r")
	if got := screen(m); !strings.Contains(got, "n add a note") {
		t.Fatalf("launch menu:\n%s", got)
	}
	press(m, "n", "text:Is this still needed?", "enter", "text:Check the export code.")
	if got := screen(m); m.mode != modeLaunchNote || !strings.Contains(got, "Note for refine on PROJ-3") ||
		!strings.Contains(got, "Is this still needed?") || !strings.Contains(got, "ctrl-s launch") {
		t.Fatalf("note box:\n%s", got)
	}
	press(m, "esc")
	if m.mode != modeMenu || m.outcome.Launch != nil {
		t.Fatalf("esc in the note box: mode %v, launch %+v", m.mode, m.outcome.Launch)
	}
	press(m, "n", "ctrl+s")
	if l := m.outcome.Launch; l == nil || l.Mode != core.RunModeRefine ||
		!strings.HasSuffix(l.Prompt, "follow it.\n\nIs this still needed?\nCheck the export code.\n") {
		t.Errorf("launch with a note: %+v", l)
	}
}

func TestMouse(t *testing.T) {
	m, _ := myproject(t, 80, 24)
	screen(m)
	click := func(x, y int) {
		m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
		screen(m) // records the zones of the new screen
	}
	// The todo column's first card starts below its title, in the second
	// column.
	x := 1 + (78-3)/4 + 1 + 3
	click(x, 5)
	if sel, _ := m.selected(); sel.Ref != "PROJ-5" || !m.detailOpen || m.detailRef != "PROJ-5" {
		t.Fatalf("click selected %s and opened %q (open %v), want PROJ-5 open", sel.Ref, m.detailRef, m.detailOpen)
	}
	click(m.w-5, 3) // "esc back"
	if m.detailOpen {
		t.Error("esc back didn't close the detail view")
	}
	click(13, 2) // "2 List" tab
	if m.view != viewList {
		t.Error("tab click didn't switch to the list")
	}
}

func TestSetUpFromPicker(t *testing.T) {
	s := seeded(t)
	m := open(t, s, Options{Folder: "~/code/website", CanSetUp: true}, 80, 24)
	if m.mode != modeProjects {
		t.Fatal("no project: the picker isn't open")
	}
	press(m, "j", "enter")
	if m.project.Name != "myproject" {
		t.Fatalf("enter opened %q", m.project.Name)
	}
	press(m, "P", "i")
	if !m.outcome.SetUp {
		t.Error("i didn't ask to set up the folder")
	}
}

func TestEditTaskInline(t *testing.T) {
	m, s := myproject(t, 80, 24)
	press(m, "l", "e", "text:Retry with backoff.", "tab", "ctrl+u", "text:Rate-limit retries", "enter", "ctrl+s")
	got := task(t, s, "PROJ-5")
	if got.Title != "Rate-limit retries" || got.Description != "Retry with backoff." || m.mode != modeNormal {
		t.Fatalf("after save: %q / %q, mode %d", got.Title, got.Description, m.mode)
	}

	// esc with changes asks; n keeps editing, y discards.
	press(m, "e", "text:More. ", "esc")
	if m.mode != modeConfirm {
		t.Fatalf("esc with changes didn't ask: mode %d", m.mode)
	}
	press(m, "n")
	if m.mode != modeEditTask || m.area.Value() != "More. Retry with backoff." {
		t.Fatalf("n: mode %d, text %q", m.mode, m.area.Value())
	}
	press(m, "esc", "y")
	if m.mode != modeNormal || task(t, s, "PROJ-5").Description != "Retry with backoff." {
		t.Errorf("y didn't discard: mode %d", m.mode)
	}

	// esc without changes just closes; an empty title is refused in place.
	press(m, "e", "esc")
	if m.mode != modeNormal {
		t.Errorf("esc without changes: mode %d", m.mode)
	}
	press(m, "e", "tab", "ctrl+u", "ctrl+s")
	if m.mode != modeEditTask || !strings.Contains(screen(m), "PROJ-5 wasn't saved: title must not be empty") {
		t.Errorf("empty title: mode %d\n%s", m.mode, screen(m))
	}
}

// Clicking a field's value in the detail pane works like its key.
func TestClickFieldValue(t *testing.T) {
	m, s := myproject(t, 80, 24)
	press(m, "l", "enter")
	screen(m)
	a := m.anchors["field:priority"]
	m.Update(tea.MouseClickMsg{X: a.x, Y: a.y, Button: tea.MouseLeft})
	if m.mode != modeMenu || m.menu.field != "priority" {
		t.Fatalf("click on priority: mode %d, menu %q", m.mode, m.menu.field)
	}
	press(m, "u", "enter")
	if got := task(t, s, "PROJ-5").Priority; got != core.PriorityUrgent {
		t.Errorf("priority = %s", got)
	}
	press(m, "#", "ctrl+u", "text:ops", "enter")
	if got := task(t, s, "PROJ-5").Labels; strings.Join(got, ",") != "ops" {
		t.Errorf("labels in the pane: %v", got)
	}
}

// A menu opened from the detail pane leaves the pane where it was.
func TestDetailMenuKeepsScroll(t *testing.T) {
	m, _ := myproject(t, 80, 24)
	press(m, "l", "l", "j", "enter", "G")
	screen(m)
	scroll := m.detailScroll
	press(m, "p")
	screen(m)
	if scroll == 0 || m.detailScroll != scroll || m.mode != modeMenu {
		t.Errorf("scroll %d → %d, mode %d", scroll, m.detailScroll, m.mode)
	}
}

// e and c work as boxes over the board and leave it as it was.
func TestBoxesFromBoard(t *testing.T) {
	m, s := myproject(t, 80, 24)
	press(m, "l", "e", "text:Backoff.", "ctrl+s")
	if m.detailOpen || task(t, s, "PROJ-5").Description != "Backoff." {
		t.Fatalf("e from the board: detail open %v, description %q", m.detailOpen, task(t, s, "PROJ-5").Description)
	}
	press(m, "c", "text:Looks fine.", "ctrl+s")
	cs, _ := s.ListComments(context.Background(), task(t, s, "PROJ-5").ID)
	if m.detailOpen || len(cs) != 1 || cs[0].Body != "Looks fine." {
		t.Errorf("c from the board: detail open %v, comments %+v", m.detailOpen, cs)
	}
	if !strings.Contains(screen(m), "Added comment #1 to PROJ-5") {
		t.Errorf("no confirmation:\n%s", screen(m))
	}
}

// The comment box shows the newest earlier comments that fit and counts
// the rest.
func TestRecentComments(t *testing.T) {
	m, _ := myproject(t, 80, 24)
	for i := 1; i <= 4; i++ {
		m.earlier = append(m.earlier, core.Comment{Number: i, Body: fmt.Sprintf("Body %d.", i)})
	}
	got := ansi.Strip(strings.Join(m.recentComments(60, 6), "\n"))
	want := "↑ 2 earlier comments\n#3 · Nov 11, 09:20\nBody 3.\n\n#4 · Nov 11, 09:20\nBody 4."
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	m.earlier = []core.Comment{{Number: 1, Body: "a\n\nb\n\nc\n\nd"}}
	if got := ansi.Strip(strings.Join(m.recentComments(60, 4), "\n")); got != "#1 · Nov 11, 09:20\na\n\n…" {
		t.Errorf("too long: %q", got)
	}
}

// Earlier comments are hidden in the comment box until ctrl-r, and hidden
// again in the next box.
func TestCommentHistoryToggle(t *testing.T) {
	m, _ := myproject(t, 80, 24)
	press(m, "l", "l", "j", "c")
	if got := screen(m); strings.Contains(got, "Started with a plain table") || !strings.Contains(got, "ctrl-r show 2 earlier comments") {
		t.Fatalf("hidden by default:\n%s", got)
	}
	press(m, "ctrl+r")
	if got := screen(m); !strings.Contains(got, "Started with a plain table") || !strings.Contains(got, "ctrl-r hide comments") {
		t.Fatalf("shown after ctrl-r:\n%s", got)
	}
	press(m, "esc", "c")
	if strings.Contains(screen(m), "Started with a plain table") {
		t.Error("the next box shows the comments")
	}
}

// esc in the comment box asks before throwing away text.
func TestCommentDiscard(t *testing.T) {
	m, s := myproject(t, 80, 24)
	press(m, "l", "c", "esc")
	if m.mode != modeNormal {
		t.Fatalf("esc on an empty box: mode %d", m.mode)
	}
	press(m, "c", "text:Half a thought", "esc")
	if m.mode != modeConfirm || !strings.Contains(screen(m), "Discard this comment?") {
		t.Fatalf("esc with text didn't ask:\n%s", screen(m))
	}
	press(m, "n")
	if m.mode != modeComment || m.area.Value() != "Half a thought" {
		t.Fatalf("n: mode %d, text %q", m.mode, m.area.Value())
	}
	press(m, "esc", "y")
	cs, _ := s.ListComments(context.Background(), task(t, s, "PROJ-5").ID)
	if m.mode != modeNormal || len(cs) != 0 {
		t.Errorf("y: mode %d, comments %d", m.mode, len(cs))
	}
}

const tabbedDescription = "Run it:\n\n```go\nfunc main() {\n\tfmt.Println(\"hi\")\n}\n```"

// The text area turns tabs into spaces; untouched text keeps its tabs.
func TestEditKeepsTabs(t *testing.T) {
	m, s := myproject(t, 80, 24)
	ctx := context.Background()
	if _, err := s.UpdateTask(ctx, "PROJ-5", store.TaskPatch{Description: ptr(tabbedDescription)}); err != nil {
		t.Fatal(err)
	}
	m.reload()
	press(m, "l", "e", "esc")
	if m.mode != modeNormal {
		t.Fatalf("esc on an untouched description asked to discard: mode %d", m.mode)
	}
	press(m, "e", "tab", "text: now", "ctrl+s")
	got := task(t, s, "PROJ-5")
	if got.Title != "Rate-limit webhook retries now" || got.Description != tabbedDescription {
		t.Errorf("after a title edit: %q\n%q", got.Title, got.Description)
	}

	c, err := s.AddComment(ctx, "PROJ-5", "Try:\n\n\tgo test ./...", "")
	if err != nil {
		t.Fatal(err)
	}
	m.startComment(got, c.Number, c.Body)
	press(m, "esc")
	if m.mode != modeNormal {
		t.Errorf("esc on an untouched comment asked to discard: mode %d", m.mode)
	}
}

func ptr[T any](v T) *T { return &v }

// A failed editor keeps the draft for e or esc.
func TestEditorFailureKeepsDraft(t *testing.T) {
	m, s := myproject(t, 80, 24)
	draft := filepath.Join(t.TempDir(), "PROJ-5.md")
	if err := os.WriteFile(draft, []byte(core.TaskMarkdown(task(t, s, "PROJ-5"))), 0o644); err != nil {
		t.Fatal(err)
	}
	m.editDraft, m.editDraftFor = draft, "PROJ-5"
	m.edited(editedMsg{"PROJ-5", draft, errors.New("exit status 1")})
	if _, err := os.Stat(draft); err != nil || m.mode != modeEditError {
		t.Fatalf("draft gone (%v) or mode %d", err, m.mode)
	}
	if got := screen(m); !strings.Contains(got, "vi failed: exit status 1") || !strings.Contains(got, "Your text is kept in") {
		t.Errorf("message:\n%s", got)
	}
	press(m, "esc")
	if _, err := os.Stat(draft); !os.IsNotExist(err) {
		t.Errorf("esc kept the draft: %v", err)
	}
}

// A rejected save from the editor names the task.
func TestEditorInvalidSaveNamesTask(t *testing.T) {
	m, _ := myproject(t, 80, 24)
	draft := filepath.Join(t.TempDir(), "PROJ-5.md")
	if err := os.WriteFile(draft, []byte("---\nref: PROJ-5\n---\n\n# \n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m.editDraft, m.editDraftFor = draft, "PROJ-5"
	m.edited(editedMsg{"PROJ-5", draft, nil})
	if got := screen(m); !strings.Contains(got, "✗ PROJ-5 wasn't saved:") {
		t.Errorf("message:\n%s", got)
	}
}

// The text area takes any number of lines.
func TestLongDescription(t *testing.T) {
	m, _ := myproject(t, 80, 24)
	press(m, "l", "e")
	m.area.SetValue(strings.Repeat("line\n", 120))
	press(m, "enter")
	if n := m.area.LineCount(); n != 122 {
		t.Errorf("lines after enter = %d, want 122", n)
	}
}

// With more projects than fit, the picker scrolls to keep the cursor in
// view and says how many more there are.
func TestPickerScrolls(t *testing.T) {
	s := newStore(t)
	for i := 1; i <= 20; i++ {
		if _, err := s.CreateProject(context.Background(), core.Project{Name: fmt.Sprintf("proj%02d", i), TaskPrefix: fmt.Sprintf("P%02d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	m := open(t, s, Options{Folder: "~"}, 80, 24)
	got := screen(m)
	if !strings.Contains(got, "proj01") || strings.Contains(got, "proj20") || !strings.Contains(got, "↓") {
		t.Fatalf("first page:\n%s", got)
	}
	press(m, "G")
	got = screen(m)
	if !strings.Contains(got, "▌proj20") || strings.Contains(got, "proj01 ") || !strings.Contains(got, "↑") {
		t.Fatalf("after G:\n%s", got)
	}
	if lines := strings.Split(got, "\n"); !strings.Contains(lines[len(lines)-3], "┛") && !strings.Contains(strings.Join(lines[:len(lines)-2], "\n"), "┛") {
		t.Errorf("the box runs past the body:\n%s", got)
	}
	press(m, "enter")
	if m.project.Name != "proj20" {
		t.Errorf("enter opened %q", m.project.Name)
	}
}

// header is the screen's first line.
func header(m *model) string { return strings.SplitN(screen(m), "\n", 2)[0] }

// Changes made elsewhere show on the next check, keeping the selection and
// the open detail view.
func TestAutoRefresh(t *testing.T) {
	m, s := myproject(t, 140, 40)
	ctx := context.Background()
	m.selectRef("PROJ-9")
	press(m, "enter") // the detail view, beside the board
	if m.detailRef != "PROJ-9" || m.selRef != "PROJ-9" {
		t.Fatalf("setup: detail %q, selected %q", m.detailRef, m.selRef)
	}
	if !strings.Contains(header(m), "✓ Up to date") {
		t.Fatalf("header: %q", header(m))
	}
	m.Update(checkMsg{})
	if m.updated {
		t.Error("a check without changes says Updated")
	}

	if _, err := s.CreateTask(ctx, "myproject", core.Task{Title: "Made elsewhere", Status: core.StatusTodo, Priority: core.PriorityNone}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateTask(ctx, "PROJ-5", store.TaskPatch{Title: ptr("Retitled elsewhere")}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetTaskArchived(ctx, "PROJ-6", true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddComment(ctx, "PROJ-9", "From another terminal.", ""); err != nil {
		t.Fatal(err)
	}
	_, cmd := m.Update(checkMsg{})
	got := screen(m)
	for _, want := range []string{"PROJ-10", "From another terminal.", "↻ Updated"} {
		if !strings.Contains(got, want) {
			t.Errorf("after the check, missing %q:\n%s", want, got)
		}
	}
	if p5, _ := m.task("PROJ-5"); p5.Title != "Retitled elsewhere" {
		t.Errorf("PROJ-5 title: %q", p5.Title)
	}
	if p6, _ := m.task("PROJ-6"); p6.ArchivedAt == nil || strings.Contains(got, "Add --json") {
		t.Errorf("PROJ-6 not archived:\n%s", got)
	}
	if m.selRef != "PROJ-9" || !m.detailOpen || m.detailRef != "PROJ-9" || len(m.comments) != 3 {
		t.Errorf("selected %q, detail %v %q, %d comments", m.selRef, m.detailOpen, m.detailRef, len(m.comments))
	}
	if cmd == nil {
		t.Fatal("the check didn't schedule anything")
	}
	m.Update(updatedDoneMsg{m.updatedGen})
	if !strings.Contains(header(m), "✓ Up to date") {
		t.Errorf("after the flash: %q", header(m))
	}

	// A comment edited elsewhere is a change too.
	if _, err := s.UpdateComment(ctx, "PROJ-9", 3, "Edited elsewhere."); err != nil {
		t.Fatal(err)
	}
	m.Update(checkMsg{})
	if !strings.Contains(screen(m), "Edited elsewhere.") {
		t.Errorf("edited comment missing:\n%s", screen(m))
	}
}

// While a box, menu or question is open, a check changes nothing on screen
// but the header; the board refreshes once it closes.
func TestRefreshWaitsForBox(t *testing.T) {
	for _, tt := range []struct {
		name  string
		open  []string
		close []string
	}{
		{"comment", []string{"c", "text:Half a thought"}, []string{"esc", "y"}},
		{"status menu", []string{"s"}, []string{"esc"}},
		{"filter", []string{"/", "text:x"}, []string{"esc"}},
		{"edit", []string{"e", "text:New "}, []string{"esc", "y"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m, s := myproject(t, 100, 30)
			press(m, "l")
			press(m, tt.open...)
			before, mode, text := len(m.tasks), m.mode, m.area.Value()
			if _, err := s.CreateTask(context.Background(), "myproject", core.Task{Title: "Made elsewhere", Status: core.StatusTodo, Priority: core.PriorityNone}); err != nil {
				t.Fatal(err)
			}
			m.Update(checkMsg{})
			if len(m.tasks) != before || m.mode != mode || m.area.Value() != text {
				t.Fatalf("the check changed the screen: %d tasks, mode %d, text %q", len(m.tasks), m.mode, m.area.Value())
			}
			if !strings.Contains(header(m), "↻ Changes detected") {
				t.Errorf("header: %q", header(m))
			}
			press(m, tt.close...)
			if m.mode != modeNormal || len(m.tasks) != before+1 || !strings.Contains(header(m), "↻ Updated") {
				t.Errorf("after closing: mode %d, %d tasks, header %q", m.mode, len(m.tasks), header(m))
			}
		})
	}
}

// R reloads at once.
func TestReloadKey(t *testing.T) {
	m, s := myproject(t, 80, 24)
	if _, err := s.CreateTask(context.Background(), "myproject", core.Task{Title: "Made elsewhere", Status: core.StatusTodo, Priority: core.PriorityNone}); err != nil {
		t.Fatal(err)
	}
	press(m, "R")
	if _, ok := m.task("PROJ-10"); !ok {
		t.Errorf("R didn't reload:\n%s", screen(m))
	}
}

// Saving the edit box over a change made elsewhere asks first.
func TestEditConflict(t *testing.T) {
	m, s := myproject(t, 80, 24)
	ctx := context.Background()
	press(m, "l", "e", "text:Mine. ")
	if _, err := s.UpdateTask(ctx, "PROJ-5", store.TaskPatch{Description: ptr("Theirs.")}); err != nil {
		t.Fatal(err)
	}
	press(m, "ctrl+s")
	if m.mode != modeConfirm || !strings.Contains(screen(m), "PROJ-5 changed elsewhere. Overwrite?") {
		t.Fatalf("no question:\n%s", screen(m))
	}
	if got := task(t, s, "PROJ-5").Description; got != "Theirs." {
		t.Fatalf("saved before asking: %q", got)
	}
	press(m, "n")
	if m.mode != modeEditTask || m.area.Value() != "Mine. " {
		t.Fatalf("n: mode %d, text %q", m.mode, m.area.Value())
	}
	press(m, "ctrl+s", "y")
	if got := task(t, s, "PROJ-5").Description; m.mode != modeNormal || got != "Mine. " {
		t.Errorf("y: mode %d, description %q", m.mode, got)
	}

	// A change elsewhere to a field the edit doesn't touch is kept, without
	// asking.
	press(m, "e", "tab", "text: now")
	if _, err := s.UpdateTask(ctx, "PROJ-5", store.TaskPatch{Status: ptr(core.StatusInProgress)}); err != nil {
		t.Fatal(err)
	}
	press(m, "ctrl+s")
	got := task(t, s, "PROJ-5")
	if m.mode != modeNormal || got.Title != "Rate-limit webhook retries now" || got.Status != core.StatusInProgress {
		t.Errorf("mode %d, %q, %s", m.mode, got.Title, got.Status)
	}
}

// Saving from the editor over a change made elsewhere asks first; the draft
// is kept if not.
func TestEditorConflict(t *testing.T) {
	m, s := myproject(t, 80, 24)
	ctx := context.Background()
	base := task(t, s, "PROJ-5")
	m.editTask(base, "") // makes the draft and sets the base; the editor doesn't run
	draft := m.editDraft
	t.Cleanup(func() { os.Remove(draft) })
	mine := base
	mine.Description = "Mine."
	if err := os.WriteFile(draft, []byte(core.TaskMarkdown(mine)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateTask(ctx, "PROJ-5", store.TaskPatch{Description: ptr("Theirs."), Priority: ptr(core.PriorityUrgent)}); err != nil {
		t.Fatal(err)
	}
	m.Update(editedMsg{"PROJ-5", draft, nil})
	if m.mode != modeConfirm || !strings.Contains(screen(m), "PROJ-5 changed elsewhere. Overwrite?") {
		t.Fatalf("no question:\n%s", screen(m))
	}
	press(m, "n")
	if _, err := os.Stat(draft); err != nil || m.mode != modeEditError || !strings.Contains(screen(m), "changed elsewhere while you edited it") {
		t.Fatalf("n: draft %v, mode %d\n%s", err, m.mode, screen(m))
	}
	if got := task(t, s, "PROJ-5").Description; got != "Theirs." {
		t.Fatalf("n saved: %q", got)
	}

	m.Update(editedMsg{"PROJ-5", draft, nil}) // as if e reopened it unchanged
	press(m, "y")
	got := task(t, s, "PROJ-5")
	if m.mode != modeNormal || got.Description != "Mine." || got.Priority != core.PriorityUrgent {
		t.Errorf("y: mode %d, %q, priority %s (the other change must stay)", m.mode, got.Description, got.Priority)
	}
	if _, err := os.Stat(draft); !os.IsNotExist(err) {
		t.Errorf("draft kept after saving: %v", err)
	}
}

// A refresh keeps the picked comment by its number.
func TestRefreshKeepsPickedComment(t *testing.T) {
	m, s := myproject(t, 80, 24)
	ctx := context.Background()
	if _, err := s.AddComment(ctx, "PROJ-9", "Third.", ""); err != nil {
		t.Fatal(err)
	}
	m.selectRef("PROJ-9")
	press(m, "enter")
	m.pick = 2 // #3
	if _, err := s.DeleteComment(ctx, "PROJ-9", 2); err != nil {
		t.Fatal(err)
	}
	m.Update(checkMsg{})
	if m.pick < 0 || m.comments[m.pick].Number != 3 {
		t.Fatalf("pick %d after #2 was deleted", m.pick)
	}
	if _, err := s.DeleteComment(ctx, "PROJ-9", 3); err != nil {
		t.Fatal(err)
	}
	m.Update(checkMsg{})
	if m.pick != -1 {
		t.Errorf("pick %d after the picked comment was deleted", m.pick)
	}
}

// The detail view beside the board stays on its task when a refresh moves
// the selection.
func TestRefreshKeepsDetail(t *testing.T) {
	m, s := myproject(t, 140, 40)
	m.selectRef("PROJ-9")
	press(m, "enter", "tab") // the focus back on the board
	if m.focusDetail || m.detailRef != "PROJ-9" {
		t.Fatalf("setup: focus %v, detail %q", m.focusDetail, m.detailRef)
	}
	if _, err := s.SetTaskArchived(context.Background(), "PROJ-9", true); err != nil {
		t.Fatal(err)
	}
	m.Update(checkMsg{})
	if !m.detailOpen || m.detailRef != "PROJ-9" || m.selRef == "PROJ-9" {
		t.Errorf("detail %v %q, selected %q", m.detailOpen, m.detailRef, m.selRef)
	}
}

// D hides and shows done tasks in the list, without changing them, and does
// nothing on the board.
func TestHideDone(t *testing.T) {
	m, s := myproject(t, 80, 24)
	press(m, "D")
	if m.hideDone {
		t.Error("D toggled on the board")
	}
	press(m, "2", "G", "D")
	for _, t2 := range m.listTasks() {
		if t2.Status == core.StatusDone {
			t.Errorf("list shows done task %s", t2.Ref)
		}
	}
	if !strings.Contains(header(m), "hiding done") {
		t.Errorf("header: %q", header(m))
	}
	if sel, ok := m.selected(); !ok || sel.Status == core.StatusDone {
		t.Errorf("selected %+v after hiding done", sel)
	}
	if got := task(t, s, "PROJ-1"); got.Status != core.StatusDone {
		t.Errorf("hiding changed PROJ-1 to %s", got.Status)
	}
	press(m, "1")
	if tasks, _ := m.column(core.StatusDone); len(tasks) != 2 {
		t.Errorf("board done column has %d tasks", len(tasks))
	}
	press(m, "2", "D")
	if n := len(m.listTasks()); n != 9 {
		t.Errorf("list shows %d tasks after showing done", n)
	}
	if strings.Contains(header(m), "hiding done") {
		t.Errorf("header: %q", header(m))
	}
}

// The board and list share the selection, but a task the view hides
// (here, done tasks in the list) leaves nothing selected there and is
// selected again where it shows. The board keeps its place in the done
// column, and moving selects the first task.
func TestSelectionAcrossViews(t *testing.T) {
	m, _ := myproject(t, 80, 24)
	press(m, "l", "l", "l", "j")
	if sel, ok := m.selected(); !ok || sel.Ref != "PROJ-2" {
		t.Fatalf("selected %q on the board", sel.Ref)
	}
	press(m, "2", "D")
	if sel, ok := m.selected(); ok {
		t.Errorf("selected %q in the list hiding done", sel.Ref)
	}
	if strings.Contains(screen(m), "▌") {
		t.Errorf("a row is highlighted:\n%s", screen(m))
	}
	press(m, "1")
	if sel, ok := m.selected(); !ok || sel.Ref != "PROJ-2" || m.rows[core.StatusDone] != 1 {
		t.Errorf("back on the board: selected %q, done row %d", sel.Ref, m.rows[core.StatusDone])
	}
	press(m, "2", "j")
	if sel, ok := m.selected(); !ok || sel.Ref != m.listTasks()[0].Ref {
		t.Errorf("moving selected %q, want the first task", sel.Ref)
	}
}

// The detail pane stays on its task when a toggle or the filter hides it.
func TestSelectionHiddenKeepsDetail(t *testing.T) {
	m, _ := myproject(t, 180, 40)
	press(m, "l", "l", "l", "j", "enter", "2", "D")
	if !m.detailOpen || m.detailRef != "PROJ-2" {
		t.Errorf("detail %v %q after hiding done", m.detailOpen, m.detailRef)
	}
	if sel, ok := m.selected(); ok {
		t.Errorf("selected %q in the list hiding done", sel.Ref)
	}
	press(m, "1", "/", "text:Rate", "enter")
	if sel, ok := m.selected(); ok {
		t.Errorf("selected %q with a filter that hides PROJ-2", sel.Ref)
	}
	if !m.detailOpen || m.detailRef != "PROJ-2" {
		t.Errorf("detail %v %q after filtering", m.detailOpen, m.detailRef)
	}
}

// Hiding the canceled lane leaves nothing selected if a canceled task was,
// and showing it again selects that task.
func TestSelectionCanceledLane(t *testing.T) {
	m, s := myproject(t, 80, 24)
	canceled := core.StatusCanceled
	if _, err := s.UpdateTask(context.Background(), "PROJ-3", store.TaskPatch{Status: &canceled}); err != nil {
		t.Fatal(err)
	}
	press(m, "R", "C", "l", "l", "l", "l")
	if sel, ok := m.selected(); !ok || sel.Ref != "PROJ-3" {
		t.Fatalf("selected %q in the canceled lane", sel.Ref)
	}
	press(m, "C")
	if sel, ok := m.selected(); ok {
		t.Errorf("selected %q after hiding canceled", sel.Ref)
	}
	press(m, "C")
	if sel, ok := m.selected(); !ok || sel.Ref != "PROJ-3" {
		t.Errorf("selected %q after showing canceled again", sel.Ref)
	}
}

// Acting on a task so that it disappears still moves the selection to a
// neighbour, so archiving one task after another works.
func TestSelectionAfterArchive(t *testing.T) {
	m, _ := myproject(t, 80, 24)
	press(m, "l", "l", "l", "a", "y")
	if sel, ok := m.selected(); !ok || sel.Ref != "PROJ-2" {
		t.Errorf("selected %q, %v after archiving PROJ-1", sel.Ref, ok)
	}
}

// When the header is full, the sync state goes first.
func TestHeaderMakesRoom(t *testing.T) {
	m, _ := myproject(t, 80, 24)
	press(m, "C", "A", "/", "text:x", "enter")
	h := header(m)
	if !strings.Contains(h, "filter x") || !strings.Contains(h, "showing canceled") || !strings.Contains(h, "showing archived") || !strings.Contains(h, "? help") || strings.Contains(h, "Up to date") {
		t.Errorf("header: %q", h)
	}
}

// The same change made elsewhere isn't a conflict.
func TestEditSameChangeElsewhere(t *testing.T) {
	m, s := myproject(t, 80, 24)
	press(m, "l", "e", "tab", "text: now")
	if _, err := s.UpdateTask(context.Background(), "PROJ-5", store.TaskPatch{Title: ptr("Rate-limit webhook retries now")}); err != nil {
		t.Fatal(err)
	}
	press(m, "ctrl+s")
	if m.mode != modeNormal {
		t.Errorf("asked about the same change: mode %d\n%s", m.mode, screen(m))
	}
}

// TestFooterFits checks that the screen footer fits at every width, dropping
// keys rather than running past the edge, keeps "? help  q quit", and shows
// each key once.
func TestFooterFits(t *testing.T) {
	for _, c := range []struct {
		name string
		keys []string
	}{
		{"board", nil},
		{"list", []string{"2"}},
		{"notes", []string{"3"}},
		{"lane", []string{"N", "h"}},
		{"details", []string{"enter"}},
		{"board filtered", []string{"/", "text:#bug", "enter"}},
		{"list filtered", []string{"2", "/", "text:#bug", "enter"}},
		{"notes filtered", []string{"3", "/", "text:PROJ", "enter"}},
	} {
		m, s := myproject(t, 200, 30)
		withNotes(t, s)
		m.reload()
		press(m, c.keys...)
		if c.name == "lane" && !m.inLane {
			t.Fatal("N h didn't select the notes lane")
		}
	widths:
		for w := 80; w <= 200; w++ {
			m.Update(tea.WindowSizeMsg{Width: w, Height: 30})
			f := ansi.Strip(m.footer())
			if ansi.StringWidth(f) > w-2 {
				t.Errorf("%s footer at %d columns is %d wide: %s", c.name, w, ansi.StringWidth(f), f)
				break
			}
			if !strings.HasSuffix(f, "? help  q quit") {
				t.Errorf("%s footer at %d columns lost ? help or q quit: %s", c.name, w, f)
				break
			}
			seen := map[string]bool{}
			for _, part := range strings.Split(f, "  ") {
				k, _, _ := strings.Cut(part, " ")
				if seen[k] {
					t.Errorf("%s footer at %d columns shows %s twice: %s", c.name, w, k, f)
					break widths
				}
				seen[k] = true
			}
		}
	}
}
