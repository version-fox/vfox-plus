// Copyright 2026 Han Li and contributors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//   http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package kit

import (
	"slices"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A snack bar stays above what the window shows at its bottom, as high as the window
// says, and above the navigation bar of a narrow window in any case.
func TestASnackbarStaysAboveWhatIsAtTheBottomOfTheWindow(t *testing.T) {
	h := newTested(t, 400, 600, func(Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill))
	})
	bottomOf := func() float32 {
		t.Helper()
		h.env.ShowSnackbar(Snack{Text: "Saved", Persist: true})
		h.tester.Frame()
		h.tester.Advance(time.Second)
		box, ok := h.tester.Find("Saved")
		if !ok {
			t.Fatalf("no snack bar; there is %q", h.tester.Texts())
		}
		return 600 - (box.Y + box.H)
	}
	h.env.Compact.Set(true)
	plain := bottomOf()
	h.env.SnackbarRoom.Set(200)
	if above := bottomOf(); above < 208 {
		t.Errorf("the snack bar is %v dp above the bottom, want more than the room of 200", above)
	}
	h.env.SnackbarRoom.Set(20)
	if above := bottomOf(); above != plain {
		t.Errorf("a room lower than the navigation bar moves the snack bar from %v to %v", plain, above)
	}
}

// A snack bar that offers an action, or stays until it is dismissed, is what the person may still need: what comes after
// it stacks over it instead of taking its place. One that only says something gives way, as does one of the group of the
// new one, and no more than three show, as many as the toolkit shows.
func TestASnackbarWithAnActionIsNotPushedOutByTheNextOne(t *testing.T) {
	h := newTested(t, 400, 600, func(Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill))
	})
	show := func(sn Snack) {
		t.Helper()
		h.env.ShowSnackbar(sn)
		h.tester.Frame()
		h.tester.Advance(time.Second)
	}
	shows := func(want ...string) {
		t.Helper()
		for _, text := range want {
			if !h.tester.HasText(text) {
				t.Errorf("%q is not shown: %q", text, h.tester.Texts())
			}
		}
	}
	gone := func(want ...string) {
		t.Helper()
		for _, text := range want {
			if h.tester.HasText(text) {
				t.Errorf("%q is still shown: %q", text, h.tester.Texts())
			}
		}
	}
	show(Snack{Text: "Install failed", Persist: true, Closable: true, CloseLabel: "Dismiss"})
	show(Snack{Text: "Removed my-app", Action: "Undo", OnAction: func() {}})
	show(Snack{Text: "Copied"})
	shows("Install failed", "Removed my-app", "Copied")
	// A plain one gives way to the next.
	show(Snack{Text: "Saved"})
	shows("Install failed", "Removed my-app", "Saved")
	gone("Copied")
	// Of a group, the newest takes the place of the one before it.
	show(Snack{Text: "Marked one", Action: "Undo", OnAction: func() {}, Group: "marks"})
	show(Snack{Text: "Marked two", Action: "Undo", OnAction: func() {}, Group: "marks"})
	shows("Marked two")
	gone("Marked one", "Saved")
	// No more than three are kept: the oldest of those that go by themselves goes, and the failure that stays is kept.
	show(Snack{Text: "Removed other", Action: "Undo", OnAction: func() {}})
	shows("Install failed", "Marked two", "Removed other")
	gone("Removed my-app")
}

// Past three, the oldest snack bar that goes by itself, one that offers an action or is kept, gives way first; one that stays
// until it is dismissed only where all the others do; and the one that comes always shows.
func TestPastThreeTheSnackbarsThatGoByThemselvesGiveWayFirst(t *testing.T) {
	h := newTested(t, 400, 600, func(Ctx) { ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)) })
	h.tester.UseScreenReader()
	stays := func(text string) Snack {
		return Snack{Text: text, Persist: true, Closable: true, CloseLabel: "Dismiss"}
	}
	undo := func(text string) Snack { return Snack{Text: text, Action: "Undo", OnAction: func() {}} }
	show := func(sn Snack, want ...string) {
		t.Helper()
		h.env.ShowSnackbar(sn)
		h.tester.Frame()
		h.tester.Advance(time.Second)
		if got := snackNames(h); !slices.Equal(got, want) {
			t.Errorf("after %q the bars are %q, want %q", sn.Text, got, want)
		}
	}
	show(stays("Failed a"), "Failed a")
	show(undo("Removed b"), "Failed a", "Removed b")
	show(Snack{Text: "Not saved", Keep: true}, "Failed a", "Removed b", "Not saved")
	// Not the older one that stays, but the oldest of those that go by themselves, with an action or kept.
	show(stays("Failed c"), "Failed a", "Not saved", "Failed c")
	show(undo("Removed d"), "Failed a", "Failed c", "Removed d")
	show(stays("Failed e"), "Failed a", "Failed c", "Failed e")
	// Where all the others stay, the oldest of them goes: the new one shows, also one that goes by itself.
	show(undo("Removed f"), "Failed c", "Failed e", "Removed f")
	show(undo("Removed g"), "Failed c", "Failed e", "Removed g")
	show(stays("Failed h"), "Failed c", "Failed e", "Failed h")
	show(Snack{Text: "Copied"}, "Failed e", "Failed h", "Copied")
}

