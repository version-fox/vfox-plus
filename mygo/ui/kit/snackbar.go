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
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Snack is a message in a snack bar.
type Snack struct {
	// Text is the message.
	Text string
	// Action is the label of a button next to the message, if any.
	Action string
	// OnAction runs when the action button is pressed.
	OnAction func()
	// Persist keeps the snack bar until the user dismisses it; otherwise it goes
	// after four seconds.
	Persist bool
	// Keep says that the message has to be seen, as why nothing was undone: it stays as long as one that offers an action,
	// and is not pushed out by what comes after it.
	Keep bool
	// Closable adds a button that dismisses the snack bar.
	Closable bool
	// CloseLabel names the close button.
	CloseLabel string
	// Group names the snack bars that take the place of one another, such as the marks of the notices, of which the last is
	// the one that can be undone. Without one, a snack bar that offers an action, that is kept, or that stays until it is
	// dismissed is replaced by no other.
	Group string
	// Kind names what the snack bar is about, such as how a task ended, for DismissSnackbars to take back once the page
	// says it; empty for none.
	Kind string
	// Where names the place that the message is about, such as an environment, while the pages show another one, and is empty
	// while they show that one. It stands before the words, as in "Ubuntu: Removed api", also in what assistive technology
	// reads of the bar, and is followed, so that it comes and goes as the pages move. Nil for a message of no place.
	Where func() string
}

// said is what the message says now: its words, after the name of the place that it is about while another one shows.
func (sn Snack) said() string {
	if sn.Where != nil {
		if where := sn.Where(); where != "" {
			return where + ": " + sn.Text
		}
	}
	return sn.Text
}

// snacksShown is how many snack bars show at once, as the toolkit does: the newest.
const snacksShown = 3

// actionTimeout is how long a snack bar that offers an action stays, longer than one that only says something, which the
// toolkit shows for 4 seconds: what it offers, such as an undo, is read and decided on.
const actionTimeout = 8 * time.Second

// ShowSnackbar shows a snack bar. One that only says something gives way to the next, as does one of its group, or one
// that says the same and offers nothing; one that offers an action, such as an undo, one that is kept (Keep), or one that
// stays until it is dismissed, such as a failure, is what the person may still need, and stays, the new one stacked over
// it, three at most. Past three, the oldest of those that go by themselves gives way, and one that stays until it is
// dismissed only where all the others do, so that the new one always shows. It is called on the main thread, as signals are
// written: in a handler, or in what is posted to it. One asked for before the window is made shows as it is made. mygo
// keeps their time (4 seconds, stopped while the pointer or the focus is in one), their stacking and their Escape.
func (e *Env) ShowSnackbar(sn Snack) {
	c := e.ctx
	if c == nil {
		e.pending = append(e.pending, sn)
		return
	}
	e.giveWay(c, sn)
	e.snackCount++
	id := "snack-" + strconv.Itoa(e.snackCount)
	e.snacks[id] = sn
	e.snackOrder = append(e.snackOrder, id)
	timeout := time.Duration(0)
	switch {
	case sn.Persist:
		timeout = -1
	case sn.Action != "" || sn.Keep:
		timeout = actionTimeout
	}
	c.AddToast(ui.Toast{
		ID: id, Title: ui.Untrack(sn.said), Timeout: timeout, Action: sn.Action, OnAction: sn.OnAction,
		OnClose: func() {
			delete(e.snacks, id)
			e.snackOrder = slices.DeleteFunc(e.snackOrder, func(other string) bool { return other == id })
		},
	})
}

// DismissSnackbars closes the snack bars of kind, as once the page shows what they say. It is called on the main
// thread, as ShowSnackbar is.
func (e *Env) DismissSnackbars(kind string) {
	c := e.ctx
	if c == nil {
		e.pending = slices.DeleteFunc(e.pending, func(sn Snack) bool { return sn.Kind == kind })
		return
	}
	for _, id := range slices.Clone(e.snackOrder) {
		if e.snacks[id].Kind == kind {
			c.CloseToast(id)
		}
	}
}

// giveWay closes the snack bars that sn takes the place of, and, where there would be more than show at once, the oldest of
// those that go by themselves, or the oldest where all of them stay until they are dismissed.
func (e *Env) giveWay(c *ui.Context, sn Snack) {
	var kept []string
	for _, id := range slices.Clone(e.snackOrder) {
		old := e.snacks[id]
		// The words of two places are two messages, which their names tell apart.
		same := old.Action == "" && ui.Untrack(old.said) == ui.Untrack(sn.said)
		if sn.Group != "" && old.Group == sn.Group || old.Action == "" && !old.Persist && !old.Keep || same {
			c.CloseToast(id)
			continue
		}
		kept = append(kept, id)
	}
	for len(kept) >= snacksShown {
		at := max(slices.IndexFunc(kept, func(id string) bool { return !e.snacks[id].Persist }), 0)
		c.CloseToast(kept[at])
		kept = slices.Delete(kept, at, at+1)
	}
}

