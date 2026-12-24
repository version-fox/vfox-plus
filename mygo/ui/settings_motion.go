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

package ui

// The motion of the settings (docs/en/dev/design-system.md#the-primitives-of-motion, #awake-on-touch and #settings-in-motion): the
// groups of the page come in one after another, a setting that changed pulses the icon of its row once, the colours of the
// appearance pop as they arrive and the one that is chosen grows a ring, and the links of the About group lift. Nothing here has a
// clock of its own or runs at rest: each is a spring of the kit that a touch sets off, which asks for frames only while it moves, and
// each is in its place at once where the theme or the desktop asks for less motion (Theme.Still).

import (
	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// SwatchFrom is the size, as a share of its own, that a colour swatch starts from as it pops in; the fast spatial spring takes it past
// its size by a few per cent and back.
const swatchFrom = 0.5

// The ring of the colour that is chosen: it grows out of the swatch, which is swatchRadius dp from its middle to its edge, to
// swatchRing dp from its middle to its outer edge, and is swatchRingWidth dp thick, which leaves 2 dp of the page between the two.
const (
	swatchRadius    = 20
	swatchRing      = 24
	swatchRingWidth = 2
)

// comesIn makes a group of the page, the title of a section and its list in one column, and has it come in with its turn among
// the groups: the first eight rise into their places one after another (rises), and the others are in theirs from the start. It
// returns the column.
func comesIn(k kit.Ctx, index int, build func()) mui.Element {
	return rises(k, mui.Column().Style(s.Width(s.Fill)).Children(build), index)
}

// groupsRise says that the groups of a page rise as it is shown. It is a variable so that a test can have the page come in without
// them, to measure what they add to a page that comes in (TestTheRiseOfTheGroupsAddsNothingToAFrameOfThePageComingIn).
var groupsRise = true

// rises has the element, the group with the index among those of a page, come in on its turn as kit.RiseIn has it: it rises from
// kit.StaggerRise dp below its place into it, on the default spatial spring, kit.StaggerDelay after the first, and without a fade, which
// would be a layer as large as the group (docs/en/dev/memory.md#motion-and-memory). A rise is a pose, which asks the processor to paint the
// groups again where they are, 3 ms for the whole of the page at 1280 by 800 dp and 5 to 7 ms in the frames in which the groups are still
// on their way once the page has come in as a whole, as every page does (kit.SwitchView), which costs the software renderer 14 ms of each
// frame of its own, with the groups' rise and without it. It is in its place at once where the theme or the desktop asks for less motion,
// and for a group after the eighth.
func rises(k kit.Ctx, el mui.Element, index int) mui.Element {
	if !groupsRise {
		return el
	}
	return kit.RiseIn(k, el, index)
}

// comesInBox is comesIn for what builds without returning an element (a button of another file), and is as wide as what it holds: the
// part of a page that comes in on its turn, in a holder of its own.
func comesInBox(k kit.Ctx, index int, build func()) mui.Element { //nolint:unparam // It gives the holder back, as comesIn gives the element.
	return kit.Stagger(k, mui.Row().Children(build), index)
}

// pulsingIcon is the icon that leads a row, which pulses once whenever value, the setting that the row holds, changes (kit.PulseOn): the
// row says that what it holds was changed, and by what, without a word. The row builds it as it builds its leading
// (kit.ListItemSpec.Leading), and the row as a whole pulses with it (kit.ListItemSpec.Parts, kit.PulsingParts).
func pulsingIcon[T comparable](k kit.Ctx, name string, value func() T) func(func() kit.Color) {
	return func(foreground func() kit.Color) {
		kit.PulseOn(k, kit.Icon(k, name, 24, foreground, 0), value, nil)
	}
}

// configLeadingFor is configLeading for an item of the configuration whose icon pulses (pulsingIcon) whenever value, the setting that
// the item holds, changes; the room of an icon that it has none of, which has nothing to pulse.
func configLeadingFor[T comparable](k kit.Ctx, iconName string, value func() T) func(func() kit.Color) {
	if iconName == "" {
		return blank(k)
	}
	return pulsingIcon(k, iconName, value)
}

// configPartsFor is configLeadingFor for the row as a whole: it pulses (kit.PulsingParts) whenever value, the setting that the item holds,
// changes, where its icon does; an item that has no icon has no pulse.
func configPartsFor[T comparable](k kit.Ctx, iconName string, value func() T) func() []kit.Part {
	if iconName == "" {
		return nil
	}
	return kit.PulsingParts(k, value)
}

// swatchSlot is the room of the colour swatch of seed in the appearance, whose build makes the swatch in it: the swatch pops in with its
// turn among the eight (it grows from swatchFrom of its size past its size and back on the fast spatial spring, as it fades in on the
// default effects spring, each swatch StaggerStep after the one before), pops again as it is chosen (it pulses once, as a changed
// setting does), and the one that is chosen has a ring round it in its own colour, which grows out of its edge on the fast spatial
// spring and goes back into it as another is chosen. The ring is drawn by the slot, round the swatch, so that it moves with it. The
// slot is as large as the swatch and takes the room of nothing else: the ring is drawn beyond its box, as the layer of a press is.
func swatchSlot(k kit.Ctx, index int, seed uint32, selected func() bool, build func()) mui.Element { //nolint:unparam // It gives the slot back, as the builders of the toolkit give their element.
	c := mui.Current()
	slot := mui.Box().Style(s.Width(2*swatchRadius), s.Height(2*swatchRadius), s.NoShrink(true))
	var pops []func() float32
	var fades []func() float32
	if theme := mui.Untrack(k.Theme); !theme.Still(mui.Untrack(c.Preferences).ReduceMotion) {
		if delay, takes := kit.StaggerDelay(index); takes {
			grow := mui.NewAnimated(swatchFrom, theme.Motion.FastSpatial.Anim())
			fade := mui.NewAnimated(0, theme.Motion.DefaultEffects.Anim())
			// It sets off in the frame after the one that shows it where it starts, as an entrance does.
			mui.OnFrame(func(mui.Frame) bool {
				up, in := theme.Motion.FastSpatial.Anim(), theme.Motion.DefaultEffects.Anim()
				up.Delay, in.Delay = delay, delay
				grow.Animate(1, up)
				fade.Animate(1, in)
				return false
			})
			pops, fades = append(pops, grow.Get), append(fades, fade.Get)
		}
	}
	pulse := kit.NewPulse(k, selected, func(now, _ bool) bool { return now }).Scale()
	if pulse != nil {
		pops = append(pops, pulse.Get)
	}
	if len(pops) > 0 {
		slot.Style(mui.LivePose(func() s.Transform {
			scale := float32(1)
			for _, pop := range pops {
				scale *= pop()
			}
			return s.Transform{Scale: scale}
		}))
	}
	if len(fades) > 0 {
		slot.Style(mui.LiveOpacity(fades[0]))
	}
	ring := k.Animate(func() float32 { return kit.Flag(selected()) }, kit.FastSpatial)
	// The colour of the ring is the one of the swatch in the theme that is, not the primary of the window, which is another one the
	// moment that another swatch is chosen, while the ring of the swatch that was shrinks away.
	var inks [2]struct {
		colour s.Color
		made   bool
	}
	slot.Draw(func(p *mui.Painter, r mui.Rect) {
		grown := ring.Peek()
		if grown <= 0.002 {
			return
		}
		dark := 0
		if k.Theme().Dark {
			dark = 1
		}
		if !inks[dark].made {
			inks[dark].colour, inks[dark].made = kit.PaletteFor(seed, dark == 1).Primary, true
		}
		// The ring comes in with the swatch as it pops in, and does not swell with the pulse of its choice: the swatch swells to meet it.
		keep := float32(1)
		if pulse != nil {
			keep = max(pulse.Peek(), 0.5)
		}
		half := (swatchRadius + (swatchRing-swatchRadius)*grown) / keep
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		p.Border(mui.Rect{X: cx - half, Y: cy - half, W: 2 * half, H: 2 * half}, inks[dark].colour.Alpha(min(grown*1.6, 1)), swatchRingWidth/keep, half)
	})
	mui.Effect(func() {
		ring.Get()
		if pulse != nil {
			pulse.Get()
		}
		k.Theme()
		slot.Repaint()
	})
	return slot.Children(build)
}

// liftedLink is a button of the About group that opens a place, and lifts while the pointer is over it or the keyboard has it
// (kit.Lift): it rises 2 dp and its shadow grows, on the springs of the lift. It is in a holder that is round as the button is,
// which has the lift, since a button of the kit has its own hover and its own pose; make makes the button.
func liftedLink(k kit.Ctx, make func() mui.Element) mui.Element { //nolint:unparam // It gives the holder back, as kit.Lift gives the element.
	hovered := mui.NewSignal(false)
	var button mui.Element
	holder := mui.Box().Style(s.Radius(kit.CornerFull))
	holder.OnHover(func(on bool) { hovered.Set(on) })
	holder.Children(func() { button = make() })
	return kit.Lift(k, holder, func() bool { return hovered.Get() || button.FocusVisible() }, 0)
}
