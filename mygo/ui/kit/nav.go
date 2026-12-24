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
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// NavDestination is a destination of the navigation rail or bar.
type NavDestination struct {
	// Icon is the icon, filled while the destination is selected.
	Icon string
	// Label names the destination.
	Label string
	// Badge shows a count on the icon when it is above zero.
	Badge int
	// BadgeName says what the count is, for assistive technology, which reads it after the label of the destination: the
	// button is named by its label, and a screen reader that reached it would not read the digits drawn on its icon. It is
	// empty where the destination has no badge, and never part of the name, which the label alone is.
	BadgeName string
	// Tooltip shows as the pointer rests on the destination, as to say the keys that open it; none shows without one.
	Tooltip string
	// Mods and Key are the keys that open the destination, which assistive technology reads with it; none where Key is 0.
	Mods ui.Modifiers
	Key  ui.Key
}

// NavSwitcher is the button of the navigation rail, above the destinations, that
// names what they are of, such as the environment that vfox runs in, and switches
// it.
type NavSwitcher struct {
	// Icon is the icon of its kind, Label its name and Detail how it is.
	Icon, Label, Detail string
	// Health marks the icon.
	Health Health
	// Tooltip names the action, such as switching the environment.
	Tooltip string
	// OnClick opens the choice of another.
	OnClick func()
}

// NavRailSpec describes the navigation rail of Material 3 Expressive
// (docs/en/dev/design-system.md#components): 96 dp wide with the labels under the
// icons, or 240 dp wide with the labels next to them, with a menu button that
// switches between the two, a switcher of what the destinations are of, and a
// floating action button.
type NavRailSpec struct {
	// ID names the rail for the automation of the end-to-end tests (Element.Key), as it is made.
	ID string
	// Destinations are the destinations, each kept while the rail has as many.
	Destinations []NavDestination
	// Selected is the index of the selected destination.
	Selected int
	// OnSelect runs with the index of the destination the user chose.
	OnSelect func(index int)
	// Expanded says whether the labels are next to the icons.
	Expanded bool
	// OnExpandedChange runs when the user presses the menu button.
	OnExpandedChange func(expanded bool)
	// ExpandTooltip and CollapseTooltip name the menu button.
	ExpandTooltip, CollapseTooltip string
	// Switcher is the switcher under the menu button; nil leaves it out.
	Switcher *NavSwitcher
	// FABIcon and FABLabel make the floating action button; it is left out
	// when OnFAB is nil.
	FABIcon, FABLabel string
	OnFAB             func()
	// FABTooltip shows beside the floating action button while it shows its icon alone, and FABMods and FABKey are the keys
	// that press it, which assistive technology reads with it; none where FABKey is 0.
	FABTooltip string
	FABMods    ui.Modifiers
	FABKey     ui.Key
}

// NavRailValue is what NavRail takes: a NavRailSpec, which it reads once, or a function giving one, which it follows.
type NavRailValue interface {
	NavRailSpec | func() NavRailSpec
}

const (
	railCollapsed = 96
	railExpanded  = 240
	// railExpandedLabelRoom is the room in dp of the label of a destination of the expanded rail: beside the icon, within
	// the indicator.
	railExpandedLabelRoom = railExpanded - (12 + 16 + 24 + 12) - 24
	// NavBarHeight is the height of the navigation bar in dp, where the text of the system is not larger than usual; BarHeight is
	// what it is where it is.
	NavBarHeight = 64
	// barPadding is the room in dp of the navigation bar above the indicator of a destination and below its label, as the bar
	// of Material 3 Expressive has it.
	barPadding = 6
)

// BarHeight is the least height in dp of the navigation bar: NavBarHeight, which holds the icon and a label of 16 dp, and more where the
// labels are larger, to the size that they are read at most (barLabelMaxScale). The bar is as high as its labels are, too, and a line of
// text is higher than the one that a label asks for where the font has a higher one, or the one that Han characters fall back to: 18 dp
// for 16 in Noto Sans CJK, 22 for 20.8 in Noto Sans. A binding that calls it follows the text scale.
func BarHeight(k Ctx) float32 { return barHeight(k.Theme()) }

func barHeight(t *Theme) float32 {
	return NavBarHeight + Type(LabelMedium).Line*max(min(t.TextScale, barLabelMaxScale)-1, 0)
}

