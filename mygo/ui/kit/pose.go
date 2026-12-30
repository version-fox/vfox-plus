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

// Part is what one motion of the primitives (Entrance, Lifting, Rise) does to an element: the pose that it moves it to and the
// opacity that it fades it to, read as the element is painted, or, for a block as large as a section where the processor draws the
// window, how far below its place it is (rise), which lays it out there (see MoveBy). The pose and the opacity are what mygo calls
// live (ui.LivePose, ui.LiveOpacity): they restyle nothing and lay nothing out. None draws a layer, and a motion costs a frame only
// while it moves (docs/en/dev/memory.md#motion-and-memory). The zero Part moves nothing, and is what a motion gives where nothing
// moves.
type Part struct {
	pose  func() s.Transform
	alpha func() float32
	rise  func() float32
}

// MoveBy moves el by x and y, in dp, from where the layout puts it, which moves nothing beside it and draws no layer, and has it
// follow them as they move; x or y is nil for an element that does not move that way. It is how what is as large as a page, a view
// or a picture comes into its place. Where a GPU draws the window it is a pose, which costs no layout. Where the processor does
// (Env.Software) it is the offset of the element (Left and Top), which lays it out again as it moves: a pose is a transform, which
// the software renderer paints point by point over all that it moves, so that the frames in which a page came in cost several times
// what they do with an offset (docs/en/dev/design-system.md#motion).
func MoveBy(k Ctx, el ui.Element, x, y *ui.Animated) ui.Element {
	if !k.Env.Software.Peek() {
		return PoseBy(k, el, x, y)
	}
	if x != nil {
		el.Style(s.Left(k.Env.whole(x)))
	}
	if y != nil {
		el.Style(s.Top(k.Env.whole(y)))
	}
	return el
}

// PoseBy moves el by x and y, in dp, as a pose, which costs no layout and on whole device pixels (Env.Whole); x or y is nil for
// an element that does not move that way. It is for what is small; MoveBy is for what is large.
func PoseBy(k Ctx, el ui.Element, x, y *ui.Animated) ui.Element {
	across, down := k.Env.whole(x), k.Env.whole(y)
	return el.Style(ui.LivePose(func() s.Transform {
		var pose s.Transform
		if across != nil {
			pose.X = across()
		}
		if down != nil {
			pose.Y = down()
		}
		return pose
	}))
}

// Pose gives el what the parts do to it, together: their translations and turns add, their scales and their opacities
// multiply. Both live values may be given to an element once, so the element that a card is, which comes in by a stagger and
// lifts when the pointer is over it, is given its two parts in one call; a Part that moves nothing is left out, and an element
// with none has no pose and no opacity of its own.
func Pose(el ui.Element, parts ...Part) ui.Element {
	var poses []func() s.Transform
	var alphas, rises []func() float32
	for _, part := range parts {
		if part.rise != nil {
			rises = append(rises, part.rise)
		}
		if part.pose != nil {
			poses = append(poses, part.pose)
		}
		if part.alpha != nil {
			alphas = append(alphas, part.alpha)
		}
	}
	if len(rises) > 0 {
		el.Style(s.Top(func() float32 {
			sum := float32(0)
			for _, rise := range rises {
				sum += rise()
			}
			return sum
		}))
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
