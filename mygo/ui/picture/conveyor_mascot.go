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

// The helper of the conveyor: a small creature of soft shapes that walks in front of the belt beside the parcel, on a spring that
// trails it, and watches it with eyes that blink; that looks at the pointer where the pointer is over the picture, hops at it, and
// cheers when a version lands and droops where one fails. It rests, with its eyes open, where the parcel left it.

import (
	"math"
	"sync"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// The helper stands this far in front of the belt, and as large as this in units of the world.
const (
	mateZ    = -1.12
	mateSize = 0.85
	// mateBeside is how far to the right of the parcel it stands, and mateShelf how far left of the shelf it may go at the most:
	// where a version has landed, it stands there.
	mateBeside = 1.62
	mateShelf  = 1.4
)

// mateBodies are the bodies of the helper: the cookie that it stands as, and what it turns into as it cheers and droops (as the
// signs of the stations morph, stationMorphs).
var mateBodies = sync.OnceValue(func() (all [2]morphed) {
	for i, end := range [2]*shapes.Polygon{shapes.ShapeSunny, shapes.ShapeCircle} {
		all[i] = newMorphed(shapes.ShapeCookie9, end)
	}
	return all
})

// mascot draws the helper in front of the belt.
func (s *conveyorPainter) mascot() {
	if !detail("mascot") {
		return
	}
	f, cs, cam, p := s.f, s.cs, s.cam, s.p
	n := &s.st.n
	st := s.st
	motion := &s.theme.Motion
	// It stands to the right of the parcel, and to its left where there is no room for it there; where a version landed it stands by
	// the shelf.
	limit := s.lay.shelf() - mateShelf
	target := s.lay.queue() + mateBeside
	if f.has {
		// Where the parcel is, not where it shakes.
		at := float64(f.x) * s.lay.k
		target = at + mateBeside
		if target > limit {
			target = at - mateBeside
		}
		if f.done {
			target = limit
		}
	}
	// It stands where it is to stand from the first frame, and drops in there as the room comes in.
	if n.age < 0.02 {
		st.put(vMateX, float32(target))
	}
	mx := float64(st.ease(vMateX, float32(target), motion.SlowSpatial))
	vx := float64(st.velocity(vMateX))
	// It walks in hops that follow the ground that it covers, and hops of its own where it cheers or where the pointer is on it.
	walk := math.Abs(math.Sin(mx*7.5)) * 0.1 * min(math.Abs(vx)*0.8, 1)
	cheerHop := n.cheer * n.e * math.Abs(math.Sin(twoPi*n.ph*1.5)) * 0.2
	breath := swing(n.ph, 0.45, 0) * 0.028 * n.e
	size := mateSize
	at := cam.at(mx, floorY, mateZ)
	// How near the pointer is to it, which makes it hop and look.
	body := cam.at(mx, floorY+size*0.5, mateZ)
	near := 0.0
	if n.pres > 0 {
		near = n.pres * math.Min(math.Max(1-math.Hypot(float64(n.gaze.x-body.x), float64(n.gaze.y-body.y))/(float64(cam.scale)*1.8), 0), 1)
	}
	// Where it is not known where the pointer is, it perks up that the picture is looked at.
	near = math.Max(near, 0.6*n.attn*(1-n.pres))
	excite := near * n.e * math.Abs(math.Sin(twoPi*n.ph*1.1)) * 0.12
	drop := math.Max(1-entry(motion.FastSpatial, n.age, 0.15), 0) * 1.3
	lift := walk + cheerHop + excite + drop
	// Its shadow on the floor, which shrinks as it leaves it.
	air := float32(min(lift/0.3, 1))
	s.soft(cam.ground(mx, floorY, mateZ, size*0.42*float64(1-0.25*air), size*0.3), black.Alpha(0.34*(1-0.5*air)), 4, 3)
	// The body: a cookie that breathes, that squashes as it droops and stretches as it hops, and leans where it walks.
	stretch := 1 + 0.1*min(lift/0.2, 1) + breath
	squash := 1 - 0.14*n.sad - 0.5*breath - 0.06*min(lift/0.2, 1) - 0.16*math.Max(entryImpulse(motion.FastSpatial, n.age, 0.3), 0)
	tilt := min(max(vx*0.06, -0.2), 0.2) + float64(n.gaze.x-body.x)*0.0004*n.pres
	bodies := mateBodies()
	cubics := bodies[0].ends[0]
	switch {
	case n.cheer > 0.01:
		cubics = bodies[0].at(math.Min(n.cheer, 1))
	case n.sad > 0.01:
		cubics = bodies[1].at(math.Min(n.sad, 1))
	}
	side := cam.scale * float32(size)
	centre := point{at.x, at.y - side*0.5*float32(stretch) - float32(lift)*cam.scale}
	base := mix(cs.Tertiary, cs.TertiaryContainer, 0.3)
	s.shapeXf(cubics, centre, side, tilt, float32(squash), float32(stretch), base, base)
	// Its eyes, which look at the pointer or at the parcel, and blink on a beat of their own.
	eyeR := side * 0.115
	eyeY := centre.y - side*0.06*float32(stretch)
	look := s.mateLook(body)
	closing := float32(1 - 0.92*hump(fract(n.ph*0.31+0.37), 0, 0.045)*n.e)
	sadEyes := float32(n.sad)
	for i, dx := range [2]float32{-1, 1} {
		ex := centre.x + dx*side*0.2*float32(squash)
		ey := eyeY
		sclera := ui.Rect{X: ex - eyeR, Y: ey - eyeR*closing, W: 2 * eyeR, H: 2 * eyeR * closing}
		p.Fill(sclera, mix(white, cs.SurfaceContainerHighest, 0.12), eyeR)
		px := ex + look.x*eyeR*0.45
		py := ey + (look.y*0.45+0.28*sadEyes)*eyeR*closing
		pupil := eyeR * 0.5
		p.Fill(ui.Rect{X: px - pupil, Y: py - pupil*closing, W: 2 * pupil, H: 2 * pupil * closing}, cs.OnSurface, pupil)
		p.Fill(ui.Rect{X: px - pupil*0.1, Y: py - pupil*0.65*closing, W: pupil * 0.55, H: pupil * 0.55 * closing}, white.Alpha(0.9), pupil*0.3)
		_ = i
	}
	// Its mouth: a smile that grows as it cheers and turns over where it droops.
	curve := float32(0.35 + 0.95*math.Min(n.cheer, 1) - 1.5*math.Min(n.sad, 1))
	pts := st.line[:0]
	for i := 0; i <= 6; i++ {
		t := float32(i)/6*2 - 1
		pts = append(pts, [2]float32{centre.x + t*side*0.13*float32(squash), centre.y + side*0.2*float32(stretch) + (1-t*t)*curve*side*0.075})
	}
	st.line = pts[:0]
	p.StrokePolyline(pts, 2, cs.OnTertiaryContainer.Alpha(0.9))
	// Its cheeks, and its hands, which go up as it cheers.
	s.dot(point{centre.x - side*0.31, centre.y + side*0.12}, side*0.07, cs.Error.Alpha(0.22+0.2*float32(n.cheer)))
	s.dot(point{centre.x + side*0.31, centre.y + side*0.12}, side*0.07, cs.Error.Alpha(0.22+0.2*float32(n.cheer)))
	wave := float32(swing(n.ph, 1.6, 0.25)) * 0.08 * float32(n.cheer*n.e)
	for _, dx := range [2]float32{-1, 1} {
		up := float32(min(n.cheer, 1))
		hand := point{centre.x + dx*side*(0.5-0.08*up), centre.y + side*(0.18-0.62*up+0.1*float32(n.sad)) + dx*wave*side}
		s.dot(hand, side*0.09, shade(base, 0.08))
		s.dot(point{hand.x - side*0.02, hand.y - side*0.03}, side*0.03, white.Alpha(0.4))
	}
	// A drop of sweat where it failed, which runs down its face.
	if n.sad > 0.4 {
		u := fract(n.ph * 0.7)
		drop := point{centre.x + side*0.38, centre.y - side*0.3 + side*0.4*float32(u*n.e)}
		s.dot(drop, side*0.05, mix(white, cs.PrimaryFixedDim, 0.4).Alpha(0.85*float32(n.sad)))
	}
}

// mateLook is where the helper looks, from -1 to 1 on each side: at the pointer as far as the pointer is over the picture, and at
// the parcel where it is not. Its eyes go there on a spring of their own, from where the helper stands and to where the parcel is
// whatever each does by itself (a breath, a hop, the squash of the stamp): a target that moved with them would never let the spring
// come to rest, which the picture does not either, and a frame would be asked for as long as the picture is awake.
func (s *conveyorPainter) mateLook(body point) point {
	n, st, f := &s.st.n, s.st, s.f
	motion := &s.theme.Motion
	to := s.cam.at(n.x, beltY-0.06-0.81*n.slide+parcelH*(1-0.84*float64(f.gone))/2, 0)
	pull := float32(n.pres)
	towards := point{to.x + (n.gaze.x-to.x)*pull, to.y + (n.gaze.y-to.y)*pull}
	dx, dy := float64(towards.x-body.x), float64(towards.y-body.y)
	reach := math.Max(math.Hypot(dx, dy), 1)
	k := math.Min(reach/(float64(s.cam.scale)*1.2), 1) / reach
	return point{st.ease(vPupilX, float32(dx*k), motion.FastSpatial), st.ease(vPupilY, float32(dy*k), motion.FastSpatial)}
}