// barGrowth is how much higher than NavBarHeight the bar is at the most, with a line that is a few dp higher than the one that a label
// asks for (barLineSlack) at the size that the labels are read at most.
func barGrowth() float32 { return Type(LabelMedium).Line*(barLabelMaxScale-1) + barLineSlack }

// barLineSlack is how many dp higher than the line that a label asks for the line of a font may be, in the bar: 6 dp is more than the
// fonts that were seen need (2 to 3 dp), and the census looks for the bar among the buttons of the window by its height.
const barLineSlack = 6

// indexes are the indexes of a list of n.
func indexes(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i
	}
	return out
}

// NavRail is the navigation rail; it is as high as the space it is given, and
// grows and shrinks between its two widths on a spatial spring.
func NavRail[R NavRailValue](k Ctx, spec R) ui.Element {
	r := follow[NavRailSpec](spec)
	rail := ui.Column().Style(s.Height(s.Fill), s.NoShrink(true), s.Align(s.Start), s.Padding(16, 0, 0, 0))
	if id := peek(r).ID; hasKey(id) {
		rail.Key(id)
	}
	t := k.Animate(func() float32 { return Flag(r().Expanded) }, DefaultSpatial)
	width := func() float32 { return Lerp(railCollapsed, railExpanded, t.Get()) }
	rail.Style(s.Width(width))
	return rail.Children(func() {
		// The menu button is centred over the collapsed rail and aligned with the
		// icons of the items when expanded.
		IconButton(k, func() IconButtonSpec {
			spec := r()
			tooltip, icon := spec.ExpandTooltip, "menu"
			if spec.Expanded {
				tooltip, icon = spec.CollapseTooltip, "menuOpen"
			}
			return IconButtonSpec{ID: "menu", Icon: icon, Tooltip: tooltip, OnClick: func() {
				now := peek(r)
				now.OnExpandedChange(!now.Expanded)
			}}
		}).Style(s.Margin(func() s.Edges { return s.Pad(0, 0, 8, Lerp((railCollapsed-48)/2, 16, t.Get())) }))
		ui.Show(func() bool { return r().Switcher != nil }, func() {
			navSwitcher(k, func() NavSwitcher {
				if sw := r().Switcher; sw != nil {
					return *sw
				}
				return NavSwitcher{}
			}, t, width)
		})
		ui.Show(func() bool { return r().OnFAB != nil }, func() {
			FAB(k, func() FABSpec {
				spec := r()
				return FABSpec{
					ID: "fab", Icon: spec.FABIcon, Label: spec.FABLabel, Tooltip: spec.FABTooltip, Expansion: t.Get(),
					OnClick: func() { peek(r).OnFAB() },
				}
			}).KeyShortcuts(peek(r).FABMods, peek(r).FABKey).Style(s.Margin(func() s.Edges { return s.Pad(0, 0, 24, Lerp((railCollapsed-56)/2, 12, t.Get())) }))
		}, func() {
			Gap(k, 0, 16)
		})
		// An item is as high as its label needs, which is more than the 16 dp of a line at 100 % where the text is larger.
		labelScale := ui.NewMemo(func() float32 { return railLabelScale(k, r()) })
		expandedScale := ui.NewMemo(func() float32 {
			return fitLabelScale(k, r().Destinations, Type(LabelLarge), railExpandedLabelRoom, k.TextScale())
		})
		itemHeight := func() float32 {
			tv := t.Get()
			return Lerp(64, 56, tv) + 4 + Type(LabelMedium).Line*max(labelScale.Get()-1, 0)*(1-tv)
		}
		// The destinations are one stop of Tab, which the arrows move among.
		ui.Column().Role(ui.RoleNavigation).FocusGroup(ui.Vertical).Style(s.Align(s.Start), s.NoShrink(true)).Children(func() {
			ui.For(func() []int { return indexes(len(r().Destinations)) }, func(i int) int { return i }, func(index int) {
				railItem(k, r, changes[NavRailSpec](spec), index, t, width, itemHeight, labelScale.Get, expandedScale.Get)
			})
		})
	})
}

// destination is the destination of the index, as the rail or the bar has it now.
func destination(destinations []NavDestination, index int) NavDestination {
	if index < len(destinations) {
		return destinations[index]
	}
	return NavDestination{}
}

