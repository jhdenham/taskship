package tui

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/jhdenham/taskship/internal/editor"
)

func (m *model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	return v
}

// render draws the whole screen and records the click zones.
func (m *model) render() string {
	m.zones = m.zones[:0]
	m.anchors = map[string]rect{}
	if m.w == 0 {
		return ""
	}
	if m.w < minWidth || m.h < minHeight {
		return m.tooSmall()
	}
	screen := make([]string, m.h)
	screen[0] = m.header()

	status := m.statusLines()
	footer := m.footer()
	bottom := append(status, footer)
	if len(status) == 0 {
		bottom = []string{"", footer}
	}
	body := rect{x: 1, y: 3, w: m.w - 2, h: m.h - 3 - len(bottom)}
	for i, l := range bottom {
		screen[m.h-len(bottom)+i] = " " + l
	}
	m.recordFooterZones(m.h-1, footer)

	// While a box is open, what is behind it shows no focus.
	m.dimmed = m.modalOpen()
	switch {
	case m.project.ID == "" && !m.hasProjects:
		m.noProjects(screen, body)
	case m.project.ID == "":
		// The picker is drawn below as an overlay.
	default:
		screen[2] = m.tabs()
		m.body(screen, body)
	}
	m.dimmed = false
	if m.editingTask() {
		m.drawEditTask(screen, body)
	}
	if m.commenting() {
		m.drawComment(screen, body)
	}
	if m.writingNote() {
		m.drawNoteBox(screen, body)
	}
	if m.mode == modeProjects || (m.project.ID == "" && m.hasProjects) {
		m.picker(screen, body)
	}
	if m.mode == modeMenu {
		m.drawMenu(screen, body)
	}
	if m.mode == modeInput && m.inputKind == inputLabels {
		m.drawLabels(screen, body)
	}
	if m.mode == modeLaunchNote {
		m.drawLaunchNote(screen, body)
	}
	if m.mode == modeHelp {
		// The help covers the tabs and the (empty) footer too, for room at
		// 80×24.
		m.help(screen, rect{body.x, 1, body.w, m.h - 1})
	}
	return strings.Join(screen, "\n")
}

// header is the top line: the project, the filter state, and "? help".
func (m *model) header() string {
	left := m.th.keyBold.Render("◆ taskship") + "  "
	switch {
	case m.project.ID == "":
		left += m.th.faint.Render(m.opts.Folder)
	case m.w < 100:
		left = m.th.key.Render("◆") + " " + m.th.faint.Render(m.project.Name)
	default:
		left += m.th.faint.Render(m.project.Name)
	}
	var right []string
	if m.project.ID != "" && m.view == viewNotes {
		if m.noteFilter != "" {
			f := m.th.faint.Render("filter ") + m.th.value.Bold(true).Render(m.noteFilter) +
				m.th.faint.Render(fmt.Sprintf(" · %d of %d notes", len(m.shownNotes()), len(m.notes)))
			if m.w >= 100 && !m.modalOpen() {
				f += m.th.faint.Render(" · ") + m.th.keyBold.Render("esc") + m.th.faint.Render(" clears")
			}
			right = append(right, f)
		}
	} else if m.project.ID != "" {
		if m.filter.active() {
			matching, total := m.counts()
			f := m.th.faint.Render("filter ") + m.th.value.Bold(true).Render(m.filter.text) + m.th.faint.Render(fmt.Sprintf(" · %d of %d", matching, total))
			switch {
			case m.w >= 100 && !m.modalOpen():
				f += m.th.faint.Render(" tasks · ") + m.th.keyBold.Render("esc") + m.th.faint.Render(" clears")
			case m.w >= 100:
				f += m.th.faint.Render(" tasks")
			}
			right = append(right, f)
		}
		if m.showArchived {
			right = append(right, m.th.faint.Render("showing ")+m.th.value.Bold(true).Render("archived"))
		}
		if m.showCanceled {
			right = append(right, m.th.faint.Render("showing ")+m.th.value.Bold(true).Render("canceled"))
		}
		if m.hideDone && m.view == viewList {
			right = append(right, m.th.faint.Render("hiding ")+m.th.value.Bold(true).Render("done"))
		}
		if m.laneShown() {
			right = append(right, m.th.faint.Render("showing ")+m.th.value.Bold(true).Render("notes"))
		}
	}
	var sync string
	switch {
	case m.project.ID == "":
	case m.stale:
		sync = m.th.keyBold.Render("↻ Changes detected")
	case m.updated:
		sync = m.th.ok.Render("↻ Updated   ") // as wide as "Up to date"
	default:
		sync = m.th.faint.Render("✓ Up to date")
	}
	// "? help" goes while a box is open, like the footer: ? doesn't open
	// the help then (the project picker lists it with its own keys).
	var help string
	if !m.modalOpen() {
		help = m.th.keyBold.Render("?") + " " + m.th.faint.Render("help")
		m.onKey(rect{m.w - 1 - lipgloss.Width(help), 0, lipgloss.Width(help), 1}, "?")
	}
	// The sync state goes first when there isn't room for everything.
	join := func(extra ...string) string {
		items := slices.Clone(right)
		for _, e := range extra {
			if e != "" {
				items = append(items, e)
			}
		}
		return strings.Join(items, "  ")
	}
	r := join(sync, help)
	if lipgloss.Width(left)+lipgloss.Width(r) >= m.w-2 {
		r = join(help)
	}
	return " " + spread(left, r, m.w-2)
}

