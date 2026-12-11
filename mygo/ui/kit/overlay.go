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
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// pop is how an element that pops in and out, a dialog or a menu, comes and goes, as Material 3 Expressive has it: it
// grows from a smaller scale to its size on a spatial spring while it fades in, and shrinks back while it fades out. Where
// the processor draws the window (Software), it only fades, and where the theme moves nothing, it is there at once and
// goes at once. Where nothing moves for the desktop's wish either (Theme.Still), an element that goes with the fade of its
// own goes so, at the smaller scale at once, as a dialog did, and one that does not, as a menu, goes at once, as it did.
//
// The fade is a transition of the element's style, which keeps the element on the screen while it goes, and which
// fades the backdrop of a dialog with it: mygo fades it while the desktop asks for less motion too, as it moves nothing.
// The scale is an animated value, which the element takes as it paints (ui.LivePose): mygo takes the pose of a
// transition of a style to its end at once while the desktop asks for less motion, whatever its animation says, and an
// animated value moves then where its spring moves regardless (Theme.MoveRegardless, Spring.Anim). So the element grows
// and shrinks while the desktop asks for less motion where the theme moves regardless, and is at its size at once and
// at the smaller scale as it goes where the theme follows the desktop, as 0.11 had it. The value belongs to what
// outlives the element, the row of a dialog or the owner of a menu, so that it moves while the element goes.
type pop struct {
	env  *Env
	from float32
	pick func(*MotionScheme) Spring
	// fades says that the element fades out as it goes where nothing moves.
	fades bool
	// scale is the scale of the element, which it takes as it paints, and going says that the element goes.
	scale *ui.Animated
	going bool
}

// newPop makes how an element pops in from the scale from, and out to it, on the spring that pick chooses; fades says
// that it fades out as it goes where nothing moves. It is made by what outlives the element.
func newPop(k Ctx, from float32, pick func(*MotionScheme) Spring, fades bool) *pop {
	p := &pop{env: k.Env, from: from, pick: pick, fades: fades}
	p.scale = ui.NewAnimated(p.start(), ui.Animation{})
	return p
}

// in makes el, which has just been made, pop in: it grows from the scale that it comes from to its size, around originX and
// originY, from 0 to 1, of its box, while it fades in, and fades out as it goes (out).
func (p *pop) in(el ui.Element, originX, originY float32) {
	env, pick, c := p.env, p.pick, ui.Current()
	el.Style(s.Origin(originX, originY), ui.LivePose(ui.AnimatedPose{Scale: p.scale}), s.Dynamic(func() s.Attr {
		t := env.theme.Get()
		gone := s.Opacity(0)
		if !p.fades && t.Still(c.Preferences().ReduceMotion) {
			return s.Of(s.Enter(gone), transition(t, pick, ui.Transition{Opacity: true}))
		}
		return s.Of(s.Enter(gone), s.Exit(gone), transition(t, pick, ui.Transition{Opacity: true}))
	}))
	// It sets off in the frame after the one that makes it, from where it comes from, unless it goes before.
	p.going = false
	ui.OnFrame(func(ui.Frame) bool {
		if !p.going {
			p.scale.Jump(p.start())
			p.to(1)
		}
		return false
	})
}

// out shrinks the element back to the scale that it came from, as it goes.
func (p *pop) out() {
	p.going = true
	p.to(p.start())
}

// start is the scale that the element comes from and goes to: from where a GPU draws the window, and its size where the
// processor draws it (Env.scaled).
func (p *pop) start() float32 { return ui.Untrack(func() float32 { return p.env.scaled(p.from) }) }

// to moves the scale to target on the spring of the theme, which moves it while the desktop asks for less motion only
// where it moves regardless (Spring.Anim), and at once where the theme moves nothing.
func (p *pop) to(target float32) {
	theme := p.env.theme.Peek()
	if theme.ReducedMotion {
		p.scale.Jump(target)
		return
	}
	p.scale.Animate(target, p.pick(&theme.Motion).Anim())
}

// arrive moves an element that appears from where from puts it, which only moves it, into its place on a spatial spring,
// unless the theme or the desktop says that nothing moves: a view that arrives draws no layer, as a transition would.
func arrive(k Ctx, el ui.Element, from s.Transform) {
	env := k.Env
	theme := env.theme.Peek()
	if theme.Still(ui.Untrack(ui.Current().Preferences).ReduceMotion) {
		return
	}
	a := theme.Motion.DefaultSpatial.Anim()
	x, y := ui.NewAnimated(from.X, a), ui.NewAnimated(from.Y, a)
	el.Style(ui.LivePose(ui.AnimatedPose{X: x, Y: y}))
	// It sets off in the frame after the one that shows it where it starts.
	ui.OnFrame(func(ui.Frame) bool {
		x.Set(0)
		y.Set(0)
		return false
	})
}