func railItem(k Ctx, r func() NavRailSpec, follows bool, index int, t *ui.Animated, width, height, labelScale, expandedScale func() float32) {
	cs := k.Colors()
	env := k.Env
	d := func() NavDestination { return destination(r().Destinations, index) }
	selected := func() bool { return index == r().Selected }
	el, in, en := press(k, pressSpec{
		id: strconv.Itoa(index), role: RoleButton,
		name: func() string { return d().Label }, selected: selected,
		onClick: func() func() { return func() { peek(r).OnSelect(index) } },
	})
	describeDestination(el, d)
	rove(el, follows, selected)
	currentPage(el, follows, selected)
	selection := k.Animate(func() float32 { return Flag(selected()) }, FastSpatial)
	fill := k.Animate(func() float32 { return Flag(selected()) }, FastEffects)
	layer := k.Animate(in.layer, FastEffects)
	// Collapsed: a 56 × 32 indicator with the label below it. Expanded: a 56 dp
	// high indicator around the icon and the label.
	indicator := func() ui.Rect {
		return lerpRect(ui.Rect{X: (railCollapsed - 56) / 2, Y: 4, W: 56, H: 32}, ui.Rect{X: 12, Y: 0, W: width() - 24, H: 56}, t.Get())
	}
	el.Style(s.Width(width), s.Height(height), s.NoShrink(true), s.Background(s.Transparent)).FocusRing(false)
	drawNavIndicator(k, el, en, func() (ui.Rect, ui.Rect) {
		ind := indicator()
		// The indicator grows out of the centre of the icon.
		return scaleRectX(ind, 0.5+0.5*min(max(selection.Get(), 0), 1.2)), ind
	}, selection, layer, in)
	iconColor := func() Color {
		if selected() {
			return cs.OnSecondaryContainer
		}
		return cs.OnSurfaceVariant
	}
	el.Children(func() {
		navIcon(k, d, iconColor, fill.Get, selected).Style(s.Position(s.Absolute),
			s.Left(func() float32 { ind := indicator(); return Lerp(ind.X+ind.W/2, ind.X+16+12, t.Get()) - 12 }),
			s.Top(func() float32 { ind := indicator(); return ind.Y + ind.H/2 - 12 }))
		ui.Show(func() bool { return 1-t.Get()*2 > 0 }, func() {
			Line(k, func() string { return d().Label }, Type(LabelMedium), func() Color {
				if selected() {
					return cs.Secondary
				}
				return cs.OnSurfaceVariant
			}, Centered(), scaleCapOf(labelScale), weightOf(func() int { return navWeight(selected()) })).
				Style(s.Position(s.Absolute), s.Left(0), s.Top(func() float32 { ind := indicator(); return ind.Y + ind.H + 4 }), s.Width(railCollapsed),
					s.Opacity(func() float32 { return 1 - t.Get()*2 }))
		})
		ui.Show(func() bool { return (t.Get()-0.5)*2 > 0 }, func() {
			Line(k, func() string { return d().Label }, Type(LabelLarge), func() Color {
				if selected() {
					return cs.OnSecondaryContainer
				}
				return cs.OnSurfaceVariant
			}, scaleCapOf(expandedScale), weightOf(func() int { return navWeight(selected()) })).
				Style(s.Position(s.Absolute), s.Left(func() float32 { return indicator().X + 16 + 24 + 12 }),
					s.Top(func() float32 {
						ind := indicator()
						line := Type(LabelLarge).Line * min(env.theme.Get().TextScale, expandedScale())
						return ind.Y + (ind.H-line)/2
					}),
					s.Width(func() float32 { return max(0, width()-(indicator().X+16+24+12)-24) }),
					s.Opacity(func() float32 { return (t.Get() - 0.5) * 2 }))
		})
		destinationTip(k, d)
	})
}

// rove has Tab stop at the destination on show alone among the destinations, as at a group of radio buttons: the arrows
// move among them. follows says that the destination on show may change.
func rove(el ui.Element, follows bool, selected func() bool) {
	stop := func() { el.TabStop(selected()) }
	if !follows {
		stop()
		return
	}
	ui.Effect(stop)
}

// describeDestination has assistive technology read what the badge of a destination counts, and its keys.
func describeDestination(el ui.Element, d func() NavDestination) {
	if first := ui.Untrack(d); first.Key != 0 {
		el.KeyShortcuts(first.Mods, first.Key)
	}
	el.Description(func() string { return d().BadgeName })
}