// tabs is the view switcher line.
func (m *model) tabs() string {
	tab := func(key, name string, on bool) string {
		if on {
			return m.th.sel.Bold(true).Foreground(m.th.key.GetForeground()).Render(" " + key + " " + name + " ")
		}
		return m.th.faint.Render(" " + key + " " + name + " ")
	}
	board := tab("1", "Board", m.view == viewBoard)
	list := tab("2", "List", m.view == viewList)
	notes := tab("3", "Notes", m.view == viewNotes)
	m.onKey(rect{1, 2, lipgloss.Width(board), 1}, "1")
	m.onKey(rect{1 + lipgloss.Width(board) + 1, 2, lipgloss.Width(list), 1}, "2")
	m.onKey(rect{1 + lipgloss.Width(board) + 1 + lipgloss.Width(list) + 1, 2, lipgloss.Width(notes), 1}, "3")
	left := board + " " + list + " " + notes
	return " " + left
}

// body draws the board or list, the detail pane, the Notes view, or an
// empty state.
func (m *model) body(screen []string, r rect) {
	if m.view == viewNotes {
		m.notesBody(screen, r)
		return
	}
	matching, total := m.counts()
	switch {
	case total == 0 && m.showArchived:
		m.centered(screen, r, "No archived tasks in "+m.th.value.Bold(true).Render(m.project.Name)+".",
			m.th.keyBold.Render("A")+m.th.faint.Render(" goes back to open tasks"))
		return
	case total == 0 && m.mode != modeInput && !m.laneShown():
		m.centered(screen, r, "No tasks in "+m.th.value.Bold(true).Render(m.project.Name)+" yet.",
			m.th.faint.Render("Press ")+m.th.keyBold.Render("n")+m.th.faint.Render(" to add one."))
		return
	case matching == 0 && total > 0 && m.mode != modeInput && !m.laneShown():
		m.centered(screen, r, "No tasks match "+m.th.value.Bold(true).Render(m.filter.text)+".",
			m.th.keyBold.Render("Esc")+m.th.faint.Render(" clears the filter."))
		return
	}
	main := r
	if m.view == viewBoard && m.noteOpen {
		if !m.wide() {
			m.notePane(screen, r)
			return
		}
		dw := m.detailWidth()
		main.w = r.w - dw - 1
		m.notePane(screen, rect{r.x + main.w + 1, r.y, dw, r.h})
	} else if m.detailOpen {
		if !m.wide() {
			m.detail(screen, r)
			return
		}
		dw := m.detailWidth()
		main.w = r.w - dw - 1
		m.detail(screen, rect{r.x + main.w + 1, r.y, dw, r.h})
	}
	if m.view == viewBoard {
		m.board(screen, main)
	} else {
		m.list(screen, main)
	}
}

