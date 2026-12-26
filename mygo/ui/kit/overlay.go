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

// popKind says what an element that pops grows from.
type popKind uint8

const (
	// popDialog grows from the box of the control that opened it and goes back into it (a container transform): from DialogFrom
	// of its size about its centre where no control opened it, as a timer or a task opens a dialog.
	popDialog popKind = iota
	// popMenu grows from where its box meets its anchor, from MenuFrom of its size.
	popMenu
)

// popPose is where an element that pops is: moved by x and y, and showing sc of its box, about the point of it that it grows from.
type popPose struct{ x, y, sc float32 }

// pop is how an element that pops in and out, a dialog or a menu, comes and goes, as Material 3 Expressive has it: it grows
// from the box of the control that opened it to its own on a spatial spring while it fades in, and goes back into that box while it
// fades out (docs/en/dev/design-system.md#surfaces). A dialog that no control opened grows from a smaller part of itself, and a
// menu from where its box meets its anchor (pivot). Where the processor draws the window (Software), it only fades, and where the theme moves
// nothing, it is there at once and goes at once. Where nothing moves for the desktop's wish either (Theme.Still), an element that
// goes with the fade of its own goes so, at the smaller part at once, as a dialog did, and one that does not, as a menu, goes at
// once, as it did; and no control is grown from.
//
// What grows is a window on the element, and not the element scaled: the pose moves the element (x and y), and a clip of its box
// shows sc of it (window), from the middle of it for a dialog and from where a menu hangs from its anchor. The toolkit rasterizes text
// that a scale draws larger or smaller at each size that it passes through, and keeps a font for each: a dialog that grew from a
// button, from 0.3 of its size, would pass through fifteen sizes of each of its texts, where it passed through three from 0.8
// (docs/en/dev/memory.md#the-surfaces-and-the-memory). The words keep their size, and the window opens on them as they fade in.
// The web interface, where the compositor scales a layer that is rasterized once, scales the panel by the same numbers.
//
// The window that follows sc is the binding of a style, which goes with the element as it goes, and a window that the engine closes
// goes on: the style of the exit has the window that it goes back into, and a transition of its own, on the spring of the fade. The
// transition is in the exit and not in the style of the element, for a transition there would have each step of the window as it
// comes chase the next one, and the window would trail the pose by a good part of a second.
//
// The fade is a transition of the element's style, which keeps the element on the screen while it goes, and which fades the
// backdrop of a dialog with it: mygo fades it while the window moves less too, as it moves nothing. The pose is animated values,
// which the element takes as it paints (ui.LivePose), and which go to their ends at once where the window moves less
// (Theme.Setting): the element is then whole at once, and at the smaller part as it goes. The values belong to what outlives
// the element, the row of a dialog or the owner of a menu, so that they move while the element goes.
type pop struct {
	env  *Env
	kind popKind
	// pick is the spring of its pose and of its fade.
	pick func(*MotionScheme) Spring
	// fades says that the element fades out as it goes where nothing moves.
	fades bool
	// radius is the corner radius of the element, which its window has.
	radius float32
	// originX and originY say where in its box the window is kept as it grows, from 0 at the start of an axis to 1 at its end: the
	// middle of a dialog, and for a menu the corner that it hangs from, until it has been laid out and the middle of what it shares
	// with its anchor can be told (pivot).
	originX, originY float32
	// opener is the control that it grows from and goes back into: the anchor of a menu, or the control that a dialog was
	// opened by; hasOpener says that there is one.
	opener    ui.Element
	hasOpener bool
	// panel is the element that pops, once it is made.
	panel ui.Element
	// x and y are how far it is moved, and sc how much of its box shows.
	x, y, sc *ui.Animated
	// exit is the window that the element goes back into, which the engine closes on the spring of its fade as the element goes (a
	// binding that follows sc cannot, having gone with the element). It is set as the element sets off, and none before.
	exit *ui.Signal[s.Inset]
	// came is the pose that it came from, which it goes back to where the control is gone, contained says that it came from
	// the box of that control, and started that it has come.
	came               popPose
	contained, started bool
	// going says that the element goes.
	going bool
}

// newPop makes how an element of the kind pops in, on the spring that pick chooses; fades says that it fades out as it goes
// where nothing moves. It is made by what outlives the element.
func newPop(k Ctx, kind popKind, pick func(*MotionScheme) Spring, fades bool) *pop {
	p := &pop{env: k.Env, kind: kind, pick: pick, fades: fades, radius: CornerExtraLarge}
	if kind == popMenu {
		p.radius = CornerLarge
	}
	// A menu that grows waits for its layout, as a dialog does, to tell where it hangs from its anchor (pivot): it shows what it comes
	// from meanwhile, so that no frame of it is the whole of it.
	shows := float32(1)
	if kind == popMenu && !k.Env.Software.Peek() {
		shows = MenuFrom
	}
	p.x, p.y, p.sc = ui.NewAnimated(0, ui.Animation{}), ui.NewAnimated(0, ui.Animation{}), ui.NewAnimated(shows, ui.Animation{})
	p.exit = ui.NewSignal(s.Inset{})
	return p
}

