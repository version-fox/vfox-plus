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

// ButtonKind is the style of a button.
type ButtonKind int

// The styles of buttons.
const (
	// FilledButton is the high emphasis button.
	FilledButton ButtonKind = iota
	// TonalButton is the medium emphasis button.
	TonalButton
	// OutlinedButton is a button with a border.
	OutlinedButton
	// TextButton is the low emphasis button.
	TextButton
)

// ButtonSpec describes a button.
type ButtonSpec struct {
	// ID names the button for the automation of the end-to-end tests (Element.Key), as it is made.
	ID string
	// Kind is the style of the button.
	Kind ButtonKind
	// Label is the text of the button.
	Label string
	// Count is the number that the Label says, which rolls as it changes (Counted): the label is the line as it is said for the count that
	// is now (`Plan (3)`, `Plan (1,234)`), and the number is cut out of it (SplitNumber), with the separators of its groups of digits where
	// the language writes them. A label that says no number, as `Plan` does for none, is a plain label, whatever the count is, and so is one
	// that writes the count in more than one number (`jdk21 (21)` for 21), which cannot say which of them is the count: it has a number
	// to roll again as soon as the count is one that it writes once. The button is named by the whole label, and is as wide as the label and the places of its number. The label is one paragraph with the number in
	// it, which breaks where the plain label breaks, at every width of the button and every size of the text, but inside its number, which
	// is a box that does not break; and the census reads the one text, the whole label, as it reads the plain label, and tells the number
	// that the counter in it shows (Node.Counted). Whether the button has a count is read as it is made; the number follows the spec, and
	// the line is not made again as it changes, which would end its roll. It is nil for a label that says no number that changes.
	Count func() int
	// Name is the accessible name of the button where it has to say more than its label does, as which of the rows that
	// hold the same button it is of. It is empty for the label to be the name.
	Name string
	// Icon is the icon before the label, if any.
	Icon string
	// Tooltip is what a tip says beside the button: the key that presses it, where it has one. Empty for none.
	Tooltip string
	// OnClick runs when the button is clicked.
	OnClick func()
	// Disabled makes the button inert.
	Disabled bool
	// Danger makes a filled button the colour of errors, for destructive
	// actions.
	Danger bool
	// Content overrides the colour of the content when it is set.
	Content Color
}

// ButtonValue is what Button takes: a ButtonSpec, which it reads once, or a function giving one, which it follows.
type ButtonValue interface {
	ButtonSpec | func() ButtonSpec
}

const (
	buttonHeight = 40
	buttonIcon   = 20
	// buttonPadding is the padding in dp at each side of the content of a button; buttonGap the space between its icon
	// and its label, and buttonMinWidth the least that it is wide.
	buttonPadding  = 16
	buttonGap      = 8
	buttonMinWidth = 48
)

// colors are the colours of a style: container, content and border.
func (b ButtonSpec) colors() (container, content, border Color) {
	cs := &scheme
	switch b.Kind {
	case TonalButton:
		container, content = cs.SecondaryContainer, cs.OnSecondaryContainer
	case OutlinedButton:
		content, border = cs.Primary, cs.Outline
	case TextButton:
		content = cs.Primary
	default:
		container, content = cs.Primary, cs.OnPrimary
		if b.Danger {
			container, content = cs.Error, cs.OnError
		}
	}
	if b.Content.IsSet() {
		content = b.Content
	}
	if b.Disabled {
		content = cs.OnSurface.Alpha(0.38)
		if b.Kind == FilledButton || b.Kind == TonalButton {
			container = cs.OnSurface.Alpha(0.12)
		}
		if b.Kind == OutlinedButton {
			border = cs.OnSurface.Alpha(0.12)
		}
	}
	return container, content, border
}

// ButtonWidth is the width in dp of a button that has the room for its label, as it is laid out now: it follows the
// language, the font and the text scale, which a binding that calls it follows. A label that says a number that rolls (Count) is as wide as
// the line that the button draws (saidWidth) and not as the text that says it whole: the number has each of its digits as wide as the widest,
// which is the width of that text where the digits of the font are all that wide, and is not where they are not, or where a test has the text
// set wider (Tracking), which the places of a number do not carry. It reads Count, which a binding that calls it follows.
func ButtonWidth(k Ctx, b ButtonSpec) float32 {
	text := k.saidWidth(b.Label, b.Count, Type(LabelLarge), k.TextScale())
	width := 2*buttonPadding + text
	if b.Icon != "" {
		width += buttonIcon + buttonGap
	}
	return max(width, buttonMinWidth)
}

