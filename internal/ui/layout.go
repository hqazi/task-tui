package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/hqazi/task-tui/internal/model"
)

// Layout thresholds, in terminal cells.
const (
	minTwoPaneW   = 40  // below this only the active pane is drawn
	minThreeColW  = 110 // automatic placement puts Focus at the side from here
	minSideW      = 80  // narrowest terminal that fits Focus at the side at all
	minStackedFoc = 4   // smallest pinned Focus panel worth drawing when stacked
	minStackedTsk = 6   // the list below a stacked Focus keeps at least this
)

// layout is the size of every pane for the current terminal and settings.
// A zero focusH means the pinned Focus panel is not drawn on its own.
type layout struct {
	single         bool // one pane at a time (narrow terminal)
	bodyH          int  // height above the hint bar
	sideW          int
	taskW, taskH   int
	focusW, focusH int
	focusRight     bool // pinned Focus is a third column, else stacked on top
}

func (m Model) pinned() bool { return m.store.Settings.PinFocus }

func (m Model) layout() layout {
	l := layout{bodyH: max(m.h-1, 1)}
	l.taskH = l.bodyH
	if m.w < minTwoPaneW {
		l.single = true
		l.sideW, l.taskW = m.w, m.w
		if m.pinned() {
			l.focusW, l.focusH = m.w, l.bodyH
		}
		return l
	}
	l.sideW = min(max(m.w/4, 18), 30)
	rest := m.w - l.sideW
	l.taskW = rest
	if !m.pinned() {
		return l
	}
	if m.focusOnSide() {
		l.focusRight = true
		l.focusW = min(max(rest*2/5, min(34, rest/2)), 56)
		l.taskW = rest - l.focusW
		l.focusH = l.bodyH
		return l
	}
	// Stacked: Focus on top, sized to its content but never more than about
	// 40% of the height, so the list below stays the main thing on screen.
	want := len(m.store.FocusTasks(m.now())) + 3 // title, rows, border
	if want == 3 {
		want = 5 // title, blank, empty message
	}
	fh := min(want, max(l.bodyH*2/5, minStackedFoc))
	fh = max(fh, minStackedFoc)
	if l.bodyH-fh < minStackedTsk {
		return l // too short to stack; the active one of the two is drawn
	}
	l.focusW, l.focusH = rest, fh
	l.taskH = l.bodyH - fh
	return l
}

// focusOnSide reports whether the pinned panel goes in a right-hand column,
// from the saved position and the terminal width. A side position on a
// terminal too narrow for three columns falls back to the top.
func (m Model) focusOnSide() bool {
	switch m.store.Settings.FocusPosition {
	case model.FocusSide:
		return m.w >= minSideW
	case model.FocusTop:
		return false
	}
	return m.w >= minThreeColW
}

// moveFocusPanel flips the pinned panel between the side and the top,
// pinning it first if needed, and saves the choice.
func (m Model) moveFocusPanel() Model {
	if !m.pinned() {
		m = m.togglePin()
	}
	pos := model.FocusSide
	if m.focusOnSide() {
		pos = model.FocusTop
	}
	m.store.Settings.FocusPosition = pos
	m.save()
	if pos == model.FocusSide && m.w < minSideW {
		m.status = "Focus will move to the side when the terminal is wider"
	}
	return m
}

// focusRowsH is the outer height the Focus view is drawn at, pinned or not.
func (m Model) focusRowsH(l layout) int {
	if m.pinned() && l.focusH > 0 {
		return l.focusH
	}
	return l.taskH
}

// renderBody draws every pane above the hint bar.
func (m Model) renderBody() string {
	l := m.layout()
	if l.single {
		switch {
		case m.pane == paneSidebar:
			return m.renderSidebar(m.w, l.bodyH)
		case m.pane == paneFocus:
			return m.renderFocusPane(m.w, l.bodyH)
		}
		return m.renderTasks(m.w, l.bodyH)
	}
	side := m.renderSidebar(l.sideW, l.bodyH)
	switch {
	case !m.pinned():
		return lipgloss.JoinHorizontal(lipgloss.Top, side, m.renderTasks(l.taskW, l.bodyH))
	case l.focusRight:
		return lipgloss.JoinHorizontal(lipgloss.Top, side, m.renderTasks(l.taskW, l.bodyH), m.renderFocusPane(l.focusW, l.bodyH))
	case l.focusH > 0:
		right := lipgloss.JoinVertical(lipgloss.Left, m.renderFocusPane(l.focusW, l.focusH), m.renderTasks(l.taskW, l.taskH))
		return lipgloss.JoinHorizontal(lipgloss.Top, side, right)
	case m.pane == paneFocus:
		return lipgloss.JoinHorizontal(lipgloss.Top, side, m.renderFocusPane(l.taskW, l.bodyH))
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, side, m.renderTasks(l.taskW, l.bodyH))
}

// renderFocusPane draws the pinned Focus panel box of outer size w x h. It
// uses the Focus accent colour so it reads as a separate, always-on panel.
func (m Model) renderFocusPane(w, h int) string {
	inner := max(w-2, 1)
	active := m.pane == paneFocus
	title, box := m.theme.focusTitleIdle, m.theme.paneIdle
	if active {
		title, box = m.theme.focusTitle, m.theme.paneFocus
	}
	lines := m.renderFocus(title, inner, h, active)
	return box.Width(inner).Height(max(h-2, 1)).MaxHeight(h).Render(strings.Join(lines, "\n"))
}

// togglePin pins or unpins Focus, keeping the user looking at the same thing:
// a Focus view open in the task pane becomes the pinned panel, and unpinning
// while in the panel opens Focus in the task pane.
func (m Model) togglePin() Model {
	wasFocus := m.inFocus() && m.pane != paneSidebar
	m.store.Settings.PinFocus = !m.store.Settings.PinFocus
	if m.pinned() {
		if m.sideSel == keyFocus {
			m.sideSel = "" // settle picks the first list
		}
		if wasFocus {
			m.focusBack = paneSidebar
			m.pane = paneFocus
		}
	} else if m.pane == paneFocus {
		m.selectSidebar(keyFocus)
		m.pane = paneTasks
	}
	m.save()
	return m
}

// toggleFocusPane moves the keyboard into the pinned Focus panel, pinning it
// first if needed, or back to where it came from.
func (m Model) toggleFocusPane() Model {
	if m.pane == paneFocus {
		m.pane = m.focusBack
		return m
	}
	if !m.pinned() {
		m = m.togglePin()
	}
	m.focusBack = m.pane
	m.pane = paneFocus
	return m
}