// growsFrom makes the control that the element grows from, and goes back into, o.
func (p *pop) growsFrom(o ui.Element) *pop {
	p.opener, p.hasOpener = o, true
	return p
}

// in makes el, which has just been made, pop in: it grows from where it comes from to its size while it fades in, and fades out as
// it goes (out). originX is where across a menu grows from, 0 at its start and 1 at its end.
func (p *pop) in(el ui.Element, originX float32) {
	env, c := p.env, ui.Current()
	p.panel, p.going, p.started, p.contained = el, false, false, false
	if popped != nil {
		popped(p)
	}
	originY := float32(0)
	if p.kind == popDialog {
		originX, originY = 0.5, 0.5
	}
	p.originX, p.originY = originX, originY
	// It grows on its spatial spring and fades on an effects spring, which does not overshoot and is quicker: it is whole while it is
	// still on its way. The dialog fades on the slow one, so that one that begins to close is not a step paler in the first frame
	// (TestAClosingDialogDoesNotDim), and the menu, whose entries come in one after the other, on the default one.
	fade := SlowEffects
	if p.kind == popMenu {
		fade = DefaultEffects
	}
	el.Style(ui.LivePose(ui.AnimatedPose{X: p.x, Y: p.y}), s.ClipInset(p.window), s.Dynamic(func() s.Attr {
		t := env.theme.Get()
		gone := s.Opacity(0)
		still := t.Still(c.Preferences().ReduceMotion)
		if !p.fades && still {
			return s.Of(s.Enter(gone), transition(t, fade, ui.Transition{Opacity: true}))
		}
		exit := gone
		if !still && !env.Software.Get() {
			// The window goes back into the control as the element goes, on the spring of the fade: a transition of the exit.
			exit = s.Of(gone, s.ClipInset(p.exit.Get()), transition(t, fade, ui.Transition{Opacity: true, ClipInset: true}))
		}
		return s.Of(s.Enter(gone), s.Exit(exit), transition(t, fade, ui.Transition{Opacity: true}))
	}))
	// It sets off in the frame after the one that makes it, from where it comes from, unless it goes before: the layout tells how
	// large it is, and the box of the control that opened it where that is. A dialog that grows from a control waits, invisible,
	// for the layout to have placed it, and so does a menu that grows from its anchor.
	waited := 0
	ui.OnFrame(func(ui.Frame) bool {
		if p.going {
			return false
		}
		if _, laid := p.room(); !laid && waited < popWait && p.hasOpener && (p.kind == popDialog || !p.env.Software.Peek()) {
			waited++
			return true
		}
		p.start()
		return false
	})
}

// popWait is how many frames an element that grows from a control waits for its layout, at the most.
const popWait = 4

// popped, where a test sets it, is told of each element that pops as it is made: what shows of it while it goes is not in the tree
// that assistive technology reads, nor in the box that the pose gives, and the test reads it from here (pop.shows).
var popped func(p *pop)

// shows is how much of its box the element shows, along each axis, from 0 to 1.
func (p *pop) shows() float32 { return min(max(p.sc.Peek(), 0), 1) }

// popBleed is how far, in dp, the window of an element that pops reaches past its box on each side by the time that it shows all of
// it: the clip hides a shadow too, and the shadow must be whole before the clip is gone, or it would come in a step at the end. The
// window reaches past its box from popBleedFrom of it on, on a curve that starts flat, so that what shows before that is exactly sc.
const (
	popBleed     = 24
	popBleedFrom = 0.85
)

// popBleedAt is how far past its box the window reaches on each side while it shows sc of it.
func popBleedAt(sc float32) float32 {
	ramp := min(max((sc-popBleedFrom)/(1-popBleedFrom), 0), 1)
	return popBleed * ramp * ramp
}

// window is the part of the element that shows while it pops, as a clip of its box that follows how much of it shows: sc of it along
// each axis, kept at the point of the box that originX and originY say. It is no clip once it shows all of it.
func (p *pop) window() s.Inset {
	sc := p.sc.Get()
	if sc > 0.999 && sc < 1.001 {
		return s.Inset{}
	}
	return p.windowAt(sc, popBleedAt(sc))
}

// popLeast is the least of its box that a window shows, so that it is never a line.
const popLeast = 0.02

// windowAt is the clip, in percent of the box of the element, that shows sc of it, reaching bleed dp past each edge of what it
// shows: none where it shows all of it. Percent, so that the window goes to and from another on the spring of the fade, which
// the engine takes between insets of the same unit, and so that the element is not laid out for it.
func (p *pop) windowAt(sc, bleed float32) s.Inset {
	if sc >= 1 && bleed == 0 {
		return s.Inset{}
	}
	sc = max(sc, popLeast)
	hidden := (1 - sc) * 100
	bleedX, bleedY := float32(0), float32(0)
	if room, laid := p.room(); laid {
		bleedX, bleedY = bleed/room.W*100, bleed/room.H*100
	}
	return s.Inset{
		Top: hidden*p.originY - bleedY, Bottom: hidden*(1-p.originY) - bleedY,
		Left: hidden*p.originX - bleedX, Right: hidden*(1-p.originX) - bleedX,
		Radius: p.radius, Percent: true,
	}
}

