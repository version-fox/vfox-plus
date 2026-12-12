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
	colors := func() (track, thumb, outline s.Color) {
		t, sw := env.theme.Get(), w()
		track, thumb, outline = cs.SurfaceContainerHighest.In(t), cs.Outline.In(t), cs.Outline.In(t)
		if sw.On {
			track, thumb = cs.Primary.In(t), cs.OnPrimary.In(t)
		}
		if sw.Disabled {
			track = cs.OnSurface.Alpha(0.12).In(t)
			thumb = cs.OnSurface.Alpha(0.38).In(t)
			outline = cs.OnSurface.Alpha(0.12).In(t)
			if sw.On {
				thumb = cs.Surface.In(t)
			}
		}
		return track, thumb, outline
	}
	centreX := func() float32 { return 4 + 24.0/2 + (switchWidth-2*4-24)*position.Get() }
	// The ring of the focus is around the track, which is the switch.
	el.Style(s.Width(switchWidth), s.Height(switchHeight), s.NoShrink(true), s.Radius(switchHeight/2))
	paints(k, el, en, func(p *ui.Painter, r ui.Rect) {
		track, thumb, outline := peek3(colors)
		t := env.theme.Peek()
		pos, pressed := position.Peek(), grow.Peek()
		// The thumb is 16 dp, 24 dp when on, 28 dp while pressed.
		diameter := Lerp(Lerp(16, 24, pos), 28, pressed)
		full := Uniform(r.H / 2)
		// The track changes colour with the state, which the position of the
		// thumb already tells; the colours are mixed by it.
		fillRRect(p, r, full, cs.SurfaceContainerHighest.In(t).Mix(track, pos))
		if !peek(w).On || pos < 1 {
			strokeRRect(p, r, full, 2, outline.Alpha(1-pos))
		}
		cx, cy := r.X+4+24.0/2+(switchWidth-2*4-24)*pos, r.Y+r.H/2
		if l := layer.Peek(); l > 0 {
			p.Fill(ui.Rect{X: cx - 20, Y: cy - 20, W: 40, H: 40}, cs.OnSurface.In(t).Mix(cs.Primary.In(t), pos).Alpha(l), 20)
		}
		p.Fill(ui.Rect{X: cx - diameter/2, Y: cy - diameter/2, W: diameter, H: diameter}, thumb, diameter/2)
	}, nil)
	ui.Effect(func() {
		colors()
		position.Get()
		grow.Get()
		layer.Get()
		el.Repaint()
	})
	return el.Children(func() {
		ui.Show(func() bool { return position.Get() > 0.01 }, func() {
			Icon(k, "check", 16, func() Color { return cs.OnPrimaryContainer.Alpha(position.Get()) }, 0).
				Style(s.Position(s.Absolute), s.Left(func() float32 { return centreX() - 8 }), s.Top(switchHeight/2-8))
		})
		touchTarget(switchHeight)
	})
}
