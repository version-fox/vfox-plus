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

package picture

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

const (
	// turnPerDip and tiltPerDip are the radians of a turn and of a tilt for each
	// dp that the pointer drags.
	turnPerDip = 0.006
	tiltPerDip = 0.004
	// flingSeconds is how long a view goes on as it was moving once it is let
	// go.
	flingSeconds = 0.18
	// clickSlop is how far in dp the pointer may move in a press that is still a
	// click.
	clickSlop = 4
	// swipeSlop is how far sideways in dp a finger moves before it turns a picture
	// that turns sideways only: as far as mygo lets a finger move before it takes
	// the swipe as one that scrolls, up or down, or one for the picture.
	swipeSlop = 8
	// restBeforeLift is how long a finger rests before it lifts to throw nothing.
	restBeforeLift = 100 * time.Millisecond
	// clickAfterRelease is how soon after a pointer lets a picture go the click of the press comes, which a press that
	// turned the picture does not make.
	clickAfterRelease = 100 * time.Millisecond
	// restAngle is how near in radians the angles that are drawn have to be to those
	// that a picture was turned to for it to be at rest: the spring that carries it
	// there is as slow to end as it is quick to come close.
	restAngle = 0.0008
)

// turn is how a picture is turned by dragging it. The pointer events of the picture change it (attach), and its painting
// draws the angles that it gives (angles).
type turn struct {
	yaw, pitch float32
	// moved is how far the pointer moved in the press that goes on, or in the last one, and dragging whether a press goes
	// on, wherever the pointer went.
	moved    float32
	dragging bool
	// Where the pointer was last in the press, how fast it went and when it last moved.
	x, y           float32
	speedX, speedY float32
	movedAt        time.Time
	// A finger on a picture that turns sideways only: where it went down, and whether it turns the picture.
	from    float32
	swiping bool
	// turned says that the last press turned the picture, which let it go at releasedAt: the click that comes as it
	// does is none.
	turned     bool
	releasedAt time.Time
	// rested are the angles that the picture came to rest on, once it did, until it is turned
	// to others.
	rested struct {
		yaw, pitch float32
		ok         bool
	}
}

// turnLimits are how far a picture turns: yaw each way from where it starts,
// and the lowest and the highest pitch.
type turnLimits struct {
	yaw, low, high float32
}

func (l turnLimits) clamp(t *turn) {
	t.yaw = min(max(t.yaw, -l.yaw), l.yaw)
	t.pitch = min(max(t.pitch, l.low), l.high)
}

// attach turns the picture as the pointer drags el, sideways only where sideways is set, and runs changed after each
// event of the pointer, for the picture to paint again. now is the time of the window.
//
// A picture that turns sideways only is draggable sideways and nowhere: a finger that swipes up or down then scrolls the
// page, whatever the height of the picture, and one that turns it is followed from where it is once it has gone
// swipeSlop, without a jump to where it went.
func (t *turn) attach(el ui.Element, limits turnLimits, sideways bool, now func() time.Time, changed func()) {
	if sideways {
		el.Draggable(nil, ui.DraggableOptions{Axis: s.Horizontal, Bounds: &ui.Rect{}, Rigid: true})
	}
	el.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			t.press(ev.X, ev.Y, now())
		case ui.PointerMove:
			if !t.dragging {
				return
			}
			t.move(ev.X, ev.Y, now(), limits, sideways)
		case ui.PointerRelease:
			if !t.dragging {
				return
			}
			t.release(ev.X, now(), limits, sideways)
		case ui.PointerCancel:
			// What the page took, as a swipe that scrolls it, turns nothing and is no click.
			t.dragging, t.swiping = false, false
			t.moved = max(t.moved, clickSlop+1)
			t.turned, t.releasedAt = true, now()
		}
		changed()
	})
}