// modalOpen reports whether a box is open over the views.
func (m *model) modalOpen() bool {
	switch m.mode {
	case modeHelp, modeProjects, modeMenu, modeEditTask, modeComment, modeLaunchNote, modeNoteBox:
		return true
	case modeInput:
		return m.inputKind == inputLabels
	}
	return m.editingTask() || m.commenting() || m.writingNote()
}

// detailWidth is the width of the detail pane.
func (m *model) detailWidth() int {
	if !m.wide() {
		return m.w - 2
	}
	return max(60, (m.w-2)*5/12)
}

// centered writes lines in the middle of r, a blank line apart.
func (m *model) centered(screen []string, r rect, lines ...string) {
	y := r.y + r.h/2 - len(lines)
	for i, l := range lines {
		screen[y+i*2] = strings.Repeat(" ", r.x) + center(l, r.w)
	}
}

func (m *model) tooSmall() string {
	lines := []string{
		m.th.bold.Render("Terminal too small."),
		"",
		m.th.faint.Render("Taskship needs at least ") + m.th.value.Render(fmt.Sprintf("%d×%d", minWidth, minHeight)) +
			m.th.faint.Render("; this one is ") + m.th.value.Render(fmt.Sprintf("%d×%d", m.w, m.h)) + m.th.faint.Render("."),
		m.th.faint.Render("Make the window bigger, or press ") + m.th.keyBold.Render("q") + m.th.faint.Render(" to quit."),
	}
	screen := make([]string, m.h)
	top := max(0, (m.h-len(lines))/2)
	for i, l := range lines {
		if top+i < m.h {
			screen[top+i] = center(l, m.w)
		}
	}
	return strings.Join(screen, "\n")
}

func (m *model) noProjects(screen []string, r rect) {
	if m.opts.CanSetUp {
		m.centered(screen, r, m.th.bold.Render("No projects yet."),
			m.th.faint.Render("A project holds the tasks of one repository or folder."),
			m.th.faint.Render("Press ")+m.th.keyBold.Render("i")+m.th.faint.Render(" to set up ")+m.th.value.Render(m.opts.Folder)+m.th.faint.Render("."))
		return
	}
	m.centered(screen, r, m.th.bold.Render("No projects yet."),
		m.th.faint.Render("A project holds the tasks of one repository or folder."),
		m.th.faint.Render("Run ")+m.th.keyBold.Render("taskship init")+m.th.faint.Render(" in a repository to set one up."))
}

// statusLines are the lines above the footer: an input, a question, or a
// message.
func (m *model) statusLines() []string {
	switch m.mode {
	case modeInput:
		return m.inputLines()
	case modeConfirm:
		if m.modalOpen() {
			return nil // the question is on the box's border
		}
		if m.confirm.comment == 0 && m.confirm.note == 0 {
			return []string{m.confirm.question + " " + m.th.keys("y", m.confirm.yes, "n", m.confirm.no)}
		}
	}
	// Long messages wrap, indented under their first word.
	var lines []string
	for _, l := range m.msg.lines {
		if lipgloss.Width(l) <= m.w-2 {
			lines = append(lines, l)
			continue
		}
		plain := ansi.Strip(l)
		style := m.th.plain
		if strings.HasPrefix(plain, "✗") {
			style = m.th.err
		}
		for i, w := range wrapWords(plain, m.w-4) {
			if i > 0 {
				w = "  " + w
			}
			lines = append(lines, style.Render(w))
		}
	}
	return lines
}