// destinationTip is a layer over a destination that shows its tooltip, as the keys that open it: on the destination
// itself, assistive technology would read the tooltip besides the count of its badge. It is made last, over the others.
func destinationTip(k Ctx, d func() NavDestination) {
	if ui.Untrack(d).Tooltip == "" {
		return
	}
	tip := ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0)).AccessHidden(true)
	tooltipOf(k, tip, func() string { return d().Tooltip })
}

// currentPage tells assistive technology which destination is the page on show: as the current page on a computer, and
// as selected on a phone, whose accessibility reads the one and not the other. follows says that the destination on show
// may change.
func currentPage(el ui.Element, follows bool, selected func() bool) {
	el.AccessSelected(selected)
	mark := func() {
		current := ui.CurrentNone
		if selected() {
			current = ui.CurrentPage
		}
		el.Current(current)
	}
	if !follows {
		mark()
		return
	}
	ui.Effect(mark)
}

// navWeight is the weight of the label of a destination: bold when it is selected.
func navWeight(selected bool) int {
	if selected {
		return 700
	}
	return 500
}

// navSwitcher draws the switcher of the rail: collapsed, a rounded square with the
// icon and the name under it; expanded, a bar with the icon, the name, how it is and
// the sign of a choice. The one fades into the other as the rail grows.
func navSwitcher(k Ctx, sw func() NavSwitcher, t *ui.Animated, width func() float32) {
	cs := k.Colors()
	env := k.Env
	name := func() string {
		w := sw()
		if w.Detail != "" {
			return w.Label + ", " + w.Detail
		}
		return w.Label
	}
	el, in, en := press(k, pressSpec{
		id: "switcher", role: RoleButton, name: name,
		tooltip: func() string { return sw().Tooltip },
		onClick: func() func() { return peek(sw).OnClick },
	})
	layer := k.Animate(in.layer, FastEffects)
	// The surface of the switcher takes its state layer and its focus ring.
	surface := func(box ui.Element) ui.Element {
		box.Draw(func(p *ui.Painter, r ui.Rect) {
			th := env.theme.Peek()
			ink := cs.OnSurface.In(th)
			fillRRect(p, r, Uniform(CornerLarge), cs.SurfaceContainerHighest.In(th))
			fillRRect(p, r, Uniform(CornerLarge), ink.Alpha(layer.Peek()))
			// The light, the ripple and the ring are those of the surface, though the pointer is kept in the box of the switcher.
			in.drawGlow(p, el.LayoutBounds(), r, Uniform(CornerLarge), ink, layer.Peek(), th)
			in.drawRipple(p, el.LayoutBounds(), r, Uniform(CornerLarge), ink, th)
			in.drawRing(p, r, Uniform(CornerLarge), th.Colors.Secondary, th)
		})
		ui.Effect(func() {
			layer.Get()
			in.keyboard()
			box.Repaint()
		})
		return box
	}
	badge := func() {
		ui.Box().Style(s.Width(24), s.Height(24), s.NoShrink(true)).Children(func() {
			Icon(k, func() string { return sw().Icon }, 24, cs.OnSurface, 0)
			healthMark(k, func() Health { return sw().Health }).Style(s.Position(s.Absolute), s.Left(15), s.Top(-6))
		})
	}
	el.Style(s.Width(width), s.NoShrink(true), s.Margin(0, 0, 12, 0), s.Background(s.Transparent)).FocusRing(false)
	paints(k, el, en, nil, nil)
	el.Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.DynamicOn(func() bool { return t.Get() < 0.5 }, func(collapsed bool) {
				if collapsed {
					ui.Column().Key("collapsed").Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4), s.Opacity(func() float32 { return 1 - 2*t.Get() })).
						Children(func() {
							surface(ui.Box().Style(s.Width(56), s.Height(56), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center))).Children(badge)
							// A name that does not fit the rail goes on a second line, at the size of the
							// text of the system up to what fits there.
							scale := func() float32 {
								return fitLabelScale(k, []NavDestination{{Label: sw().Label}}, Type(LabelMedium), railCollapsed-navLabelMargin, k.TextScale())
							}
							Label(k, func() string { return sw().Label }, Type(LabelMedium), cs.OnSurfaceVariant, Centered(), scaleCapOf(scale), Lines(2), Breakable()).
								Style(s.MaxWidth(railCollapsed - navLabelMargin))
						})
					return
				}
				bar := ui.Row().Key("expanded").Style(s.Width(func() float32 { return width() - 24 }), s.MinHeight(56), s.NoShrink(true),
					s.Padding(8, 12, 8, 16), s.Gap(12), s.Align(s.Center), s.Opacity(func() float32 { return 2*t.Get() - 1 }))
				surface(bar).Children(func() {
					badge()
					ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
						Label(k, func() string { return sw().Label }, Type(TitleSmall), cs.OnSurface, Lines(3), Breakable())
						ui.Show(func() bool { return sw().Detail != "" }, func() {
							Label(k, func() string { return sw().Detail }, Type(BodySmall), cs.OnSurfaceVariant, Lines(3), Breakable())
						})
					})
					Icon(k, "envSwitch", 20, cs.OnSurfaceVariant, 0)
				})
			})
		})
	})
}