// press starts a press at (x, y), which is a click until it moves clickSlop.
func (t *turn) press(x, y float32, now time.Time) {
	t.dragging, t.swiping, t.moved = true, false, 0
	t.x, t.y, t.from = x, y, x
	t.speedX, t.speedY, t.movedAt = 0, 0, now
}

// move turns the picture as the pointer of the press moves to (x, y).
func (t *turn) move(x, y float32, now time.Time, limits turnLimits, sideways bool) {
	if sideways && !t.swiping {
		gone := float32(math.Abs(float64(x - t.from)))
		if gone < swipeSlop {
			return
		}
		t.swiping, t.x, t.movedAt = true, x, now
		t.moved += gone
		return
	}
	dx, dy := x-t.x, y-t.y
	if sideways {
		dy = 0
	}
	if dx == 0 && dy == 0 {
		return
	}
	t.moved += float32(math.Abs(float64(dx)) + math.Abs(float64(dy)))
	t.yaw += dx * turnPerDip
	t.pitch += dy * tiltPerDip
	limits.clamp(t)
	if elapsed := now.Sub(t.movedAt).Seconds(); elapsed > 0 {
		t.speedX, t.speedY = dx/float32(elapsed), dy/float32(elapsed)
	}
	t.x, t.y, t.movedAt = x, y, now
}

// release ends the press at x: a picture that was turned goes on the way it went, as fast as the pointer went, unless
// the pointer rested before it let go.
func (t *turn) release(x float32, now time.Time, limits turnLimits, sideways bool) {
	t.dragging = false
	defer func() { t.turned, t.releasedAt = t.moved > clickSlop, now }()
	if sideways && !t.swiping {
		// A swipe quicker than the frames is no tap.
		if gone := float32(math.Abs(float64(x - t.from))); gone >= swipeSlop {
			t.moved += gone
		}
		return
	}
	t.swiping = false
	if t.moved <= clickSlop || now.Sub(t.movedAt) > restBeforeLift {
		return
	}
	t.yaw += t.speedX * turnPerDip * flingSeconds
	t.pitch += t.speedY * tiltPerDip * flingSeconds
	limits.clamp(t)
}

// grabbed reports whether the pointer drags the picture beyond a click, which the angles follow at once.
func (t *turn) grabbed() bool { return t.dragging && t.moved > clickSlop }

// takesClick reports whether a click that comes at now is one: that of a press that turned the picture, which comes as
// the pointer lets it go, is none. A click of the keyboard, later, is one.
func (t *turn) takesClick(now time.Time) bool {
	turned := t.turned && now.Sub(t.releasedAt) < clickAfterRelease
	t.turned = false
	return !turned
}

// angles are the angles to draw: those under the pointer while it drags, and once it lets go, on a spring that goes on
// the way it went.
func (t *turn) angles(sp *springs, spring kit.Spring) (yaw, pitch float32) {
	if t.grabbed() {
		return sp.jump("yaw", t.yaw), sp.jump("pitch", t.pitch)
	}
	return sp.to("yaw", t.yaw, spring), sp.to("pitch", t.pitch, spring)
}

// turning reports whether the picture is being turned at the angles that are drawn: it is
// dragged beyond a click, or it has not come to rest on the angles that it was turned to,
// as it goes on for a moment after it is let go. The spring that carries it there swings
// across them a few times before it ends: once it has come to rest, it stays at rest until
// it is turned to others, so that what it is drawn with does not flicker at the end.
func (t *turn) turning(yaw, pitch float32) bool {
	if t.grabbed() {
		t.rested.ok = false
		return true
	}
	if t.rested.ok && t.rested.yaw == t.yaw && t.rested.pitch == t.pitch {
		return false
	}
	if math.Abs(float64(yaw-t.yaw)) > restAngle || math.Abs(float64(pitch-t.pitch)) > restAngle {
		t.rested.ok = false
		return true
	}
	t.rested.yaw, t.rested.pitch, t.rested.ok = t.yaw, t.pitch, true
	return false
}
