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

// SwitchSpec describes a switch.
type SwitchSpec struct {
	// ID names the switch for the automation of the end-to-end tests (Element.Key), as it is made.
	ID string
	// On says whether the switch is on.
	On bool
	// OnChange runs with the new state when the user flips the switch: the switch shows On, which the application changes
	// in it.
	OnChange func(on bool)
	// Disabled makes the switch inert.
	Disabled bool
	// Label names the switch for assistive technology.
	Label string
}

// SwitchValue is what Switch takes: a SwitchSpec, which it reads once, or a function giving one, which it follows.
type SwitchValue interface {
	SwitchSpec | func() SwitchSpec
}

const (
	switchWidth  = 52
	switchHeight = 32
)

// switchInks are the colours of a switch off and on: the track, the thumb, and the outline that the track has while it is off.
type switchInks struct{ trackOff, trackOn, thumbOff, thumbOn, outline s.Color }

// Switch is a Material 3 switch: a track with a thumb that slides, and grows
// while it is pressed. It shows what its spec says (On), which a switch bound to a setting gives as a function of the
// setting: a flip asks the application (OnChange), which changes the setting, and the switch follows.
func Switch[W SwitchValue](k Ctx, spec W) ui.Element {
	w := follow[SwitchSpec](spec)
	env := k.Env
	cs := k.Colors()
	inert := func() bool { sw := w(); return sw.Disabled || sw.OnChange == nil }
	// The switch of mygo turns this signal, which follows the spec: a flip is told to the application, and the switch
	// shows what the spec says then.
	on := ui.NewSignal(peek(w).On)
	if changes[SwitchSpec](spec) {
		ui.Watch(func() bool { return w().On }, func(v, _ bool) { on.Set(v) })
	}
	el := ui.SwitchBase(on)
	first := peek(w)
	if hasKey(first.ID) {
		el.Key(first.ID)
	}
	// As a button, a switch that has the focus keeps it while it is unavailable (press).
	el.Label(func() string { return w().Label }).Disabled(func() bool { return inert() && !el.Focused() }).AccessDisabled(inert)
	in := &interaction{el: el, hovered: ui.NewSignal(false), pressed: ui.NewSignal(false), disabled: inert}
	el.OnHover(func(v bool) { in.hovered.Set(v) }).OnPress(func(down bool) { in.pressed.Set(down) })
	el.OnChange(func() {
		flipped := on.Peek()
		// What shows is what the spec says, until the application changes it.
		on.Set(peek(w).On)
		if change := peek(w).OnChange; change != nil && !ui.Untrack(inert) {
			change(flipped)
		}
	})
	en := k.register(el, Node{Role: RoleSwitch, Name: first.Label}, liveNode{
		name: func() string { return w().Label }, enabled: func() bool { return !inert() }, selected: func() bool { return w().On },
	})
	position := k.Animate(func() float32 { return Flag(w().On) }, FastSpatial)
	grow := k.Animate(func() float32 { return Flag(in.pressing()) }, FastSpatial)
	layer := k.Animate(in.layer, FastEffects)
	// The colours that the switch has off and on, which the position of the thumb mixes as it travels, in both directions: the track
	// and the thumb change colour on the way, and do not jump to those of the state that the switch is going to (a white thumb in a
	// track that is still pale, in the first frame after the press is let go).
	colors := func() (c switchInks) {
		t, sw := env.theme.Get(), w()
		c = switchInks{
			trackOff: cs.SurfaceContainerHighest.In(t), trackOn: cs.Primary.In(t),
			thumbOff: cs.Outline.In(t), thumbOn: cs.OnPrimary.In(t), outline: cs.Outline.In(t),
		}
		if sw.Disabled {
			c.trackOn = cs.OnSurface.Alpha(0.12).In(t)
			c.thumbOff, c.thumbOn = cs.OnSurface.Alpha(0.38).In(t), cs.Surface.In(t)
			c.outline = cs.OnSurface.Alpha(0.12).In(t)
		}
		return c
	}
	// Where the thumb is across the track, and which way it leans while it is pressed: toward the end that it will travel to,
	// the one that it is not at (it leans to the start while the switch is on).
	lean := func() float32 { return (1 - 2*Flag(w().On)) * SwitchStretch * grow.Get() / 2 }
	centreX := func() float32 { return 4 + 24.0/2 + (switchWidth-2*4-24)*position.Get() + lean() }
	// The ring of the focus is around the track, which is the switch; it grows out from its edge (press_life.go).
	el.Style(s.Width(switchWidth), s.Height(switchHeight), s.NoShrink(true), s.Radius(switchHeight/2)).FocusRing(false)
	paints(k, el, en, func(p *ui.Painter, r ui.Rect) {
		ink := peek(colors)
		t := env.theme.Peek()
		pos, pressed := position.Peek(), grow.Peek()
		// The thumb is SwitchThumbOff dp, SwitchThumbOn dp when on, SwitchThumbPressed dp while pressed, and while it is pressed
		// it stretches by SwitchStretch dp toward the end that it will travel to: it keeps the edge that it comes from.
		diameter := Lerp(Lerp(SwitchThumbOff, SwitchThumbOn, pos), SwitchThumbPressed, pressed)
		stretch := SwitchStretch * pressed
		full := Uniform(r.H / 2)
		// The track changes colour with the state, which the position of the
		// thumb already tells; the colours are mixed by it.
		fillRRect(p, r, full, ink.trackOff.Mix(ink.trackOn, pos))
		if !peek(w).On || pos < 1 {
			strokeRRect(p, r, full, 2, ink.outline.Alpha(1-pos))
			// A track that is off is sunk a little under its edge, as a slot that the thumb sits in.
			p.InsetShadow(r, r.H/2, 0, 1, 2, 0, t.Colors.Shadow.Alpha(0.14*(1-clamp01(pos))))
		}
		cx, cy := r.X+4+24.0/2+(switchWidth-2*4-24)*pos+(1-2*Flag(peek(w).On))*stretch/2, r.Y+r.H/2
		if l := layer.Peek(); l > 0 {
			p.Fill(ui.Rect{X: cx - 20, Y: cy - 20, W: 40, H: 40}, cs.OnSurface.In(t).Mix(cs.Primary.In(t), pos).Alpha(l), 20)
		}
		body := ui.Rect{X: cx - (diameter+stretch)/2, Y: cy - diameter/2, W: diameter + stretch, H: diameter}
		// The thumb stands over the track: it casts a soft shadow, which grows as it is lifted by the press, and has a light edge
		// above, where the light falls.
		p.Shadow(body, diameter/2, 0, 1+pressed, 2+2*pressed, 0, t.Colors.Shadow.Alpha(0.30))
		p.Fill(body, ink.thumbOff.Mix(ink.thumbOn, pos), diameter/2)
		p.InsetShadow(body, diameter/2, 0, 1, 0, 0, t.Colors.Surface.Alpha(0.35*(0.4+0.6*pos)))
	}, func(p *ui.Painter, r ui.Rect) {
		t := env.theme.Peek()
		in.drawRing(p, r, Uniform(r.H/2), t.Colors.Secondary, t)
	})
	ui.Effect(func() {
		colors()
		position.Get()
		grow.Get()
		layer.Get()
		in.keyboard()
		el.Repaint()
	})
	return el.Children(func() {
		ui.Show(func() bool { return position.Get() > 0.01 }, func() {
			// The check morphs in the thumb as the thumb arrives: it turns in from a quarter of a turn, and grows from two
			// fifths of its size, on the spring of the thumb, which overshoots a little, so that it settles.
			Icon(k, "check", 16, func() Color { return cs.OnPrimaryContainer.Alpha(clamp01(position.Get())) }, 0).
				Style(s.Position(s.Absolute), s.Left(func() float32 { return centreX() - 8 }), s.Top(switchHeight/2-8),
					ui.LivePose(func() s.Transform {
						p := position.Get()
						return s.Transform{Scale: Lerp(SwitchCheckFrom, 1, p), Rotate: SwitchCheckTurn * (1 - p)}
					}))
		})
		touchTarget(switchHeight)
	})
}
