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

// The lift of an element that the pointer is over (docs/en/dev/design-system.md#the-primitives-of-motion): it rises a little and
// its shadow grows, as a card does that is picked up. The rise is on the fast spatial spring, which overshoots a little, so that
// it settles as a thing does; the shadow is on the fast effects spring, which does not, as a shadow that grows past its size and
// comes back would be a pulse. The web interface does the same with `lift` of mygo/web/src/motion.ts.
const (
	// LiftRise is how far an element rises, in dp.
	LiftRise = 2
	// LiftLevels is how many levels of the scale of elevation its shadow grows by.
	LiftLevels = 2
)

// Lifting is the lift of one element: its rise and the growth of its shadow, which follow whether the pointer is over it.
type Lifting struct {
	rise, level *ui.Animated
}

// NewLift makes the lift of an element that is raised while over is true, which follows the signals that it reads (what the
// pointer and the keyboard do with the element). It is made as the view of the element is, and goes with it. Where the theme or
// the desktop asks for less motion the lift is at its end at once, as every spring of the kit is.
func NewLift(k Ctx, over func() bool) *Lifting {
	return &Lifting{
		rise:  k.Animate(func() float32 { return -LiftRise * Flag(over()) }, FastSpatial),
		level: k.Animate(func() float32 { return Flag(over()) }, FastEffects),
	}
}

// Part is the rise of the lift, for Pose.
func (l *Lifting) Part() Part {
	return Part{pose: func() s.Transform { return s.Transform{Y: l.rise.Get()} }}
}

// Shadow is the shadow of the element, from the level of the scale of elevation that it has at rest, as Ctx.Elevation draws one,
// to LiftLevels more as it is lifted: the style to give the element in place of its Elevation.
func (l *Lifting) Shadow(k Ctx, level int) s.Attr {
	env := k.Env
	return s.Shadow(func() []s.BoxShadow {
		return shadowsAt(env.theme.Get().Colors.Shadow, float32(level)+LiftLevels*l.level.Get())
	})
}

// shadowsAt is the shadow of a surface at a level of the scale of elevation that need not be whole, as Ctx.Elevation casts it:
// a sharp shadow under the edge, and a soft one around.
func shadowsAt(shadow s.Color, level float32) []s.BoxShadow {
	if level <= 0 {
		return nil
	}
	return []s.BoxShadow{
		{Y: level, Blur: level * 2, Color: shadow.Alpha(0.30)},
		{Y: level * 0.5, Blur: level, Color: shadow.Alpha(0.15)},
	}
}

// Lift raises the element while over is true, and grows its shadow from level (Lifting.Shadow), and returns it: the way to lift an
// element that no other motion moves, as a card that has no entrance. over is what the pointer and the keyboard do with the
// element, as in the pressable areas of the kit (hovering, and the focus that the keyboard gave); for an element that has no such
// state yet LiftOnHover reads the pointer itself.
func Lift(k Ctx, el ui.Element, over func() bool, level int) ui.Element {
	l := NewLift(k, over)
	el.Style(l.Shadow(k, level))
	return Pose(el, l.Part())
}

// LiftOnHover is Lift for an element that nothing else follows the pointer over: it is lifted while the pointer is over it or
// the keyboard has the focus on it. It sets the hover handler of the element, which a pressable area of the kit has set already.
func LiftOnHover(k Ctx, el ui.Element, level int) ui.Element {
	hovered := ui.NewSignal(false)
	el.OnHover(func(on bool) { hovered.Set(on) })
	return Lift(k, el, func() bool { return hovered.Get() || el.FocusVisible() }, level)
}
