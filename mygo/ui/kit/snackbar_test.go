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
// new one, and the toolkit shows three at most.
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
	// No more than three are kept: the oldest goes.
	show(Snack{Text: "Removed other", Action: "Undo", OnAction: func() {}})
	shows("Removed my-app", "Marked two", "Removed other")
	gone("Install failed")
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
