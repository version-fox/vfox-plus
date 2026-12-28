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

package screens

// The check that a pairing which worked draws (docs/en/dev/design-system.md#phone-app): the dialog that asked to trust the computer
// does not vanish as the phone is paired, but shows a disc that pops in on the fast spatial spring, which overshoots, and a check
// that draws itself in it on the slow effects spring, which does not (ui.Path.Trim), and closes a moment after the check is whole.
// The check is made of what the dialog said already: no word is added. It moves only while it is drawn: once it is whole the window
// asks for no frame, and the dialog goes on its own spring.

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// The check, in dp: the box that it is drawn in, the radius of its disc at rest and the width of its stroke, and how long it rests, once
// it is whole, before the dialog closes.
const (
	pairCheckSize   = 64
	pairCheckDisc   = 28
	pairCheckStroke = 5
	pairCheckHold   = 180 * time.Millisecond
	// pairCheckDelay is how long after the disc begins to grow the check begins to be drawn.
	pairCheckDelay = 60 * time.Millisecond
)

// pairCheckMark is where the check mark goes: from the end of its short stroke, to the corner, and to the end of its long stroke.
var pairCheckMark = [3][2]float32{{19, 33}, {28, 42}, {45, 23}}

// pairCheckMarkAt is where the corners of the check mark are, in the window, for a box of the check whose top left corner is at
// origin and whose disc is disc times its size at rest (more than 1 where the spring overshoots): the mark grows with the disc.
func pairCheckMarkAt(origin [2]float32, disc float32) [3][2]float32 {
	centre := float32(pairCheckSize) / 2
	var out [3][2]float32
	for i, point := range pairCheckMark {
		out[i] = [2]float32{origin[0] + centre + (point[0]-centre)*disc, origin[1] + centre + (point[1]-centre)*disc}
	}
	return out
}

// pairCheck is the check that the dialog shows once the phone is paired, which calls done a moment after it is whole. It sets off in
// the frame after the one that shows it, so that its first frame is the empty disc; where the theme moves nothing the dialog does not
// make it (pairConfirmSpec closes at once).
func pairCheck(k kit.Ctx, done func()) ui.Element { //nolint:unparam // It gives the box back, as the builders of the toolkit give their element.
	cs := k.Colors()
	theme := ui.Untrack(k.Theme)
	pop := ui.NewAnimated(0, theme.Motion.FastSpatial.Anim())
	drawn := theme.Motion.SlowEffects.Anim()
	drawn.Delay = pairCheckDelay
	mark := ui.NewAnimated(0, drawn)
	el := ui.Box().Style(s.Width(pairCheckSize), s.Height(pairCheckSize), s.NoShrink(true), s.AlignSelf(s.Center))
	// The two paths are kept, and made again in each frame that they move in, which allocates nothing once their storage has grown.
	var disc, check ui.Path
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		th := ui.Untrack(k.Theme)
		grown := max(pop.Peek(), 0)
		disc.Reset().Circle(r.X+r.W/2, r.Y+r.H/2, pairCheckDisc*grown)
		p.FillPath(&disc, cs.Primary.In(th))
		to := min(max(mark.Peek(), 0), 1)
		if to <= 0 {
			return
		}
		at := pairCheckMarkAt([2]float32{r.X, r.Y}, grown)
		check.Reset().MoveTo(at[0][0], at[0][1]).LineTo(at[1][0], at[1][1]).LineTo(at[2][0], at[2][1]).Trim(0, to)
		p.StrokePath(&check, pairCheckStroke*grown, cs.OnPrimary.In(th))
	})
	ui.Effect(func() {
		k.Theme()
		pop.Get()
		mark.Get()
		el.Repaint()
	})
	// It sets off in the frame after the one that shows it where it starts. Once the check is whole it rests for a moment and the
	// dialog closes; a dialog that was closed meanwhile takes the wait away with it.
	ui.OnFrame(func(ui.Frame) bool {
		pop.Set(1)
		mark.Set(1)
		return false
	})
	var cancel func()
	ui.Watch(mark.Settled, func(settled, _ bool) {
		if settled && mark.Peek() > 0.99 && cancel == nil {
			cancel = ui.Current().After(pairCheckHold, done)
		}
	})
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	return el
}