// footer is the key line for the current view and mode.
func (m *model) footer() string {
	narrow := m.w < 100
	if m.modalOpen() {
		// A box lists its own keys, and the others don't work while it's
		// open.
		return ""
	}
	switch m.mode {
	case modeInput:
		switch m.inputKind {
		case inputFilter:
			return m.footerKeys("enter", "apply", "esc", "cancel", "#web", "label", "status:todo", "", "prio:high", "")
		case inputNew:
			return m.footerKeys("enter", "add", "ctrl-g", "add and open in "+editor.Name(), "esc", "cancel")
		case inputNoteFilter:
			return m.footerKeys("enter", "apply", "esc", "cancel")
		case inputNewNote:
			return m.footerKeys("enter", "add", "ctrl-g", "add and open in "+editor.Name(), "esc", "cancel")
		}
	case modeConfirm:
		return m.footerKeys("y", m.confirm.yes, "n", m.confirm.no)
	case modeEditError:
		return m.footerKeys("e", "reopen "+editor.Name()+" with your changes", "esc", "discard them")
	}
	if m.project.ID == "" {
		if !m.hasProjects && m.opts.CanSetUp {
			return m.footerKeys("i", "set up", "?", "help", "q", "quit")
		}
		return m.footerKeys("?", "help", "q", "quit")
	}
	if m.view == viewNotes {
		return m.notesFooter(narrow)
	}
	if m.view == viewBoard && m.inLane {
		return m.laneFooter(narrow)
	}
	matching, total := m.counts()
	switch {
	case total == 0 && m.showArchived:
		return m.footerKeys("A", "open tasks", "1 2 3", "views", "?", "help", "q", "quit")
	case total == 0 && !m.laneShown():
		return m.footerKeys("n", "new task", "P", "projects", "?", "help", "q", "quit")
	case matching == 0 && !m.laneShown():
		return m.footerKeys("esc", "clear filter", "/", "edit filter", "?", "help", "q", "quit")
	}
	if m.detailFocused() {
		keys := []string{"esc", "close", "j k", "scroll", "[ ]", "pick comment"}
		if m.pick >= 0 {
			keys = append(keys, "e", "edit comment", "d", "delete comment")
		}
		if m.wide() {
			keys = append(keys, "tab", "board", "/", "filter")
		}
		return m.footerKeys(append(keys, "?", "help", "q", "quit")...)
	}
	var keys []string
	if m.filter.active() {
		keys = append(keys, "esc", "clear filter", "/", "edit filter")
	}
	// While archived tasks show, A hides them again, and the notes lane is
	// hidden, so N does nothing.
	archived, archivedShort := "show archived", "archived"
	lane := []string{"N", m.laneWord()}
	if m.showArchived {
		archived, archivedShort = "hide archived", "hide archived"
		lane = []string{"A", "hide archived"}
	}
	switch {
	case m.view == viewList && narrow:
		keys = append(keys, "j k", "move", "enter", "open", "o", "sort", "n", "new", "/", "filter", "A", archivedShort)
	case m.view == viewList:
		keys = append(keys, "j k", "move", "enter", "open", "o", "sort", "n", "new task", "s", "status", "p", "priority",
			"#", "labels", "a", m.archiveWord(), "/", "filter", "A", archived, "D", m.doneWord(), "1 2 3", "views", "P", "projects")
	case narrow && m.showArchived:
		keys = append(keys, "hjkl", "move", "enter", "open", "A", "hide archived", "/", "filter")
	case narrow:
		keys = append(keys, "hjkl", "move", "enter", "open", "n", "new", "H L", "move card", "N", "notes", "/", "filter")
	default:
		keys = append(keys, "h j k l", "move", "enter", "open", "n", "new task", "H L", "move card", "s", "status",
			"p", "priority", "#", "labels", "a", m.archiveWord(), "/", "filter")
		keys = append(append(keys, lane...), "C", "show canceled", "1 2 3", "views", "P", "projects")
	}
	return m.footerKeys(append(keys, "?", "help", "q", "quit")...)
}