// A snack bar that has to be seen, such as one that says why nothing was undone, is not pushed out by what comes after it,
// and stays as long as one that offers an action; one of its group takes its place all the same.
func TestASnackbarThatHasToBeSeenIsNotPushedOut(t *testing.T) {
	h := newTested(t, 400, 600, func(Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill))
	})
	show := func(sn Snack) {
		t.Helper()
		h.env.ShowSnackbar(sn)
		h.tester.Frame()
		h.tester.Advance(time.Second)
	}
	show(Snack{Text: "Not undone", Keep: true})
	show(Snack{Text: "maven@3.9.1 installed"})
	for _, text := range []string{"Not undone", "maven@3.9.1 installed"} {
		if !h.tester.HasText(text) {
			t.Errorf("%q is not shown: %q", text, h.tester.Texts())
		}
	}
	// Longer than a snack bar that only says something is shown.
	h.tester.Advance(3 * time.Second)
	if !h.tester.HasText("Not undone") {
		t.Errorf("it went as soon as a plain one does: %q", h.tester.Texts())
	}
	show(Snack{Text: "Marked one", Keep: true, Group: "marks"})
	show(Snack{Text: "Marked two", Group: "marks"})
	if h.tester.HasText("Marked one") {
		t.Errorf("one of its group did not take its place: %q", h.tester.Texts())
	}
}

// snackNames are the names that assistive technology reads of the snack bars of the window.
func snackNames(h *tested) []string {
	var names []string
	for _, node := range h.tester.Access().Nodes {
		if node.Role == ui.RoleStatus {
			names = append(names, node.Label)
		}
	}
	return names
}

// A snack bar that knows where what it is about was done (Snack.Where) says that before its words while another place shows,
// and takes it away as that one shows again: in the words, in the name that assistive technology reads of the bar, and in what
// it is told as the bar comes. Once it has settled, it draws no frame for it.
func TestASnackbarSaysWhereItWasDoneWhileAnotherPlaceShows(t *testing.T) {
	where := ui.NewSignal("Ubuntu")
	h := newTested(t, 400, 600, func(Ctx) { ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)) })
	h.tester.UseScreenReader()
	h.env.ShowSnackbar(Snack{Text: "Removed api", Action: "Undo", Where: where.Get})
	h.tester.Advance(time.Second)
	says := func(want string) {
		t.Helper()
		if !h.tester.HasExactText(want) {
			t.Errorf("the bar does not say %q: %q", want, h.tester.Texts())
		}
		if got := snackNames(h); !slices.Equal(got, []string{want}) {
			t.Errorf("assistive technology reads the bar as %q, want %q", got, want)
		}
	}
	says("Ubuntu: Removed api")
	if told := h.tester.Announcements(); !slices.Contains(told, "Ubuntu: Removed api") {
		t.Errorf("a screen reader was told %q as the bar came", told)
	}
	where.Set("")
	h.tester.Advance(time.Second)
	says("Removed api")
	where.Set("Ubuntu")
	h.tester.Advance(time.Second)
	says("Ubuntu: Removed api")
	frames := h.tester.Stats().Frames
	h.tester.Advance(2 * time.Second)
	if drawn := h.tester.Stats().Frames - frames; drawn != 0 {
		t.Errorf("%d frames drawn once the bar had its name", drawn)
	}
}

// Snack bars with the same words from two places are two, which the name of one tells apart; the same words of one place are
// one, the newer in the place of the older.
func TestSnackbarsOfTwoPlacesDoNotReplaceOneAnother(t *testing.T) {
	h := newTested(t, 400, 600, func(Ctx) { ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)) })
	here := func() string { return "" }
	there := func() string { return "Ubuntu" }
	show := func(where func() string) {
		h.env.ShowSnackbar(Snack{Text: "Not undone", Persist: true, Where: where})
		h.tester.Advance(time.Second)
	}
	show(here)
	show(there)
	if got, want := snackNames(h), []string{"Not undone", "Ubuntu: Not undone"}; !slices.Equal(got, want) {
		t.Errorf("the bars are %q, want %q", got, want)
	}
	show(there)
	if got, want := snackNames(h), []string{"Not undone", "Ubuntu: Not undone"}; !slices.Equal(got, want) {
		t.Errorf("the bars are %q after the same words of the second place again, want %q", got, want)
	}
}