// healthMark is the mark of a health at the top end of an icon: a dot for what works
// or does not run, a sign for a limit or a failure.
func healthMark(k Ctx, health func() Health) ui.Element {
	cs := k.Colors()
	mark := ui.Box().Style(s.Width(12), s.Height(12), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(6),
		s.Background(func() s.Color {
			if health() == HealthUnknown {
				return s.Transparent
			}
			return cs.SurfaceContainerHighest.In(k.Env.theme.Get())
		}))
	return mark.Children(func() {
		ui.DynamicOn(health, func(h Health) {
			switch h {
			case HealthGood:
				ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), k.Background(cs.Primary))
			case HealthOff:
				ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.BorderWidth(1.5), k.BorderColor(cs.Outline))
			case HealthWarning, HealthError:
				icon := "warning"
				if h == HealthError {
					icon = "error"
				}
				Icon(k, icon, 12, cs.Error, 1)
			}
		})
	})
}

// navIcon is the icon of a destination, a 24 dp box with the badge at its top end. The icon bounces as the destination becomes
// selected (iconBounce), and the badge, which is not part of the icon, does not: it pops in and out as its count comes and goes, and
// rolls as it changes (badgeLife).
func navIcon(k Ctx, d func() NavDestination, col func() Color, fill func() float32, selected func() bool) ui.Element {
	return ui.Box().Style(s.Width(24), s.Height(24), s.NoShrink(true)).Children(func() {
		bounce := iconBounce(k, selected)
		iconOf(k, func() string { return d().Icon }, 24, col, fill, never).Style(ui.LivePose(func() s.Transform {
			return s.Transform{Scale: bounce.Get()}
		}))
		count := func() int { return d().Badge }
		life := newBadgeLife(k, count)
		ui.Show(life.shown.Get, func() {
			badge(k, life, life.count(count)).Style(s.Position(s.Absolute), s.Left(16), s.Top(-4))
		})
	})
}

// badge is the count at the top end of an icon: a pill of the error colour, which pops in and out on the fast spatial spring (life),
// and the digits of the count over it, which roll as it changes (CounterCapped) and come and go with the pill. The count is as large
// as the labels are read, and no larger, and the badge is as high as its line: a count of 22 dp was drawn in a badge of 16, as high as
// the digit. The pill is the sibling of the digits and not their parent, since what is scaled is drawn again at its scale, and a
// digit would make a font of each size that it passes through.
func badge(k Ctx, life *badgeLife, count func() int) ui.Element {
	cs := k.Colors()
	height := func() float32 { return Type(LabelSmall).Line * max(min(k.TextScale(), barLabelMaxScale), 1) }
	return ui.Row().Style(s.Height(height), s.MinWidth(height), s.PaddingX(4), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).
		Children(func() {
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
				s.Radius(func() float32 { return height() / 2 }), k.Background(cs.Error), ui.LivePose(life.scale))
			CounterCapped(k, count, Type(LabelSmall), cs.OnError, barLabelMaxScale, life.ink)
		})
}

