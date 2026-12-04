package tui

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/vt"
)

// TestTerminal runs the real program against a terminal emulator, typing
// into it like a user, and checks after each step that the emulator's
// screen shows what the model drew. The goldens check render() alone; this
// checks Bubble Tea's renderer, which redraws only what changed, so a
// leftover character after a box closes or a resize fails here.
func TestTerminal(t *testing.T) {
	s := seeded(t)
	opts := Options{Project: "myproject", Folder: "~/code/myproject", CanSetUp: true}
	w, h := 100, 30
	// want gets the same keys as the program and draws the expected screen.
	want := open(t, s, opts, w, h)

	emu := vt.NewSafeEmulator(w, h)
	ctx, cancel := context.WithCancel(context.Background())
	// TERM decides which sequences the renderer uses. Fix it, so the test
	// doesn't depend on where it runs: without a TERM it would also insert
	// text with insert mode (IRM), which real terminals support but the
	// emulator doesn't.
	p := tea.NewProgram(newModel(ctx, s, opts),
		tea.WithContext(ctx), tea.WithInput(emu), tea.WithOutput(onlcr{emu}),
		tea.WithEnvironment([]string{"TERM=xterm-256color"}),
		tea.WithWindowSize(w, h), tea.WithoutSignals())
	done := make(chan error, 1)
	go func() { _, err := p.Run(); done <- err }()
	t.Cleanup(func() {
		cancel()
		emu.Close()
		<-done
	})

	settle(t, emu, want, "start")
	for _, step := range [][]string{
		{"l", "j"},       // move the selection
		{"enter"},        // open the details pane
		{"esc"},          // and close it
		{"?"},            // open help over the board
		{"esc"},          // and close it
		{"c"},            // open the comment box
		{"esc"},          // and close it
		{"2", "j", "j"},  // list
		{"3"},            // notes
		{"1"},            // back to the board
		{"resize:80x24"}, // shrink the terminal
		{"resize:120x36"},
	} {
		for _, k := range step {
			if size, ok := strings.CutPrefix(k, "resize:"); ok {
				var sw, sh int
				fmt.Sscanf(size, "%dx%d", &sw, &sh)
				emu.Resize(sw, sh)
				p.Send(tea.WindowSizeMsg{Width: sw, Height: sh})
				want.Update(tea.WindowSizeMsg{Width: sw, Height: sh})
				continue
			}
			typeKey(emu, k)
			want.Update(keyMsg(k))
		}
		settle(t, emu, want, strings.Join(step, " "))
	}
}

// onlcr turns "\n" into "\r\n" on the way to the emulator, as a terminal
// driver does. Bubble Tea relies on it when its input isn't a terminal.
type onlcr struct{ emu *vt.SafeEmulator }

func (o onlcr) Write(p []byte) (int, error) {
	if _, err := o.emu.Write(bytes.ReplaceAll(p, []byte("\n"), []byte("\r\n"))); err != nil {
		return 0, err
	}
	return len(p), nil
}

// typeKey types a key named as keyMsg takes it into the emulator.
func typeKey(emu *vt.SafeEmulator, k string) {
	switch k {
	case "enter":
		emu.SendKey(uv.KeyPressEvent{Code: uv.KeyEnter})
	case "esc":
		emu.SendKey(uv.KeyPressEvent{Code: uv.KeyEscape})
	default:
		emu.SendText(k)
	}
}

// settle waits for the emulator to show want's screen, and fails with the
// first differing line if it doesn't within a few seconds.
func settle(t *testing.T, emu *vt.SafeEmulator, want *model, step string) {
	t.Helper()
	// The terminal cuts lines at its edge, so compare with what fits.
	exp := lines(ansi.Strip(want.render()))
	for i, l := range exp {
		exp[i] = strings.TrimRight(ansi.Truncate(l, want.w, ""), " ")
	}
	var got []string
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		got = lines(ansi.Strip(emu.Render()))
		if strings.Join(got, "\n") == strings.Join(exp, "\n") {
			return
		}
	}
	for i := range max(len(got), len(exp)) {
		g, e := at(got, i), at(exp, i)
		if g != e {
			t.Fatalf("after %q the terminal differs from the model at line %d\nwant: %s\n got: %s", step, i+1, e, g)
		}
	}
}

// lines splits a screen into lines without trailing spaces or blank lines.
func lines(s string) []string {
	l := strings.Split(s, "\n")
	for i := range l {
		l[i] = strings.TrimRight(l[i], " ")
	}
	for len(l) > 0 && l[len(l)-1] == "" {
		l = l[:len(l)-1]
	}
	return l
}

func at(l []string, i int) string {
	if i < len(l) {
		return l[i]
	}
	return "(end of screen)"
}
