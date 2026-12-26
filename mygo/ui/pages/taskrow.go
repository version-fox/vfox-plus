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

// What a row of the list of the tasks does as its task comes, ends and fails (docs/en/dev/design-system.md#the-tasks-and-the-dock), in the desktop
// application and in the phone app alike:
//
//   - a row that comes after the list was shown rises into its place and fades in, on the default spatial spring (Live), while the rows below it glide down
//     to give way to it, on the same spring, and glide up where a row goes (RowGlide);
//   - what shows how far a task has come stays for a moment after the task ended, its mark ringing the check, and then folds away (Linger);
//   - the row of a task that fails shakes once, a few kicks of the fast spatial spring that die out (Live, RowShakeKicks), as the tile of a project that
//     misses tools does.
//
// With less motion the row is in its place, what shows how far the task has come goes at once, and nothing shakes.

import (
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// RowRise is how far below its place a row of a task rises from as it comes, in dp, and RowScale how large it is as it begins, as a share of its size.
const (
	RowRise  = 12
	RowScale = 0.96
	// RowShake is how far the row of a task that failed is pulled to the side by the first kick of its shake, in dp.
	RowShake = 3
	// RowShakeStep is how long each kick of the shake lasts before the next one.
	RowShakeStep = 70 * time.Millisecond
)

// RowShakeKicks are the targets of the shake of the row of a task that failed, in shares of RowShake, one for each RowShakeStep: the row is pulled to one side, to
// the other, back a little less each time, and comes to rest at 0. Each is a new target of the fast spatial spring, which alone overshoots too little (9 %) to be
// seen shake. They are the numbers of the shake of the tile of a project that misses tools, which the rows keep to themselves, so that the page of the
// projects can change its own.
var RowShakeKicks = [...]float32{1, -0.8, 0.5, -0.25, 0}

// Linger follows active, and keeps it true for hold after it turned false: what shows how far a task has come is there while the task ends, and goes after. It
// is false from the start for what was never active. With less motion it is active itself. A timer runs for hold only, and none at rest.
func Linger(k kit.Ctx, active func() bool, hold time.Duration) func() bool {
	if taskStill(k) {
		return active
	}
	c := ui.Current()
	on := ui.NewSignal(ui.Untrack(active))
	var cancel func()
	ui.Watch(active, func(now, _ bool) {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		if now {
			on.Set(true)
			return
		}
		cancel = c.After(hold, func() {
			cancel = nil
			on.Set(false)
		})
	})
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	return on.Get
}

// Live gives row, the row of a task, what it does as its task comes and fails: where arrives says that the task was queued after the list was shown, the row
// is made small and clear a little below its place, and goes to its place on the default spatial spring, which overshoots a little so that it settles, while
// it fades in on the default effects spring; and as failed turns true the row shakes once: the first kick pulls it RowShake dp to one side, the next to the
// other, each a new target of the fast spatial spring, a little less each time (RowShakeKicks), and it comes to rest. A row that is made failed does not
// shake. Where the page knows the control that queued the task, the row leaves it as the rows of the projects do (Rows); the pages do not, and the row rises
// from below. The element is given one live pose and one live opacity, which are all that mygo takes of an element. With less motion the row is in its place and
// does not shake.
func Live(k kit.Ctx, row ui.Element, arrives bool, failed func() bool) {
	if taskStill(k) {
		return
	}
	theme := ui.Untrack(k.Theme)
	x := ui.NewAnimated(0, ui.Smooth)
	y, scale, fade := ui.NewAnimated(0, ui.Smooth), ui.NewAnimated(1, ui.Smooth), ui.NewAnimated(1, ui.Smooth)
	if arrives {
		y.Jump(RowRise)
		scale.Jump(RowScale)
		fade.Jump(0)
		row.Style(ui.LiveOpacity(fade))
	}
	row.Style(ui.LivePose(ui.AnimatedPose{X: x, Y: y, Scale: scale}))
	var (
		elapsed time.Duration
		at      = -1
		kicking bool
		coming  = arrives
	)
	loop := ui.OnFrame(func(f ui.Frame) bool {
		if coming {
			// It sets off in the frame after the one that shows it where it starts.
			coming = false
			up, grow, in := theme.Motion.DefaultSpatial.RiseAnim(), theme.Motion.DefaultSpatial.Anim(), theme.Motion.DefaultEffects.Anim()
			y.Animate(0, up)
			scale.Animate(1, grow)
			fade.Animate(1, in)
		}
		if !kicking {
			return false
		}
		elapsed += f.Delta
		step := int(elapsed / RowShakeStep)
		if step == at {
			return true
		}
		at = step
		kick := float32(0)
		if step < len(RowShakeKicks) {
			kick = RowShakeKicks[step]
		}
		x.Animate(kick*RowShake, theme.Motion.FastSpatial.Anim())
		if step >= len(RowShakeKicks)-1 {
			kicking = false
			return false
		}
		return true
	})
	ui.Watch(failed, func(now, was bool) {
		if now && !was {
			elapsed, at, kicking = 0, -1, true
			loop.Start()
		}
	})
}

// RowGlide is the animation with which the rows of the list of the tasks glide to their places as the tasks change, for the list's MoveAnimation
// (`ui.List(...).MoveAnimation(pages.RowGlide(k))`): the rows below a row that comes slide down to give way to it while it rises into its place and fades in (Live),
// those below a row that goes slide up into the room that it leaves, and a row that moves in the order, as a task begins or ends, glides to its new place. They
// glide on the default spatial spring, which goes a little past the place and settles, as the rise of a row does, so that the row that comes and the rows that give
// way to it move as one thing.
//
// The rows of a virtual list cannot take room as they grow in (kit.CollapseRoom does nothing in it), which is how the rows of the lists of the projects give way;
// this is what the engine's own list does instead: a row in view whose place changed because the items changed shows where it showed and goes on from there, as a
// pose, which is drawn without a layer, so that the glide costs no memory, and no frame follows once the rows are in their places. A row that is made as the
// items change is not given the glide of its neighbours: it is the row that comes, whose own rise is Live's.
//
// It is not a Position transition of each row, which is what comes to mind first: the list places its rows on every layout, and the engine glides every
// placement of an element with a Position transition, a scroll too, so that the rows trail the wheel for some eight frames. The glide of the list follows a change of
// its items alone, and a scroll is not animated. Where the window asks for less motion the engine puts the rows in their places at once, and the setting of the
// application is one way that the window is asked (kit.Env.Window tells it to the engine), so that nothing of the theme is read here but the spring. The one
// place that says which spring the rows of the tasks glide on is this, in the desktop application and in the phone app alike.
func RowGlide(k kit.Ctx) ui.Animation {
	return ui.Untrack(k.Theme).Motion.DefaultSpatial.RiseAnim()
}