// Button is a Material 3 Expressive button: round at rest, and squarer while it
// is pressed (docs/en/dev/design-system.md#shape-morphing-on-interaction).
func Button[B ButtonValue](k Ctx, spec B) ui.Element {
	b := follow[ButtonSpec](spec)
	env := k.Env
	color := func(pick func(container, content, border Color) Color) func() s.Color {
		return func() s.Color { return pick(b().colors()).In(env.theme.Get()) }
	}
	content := color(func(_, content, _ Color) Color { return content })
	el, in, en := press(k, pressSpec{
		id: peek(b).ID, role: RoleButton,
		name: func() string {
			if name := b().Name; name != "" {
				return name
			}
			return b().Label
		},
		tooltip:  func() string { return b().Tooltip },
		disabled: func() bool { return b().Disabled },
		onClick:  func() func() { return peek(b).OnClick },
	})
	// The button breathes while the pointer is over it, and its corners pinch while it is pressed.
	in.breathes(k)
	pressed := k.Animate(func() float32 { return Flag(in.pressing()) }, FastSpatial)
	radius := func() float32 { return Lerp(buttonHeight/2, CornerSmall, pressed.Get()) }
	border := func() float32 {
		if _, _, border := b().colors(); border.IsSet() {
			return 1
		}
		return 0
	}
	// A button is never wider than what holds it: a label that has not the room, because the window is narrow, the text large or
	// the font wide, goes on as many lines as it needs, and the button is as high as they are, with the padding that makes a line
	// of it 40 dp high, the border included.
	el.Style(
		s.MinWidth(buttonMinWidth), s.MaxWidth(s.Percent(100)), s.PaddingX(buttonPadding), s.Gap(buttonGap), s.Radius(radius),
		s.Background(color(func(container, _, _ Color) Color { return container })), s.TextColor(content),
		s.MinHeight(buttonHeight), s.PaddingY(func() float32 { return (buttonHeight - Type(LabelLarge).Line - 2*border()) / 2 }),
		s.BorderWidth(border), s.BorderColor(color(func(_, _, border Color) Color { return border })),
	)
	paintPress(k, el, en, in, func() Radii { return Uniform(radius()) }, content)
	contentInk := func() Color {
		_, c, _ := b().colors()
		return c
	}
	return el.Children(func() {
		ui.Show(func() bool { return b().Icon != "" }, func() {
			Icon(k, func() string { return b().Icon }, buttonIcon, contentInk, 0)
		})
		ui.Show(func() bool { return b().Label != "" }, func() {
			label := func() string { return b().Label }
			plain := func() { Label(k, label, Type(LabelLarge), contentInk, Breakable()).Style(s.Shrink(1)) }
			if peek(b).Count == nil {
				plain()
				return
			}
			// A label that says its number rolls it, in a line that follows the label and the count, and is not made again as the number
			// changes; a label that says none is a plain label.
			count := func() int {
				if c := b().Count; c != nil {
					return c()
				}
				return -1
			}
			countedLabel(k, label, count, Type(LabelLarge), contentInk, 0, plain)
		})
		touchTarget(buttonHeight)
	})
}

// IconButtonKind is the style of an icon button.
type IconButtonKind int

// The styles of icon buttons.
const (
	// StandardIconButton has no container.
	StandardIconButton IconButtonKind = iota
	// FilledIconButton has a primary container.
	FilledIconButton
	// TonalIconButton has a secondary container.
	TonalIconButton
)

// IconButtonSpec describes an icon button.
type IconButtonSpec struct {
	// ID names the button for the automation of the end-to-end tests (Element.Key), as it is made.
	ID string
	// Kind is the style.
	Kind IconButtonKind
	// Icon is the icon.
	Icon string
	// Tooltip names the button, and shows when the pointer rests on it. It is
	// the accessible name of the button, unless Name says more.
	Tooltip string
	// Name is the accessible name of the button where it has to say more than the tooltip does: which of the rows that
	// hold the same button it is of, as "Mark nodejs as read" and "Mark java as read" in the rows of a list whose tooltip
	// is "Mark as read" in each. It is empty for the tooltip to be the name.
	Name string
	// OnClick runs when the button is clicked.
	OnClick func()
	// Disabled makes the button inert.
	Disabled bool
	// Busy, where it is not empty, shows a loading indicator in place of the icon, which it names for assistive technology:
	// what the button does is being done.
	Busy string
	// Selected tells that the button is a toggle that is on: its icon is
	// filled.
	Selected bool
	// Color overrides the colour of the icon when it is set.
	Color Color
	// Size is the diameter of the container in dp; 40 by default, as the button is made. The
	// button takes at least 48 dp for the pointer.
	Size float32
	// Rotation turns the icon, in degrees: the chevron of a button that
	// expands something.
	Rotation float32
	// Menu makes the button open a menu of entries below it, instead of
	// running OnClick; MenuAlignEnd aligns the menu with the end of the button. Whether the button has a menu is read as it
	// is made; the entries follow the spec.
	Menu         []MenuItem
	MenuAlignEnd bool
}

