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

// The pulse of a part that was changed (docs/en/dev/design-system.md#settings-in-motion): it swells to PulseScale as what it holds
// changes and goes back PulseHold later, each on the fast spatial spring, which gives a little, as the action of a snack bar does. It
// says that a thing was changed, and by what, without a word. The part may be an icon, a swatch or a whole row (ListItemSpec.Parts
// gives a row its motions): a pulse is the scale of the part, which makes no layer. The web interface does the same with the
// animation of `pulse` of mygo/web/src/settings-motion.ts, on the same numbers.

// PulseRowScale is how far a whole row swells as it pulses, as a ratio of its size. A row is as wide as the page, so the 12 per cent that
// an icon swells to (PulseScale) would be tens of dp on each side, over the rows around it: 2 per cent is 3.6 dp at 360 dp, which is seen as
// the row giving a little and settling, and which the rows round it are not covered by more than the 2 dp between them.
const PulseRowScale = 1.02

// Pulsing is the pulse of one part: its scale, which is 1 at rest. NewPulse and NewRowPulse make one for every part that is given to them,
// also where nothing is to move, whose scale then stays at 1 as what the part holds changes (NewPulse). A nil *Pulsing is that of a part
// that has none, and its methods take it: Part gives the zero Part, and Scale nil.
type Pulsing struct {
	scale *ui.Animated
}

// NewPulse makes the pulse of a part, which follows value and swells once whenever it changes: not as the part is made, since the
// value that it is made with is no change, and not for a change that when (which is given the value now and the one before it; nil
// for every change) says is none. A change that comes while the part pulses takes over from where its scale is. It asks for frames
// while the scale moves and for none after, and its timer goes with what made it, so it is made as the view of the part is, and in a
// scope that stays: not in a binding that runs again. It moves nothing where the theme or the desktop asks for less motion as the value
// changes, which is read then and not as the part is made, so that a setting that is changed on the page that holds it (the one of the
// motion is) counts for the parts that the page already has; the part then shows what changed at once.
func NewPulse[T comparable](k Ctx, value func() T, when func(now, before T) bool) *Pulsing {
	return newPulse(k, value, when, PulseScale)
}

// NewRowPulse is NewPulse for a whole row, which swells as far as PulseRowScale: the pulse that ListItemSpec.Parts gives a row.
func NewRowPulse[T comparable](k Ctx, value func() T, when func(now, before T) bool) *Pulsing {
	return newPulse(k, value, when, PulseRowScale)
}

func newPulse[T comparable](k Ctx, value func() T, when func(now, before T) bool, to float32) *Pulsing {
	c := ui.Current()
	pulse := ui.NewAnimated(1, ui.Animation{})
	var back func()
	ready := false
	ui.Watch(value, func(now, before T) {
		if !ready {
			ready = true
			return
		}
		if when != nil && !when(now, before) {
			return
		}
		theme := k.Theme()
		if theme.Still(c.Preferences().ReduceMotion) {
			return
		}
		if back != nil {
			back()
		}
		pulse.Animate(to, theme.Motion.FastSpatial.Anim())
		back = c.After(PulseHold, func() { pulse.Animate(1, k.Theme().Motion.FastSpatial.Anim()) })
	})
	ui.OnCleanup(func() {
		if back != nil {
			back()
		}
	})
	return &Pulsing{scale: pulse}
}

// Part is the pulse for Pose: the scale of the element, with the other motions that it has.
func (p *Pulsing) Part() Part {
	if p == nil {
		return Part{}
	}
	return Part{pose: func() s.Transform { return s.Transform{Scale: p.scale.Get()} }}
}

// Scale is the scale of the part as the pulse has it, which a drawing that is no element reads (a ring that is drawn round a swatch
// keeps its size as the swatch swells): 1 at rest, and where nothing is to move, too. It is nil for a nil *Pulsing and for no other.
func (p *Pulsing) Scale() *ui.Animated {
	if p == nil {
		return nil
	}
	return p.scale
}

// PulseOn has the element pulse whenever value changes (NewPulse), and returns it: the way to call it for an element that no other
// motion moves, such as the icon that leads a row. The scale is the pose of the element as the spring moves it, with no binding to run.
func PulseOn[T comparable](k Ctx, el ui.Element, value func() T, when func(now, before T) bool) ui.Element {
	el.Style(ui.LivePose(ui.AnimatedPose{Scale: NewPulse(k, value, when).Scale()}))
	return el
}

// PulsingIconSeen is, where a test sets it, told as an icon that pulses is made (PulseIconOn, PulsingIcon), of its name and of the scale that
// moves it: the icons of the application are not drawn in the tests, so a test reads the scale of the icon that it follows instead. It is nil
// outside of the tests, and nothing else writes it.
var PulsingIconSeen func(name string, scale *ui.Animated)

// PulseIconOn has the icon el, the one that leads a row or a card, pulse once whenever value, the setting that the row holds, changes (and
// when says that the change is one to pulse for, where it is not nil), as PulseOn does, and tells PulsingIconSeen of the scale that moves
// it, by name. It is made as the view of the icon is, and nothing moves where the theme or the desktop asks for less motion (NewPulse): the
// row shows what changed at once.
func PulseIconOn[T comparable](k Ctx, name string, el ui.Element, value func() T, when func(now, before T) bool) {
	scale := NewPulse(k, value, when).Scale()
	el.Style(ui.LivePose(ui.AnimatedPose{Scale: scale}))
	if PulsingIconSeen != nil {
		PulsingIconSeen(name, scale)
	}
}

// PulsingIcon is the leading of a row (ListItemSpec.Leading) that is the icon with the name, 24 dp, which pulses once whenever value, the
// setting that the row holds, changes (PulseIconOn): the row says that what it holds was changed, and by what, without a word. The row as a
// whole pulses with it where it has PulsingParts. The row builds it as it builds its leading, and it is made with the row.
func PulsingIcon[T comparable](k Ctx, name string, value func() T) func(foreground func() Color) {
	return func(foreground func() Color) {
		PulseIconOn(k, name, Icon(k, name, 24, foreground, 0), value, nil)
	}
}

// PulsingParts is ListItemSpec.Parts for a row that pulses as a whole whenever value, the setting that it holds, changes (NewRowPulse):
// the row says that what it holds was changed, without a word, as the icon that leads it does (PulseOn). The pulse is made with the row.
func PulsingParts[T comparable](k Ctx, value func() T) func() []Part {
	return func() []Part { return []Part{NewRowPulse(k, value, nil).Part()} }
}
