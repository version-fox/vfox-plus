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

// groupsRise says that the groups of a page rise as it is shown (kit.RisingSection, which settingsPage calls for each of them). It is a
// variable so that a test can have the page come in without them, to measure what they add to a page that comes in as a whole, which
// every page does (kit.SwitchView) and which costs the software renderer 14 ms of each frame of its own, with the groups' rise and
// without it (TestTheRiseOfTheGroupsAddsNothingToAFrameOfThePageComingIn).
var groupsRise = true

// configLeadingFor is the leading icon of an item of the configuration, which pulses (kit.PulsingIcon) whenever value, the setting that
// the item holds, changes; the room of an icon that it has none of, which has nothing to pulse. The pulse is the kit's: what is the
// desktop's is that a key of the configuration may have no icon.
func configLeadingFor[T comparable](k kit.Ctx, iconName string, value func() T) func(func() kit.Color) {
	if iconName == "" {
		return blank(k)
	}
	return kit.PulsingIcon(k, iconName, value)
}

// configPartsFor is configLeadingFor for the row as a whole: it pulses (kit.PulsingParts) whenever value, the setting that the item holds,
// changes, where its icon does; an item that has no icon has no pulse.
func configPartsFor[T comparable](k kit.Ctx, iconName string, value func() T) func() []kit.Part {
	if iconName == "" {
		return nil
	}
	return kit.PulsingParts(k, value)
}

// heldPulse is the pulse of a row whose parts the item makes anew as its text comes and goes (kit.ListItemSpec says which changes do it).
// kit.PulsingIcon and kit.PulsingParts make their pulse with the parts, so they cannot follow such a row: the pulse that is made with
// them is made with the new value, and a value that a pulse is made with is no change. The row of the other devices is one, since it
// says on which port the server listens while it does, which begins as the switch is flipped. The pulse of a held one is made with the
// section, which stays, and the parts take it.
type heldPulse struct{ icon, row *kit.Pulsing }

// holdPulse makes the pulses of the icon and of the row of the setting that value follows, in the scope that it is called in: one that
// stays, the body of the section, and not the function that gives the items, which runs again.
func holdPulse[T comparable](k kit.Ctx, value func() T) heldPulse {
	return heldPulse{icon: kit.NewPulse(k, value, nil), row: kit.NewRowPulse(k, value, nil)}
}

// leading is the leading icon of the row (ListItemSpec.Leading): the icon with the name, 24 dp, which swells with the pulse, as the icon
// of kit.PulsingIcon does with its own.
func (h heldPulse) leading(k kit.Ctx, name string) func(foreground func() kit.Color) {
	return func(foreground func() kit.Color) {
		scale := h.icon.Scale()
		kit.Icon(k, name, 24, foreground, 0).Style(mui.LivePose(mui.AnimatedPose{Scale: scale}))
		if kit.PulsingIconSeen != nil {
			kit.PulsingIconSeen(name, scale)
		}
	}
}

// parts is ListItemSpec.Parts: the row swells with the pulse, as the row of kit.PulsingParts does with its own.
func (h heldPulse) parts() func() []kit.Part {
	return func() []kit.Part { return []kit.Part{h.row.Part()} }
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