// IconButtonValue is what IconButton takes: an IconButtonSpec, which it reads once, or a function giving one, which it
// follows.
type IconButtonValue interface {
	IconButtonSpec | func() IconButtonSpec
}

// colors are the colours of the container and of the icon.
func (b IconButtonSpec) colors() (container, content Color) {
	cs := &scheme
	container, content = Fixed(s.Transparent), cs.OnSurfaceVariant
	switch b.Kind {
	case FilledIconButton:
		container, content = cs.Primary, cs.OnPrimary
	case TonalIconButton:
		container, content = cs.SecondaryContainer, cs.OnSecondaryContainer
	}
	if b.Color.IsSet() {
		content = b.Color
	}
	if b.Disabled {
		content = cs.OnSurface.Alpha(0.38)
		if b.Kind != StandardIconButton {
			container = cs.OnSurface.Alpha(0.12)
		}
	}
	return container, content
}

// IconButton is a button that shows only an icon. Its tooltip is its
// accessible name.
func IconButton[B IconButtonValue](k Ctx, spec B) ui.Element {
	b := follow[IconButtonSpec](spec)
	first := peek(b)
	env := k.Env
	diameter := first.Size
	if diameter == 0 {
		diameter = 40
	}
	box := max(48, diameter)
	var open *ui.Signal[bool]
	onClick := func() func() { return peek(b).OnClick }
	if len(first.Menu) > 0 {
		open = ui.NewSignal(false)
		onClick = func() func() { return func() { open.Set(!open.Peek()) } }
	}
	el, in, en := press(k, pressSpec{
		id: first.ID, role: RoleButton,
		// An empty name is the tooltip, which press falls back to.
		name:     func() string { return b().Name },
		tooltip:  func() string { return b().Tooltip },
		selected: func() bool { return b().Selected },
		disabled: func() bool { return b().Disabled },
		onClick:  onClick,
	})
	pressed := k.Animate(func() float32 { return Flag(in.pressing()) }, FastSpatial)
	layer := k.Animate(in.layer, FastEffects)
	radius := func() float32 { return Lerp(diameter/2, CornerMedium, pressed.Get()) }
	container := func() s.Color {
		c, _ := b().colors()
		return c.In(env.theme.Get())
	}
	content := func() Color {
		_, c := b().colors()
		return c
	}
	// The ring of the keyboard focus is around the disc, not around the room that the button takes for the pointer.
	el.Style(s.Width(box), s.Height(box), s.NoShrink(true)).FocusRing(false)
	disc := func(r ui.Rect, grow float32) ui.Rect {
		return ui.Rect{X: r.X + (r.W-diameter)/2 - grow, Y: r.Y + (r.H-diameter)/2 - grow, W: diameter + 2*grow, H: diameter + 2*grow}
	}
	paints(k, el, en, func(p *ui.Painter, r ui.Rect) {
		theme := env.theme.Peek()
		radii := Uniform(ui.Untrack(radius))
		ink := k.Now(ui.Untrack(content))
		fillRRect(p, disc(r, 0), radii, ui.Untrack(container))
		fillRRect(p, disc(r, 0), radii, ink.Alpha(layer.Peek()))
		// The light under the pointer and the ripple of a press are the disc's, not the room that it takes for the pointer.
		in.drawGlow(p, r, disc(r, 0), radii, ink, layer.Peek(), theme)
		in.drawRipple(p, r, disc(r, 0), radii, ink, theme)
	}, func(p *ui.Painter, r ui.Rect) {
		theme := env.theme.Peek()
		in.drawRing(p, disc(r, 0), Uniform(ui.Untrack(radius)), theme.Colors.Secondary, theme)
	})
	ui.Effect(func() {
		radius()
		container()
		content()
		layer.Get()
		in.keyboard()
		el.Repaint()
	})
	el.Children(func() {
		ui.Show(func() bool { return b().Busy != "" }, func() {
			LoadingIndicator(k, func() LoadingSpec { return LoadingSpec{ID: first.ID + "-busy", Size: 24, Label: b().Busy} })
		}, func() {
			// The icon of a toggle that is on is filled.
			iconOf(k, func() string { return b().Icon }, 24, content, nil, func() bool { return b().Selected }).
				Style(s.Rotate(func() float32 { return b().Rotation }))
		})
	})
	if open != nil {
		Menu(k, el, open, func() []MenuItem { return b().Menu }, MenuOptions{AlignEnd: first.MenuAlignEnd})
	}
	return el
}

