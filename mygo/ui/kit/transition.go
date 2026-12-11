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

// Transition is how a view gives way to another one
// (docs/en/dev/design-system.md#motion).
type Transition int

const (
	// FadeThrough fades the old view out while the new one fades in and grows a
	// little: for views that have nothing to do with each other, such as the
	// pages of the navigation.
	FadeThrough Transition = iota
	// SharedAxisX slides the views along the horizontal axis while they fade: for
	// views that belong together, such as a list and the details of one of its
	// items.
	SharedAxisX
)

// How far in dp a view comes in from, where the interface draws no transitions.
const (
	riseFrom  = 24
	slideFrom = 30
)

// SwitchView shows the view that build makes for the key that key gives, which it follows: when the key changes, the
// view of the old key goes and build makes the one of the new key. Where the theme draws transitions (Theme.Transitions),
// the old view gives way to the new one on a slow effects spring; where it does not, as on the desktop and the phone, the
// old view goes at once and the new one moves into its place, from below or from its side, which draws no layer. side
// tells where the view of SharedAxisX that is being made lives, so that it comes from there and goes back there: -1 for
// the list at the start, 1 for the details at the end; it is read as the view is made, and may be nil for the other
// transitions. What the views of a key show that changes, they bind: the view is made again only for
// another key.
func SwitchView[K comparable](k Ctx, kind Transition, side func() float32, key func() K, build func(K)) ui.Element {
	env := k.Env
	view := s.Of(s.Grow(1), s.Shrink(1), s.MinHeight(0), s.MinWidth(0))
	return ui.Column().Children(func() {
		ui.DynamicOn(key, func(v K) {
			el := ui.Column().Style(view)
			theme := env.theme.Peek()
			var from float32
			if side != nil {
				from = ui.Untrack(side)
			}
			if !theme.Transitions || theme.ReducedMotion {
				// Without a transition the view is made where it is, and the layers that a transition draws its children in are
				// not made: a pose that only moves it brings it into place.
				pose := s.Transform{Y: riseFrom}
				if kind == SharedAxisX {
					pose = s.Transform{X: slideFrom * from}
				}
				arrive(k, el, pose)
				el.Children(func() { build(v) })
				return
			}
			el.Style(s.Dynamic(func() s.Attr {
				var enter, exit s.Attr
				switch kind {
				case SharedAxisX:
					enter, exit = s.Of(s.X(slideFrom*from), s.Opacity(0)), s.Of(s.X(slideFrom*from), s.Opacity(0))
				default:
					enter, exit = s.Of(s.Scale(env.scaled(0.92)), s.Opacity(0)), s.Opacity(0)
				}
				return s.Of(s.Enter(enter), s.Exit(exit), transition(env.theme.Get(), SlowEffects, ui.Transition{Pose: true, Opacity: true}))
			}))
			el.Children(func() { build(v) })
		})
	})
}

// Collapsible shows what build makes while open is true (a bool, or a function, signal or memo of one, which it follows),
// so that content appears and disappears by growing where the theme draws transitions: under a height that follows a
// spring. Where it draws none, the content is there while the section is open, and not while it is shut. id names it for
// the automation of the end-to-end tests.
func Collapsible[V ui.BoolValue](k Ctx, id string, open V, build func()) ui.Element {
	env := k.Env
	el := ui.Column().Style(s.Overflow(s.ClipY))
	if id != "" {
		el.Key(id)
	}
	return el.Children(func() {
		ui.Show(open, func() {
			content := ui.Column()
			if env.theme.Peek().Transitions {
				content.Style(s.Dynamic(func() s.Attr {
					return s.Of(s.Enter(s.Collapse(true)), s.Exit(s.Collapse(true)),
						transition(env.theme.Get(), DefaultSpatial, ui.Transition{Size: true}))
				}))
			}
			content.Children(build)
		})
	})
}
