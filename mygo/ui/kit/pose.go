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

// Part is what one motion of the primitives (Entrance, Lifting) does to an element: the pose that it moves it to and the
// opacity that it fades it to, read as the element is painted. Both are what mygo calls live (ui.LivePose, ui.LiveOpacity): they
// restyle nothing and lay nothing out, and they draw no layer, so that a motion costs a frame only while it moves
// (docs/en/dev/memory.md#motion-and-memory). The zero Part moves nothing, and is what a motion gives where nothing moves.
type Part struct {
	pose  func() s.Transform
	alpha func() float32
}

// Pose gives el what the parts do to it, together: their translations and turns add, their scales and their opacities
// multiply. Both live values may be given to an element once, so the element that a card is, which comes in by a stagger and
// lifts when the pointer is over it, is given its two parts in one call; a Part that moves nothing is left out, and an element
// with none has no pose and no opacity of its own.
func Pose(el ui.Element, parts ...Part) ui.Element {
	var poses []func() s.Transform
	var alphas []func() float32
	for _, part := range parts {
		if part.pose != nil {
			poses = append(poses, part.pose)
		}
		if part.alpha != nil {
			alphas = append(alphas, part.alpha)
		}
	}
	switch len(poses) {
	case 0:
	case 1:
		el.Style(ui.LivePose(poses[0]))
	default:
		el.Style(ui.LivePose(func() s.Transform { return summed(poses) }))
	}
	switch len(alphas) {
	case 0:
	case 1:
		el.Style(ui.LiveOpacity(alphas[0]))
	default:
		el.Style(ui.LiveOpacity(func() float32 {
			product := float32(1)
			for _, alpha := range alphas {
				product *= alpha()
			}
			return product
		}))
	}
	return el
}

// summed is the pose that the poses make together: translations and turns add, scales multiply (a scale of 0 is none).
func summed(poses []func() s.Transform) s.Transform {
	var sum s.Transform
	for _, pose := range poses {
		p := pose()
		sum.X += p.X
		sum.Y += p.Y
		sum.Rotate += p.Rotate
		if p.Scale != 0 {
			if sum.Scale == 0 {
				sum.Scale = p.Scale
			} else {
				sum.Scale *= p.Scale
			}
		}
	}
	return sum
}
