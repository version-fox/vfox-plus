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

// What a touch does to a pressable area besides the layer that tells its state (docs/en/dev/design-system.md#surfaces): a light
// that follows the pointer over it, a ripple that a press spreads from where it was pressed, the ring of the keyboard, which
// grows out from the edge, and, for the buttons and the chips, a breath that the pointer over them wakes. The first three are
// drawn, in the paint of the area, from a few numbers that it keeps from the touch and the time of the frame: nothing of them is
// made until the area is first touched, and they ask for a frame only while they move, so that an area that nothing touches costs
// nothing, and one that was touched costs nothing once they have come to rest. The breath is the awake clock of the area
// (Awake): the pointer touches it as it comes and as it moves over the area, its tail is the tail of the desktop, and a frame
// loop that steps it runs while it is awake and stops with it, so that a pointer that rests on a button asks for no frame. With
// less motion (Theme.Still) there is no ripple, no light and no breath, and the ring is at its place at once.

import (
	"math"
	"sync/atomic"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// life is what an area keeps of its touches, made as the first of them comes.
type life struct {
	// seen says that the pointer moved over the area, at (px, py) in its box: where the light under it is (it stays there
	// while the light fades out as the pointer goes). over says that the pointer is over the area now.
	seen, over bool
	px, py     float32
	// rippling says that a ripple is shown: it began at begun, from (rx, ry) of the box where known says that the pointer was
	// (the middle of the box where it was not, as with a finger), and the press was let go at let (zero while it is held).
	rippling, known bool
	begun, let      time.Time
	rx, ry          float32
	// ringing says that the ring of the keyboard is shown, which began to grow out at ringAt.
	ringing bool
	ringAt  time.Time
	// stops are the two stops of the light under the pointer, which each frame that draws it sets again: they are kept, so that a
	// frame allocates none.
	stops [2]ui.GradientStop
}

// lived is what the area keeps of its touches, made if it keeps none.
func (in *interaction) lived() *life {
	if in.life == nil {
		in.life = &life{}
	}
	return in.life
}

// moved is the pointer moving over the area: where it is, which the light under it follows.
func (in *interaction) moved(x, y float32) {
	if ui.Untrack(in.disabled) {
		return
	}
	l := in.lived()
	l.seen, l.over, l.px, l.py = true, true, x, y
	in.el.Repaint()
	if in.breath != nil {
		in.breath.poke()
	}
}

// hover is the pointer coming to the area or leaving it: where it comes, it wakes the breath, which then goes on for the tail.
func (in *interaction) hover(on bool) {
	if in.life != nil && !on {
		in.life.over = false
	}
	if on && in.breath != nil && !ui.Untrack(in.disabled) {
		in.breath.poke()
	}
}

// touch is the area being pressed (down) or let go: the ripple begins where the pointer is, or is let go.
func (in *interaction) touch(down bool) {
	if ui.Untrack(in.disabled) {
		return
	}
	l := in.lived()
	now := ui.Current().Now()
	switch {
	case down:
		l.rippling, l.begun, l.let = true, now, time.Time{}
		l.known, l.rx, l.ry = l.over, l.px, l.py
	case l.rippling && l.let.IsZero():
		l.let = now
	}
	in.el.Repaint()
}

// glowRadius is how far the light under the pointer reaches, in dp, and glowStrength how much of the layer of the state it adds
// at the pointer, as a share of it.
const (
	glowRadius   = 120
	glowStrength = 1.2
)

// drawGlow draws the light under the pointer: a soft round spot of the colour of the content, over the layer of the state,
// which it goes with (layer is its opacity, from 0 to 0.10, which follows a spring: the light comes and goes with it). It is
// where the pointer was last, and clipped by the shape of the area, r, which is the box of the element (box) or a part of it, as the
// indicator of a destination of the navigation is: the pointer is kept in the box.
func (in *interaction) drawGlow(p *ui.Painter, box, r ui.Rect, radii Radii, ink s.Color, layer float32, theme *Theme) {
	l := in.life
	if l == nil || !l.seen || layer <= 0.001 || r.W <= 0 || r.H <= 0 || theme.Still(p.ReduceMotion()) {
		return
	}
	strength := min(glowStrength*layer, 0.3)
	x, y := l.px-(r.X-box.X), l.py-(r.Y-box.Y)
	l.stops = [2]ui.GradientStop{{Color: ink.Alpha(strength), At: 0}, {Color: ink.Alpha(0), At: 1}}
	p.FillRadialGradient(r, ui.RadialGradient{
		Stops:  l.stops[:],
		Center: ui.Point{X: x / r.W, Y: y / r.H},
		Radius: glowRadius,
	}, min(radii[0], min(r.W, r.H)/2))
}

// drawRipple draws the ripple of a press: a circle that spreads from where the press began, on the default spatial spring, to
// the farthest corner of the area, in the colour of the content and RippleAlpha of it, clipped by the shape of the area, and that
// fades out on a default effects spring once the press is let go. It asks for the next frame while it spreads and while it fades, and
// for none while a press is held with the ripple spread. r is the shape of the area, which is the box of the element (box) or a part
// of it, as for the light under the pointer (drawGlow): the press is kept in the box.
func (in *interaction) drawRipple(p *ui.Painter, box, r ui.Rect, radii Radii, ink s.Color, theme *Theme) {
	l := in.life
	if l == nil || !l.rippling {
		return
	}
	if theme.Still(p.ReduceMotion()) {
		l.rippling = false
		return
	}
	now := p.Now()
	age := max(now.Sub(l.begun).Seconds(), 0)
	spread := theme.Motion.DefaultSpatial
	grown := float32(spread.Position(age))
	fade := float32(1)
	released := !l.let.IsZero()
	if released {
		fade = float32(1 - theme.Motion.DefaultEffects.Position(max(now.Sub(l.let).Seconds(), 0)))
	}
	if released && fade <= 0.01 {
		l.rippling = false
		return
	}
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	if l.known {
		cx, cy = box.X+l.rx, box.Y+l.ry
	}
	far := float32(math.Hypot(float64(max(cx-r.X, r.X+r.W-cx)), float64(max(cy-r.Y, r.Y+r.H-cy))))
	radius := far * max(grown, 0)
	if radius > 0 && fade > 0 {
		circle := ui.Rect{X: cx - radius, Y: cy - radius, W: 2 * radius, H: 2 * radius}
		p.Clip(r, min(radii[0], min(r.W, r.H)/2), func() { p.Fill(circle, ink.Alpha(RippleAlpha*fade), radius) })
	}
	if released || age < spread.SettleTime().Seconds() {
		p.RepaintNext()
	}
}

// drawRing draws the ring of the keyboard focus, which the area has as its own where it drew its own (paintPress): it grows out
// from the edge of the area to its place, focusRingOffset and the width of the ring out of it, on the default spatial spring,
// which it does not overshoot (a pixel outside what the window repaints would be left behind), and shows as it grows. mygo draws
// it, as it draws its ring around any element, in the colour of the focus, with the corners of the element. Where the window moves
// less, it is at its place at once.
func (in *interaction) drawRing(p *ui.Painter, r ui.Rect, radii Radii, ring s.Color, theme *Theme) {
	if !in.el.FocusVisible() || ui.Untrack(in.disabled) {
		if in.life != nil {
			in.life.ringing = false
		}
		return
	}
	l := in.lived()
	now := p.Now()
	if !l.ringing {
		l.ringing, l.ringAt = true, now
	}
	grown := float32(1)
	if !theme.Still(p.ReduceMotion()) {
		grown = min(float32(theme.Motion.DefaultSpatial.Position(max(now.Sub(l.ringAt).Seconds(), 0))), 1)
	}
	out := (focusRingOffset + focusRingWidth) * max(grown, 0)
	box := ui.Rect{X: r.X - out, Y: r.Y - out, W: r.W + 2*out, H: r.H + 2*out}
	grownRadii := radii.fit(r.W, r.H)
	for i, v := range grownRadii {
		if v > 0 {
			grownRadii[i] = v + out
		}
	}
	strokeRRect(p, box, grownRadii, focusRingWidth, ring.Alpha(clamp01(grown*1.6)))
	if grown < 1 {
		p.RepaintNext()
	}
}

// dormant says that the window is hidden or has lost the focus of the system: what is awake in it is not, as a window that nobody
// looks at asks for no frame.
func dormant(c *ui.Context) bool { return !c.WindowActive().Peek() || c.WindowHidden().Peek() }

// breath is the breathing of a control while the pointer is over it: its clock, and the scale that it gives its element, which a
// frame loop that runs while the clock is awake sets from the clock. A control that no pointer has been over has none of them: it
// is made as the pointer first moves over it (mount), by an effect of the control, so that it belongs to the control and goes with
// it, and a window of controls that nothing touches keeps no pose, no animated value and no loop for any of them.
type breath struct {
	env *Env
	el  ui.Element
	// first says that the pointer was over the control, which has the effect that mounts the rest.
	first *ui.Signal[bool]
	clock *Awake
	scale *ui.Animated
	loop  *ui.FrameLoop
	// offset is the time in seconds that the breath of this control is ahead of the clock by, so that neighbours are not in step.
	offset float64
}

// breaths counts the controls that breathe, for the offsets of their breaths.
var breaths atomic.Uint32

// breathes has the control breathe while the pointer is over it: its element swells by HoverBreath of the breath of a shape (a
// few per cent at the most), on a clock that the pointer holds, and settles to exactly its size as the tail ends. It is made as the
// view of the control is, and gives the element a pose when the pointer first moves over it (mount): a pose of its own, which an
// element may have once (Pose), is the page's to give to what holds the control.
func (in *interaction) breathes(k Ctx) {
	b := &breath{env: k.Env, el: in.el, first: ui.NewSignal(false), offset: BreathPhase(breaths.Add(1) * 2654435761)}
	in.breath = b
	ui.Effect(func() {
		if b.first.Get() && b.clock == nil {
			ui.Untrack(func() struct{} { b.mount(); return struct{}{} })
		}
	})
}

// mount makes the clock, the scale and the loop of the breath, and gives the element the pose that the scale moves. It runs in the
// effect of the control, which owns them.
func (b *breath) mount() {
	b.clock = NewAwake(AwakeSpec{Entrance: -1, Painting: b.env.PaintsAgain})
	b.scale = ui.NewAnimated(1, ui.Animation{})
	b.loop = ui.OnFrame(b.step)
	b.loop.Stop()
	b.el.Style(ui.LivePose(ui.AnimatedPose{Scale: b.scale}))
}

// poke has the pointer touch the clock as it comes to the control and as it moves over it: the control is awake for as long as it
// moves and for the tail after it, and a pointer that rests on it lets it come to rest, which asks for no frame. The first touch
// makes what the breath is made of, and the next one wakes it.
func (b *breath) poke() {
	if b.env.theme.Peek().Still(ui.Current().Preferences().ReduceMotion) {
		return
	}
	if b.clock == nil {
		b.first.Set(true)
		if b.clock == nil {
			return
		}
	}
	b.clock.Poke(TouchPointer, ui.Current().Now())
	b.loop.Start()
}

// step is what the frame loop does in each frame: the clock is stepped, the scale follows it, and the loop goes on while the
// clock is awake. The scale is exactly 1 when it stops.
func (b *breath) step(f ui.Frame) bool {
	c := ui.Current()
	still := b.env.theme.Peek().Still(c.Preferences().ReduceMotion)
	if dormant(c) {
		// A window that is hidden or has lost the focus stops it at once.
		b.clock.Rest(f.Now)
	}
	pulse := b.clock.Advance(f.Now, still)
	scale, _ := Breath(float64(pulse.Energy), pulse.Phase+b.offset)
	b.scale.Jump(1 + HoverBreath*float32(scale-1))
	if pulse.Awake {
		b.env.PaintsAgain()
	}
	return pulse.Awake
}