// FABSpec describes a floating action button.
type FABSpec struct {
	// ID names the button for the automation of the end-to-end tests (Element.Key), as it is made.
	ID string
	// Icon is the icon.
	Icon string
	// Label is shown next to the icon of an extended button, as much of it as
	// Expansion (0 to 1) reveals.
	Label string
	// Expansion is how far the button is extended: 0 is the icon alone.
	Expansion float32
	// Tooltip names the button when it shows only its icon.
	Tooltip string
	// OnClick runs when the button is clicked.
	OnClick func()
	// Disabled makes the button inert.
	Disabled bool
}

// FABValue is what FAB takes: a FABSpec, which it reads once, or a function giving one, which it follows.
type FABValue interface {
	FABSpec | func() FABSpec
}

// FAB is a floating action button: a primary container with an icon, and a label
// when it is extended.
func FAB[B FABValue](k Ctx, spec B) ui.Element {
	b := follow[FABSpec](spec)
	cs := k.Colors()
	el, in, en := press(k, pressSpec{
		id: peek(b).ID, role: RoleButton,
		name: func() string { return b().Label },
		tooltip: func() string {
			if f := b(); f.Expansion < 0.5 && f.Label != "" {
				return f.Label
			}
			return b().Tooltip
		},
		disabled: func() bool { return b().Disabled },
		onClick:  func() func() { return peek(b).OnClick },
	})
	expansion := func() float32 { return clamp01(b().Expansion) }
	el.Style(s.Height(56), s.PaddingX(16), s.Radius(CornerLarge), k.Background(cs.PrimaryContainer), k.TextColor(cs.OnPrimaryContainer),
		s.Justify(s.Start), s.NoShrink(true), k.Elevation(1))
	paintPress(k, el, en, in, func() Radii { return Uniform(CornerLarge) }, k.Color(cs.OnPrimaryContainer))
	return el.Children(func() {
		Icon(k, func() string { return b().Icon }, 24, cs.OnPrimaryContainer, 0)
		ui.Show(func() bool { return b().Label != "" && expansion() > 0 }, func() {
			room := func() float32 {
				label, _ := k.Measure(b().Label, Type(TitleSmall), k.TextScale(), 0)
				return (label + 12 + 4) * expansion()
			}
			ui.Box().Style(s.Width(room), s.NoShrink(true), s.Overflow(s.ClipX)).Children(func() {
				Line(k, func() string { return b().Label }, Type(TitleSmall), cs.OnPrimaryContainer).
					Style(s.MarginStart(12), s.Opacity(func() float32 { return clamp01((expansion() - 0.5) * 2) }), s.NoShrink(true), s.NoWrap(true))
			})
		})
	})
}

// TagSpec describes a tag.
type TagSpec struct {
	// Label is the text.
	Label string
	// Icon is an icon before the text, if any.
	Icon string
	// Emphasized uses the tertiary container instead of the neutral one.
	Emphasized bool
}

// TagValue is what Tag takes: a TagSpec, which it reads once, or a function giving one, which it follows.
type TagValue interface {
	TagSpec | func() TagSpec
}

// Tag is a small label in a pill: the current version, a note such as LTS.
func Tag[T TagValue](k Ctx, spec T) ui.Element {
	t := follow[TagSpec](spec)
	colors := func() (background, foreground Color) {
		cs := &scheme
		if t().Emphasized {
			return cs.TertiaryContainer, cs.OnTertiaryContainer
		}
		return cs.SurfaceContainerHighest, cs.OnSurfaceVariant
	}
	foreground := func() Color {
		_, f := colors()
		return f
	}
	// A tag is as wide as its label, and shrinks when the room is short, where the label goes on as many lines as it needs.
	return ui.Row().Style(s.Padding(3, 10), s.Gap(4), s.Radius(CornerFull), s.Shrink(1), s.MinWidth(0),
		s.Background(func() s.Color {
			b, _ := colors()
			return b.In(k.Env.theme.Get())
		})).Children(func() {
		ui.Show(func() bool { return t().Icon != "" }, func() {
			Icon(k, func() string { return t().Icon }, 16, foreground, 1)
		})
		Label(k, func() string { return t().Label }, Type(LabelMedium), foreground, Breakable()).Style(s.Shrink(1))
	})
}
