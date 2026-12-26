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

// The conveyor of the installations: a parcel with the version that installs
// rides a belt from station to station as vfox says which stage it reached, fills
// with its download, is checked, opens and goes to the shelf, or into the bin of
// what failed. At rest nothing is drawn again.

import (
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The places of the world of the conveyor, along x.
var stationX = [4]float64{-3.3, -1.1, 1.15, 3.35}

const (
	shelfX = 5.35
	queueX = -5.85
	beltY  = 0.25
	headY  = 2.2
	// badgeDX is how far left of the middle of a station its sign hangs, in units: its mechanism is over the parcel, the sign beside it.
	badgeDX = -0.58

	parcelW = 1.58
	parcelH = 0.94
	parcelD = 0.96
	binZ    = -1.32

	conveyorPitch = 0.46
	conveyorYaw   = -0.24
	// signRoom and signText are the room in dp over the heads of the stations for
	// their signs and, as large as their text, for their names; nameRoom and
	// nameText that under the belt for the name of the parcel.
	signRoom = 50
	signText = 12
	nameRoom = 14
	nameText = 12
	// yawRange is how far the view turns each way from where it starts, radians.
	yawRange = 0.6

	shakeTime    = 600 * time.Millisecond
	binDelay     = 900 * time.Millisecond
	binTime      = 700 * time.Millisecond
	cubeDelay    = 350 * time.Millisecond
	cubeEvery    = 200 * time.Millisecond
	cubeFlight   = 520 * time.Millisecond
	confettiTime = 1500 * time.Millisecond
	verifyShown  = 900 * time.Millisecond
)

// since is how long ago t was, and a long time for the zero time, whose motion
// is over.
func elapsed(now, t time.Time) time.Duration {
	if t.IsZero() {
		return time.Hour
	}
	return now.Sub(t)
}

func clamp01(v float64) float64 { return min(max(v, 0), 1) }

// smooth eases from 0 to 1.
func smooth(u float64) float64 {
	u = clamp01(u)
	return u * u * (3 - 2*u)
}

// The room spreads out to the sides as the picture is wide (spreadOf): the distances along the belt grow with the width, from where
// the composition fits the picture at the scale that its height gives it, as far as spreadMax times, and the room around it is laid
// out for the width that is left (conveyor_room.go).
const (
	// spreadAspect is how wide the composition is at its own distances, as a multiple of the height of the picture: 660 dp of 300.
	spreadAspect = 2.2
	// spreadMax is the most that the distances grow by.
	spreadMax = 1.6
	// spreadMargin is the room in dp that a wide picture keeps at its sides before the distances grow.
	spreadMargin = 24
	// spreadBay is how much more the distances grow by for each bay that the shelf has beyond its first, and maxBays how many it has.
	spreadBay = 0.2
	maxBays   = 2
)

// spread is how the world of the conveyor is laid out for the width of its picture: the distances along the belt, which the
// queue, the stations, the shelf and the belt itself are put at, are multiplied by k, and the view rests at the yaw that keeps the
// belt from slanting across a picture that it crosses from side to side (a longer belt turned by the yaw of a short one would rise
// as much more as it is longer, and take the height of the picture from what is on it). The sizes of what stands along the belt
// do not change.
type spread struct {
	k, yaw float64
	// bays is how many bays the shelf has beyond its first.
	bays int
	// from and to are where the belt starts and ends: a tray's width after the queue, and before the first board of the shelf.
	from, to float64
}

// spreadOf is the spread of a picture w dp wide and h dp high: 1, and the yaw of the conveyor, where the picture is narrow, and
// where it is wide the stretch that its width has room for, with the yaw that makes the slant of the belt on the screen the same
// as it is at 1.
func spreadOf(w, h float32) spread {
	l := spread{k: 1, yaw: conveyorYaw}
	if w >= narrowPicture {
		l.k = min(max((float64(w)-spreadMargin)/(spreadAspect*float64(h)), 1), spreadMax)
		l.yaw = math.Asin(math.Sin(conveyorYaw) / l.k)
		l.bays = min(int((l.k-1)/spreadBay), maxBays)
	}
	l.from, l.to = l.queue()+1.1, l.shelf()-0.8
	return l
}

// station is where the station i is along the belt, and queue and shelf where those are.
func (l spread) station(i int) float64 { return stationX[i] * l.k }
func (l spread) queue() float64        { return queueX * l.k }
func (l spread) shelf() float64        { return shelfX * l.k }

// worldX is the x of the world that is at x on the screen, in the plane z.
func (c camera) worldX(x float32, z float64) float64 {
	return (float64(x-c.cx)/float64(c.scale) - z*c.sinY) / c.cosY
}

// conveyorPainter draws the world of a conveyor: its camera, the state that it keeps beside its clock and the numbers of the
// frame that the parts of the scene share.
type conveyorPainter struct {
	*painting
	cam camera
	lay spread
	st  *conveyorState
	// faceSize is the size of the face that parcelFace draws, and faceRun is parcelFace itself, a value made once so that drawing
	// in the plane of a face makes no closure; shapeRun and its colours are the same for a shape that is turned.
	faceSize faceBox
	faceRun  func()
	shapeRun func()
	top, bot style.Color
	// rect, rectRadius and rectColour are the rectangle that rotFill fills, and boxRun is fillBox, a value made once for the same reason.
	rect       ui.Rect
	rectRadius float32
	rectColour style.Color
	boxRun     func()
	// iconName, iconAt, iconSize and iconColour are the icon that iconTurned draws, and iconRun is fillIcon, made once.
	iconName   string
	iconAt     point
	iconSize   float32
	iconColour style.Color
	iconRun    func()
}

// view is the camera that fits the conveyor into r, as it is seen before it is
// turned, so that turning it keeps its size: the whole of it, or in a narrow
// picture the part where the parcel is.
func (f *frame) view(r ui.Rect) (camera, spread) {
	lay := spreadOf(r.W, r.H)
	rest := newCamera(lay.yaw, conveyorPitch, 1)
	minU, maxU, minV, maxV := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	include := func(x, y, z float64) {
		u, v, _ := rest.raw(x, y, z)
		minU, maxU = math.Min(minU, u), math.Max(maxU, u)
		minV, maxV = math.Min(minV, v), math.Max(maxV, v)
	}
	// The belt, from the queue to the shelf, with the bays that it has.
	end := lay.shelf() + float64(lay.bays)*bayPitch
	for _, x := range []float64{lay.queue() - 0.7, end + 0.75} {
		for _, y := range []float64{-0.66, beltY} {
			for _, z := range []float64{-0.75, 0.95} {
				include(x, y, z)
			}
		}
	}
	// The heads of the stations, the queue and the shelf with its name.
	for _, x := range []float64{lay.station(0) + badgeDX - 0.4, lay.station(3) + 0.8} {
		include(x, headY, 0)
		include(x, headY+0.17, 0.86)
	}
	include(lay.queue()-0.7, 1.4, 0)
	include(end+0.7, 2, 0.4)
	// The bin of what failed, in front of the belt, comes into view as it is
	// shown.
	if f.errored > 0 {
		before := [4]float64{minU, maxU, minV, maxV}
		x := lay.station(min(f.station, 3))
		include(x-1.05, -0.66, binZ-0.65)
		include(x+1.05, -0.66, binZ-0.65)
		by := float64(min(f.errored, 1))
		minU = before[0] + (minU-before[0])*by
		maxU = before[1] + (maxU-before[1])*by
		minV = before[2] + (minV-before[2])*by
		maxV = before[3] + (maxV-before[3])*by
	}
	signs := signRoom + signText*f.text
	height := float64(r.H - signs - nameRoom - nameText*f.text)
	scale := height / (maxV - minV)
	narrow := r.W < narrowPicture
	if narrow {
		scale = math.Min(scale, float64(r.W)/6.1)
	} else {
		scale = math.Min(scale, float64(r.W-16)/(maxU-minU))
	}
	middle := (minU + maxU) / 2
	if narrow {
		focus := min(max(float64(f.x), -3.5), 3.8)
		if f.done {
			focus = shelfX - 1.4
		}
		middle, _, _ = rest.raw(focus, 0.75, -0.25)
	}
	cam := newCamera(lay.yaw+float64(f.yaw), conveyorPitch, float32(scale))
	cam.cx = r.X + r.W/2 - float32(middle*scale)
	cam.cy = r.Y + signs + float32((height-(maxV-minV)*scale)/2-minV*scale)
	return cam, lay
}

// conveyor draws the conveyor.
func (s *painting) conveyor() {
	st := conveyorStateOf(s.f.wake)
	st.begin(s.now, s.f.still)
	c := &st.paint
	c.painting = s
	c.cam, c.lay = s.f.view(s.r)
	c.prepare()
	// A room that is jolted (a station jammed) moves as a whole: what is in it and the walls with it.
	c.cam.cx, c.cam.cy = c.cam.cx+st.n.jolt.x, c.cam.cy+st.n.jolt.y
	c.backdrop()
	c.floorDetails()
	c.tape()
	c.crates()
	c.gantryShadows()
	c.queue()
	c.belt()
	c.stations()
	c.bin(false)
	c.parcel()
	c.bin(true)
	c.cubes()
	c.mascot()
	c.effects()
	c.name()
	c.badges()
	c.pinnedQueue()
	c.touchLight()
	// The springs of the picture that are still on their way ask for frames, which the clock does not know of; a window that is
	// hidden or not in use stops them at once, and they go on from where they were when it is back.
	if st.moving && !s.f.still {
		switch wake := s.f.wake; {
		case wake == nil:
			s.p.RepaintNext()
		case !wake.Paused():
			wake.Ask(s.p)
		}
	}
	// The state outlives the frame, and is kept for as long as the clock lives (conveyorStateOf): it must not hold the painter, the
	// frame and with them the clock and the window, or it would keep them alive.
	c.painting = nil
}
