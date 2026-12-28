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

package pages

// The steps of a dialog that is not as wide in each of them (docs/en/dev/design-system.md#motion): a dialog is as wide as what it
// holds, so the step that asks for a field is as wide as the field and the step that only reads is as wide as its buttons, and a
// dialog that goes from one to the other jumped. The room that holds the steps (StepRoom) takes the width that the dialog has as
// the step changes and goes on to the width that the new step needs on the default spatial spring; the buttons that change with
// the step swap as the rows of a list do (Crossfade). Both are the desktop's and the phone's alike.

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// unbounded is the room that a measure of what an element asks for is given: more than any window has.
const unbounded = 1e30

// StepRoom holds the view of the steps of a dialog (the view that kit.SwitchView makes, which build returns), and has the dialog
// follow the width that each step needs. It is the content of the dialog: it fills the height that the dialog gives it, as the
// view would, and, while a step arrives, is as wide as the dialog is on the spring that carries it from the width that it had to
// the width that the new step needs: the view is cut at its sides, so that a step that is wider than the room that it has is
// laid out at that room, and its text goes on lines as it grows.
//
//   - step says which step is shown, and the room follows it: a step that is shown as the room is made does not move it.
//   - limit is the widest that a step may be, the width of the content of the dialog (kit.DialogContentWidth).
//   - under is the width that what stands under the content, the buttons of the step, asks for: the content is as wide as the
//     buttons, which the dialog is as wide as, at the least. The page measures its buttons (RowWidth), those of the step that is
//     shown, since the ones that go are still there while they collapse.
//
// The width that the step needs is measured once, in the frame after the one that makes the view of the step, when the view is
// there: the room has a width of its own from then until the spring is at rest, and none after, so that the dialog follows its
// content again as the window or the language changes. Nothing runs while the dialog is at rest, and with less motion
// (kit.Theme.ReducedMotion, or the desktop asking for it) the room has no width of its own at any time: the dialog is as wide as
// the step at once.
//
// A dialog that narrows does not go below the width that the new step needs, as a spring that goes past its end would have it:
// the lines of the step, which fit it by a few dp, would go on two lines for the frames that it is narrower, and come back to
// one as it settles. A dialog that widens goes past its end by the little that the spring does, which moves no line, but not past
// the widest that a step may be.
func StepRoom(k kit.Ctx, step func() bool, limit, under func() float32, build func() ui.Element) ui.Element {
	width := ui.NewAnimated(0, ui.Animation{})
	moving := ui.NewSignal(false)
	// floor is the narrowest that the room goes while it moves: the width that the new step needs where the room narrows to it,
	// and none where it widens. ceiling is the widest.
	var floor, ceiling float32
	room := ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinHeight(0), s.Width(func() s.Length {
		if !moving.Get() {
			return s.Auto
		}
		return s.Px(min(max(width.Get(), floor), ceiling))
	}))
	var view ui.Element
	room.Children(func() { view = build() })
	shown := false
	ui.Watch(step, func(_, _ bool) {
		// The step that the room is made with does not move it.
		if !shown {
			shown = true
			return
		}
		theme := k.Env.Theme()
		if theme.Still(ui.Current().Preferences().ReduceMotion) {
			return
		}
		// What the dialog is as wide as now: the last frame laid it out, and the view of the new step is not laid out yet.
		from := room.LayoutBounds().W
		if from <= 0 {
			return
		}
		width.Jump(from)
		floor, ceiling = 0, max(limit(), from)
		moving.Set(true)
		ui.OnFrame(func(ui.Frame) bool {
			content, _ := view.MeasureWithin(unbounded, unbounded)
			to := min(max(content, under()), limit())
			if to < from {
				floor = to
			}
			width.Animate(to, ui.Untrack(k.Env.Theme).Motion.DefaultSpatial.Anim())
			if width.Peek() == to {
				moving.Set(false)
			}
			return false
		})
	})
	// The room is as wide as its content again once the spring is at rest.
	ui.Watch(width.Settled, func(settled, _ bool) {
		if settled && moving.Peek() {
			moving.Set(false)
		}
	})
	return room
}

// RowWidth is the width that the elements take side by side, gap dp apart: the width of a row of buttons that the dialog is as
// wide as. An element that is not there (not made yet, or gone) takes none, and no gap.
func RowWidth(gap float32, elements ...ui.Element) float32 {
	var total float32
	for _, el := range elements {
		w, _ := el.MeasureWithin(unbounded, unbounded)
		if w <= 0 {
			continue
		}
		if total > 0 {
			total += gap
		}
		total += w
	}
	return total
}

// Crossfade is the style of a control that takes the place of another, or of none, as a dialog changes its step: the room that it
// takes grows from nothing as it comes and collapses to nothing as it goes while it fades, on the default spatial spring, so that
// the buttons that change with the step are not there at once, and those that stay do not jump. Give it, in the builder of what
// shows the control (ui.Show, ui.DynamicOn), to the element that is made for it, which is gone, with the room that it took, once
// it has faded out. Where the theme moves nothing (kit.Theme.ReducedMotion), or the desktop asks for less motion, it comes and goes
// at once.
func Crossfade(k kit.Ctx) s.Attr {
	return s.Dynamic(func() s.Attr {
		theme := k.Env.Theme()
		if theme.ReducedMotion {
			return ui.Animate(nil)
		}
		gone := s.Of(s.Collapse(true), s.Opacity(0))
		return s.Of(
			s.Enter(gone), s.Exit(gone),
			ui.Animate(&ui.Transition{Pose: true, Opacity: true, Animation: theme.Motion.DefaultSpatial.Anim()}),
		)
	})
}