// footerKeys renders the footer's key pairs, dropping the ones before the last
// two ("? help  q quit" in most footers) from the end until the line fits.
// Help lists every key, so the dropped ones are still a key away. A key shows
// once, with its first label: with a filter set, "/ edit filter" leads and the
// view's own "/ filter" goes.
func (m *model) footerKeys(pairs ...string) string {
	seen := map[string]bool{}
	var once []string
	for i := 0; i+1 < len(pairs); i += 2 {
		if !seen[pairs[i]] {
			seen[pairs[i]] = true
			once = append(once, pairs[i], pairs[i+1])
		}
	}
	pairs = once
	for {
		out := m.th.keys(pairs...)
		if lipgloss.Width(out) <= m.w-2 || len(pairs) <= 4 {
			return out
		}
		pairs = append(pairs[:len(pairs)-6], pairs[len(pairs)-4:]...)
	}
}

// laneWord is what N does.
func (m *model) laneWord() string {
	if m.laneShown() {
		return "hide notes"
	}
	return "show notes"
}

// laneFooter is the key line while the selection is in the notes lane.
func (m *model) laneFooter(narrow bool) string {
	switch {
	case m.noteFocused():
		keys := []string{"esc", "close", "j k", "scroll"}
		if m.wide() {
			keys = append(keys, "tab", "board")
		}
		return m.footerKeys(append(keys, "?", "help", "q", "quit")...)
	case narrow:
		return m.footerKeys("hjkl", "move", "enter", "open", "n", "new", "t", "make task", "d", "delete", "N", "hide", "?", "help", "q", "quit")
	}
	return m.footerKeys("h j k l", "move", "enter", "open", "n", "new note", "e", "edit", "t", "make task", "d", "delete", "y", "copy",
		"/", "filter", "N", "hide notes", "C", "show canceled", "1 2 3", "views", "P", "projects", "?", "help", "q", "quit")
}

// notesFooter is the key line of the Notes view.
func (m *model) notesFooter(narrow bool) string {
	switch {
	case len(m.notes) == 0:
		return m.footerKeys("n", "new note", "1 2 3", "views", "P", "projects", "?", "help", "q", "quit")
	case len(m.shownNotes()) == 0:
		return m.footerKeys("esc", "clear filter", "/", "edit filter", "?", "help", "q", "quit")
	case m.noteFocused():
		keys := []string{"esc", "close", "j k", "scroll"}
		if m.wide() {
			keys = append(keys, "tab", "notes", "/", "filter")
		}
		return m.footerKeys(append(keys, "?", "help", "q", "quit")...)
	}
	var keys []string
	if m.noteFilter != "" {
		keys = append(keys, "esc", "clear filter", "/", "edit filter")
	}
	if narrow {
		keys = append(keys, "hjkl", "move", "enter", "open", "n", "new", "t", "make task", "d", "delete", "/", "filter")
	} else {
		keys = append(keys, "h j k l", "move", "enter", "open", "n", "new note", "e", "edit", "t", "make task", "d", "delete",
			"y", "copy", "/", "filter", "1 2 3", "views", "P", "projects")
	}
	return m.footerKeys(append(keys, "?", "help", "q", "quit")...)
}

// doneWord is what D does in the list.
func (m *model) doneWord() string {
	if m.hideDone {
		return "show done"
	}
	return "hide done"
}

// archiveWord is what a does in the current view.
func (m *model) archiveWord() string {
	if m.showArchived {
		return "restore"
	}
	return "archive"
}

// recordFooterZones makes the single keys in the footer clickable.
func (m *model) recordFooterZones(y int, footer string) {
	plain := ansi.Strip(footer)
	x := 1
	for _, part := range strings.Split(plain, "  ") {
		k, _, _ := strings.Cut(part, " ")
		switch k {
		case "enter", "esc", "tab", "?", "q", "n", "o", "/", "A", "C", "D", "P", "s", "p", "#", "a", "i", "y", "e", "d", "R", "t", "N":
			m.onKey(rect{x, y, lipgloss.Width(part), 1}, k)
		case "ctrl-s", "ctrl-g", "ctrl-r":
			m.onKey(rect{x, y, lipgloss.Width(part), 1}, strings.Replace(k, "-", "+", 1))
		}
		x += lipgloss.Width(part) + 2
	}
}