// start moves the element that has been laid out from where it comes from to its place.
func (p *pop) start() {
	theme := p.env.theme.Peek()
	if box, boxed := p.box(); boxed && p.kind == popMenu {
		if room, laid := p.room(); laid {
			p.originX, p.originY = pivot(box, room)
		}
	}
	from := p.comes(theme)
	p.came, p.started = from, true
	p.exit.Set(p.windowAt(from.sc, 0))
	p.x.Jump(from.x)
	p.y.Jump(from.y)
	p.sc.Jump(from.sc)
	p.move(popPose{sc: 1}, theme)
}

// pivot is where in the box room of a menu it hangs from its anchor, along each axis from 0 at its start to 1 at its end, as Compose's
// DropdownMenu has it: the middle of what the two share, and the end that faces the other where they share nothing. A menu under a
// button that it is aligned with the start of grows from near its start, and under one at the end of a row from near its end.
func pivot(anchor, room ui.Rect) (x, y float32) {
	axis := func(a0, a1, r0, r1 float32) float32 {
		switch {
		case a0 >= r1:
			return 1
		case a1 <= r0:
			return 0
		}
		return ((max(a0, r0)+min(a1, r1))/2 - r0) / (r1 - r0)
	}
	return axis(anchor.X, anchor.X+anchor.W, room.X, room.X+room.W), axis(anchor.Y, anchor.Y+anchor.H, room.Y, room.Y+room.H)
}

// box is the box of the control that it grows from as it is now, and whether there is one that is on the screen.
func (p *pop) box() (ui.Rect, bool) {
	if !p.hasOpener {
		return ui.Rect{}, false
	}
	box := p.opener.Bounds()
	return box, box.W > 0 && box.H > 0
}

// room is the box that the layout gave the element, and whether it has one.
func (p *pop) room() (ui.Rect, bool) {
	room := p.panel.LayoutBounds()
	return room, room.W > 0 && room.H > 0
}

// comes is the pose that the element comes from, as the layout has put it and where the control is.
func (p *pop) comes(theme *Theme) popPose {
	still := theme.Still(ui.Untrack(ui.Current().Preferences).ReduceMotion)
	if p.env.Software.Peek() {
		// Where the processor draws it, what scales is drawn again in each frame: it fades.
		return popPose{sc: 1}
	}
	if p.kind == popMenu {
		return popPose{sc: MenuFrom}
	}
	if box, boxed := p.box(); boxed && !still {
		if room, laid := p.room(); laid {
			p.contained = true
			return containFrom(box, room)
		}
	}
	return popPose{sc: DialogFrom}
}

// containFrom is the pose that has a panel of the box room show at the size of the control of the box, centred on it: the container
// transform. The panel is not squeezed to the shape of the control, which would squeeze what it holds: it is as large, in the
// direction that the control is the more of, as the control is.
func containFrom(box, room ui.Rect) popPose {
	return popPose{
		x:  box.X + box.W/2 - (room.X + room.W/2),
		y:  box.Y + box.H/2 - (room.Y + room.H/2),
		sc: min(max(box.W/room.W, box.H/room.H, ContainFromLeast), ContainFromMost),
	}
}

// out takes the element back to where it came from, as it goes: into the control that opened it, where it is, and into the box
// that it came from where it is gone.
func (p *pop) out() {
	p.going = true
	if !p.started {
		return
	}
	to := p.came
	if p.contained {
		if box, boxed := p.box(); boxed {
			if room, laid := p.room(); laid {
				to = containFrom(box, room)
			}
		}
	}
	p.move(to, p.env.theme.Peek())
}

// move takes the pose to the one given, on the spring of the theme, at once where the theme moves nothing or the window moves
// less.
func (p *pop) move(to popPose, theme *Theme) {
	for _, v := range []struct {
		a      *ui.Animated
		target float32
	}{{p.x, to.x}, {p.y, to.y}, {p.sc, to.sc}} {
		if theme.ReducedMotion {
			v.a.Jump(v.target)
			continue
		}
		v.a.Animate(v.target, p.pick(&theme.Motion).Anim())
	}
}

// arrive moves an element that appears from where from puts it, which only moves it, into its place on a spatial spring,
// unless the theme or the desktop says that nothing moves: a view that arrives draws no layer, as a transition would. It is
// moved as what is as large as a page is (MoveBy).
func arrive(k Ctx, el ui.Element, from s.Transform) {
	env := k.Env
	theme := env.theme.Peek()
	if theme.Still(ui.Untrack(ui.Current().Preferences).ReduceMotion) {
		return
	}
	a := theme.Motion.DefaultSpatial.Anim()
	x, y := ui.NewAnimated(from.X, a), ui.NewAnimated(from.Y, a)
	MoveBy(k, el, x, y)
	// It sets off in the frame after the one that shows it where it starts.
	ui.OnFrame(func(ui.Frame) bool {
		x.Set(0)
		y.Set(0)
		return false
	})
}