// snackPulse is the scale of the action of a snack bar that is being made, which pulses once: it swells to PulseScale PulseDelay
// after the bar came, and goes back PulseHold later, each on the fast spatial spring, which gives a little. It is nil where nothing
// moves (Theme.Still). The timers go with the bar.
func (e *Env) snackPulse() *ui.Animated {
	c := ui.Current()
	if e.theme.Peek().Still(ui.Untrack(func() bool { return c.Preferences().ReduceMotion })) {
		return nil
	}
	pulse := ui.NewAnimated(1, ui.Animation{})
	var back func()
	forth := c.After(PulseDelay, func() {
		pulse.Animate(PulseScale, e.theme.Peek().Motion.FastSpatial.Anim())
		back = c.After(PulseHold, func() { pulse.Animate(1, e.theme.Peek().Motion.FastSpatial.Anim()) })
	})
	ui.OnCleanup(func() {
		forth()
		if back != nil {
			back()
		}
	})
	return pulse
}

// snackbarsView shows the snack bars, above everything else: at the bottom of the window, above the navigation bar, the
// dock of the tasks and what else the window shows there (Compact, Dock, SnackbarRoom), and the bars of the system.
func (e *Env) snackbarsView() {
	k := Ctx{Env: e}
	cs := k.Colors()
	c := ui.Current()
	size, safe := c.Size(), c.SafeArea()
	// A snack bar is as wide as the window leaves it, up to 480 dp.
	width := func() float32 { return min(480, size.Get().Width-32) }
	ui.ToastViewportBase(func(viewport ui.Element) {
		// The viewport is where the snack bars are, and no larger: what is beside them and above them takes the pointer.
		viewport.Style(s.Position(s.Absolute), s.Align(s.Center), s.Gap(8), s.Width(width),
			s.Left(func() float32 {
				in := safe.Get()
				room := size.Get().Width - in.Left - in.Right
				return in.Left + (room-width())/2
			}),
			s.Bottom(func() float32 {
				// The viewport is over the window, whose edges the bars, the cutout and the keyboard of a phone cover: the
				// navigation bar and what else the window shows at its bottom stand above them.
				bottom := 16 + e.Dock.Get() + safe.Get().Bottom
				if e.Compact.Get() {
					bottom += barHeight(e.theme.Get())
				}
				if room := e.SnackbarRoom.Get(); room > 0 {
					// Measured from the bottom of the window.
					bottom = max(bottom, room+8)
				}
				return bottom
			}))
	}, func(t ui.ToastParts) {
		sn := e.snacks[t.ID]
		// Assistive technology reads the bar by what it says now, as the pages move.
		t.Root.Label(sn.said)
		t.Root.Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(6, 8, 6, 16), s.Radius(CornerMedium),
			k.Background(cs.InverseSurface), s.MinHeight(48), s.MaxWidth(480), k.Elevation(3),
			s.MinWidth(width))
		// The bar rises from below the edge of the window, on a spring that gives a little, so that it settles, and goes back
		// down as it closes: a move of its pose, which draws no layer, in every theme (where the theme or the desktop moves
		// nothing it is in its place at once).
		t.Root.Style(s.Dynamic(func() s.Attr {
			theme := e.theme.Get()
			if theme.ReducedMotion {
				return s.Of()
			}
			return s.Of(s.Enter(s.Y(SnackRise)), s.Exit(s.Y(SnackRise)), transition(theme, FastSpatial, ui.Transition{Pose: true}))
		}))
		paints(k, t.Root, nil, func(*ui.Painter, ui.Rect) { e.PaintsAgain() }, nil)
		// What vfox says of a failure names paths and files, which are one word
		// each and break where the bar is narrow.
		Label(k, sn.said, Type(BodyMedium), cs.InverseOnSurface, Breakable()).Style(s.Grow(1), s.Shrink(1))
		if t.Action != "" {
			action := t.ActionButton()
			action.Style(s.Height(40), s.PaddingX(12), s.Radius(CornerFull), s.Justify(s.Center), k.TextColor(cs.InversePrimary))
			// What the bar offers pulses once, a moment after the bar has come.
			if pulse := e.snackPulse(); pulse != nil {
				action.Style(ui.LivePose(ui.AnimatedPose{Scale: pulse}))
			}
			paints(k, action, k.register(action, Node{Role: RoleButton, Name: t.Action, Enabled: true}, liveNode{}), nil, nil)
			action.Children(func() {
				Line(k, t.Action, Type(LabelLarge), cs.InversePrimary)
			})
		}
		if sn.Closable {
			closeButton := t.CloseButton().Label(sn.CloseLabel).
				Style(s.Width(32), s.Height(32), s.Radius(CornerFull), s.Align(s.Center), s.Justify(s.Center), k.TextColor(cs.InverseOnSurface))
			paints(k, closeButton, k.register(closeButton, Node{Role: RoleButton, Name: sn.CloseLabel, Enabled: true}, liveNode{}), nil, nil)
			closeButton.Children(func() {
				Icon(k, "close", 20, cs.InverseOnSurface, 0)
			})
		}
	})
	// The snack bars asked for before the window was made show now, as from a handler.
	if len(e.pending) > 0 {
		ui.OnFrame(func(ui.Frame) bool {
			pending := e.pending
			e.pending = nil
			for _, sn := range pending {
				e.ShowSnackbar(sn)
			}
			return false
		})
	}
}
