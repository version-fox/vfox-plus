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

package screens

// A card that a finger holds (docs/en/dev/design-system.md#phone-app): while the finger is down the card takes the shape of a held
// thing, as the buttons of Material 3 Expressive do as they are pressed, and keeps it until the finger lifts, where it springs back:
// its corners go from their radius to the largest one (kit.CornerExtraLarge) and it shrinks a little, both on the fast spatial
// spring, which overshoots, so that the lift is seen as a card that is let go. Half a second of the hold is a long press
// (ui.Element.OnLongPress), which does what the card says. The morph is the state of the card (s.Pressed) with a transition of its
// radius and its pose: it runs no binding and lays nothing out, makes no layer, and asks for frames only while it moves.

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// holdScale is how much of its size a card that is held keeps, as a fraction.
const holdScale = 0.97

// holdMorph gives the element the shape that it takes while a finger holds it, and returns it. Where the theme or the system asks
// for less motion nothing moves and the shape is its own, which the long press has no need of: what it does is its answer.
func holdMorph(k kit.Ctx, el ui.Element) ui.Element {
	window := ui.Current()
	return el.Style(s.Dynamic(func() s.Attr {
		theme := k.Theme()
		if theme.Still(ui.Untrack(window.Preferences).ReduceMotion) {
			return s.Of()
		}
		return s.Of(
			s.Pressed(s.Radius(kit.CornerExtraLarge), s.Scale(holdScale)),
			ui.Animate(&ui.Transition{Animation: theme.Motion.FastSpatial.Anim(), Radius: true, Pose: true}),
		)
	}))
}

// holdToCopy has a long press on the element copy what text says (Root.copied says so with a snack bar), and the card take the
// shape of a held one while the finger is down. It returns the element.
func (r *Root) holdToCopy(k kit.Ctx, el ui.Element, text func() string) ui.Element {
	el.OnLongPress(func() { r.copied(text()) })
	return holdMorph(k, el)
}
