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

// interaction is what the pointer and the keyboard do with a pressable area, which bindings follow.
type interaction struct {
	el               ui.Element
	hovered, pressed *ui.Signal[bool]
	disabled         func() bool
	// life is what the area keeps of its touches that are drawn, made as the first comes (press_life.go), and breath the
	// breathing of a button or a chip that the pointer wakes, made by breathes.
	life   *life
	breath *breath
	// ownRing says that the area draws the ring of the keyboard focus itself, which paintPress then leaves to it.
	ownRing bool
}

// hovering reports whether the pointer rests on the area, which reacts to it.
func (in *interaction) hovering() bool { return in.hovered.Get() && !in.disabled() }

// pressing reports whether the area is pressed, by the pointer or by a key.
func (in *interaction) pressing() bool { return in.pressed.Get() && !in.disabled() }

// keyboard reports whether the area has the focus that the keyboard gave it, which a ring shows.
func (in *interaction) keyboard() bool { return in.el.FocusVisible() && !in.disabled() }

// layer is the opacity of the layer that tells the state of the area, drawn over it in the colour of its content: 8 % when
// hovered, 10 % when focused with the keyboard or pressed.
func (in *interaction) layer() float32 {
	switch {
	case in.pressing() || in.keyboard():
		return 0.10
	case in.hovering():
		return 0.08
	}
	return 0
}

// pressSpec describes a pressable area to the registry and to the keyboard.
type pressSpec struct {
	// id names the element for the automation of the end-to-end tests (Element.Key); empty for none.
	id   any
	role Role
	// name and tooltip name the area; disabled makes it inert, selected says that it is chosen.
	name, tooltip func() string
	selected      func() bool
	disabled      func() bool
	// choice is how assistive technology reads an area that is chosen or not: a radio button or a toggle button, which it
	// is told the state of (selected). The area reads as a button without one, whose state no desktop reads.
	choice ui.AccessRole
	// inert says that the area reacts to nothing for now, without being disabled: it shows no state, and a click on it
	// does nothing, but what it holds is not disabled with it.
	inert func() bool
	// unavailable says that the area cannot be pressed for now, as inert does, and that assistive technology and the
	// census are told so, as of a disabled one; what it holds is not disabled with it, and it keeps the focus.
	unavailable func() bool
	// onClick gives what a click on the area does, by a pointer, the keyboard or assistive technology: the latest that
	// the spec of its component gives, as it is clicked.
	onClick func() func()
}

// hasKey tells whether an id identifies something: nil and the empty string do
// not.
func hasKey(id any) bool {
	if s, ok := id.(string); ok {
		return s != ""
	}
	return id != nil
}

// never is a condition that is never true.
func never() bool { return false }

// Discloses tells assistive technology that el shows and hides something, and whether it shows it now, as open says.
//
// A computer is told by the role of a disclosure: it reads no state of a plain button that is closed, and Windows none of
// an open one either. A phone reads no such state of anything, so words says it there, as the state of el, which keeps its
// role, as a row of a list that holds controls must. words is nil on a computer.
func Discloses(el ui.Element, open func() bool, words func(open bool) string) ui.Element {
	el.Expanded(open)
	if words == nil {
		return el.Role(ui.RoleDisclosure)
	}
	return el.Value(func() string { return words(open()) })
}

// press makes the element of a pressable area: a row that takes the keyboard focus and is clicked, without a look, which
// mygo rings while the keyboard has the focus on it. It follows what the pointer and the keyboard do with it, registers it
// for the census, and returns the entry, which the drawing of the area takes (paintPress).
func press(k Ctx, spec pressSpec) (ui.Element, *interaction, *entry) {
	if spec.disabled == nil {
		spec.disabled = never
	}
	if spec.selected == nil {
		spec.selected = never
	}
	if spec.tooltip == nil {
		spec.tooltip = func() string { return "" }
	}
	if spec.inert == nil {
		spec.inert = never
	}
	if spec.unavailable == nil {
		spec.unavailable = never
	}
	name := func() string {
		if n := spec.name(); n != "" {
			return n
		}
		return spec.tooltip()
	}
	el := ui.ButtonBase()
	if hasKey(spec.id) {
		el.Key(spec.id)
	}
	disabled, inert, unavailable := spec.disabled, spec.inert, spec.unavailable
	off := func() bool { return disabled() || unavailable() }
	in := &interaction{el: el, hovered: ui.NewSignal(false), pressed: ui.NewSignal(false), disabled: func() bool { return off() || inert() }}
	// mygo takes the keyboard focus from an element as it is disabled, and does not give it back, as where a button is
	// disabled while what it started runs: an element that has the focus keeps it while it is unavailable, ignoring what is
	// done to it, and is disabled once the focus leaves it.
	el.Label(name).Disabled(func() bool { return disabled() && !el.Focused() }).AccessDisabled(off).
		OnHover(func(on bool) {
			in.hovered.Set(on)
			in.hover(on)
		}).
		OnPress(func(down bool) {
			in.pressed.Set(down)
			in.touch(down)
		}).
		// Where the pointer is over the area, for the light under it (OnPointer would take the finger from the scroll).
		OnPointerMove(in.moved)
	if spec.onClick != nil {
		pressed := func() {
			if ui.Untrack(inert) || ui.Untrack(off) {
				return
			}
			if click := spec.onClick(); click != nil {
				// A dialog that the click opens grows from this control, and goes back into it (pop).
				done := k.Env.activate(el)
				click()
				done()
			}
		}
		el.OnClick(pressed)
		if spec.choice != ui.RoleGroup {
			// mygo leaves Enter on a toggle or a radio button to the window: it presses this area, as it presses a button.
			el.OnKey(func(key ui.KeyEvent) bool {
				if key.Key != ui.KeyEnter || key.Mods != 0 {
					return false
				}
				pressed()
				return true
			})
		}
	}
	if spec.choice != ui.RoleGroup {
		el.Role(spec.choice).Checked(spec.selected)
	}
	en := k.register(el, Node{Role: spec.role, Tooltip: ui.Untrack(spec.tooltip)}, liveNode{
		name: name, selected: spec.selected,
		enabled: func() bool { return !off() },
	})
	tooltipOf(k, el, func() string {
		if spec.disabled() {
			return ""
		}
		return spec.tooltip()
	})
	return el, in, en
}