// drawNavIndicator draws the indicator of a destination, its state layer and its
// focus ring, and tells the census where the destination is. rects gives the indicator as it grows and as it rests, in
// the box of the destination.
func drawNavIndicator(k Ctx, el ui.Element, en *entry, rects func() (grown, indicator ui.Rect), selection, layer *ui.Animated, in *interaction) {
	cs := k.Colors()
	env := k.Env
	paints(k, el, en, func(p *ui.Painter, r ui.Rect) {
		th := env.theme.Peek()
		grown, _ := peek2(rects)
		g := ui.Rect{X: r.X + grown.X, Y: r.Y + grown.Y, W: grown.W, H: grown.H}
		radii := Uniform(g.H / 2)
		ink := cs.OnSurface.In(th)
		fillRRect(p, g, radii, cs.SecondaryContainer.In(th).Alpha(clamp01(selection.Peek())))
		fillRRect(p, g, radii, ink.Alpha(layer.Peek()))
		// The light under the pointer and the ripple of a press are the indicator's, not the room that the destination takes.
		in.drawGlow(p, r, g, radii, ink, layer.Peek(), th)
		in.drawRipple(p, r, g, radii, ink, th)
	}, func(p *ui.Painter, r ui.Rect) {
		th := env.theme.Peek()
		_, ind := peek2(rects)
		in.drawRing(p, ui.Rect{X: r.X + ind.X, Y: r.Y + ind.Y, W: ind.W, H: ind.H}, Uniform(ind.H/2), th.Colors.Secondary, th)
	})
	ui.Effect(func() {
		rects()
		selection.Get()
		layer.Get()
		in.keyboard()
		el.Repaint()
	})
}

func lerpRect(a, b ui.Rect, t float32) ui.Rect {
	return ui.Rect{X: Lerp(a.X, b.X, t), Y: Lerp(a.Y, b.Y, t), W: Lerp(a.W, b.W, t), H: Lerp(a.H, b.H, t)}
}

func scaleRectX(r ui.Rect, scale float32) ui.Rect {
	centre := r.X + r.W/2
	half := r.W / 2 * scale
	return ui.Rect{X: centre - half, Y: r.Y, W: half * 2, H: r.H}
}

// NavBarSpec describes the navigation bar of Material 3 for compact windows: the
// destinations at the bottom, the selected one on an indicator.
type NavBarSpec struct {
	// ID names the bar for the automation of the end-to-end tests (Element.Key), as it is made.
	ID string
	// Destinations are the destinations, each kept while the bar has as many.
	Destinations []NavDestination
	// Selected is the index of the selected destination.
	Selected int
	// OnSelect runs with the index of the destination the user chose.
	OnSelect func(index int)
}

// NavBarValue is what NavBar takes: a NavBarSpec, which it reads once, or a function giving one, which it follows.
type NavBarValue interface {
	NavBarSpec | func() NavBarSpec
}

// NavBar is the navigation bar: as wide as the space it is given.
func NavBar[B NavBarValue](k Ctx, spec B) ui.Element {
	b := follow[NavBarSpec](spec)
	cs := k.Colors()
	bar := ui.Row().Style(s.MinHeight(func() float32 { return BarHeight(k) }), s.NoShrink(true), s.Align(s.Stretch), k.Background(cs.SurfaceContainer))
	if id := peek(b).ID; hasKey(id) {
		bar.Key(id)
	}
	size := ui.Current().Size()
	return bar.Children(func() {
		labelScale := ui.NewMemo(func() float32 { return barLabelScale(k, b(), size.Get().Width) })
		// The destinations are one stop of Tab, which the arrows move among.
		ui.Row().Role(ui.RoleNavigation).FocusGroup(ui.Horizontal).Style(s.Grow(1), s.Align(s.Stretch)).Children(func() {
			ui.For(func() []int { return indexes(len(b().Destinations)) }, func(i int) int { return i }, func(index int) {
				barItem(k, b, changes[NavBarSpec](spec), index, labelScale.Get)
			})
		})
	})
}

// barLabelMaxScale is the text scale beyond which the labels of the navigation bar do not grow: each destination has its
// share of the window to be read in, and the bar is as high as it is.
const barLabelMaxScale = 1.3

// navLabelMargin is the room in dp that a label of a destination leaves in its slot, between itself and what is beside it.
const navLabelMargin = 8

