package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestPinTogglesSettingAndSidebar(t *testing.T) {
	f, _ := newFixture(t)
	f.keys("p")
	if !f.m.store.Settings.PinFocus || f.saves != 1 {
		t.Fatalf("pin = %v, saves = %d", f.m.store.Settings.PinFocus, f.saves)
	}
	for _, it := range f.m.sidebarItems() {
		if it.kind == itemFocus {
			t.Fatal("pinned Focus still listed in the sidebar")
		}
	}
	if f.m.pane != paneSidebar || !strings.HasPrefix(f.side(), "list:") {
		t.Fatalf("pane %v side %q", f.m.pane, f.side())
	}
	f.keys("p")
	if f.m.store.Settings.PinFocus || f.m.sidebarItems()[0].kind != itemFocus {
		t.Fatal("unpin did not restore the sidebar entry")
	}
}

func TestPinWhileViewingFocusKeepsFocusActive(t *testing.T) {
	f, ids := newFixture(t)
	f.star(ids["reply"])
	f.openFocus()
	f.keys("p")
	if f.m.pane != paneFocus || !f.m.inFocus() {
		t.Fatalf("pane = %v after pinning from Focus", f.m.pane)
	}
	f.keys("p")
	if f.m.pane != paneTasks || f.side() != keyFocus {
		t.Fatalf("unpin: pane %v side %q", f.m.pane, f.side())
	}
}

func TestFocusPaneKeysAndReturn(t *testing.T) {
	f, ids := newFixture(t)
	f.star(ids["changelog"], ids["reply"])
	f.keys("tab", "down") // in Work, on changelog
	before := f.task()
	f.keys("F") // pins and enters the panel
	if !f.m.pinned() || f.m.pane != paneFocus {
		t.Fatalf("F: pinned %v pane %v", f.m.pinned(), f.m.pane)
	}
	f.keys("down", "d")
	if loc, _ := f.m.store.FindTask(ids["reply"]); !loc.Task.Done {
		t.Fatal("d in the Focus panel did not complete the task")
	}
	f.keys("esc")
	if f.m.pane != paneTasks || f.task() != before {
		t.Fatalf("esc: pane %v task %q, want tasks / %q", f.m.pane, f.task(), before)
	}
	f.keys("F", "F")
	if f.m.pane != paneTasks {
		t.Fatalf("F twice: pane %v", f.m.pane)
	}
	f.keys("F", "up", "enter") // jump keeps the panel on screen
	if f.m.pane != paneTasks || f.task() != ids["changelog"] || !f.m.pinned() {
		t.Fatalf("jump: pane %v task %q", f.m.pane, f.task())
	}
}

func TestPinnedEditDrawsOneInput(t *testing.T) {
	f, ids := newFixture(t)
	f.star(ids["reply"])
	f.keys("tab", "F", "e", "X") // Work list is visible next to the panel
	v := ansi.Strip(f.m.View())
	if n := strings.Count(v, "Reply to SamX"); n != 1 {
		t.Fatalf("edit input drawn %d times:\n%s", n, v)
	}
	f.send(tea.KeyMsg{Type: tea.KeyEnter})
	if loc, _ := f.m.store.FindTask(ids["reply"]); loc.Task.Text != "Reply to SamX" {
		t.Fatalf("text = %q", loc.Task.Text)
	}
}

func TestPinnedLayouts(t *testing.T) {
	for _, tc := range []struct {
		w, h  int
		right bool
	}{{130, 30, true}, {90, 30, false}} {
		f := renderFixture(t, tc.w, tc.h, "p")
		l := f.m.layout()
		if l.focusRight != tc.right || l.focusH == 0 {
			t.Errorf("%dx%d: %+v", tc.w, tc.h, l)
		}
		v := ansi.Strip(f.m.View())
		for _, want := range []string{"★ FOCUS · Thu 26 Nov", "Write changelog · Work › Ship v2", "Work", "Ship v2"} {
			if !strings.Contains(v, want) {
				t.Errorf("%dx%d: missing %q:\n%s", tc.w, tc.h, want, v)
			}
		}
		if tc.right {
			continue
		}
		lines := strings.Split(v, "\n")
		if !strings.Contains(lines[1], "FOCUS") {
			t.Errorf("stacked: Focus is not on top:\n%s", v)
		}
	}
}

func TestPinnedNoLists(t *testing.T) {
	f, _ := newFixture(t)
	f.m.store.Settings.PinFocus = true
	f.m.store.Lists = nil
	f.m = f.m.settle()
	f.keys("down", "tab", "a", "d")
	if v := ansi.Strip(f.m.View()); !strings.Contains(v, "No lists yet") {
		t.Fatalf("view:\n%s", v)
	}
}

func TestFocusPositionSetting(t *testing.T) {
	f := renderFixture(t, 130, 30, "p")
	if !f.m.layout().focusRight {
		t.Fatal("auto at 130 columns should be side")
	}
	f.keys("P")
	if f.m.store.Settings.FocusPosition != "top" || f.m.layout().focusRight {
		t.Fatalf("P from side: pos %q", f.m.store.Settings.FocusPosition)
	}
	if v := ansi.Strip(f.m.View()); !strings.Contains(strings.Split(v, "\n")[1], "FOCUS") {
		t.Fatalf("top placement not drawn on top:\n%s", v)
	}
	f.keys("P")
	if f.m.store.Settings.FocusPosition != "side" || !f.m.layout().focusRight {
		t.Fatal("P from top should go back to side")
	}

	// Side is honoured below the automatic threshold, down to minSideW.
	f.send(tea.WindowSizeMsg{Width: 90, Height: 30})
	if !f.m.layout().focusRight {
		t.Fatal("side position ignored at 90 columns")
	}
	f.send(tea.WindowSizeMsg{Width: 70, Height: 30})
	if f.m.layout().focusRight || f.m.layout().focusH == 0 {
		t.Fatal("side position should fall back to top when too narrow")
	}

	// P while unpinned pins as well.
	g := renderFixture(t, 130, 30, "P")
	if !g.m.pinned() || g.m.store.Settings.FocusPosition != "top" {
		t.Fatalf("P unpinned: pinned %v pos %q", g.m.pinned(), g.m.store.Settings.FocusPosition)
	}
	g = renderFixture(t, 60, 20, "p", "P")
	if !strings.Contains(g.m.status, "wider") {
		t.Fatalf("status = %q", g.m.status)
	}
}