// paintPress draws the state layer of a pressable area of corners radii, in the colour of its content, under what it
// holds, and has the area tell the census where it is. The layer follows an effects spring. Over the layer it draws what a touch
// does to the area (press_life.go): the light that follows the pointer, the ripple that a press spreads, and, over what the area
// holds, the ring of the keyboard focus, which grows out from its edge (an area that rings itself, as a dropdown whose border is
// its ring, says so in interaction.ownRing).
func paintPress(k Ctx, el ui.Element, en *entry, in *interaction, radii func() Radii, content func() s.Color) {
	env := k.Env
	layer := k.Animate(in.layer, FastEffects)
	if !in.ownRing {
		// mygo's ring is at its place at once; the one that paintPress draws grows out to it.
		el.FocusRing(false)
	}
	paints(k, el, en, func(p *ui.Painter, r ui.Rect) {
		theme := env.theme.Peek()
		radii := ui.Untrack(radii).fit(r.W, r.H)
		ink := ui.Untrack(content)
		l := layer.Peek()
		if l > 0 {
			fillRRect(p, r, radii, ink.Alpha(l))
		}
		in.drawGlow(p, r, r, radii, ink, l, theme)
		in.drawRipple(p, r, r, radii, ink, theme)
	}, func(p *ui.Painter, r ui.Rect) {
		if !in.ownRing {
			theme := env.theme.Peek()
			in.drawRing(p, r, ui.Untrack(radii), theme.Colors.Secondary, theme)
		}
	})
	// The layer is drawn, not styled: what it reads paints the area again.
	ui.Effect(func() {
		layer.Get()
		radii()
		content()
		el.Repaint()
	})
}

// touchSize is the least height in dp over which a control takes the pointer: Material's 48 dp, though what is drawn of it
// may be smaller, as a chip of 32 dp is.
const touchSize = 48

// touchTarget has the control whose children are being made, which is drawn drawn dp high, take the pointer over touchSize,
// centred on it: where what holds it has room above and below it, and nothing else takes the pointer there. It takes no
// room in the layout: it is a box that reaches out of the control, which a press on is a press on the control.
func touchTarget(drawn float32) {
	// The box is placed inside the border of the control, of 1 dp where it has one.
	reach := (touchSize-drawn)/2 + 1
	ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(-reach), s.Bottom(-reach)).AccessHidden(true)
}

// radiiAttr is the attribute of the corners that radii gives, which follows it.
func radiiAttr(radii func() Radii) s.Attr {
	return s.Dynamic(func() s.Attr { return radii().Attr() })
}

// tooltipOf shows a tip beside an element when the pointer rests on it, or the keyboard focus comes to it, while text gives
// one: a plain tooltip of Material 3, a small label on the inverse surface. The tip describes the element to assistive
// technology.
func tooltipOf(k Ctx, anchor ui.Element, text func() string) {
	ui.TooltipBase(anchor, text, func(tip ui.Element) {
		tip.Style(s.Margin(6, 0, 6, 0), s.Padding(4, 8), s.Radius(CornerExtraSmall), k.Background(scheme.InverseSurface))
		tipView(k, tip, text)
	})
}

// tipView is what a tooltip shows: its text, which goes on as many lines as it needs in its 240 dp. It was held to two,
// and a name of 200 % in a text that is wider by two fifths wants three ("More ways to install this version").
func tipView(k Ctx, tip ui.Element, text func() string) {
	// A tooltip is what the census of its screen reads, over what it covers.
	paints(k, tip, k.scope(tip, scopeOf{name: "tooltip", modal: true}), nil, nil)
	Label(k, text, Type(BodySmall), scheme.InverseOnSurface).Style(s.MaxWidth(240))
}

// Tip shows a tip beside an element when the pointer rests on it, and names the
// element for assistive technology, which also reads the tip. The text is a string, or a function, signal or memo of one,
// which the tip and the name follow, as a text in the language of the window does.
func Tip[T Text](k Ctx, anchor ui.Element, text T) ui.Element {
	said := textOf(text)
	anchor.Label(said)
	tooltipOf(k, anchor, said)
	return anchor
}