// fitLabelScale is the text scale of the labels of the destinations, which have a room that does not grow with the text: the text
// scale of the system, up to limit, and less where the longest of the labels does not fit the room, down to 100 %. A label that does
// not fit at that size is cut with an ellipsis, as the text of the interface is where it has not the room, and the size of the text
// is not made less than it is. A binding that calls it follows the text scale.
func fitLabelScale(k Ctx, destinations []NavDestination, style TextStyle, room, limit float32) float32 {
	textScale := k.TextScale()
	floor := min(1, textScale)
	scale := min(textScale, limit)
	for _, d := range destinations {
		// The label of the selected destination is bold, which is the widest that a label is.
		natural, _ := k.Measure(d.Label, style.WithWeight(700), 1, 0)
		if natural > 0 {
			scale = min(scale, room/natural)
		}
	}
	return max(scale, floor)
}

// barLabelScale is the text scale of the labels of the bar: each has its share of the window.
func barLabelScale(k Ctx, b NavBarSpec, windowWidth float32) float32 {
	room := windowWidth/float32(max(1, len(b.Destinations))) - navLabelMargin
	return fitLabelScale(k, b.Destinations, Type(LabelMedium), room, barLabelMaxScale)
}

// railLabelScale is the text scale of the labels of the rail when it is collapsed, which are under the icons, in the width of the rail.
func railLabelScale(k Ctx, r NavRailSpec) float32 {
	return fitLabelScale(k, r.Destinations, Type(LabelMedium), railCollapsed-navLabelMargin, k.TextScale())
}

func barItem(k Ctx, b func() NavBarSpec, follows bool, index int, labelScale func() float32) {
	cs := k.Colors()
	env := k.Env
	d := func() NavDestination { return destination(b().Destinations, index) }
	selected := func() bool { return index == b().Selected }
	el, in, en := press(k, pressSpec{
		id: strconv.Itoa(index), role: RoleButton,
		name: func() string { return d().Label }, selected: selected,
		onClick: func() func() { return func() { peek(b).OnSelect(index) } },
	})
	describeDestination(el, d)
	rove(el, follows, selected)
	currentPage(el, follows, selected)
	selection := k.Animate(func() float32 { return Flag(selected()) }, FastSpatial)
	fill := k.Animate(func() float32 { return Flag(selected()) }, FastEffects)
	layer := k.Animate(in.layer, FastEffects)
	el.Style(s.Grow(1), s.Basis(0), s.Align(s.Start), s.Justify(s.Start)).FocusRing(false)
	barIndicator := func(r ui.Rect) ui.Rect { return ui.Rect{X: r.X + (r.W-64)/2, Y: r.Y + barPadding, W: 64, H: 32} }
	paints(k, el, en, func(p *ui.Painter, r ui.Rect) {
		th := env.theme.Peek()
		grown := scaleRectX(barIndicator(r), 0.5+0.5*min(max(selection.Peek(), 0), 1.2))
		radii := Uniform(grown.H / 2)
		ink := cs.OnSurface.In(th)
		fillRRect(p, grown, radii, cs.SecondaryContainer.In(th).Alpha(clamp01(selection.Peek())))
		fillRRect(p, grown, radii, ink.Alpha(layer.Peek()))
		in.drawGlow(p, r, grown, radii, ink, layer.Peek(), th)
		in.drawRipple(p, r, grown, radii, ink, th)
	}, func(p *ui.Painter, r ui.Rect) {
		th := env.theme.Peek()
		indicator := barIndicator(r)
		in.drawRing(p, indicator, Uniform(indicator.H/2), th.Colors.Secondary, th)
	})
	ui.Effect(func() {
		selection.Get()
		layer.Get()
		in.keyboard()
		el.Repaint()
	})
	iconColor := func() Color {
		if selected() {
			return cs.OnSecondaryContainer
		}
		return cs.OnSurfaceVariant
	}
	labelColor := func() Color {
		if selected() {
			return cs.OnSurface
		}
		return cs.OnSurfaceVariant
	}
	el.Children(func() {
		// The icon is centred in the indicator, and the label has the room of the bar below it.
		ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(barPadding+4, 0, barPadding, 0), s.Gap(8)).Children(func() {
			navIcon(k, d, iconColor, fill.Get, selected)
			Line(k, func() string { return d().Label }, Type(LabelMedium), labelColor, Centered(), scaleCapOf(labelScale),
				weightOf(func() int { return navWeight(selected()) })).Style(s.MaxWidth(100))
		})
		destinationTip(k, d)
	})
}
