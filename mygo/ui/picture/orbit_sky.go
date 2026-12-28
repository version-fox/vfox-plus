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

// The sky of the orbit: the numbers of what it draws that do not depend on the painter, and what an orbit remembers between its
// frames. The web interface draws the picture with the same numbers (mygo/web/src/orbit-sky.ts, held to them by a test of each
// side).
//
// Whatever moves by itself moves by the energy and the phase of the clock of the picture (kit.Awake): by as far as the energy lets
// it, so that the picture at rest is exactly the picture that was composed, whatever touched it before. What answers a touch or an
// event has a spring of its own (the pointer's mass, the journey of the bead of the task, the moons), which settles on the place
// that the state of the task gives it, so that the picture at rest depends on what became of the task and on nothing else. All
// lengths are in dp for a ring of radius 108, which the unit of the ring (orbitView.u) scales to the ring that is drawn.

import (
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"weak"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// The stars come in three depths, the nearest of which are the largest, the brightest and the most moved by the pointer and by the
// time. For each depth: how many there are, how large they are and how much more, how bright, how far, in dp, a pointer a ring's
// radius from the middle moves them, how far they drift, and how much of their light they lose as they twinkle.
var orbitDepths = [3]struct {
	count                                         int
	size, spread, alpha, parallax, drift, twinkle float64
}{
	{24, 1.5, 0.6, 0.42, 3, 1.2, 0.55},
	{14, 2.1, 0.7, 0.58, 7, 2.6, 0.45},
	{8, 3.0, 1.0, 0.85, 14, 4.2, 0.35},
}

// orbitStar is a star: where it is, from 0 to 1 across the picture and over its sky, how large, how far on in its twinkle, its depth
// and its tone, which picks its colour.
type orbitStar struct {
	x, y, size, phase float64
	depth, tone       int
}

// orbitStarSeed and orbitDustSeed seed the generators that place the stars and the dust: the same everywhere (seeded).
const (
	orbitStarSeed = 2718
	orbitDustSeed = 3141
)

// orbitKind is a kind of detail of the orbit, each of which moves by a phase of its own (orbit_test.go leaves one out at a time to
// see what it adds, and what of the picture moves by it).
type orbitKind uint32

const (
	// The lights behind the orbit and the light of the pointer on the ground, the clouds that spread the sky across the picture,
	// the stars at three depths and the crosses that the nearest flare with, the rings of dust, the beaded rings of the sky and the
	// moons that go round them, the other versions that are beads of the ring, the dotted track of the tasks that wait and those
	// that go round on it, the older tasks that ended, the bead that the task is about (its pulse, its orbit and its wake), the
	// scope in the sky, the flare of the version that comes in, the bloom of the whole sky and the shock of a press, the light round
	// the middle and the highlight of its shape, the rays of the sun, and the beads round the shape that waits where nothing is in
	// use.
	orbitKindNebula orbitKind = 1 << iota
	orbitKindPointer
	orbitKindClouds
	orbitKindStars
	orbitKindGlints
	orbitKindDust
	orbitKindRings
	orbitKindMoons
	orbitKindBeads
	orbitKindTrack
	orbitKindSatellites
	orbitKindEchoes
	orbitKindTraveller
	orbitKindScope
	orbitKindFlare
	orbitKindBloom
	orbitKindHalo
	orbitKindCorona
	orbitKindSeed
)

// orbitOff is the kinds of detail that the orbit leaves out: none, but in a test.
var orbitOff atomic.Uint32

// orbitDrawn says whether the orbit draws the kind of detail k.
func orbitDrawn(k orbitKind) bool { return orbitOff.Load()&uint32(k) == 0 }

// orbitSkyStars are the stars of the orbit, which are the same in every picture of every size.
var orbitSkyStars = sync.OnceValue(func() []orbitStar {
	random := seeded(orbitStarSeed)
	var stars []orbitStar
	for depth, kind := range orbitDepths {
		for range kind.count {
			stars = append(stars, orbitStar{
				x: random(), y: random(), size: kind.size + random()*kind.spread, phase: random() * 2 * math.Pi,
				depth: depth, tone: int(random() * 3),
			})
		}
	}
	return stars
})

// The rings of dust around the middle of the orbit: how far across and how far up their ellipses reach, as shares of the radius of
// the ring (the last, as a share of the half of the picture), how many specks they hold, how far, in radians, they sway, and how
// much each tilts.
var orbitDustRings = [3]struct {
	rx, ry     float64
	count      int
	sway, tilt float64
}{
	{1.32, 0.28, 44, 0.05, -0.1},
	{2.45, 0.52, 30, 0.035, 0.07},
	{0.78, 0.15, 46, 0.03, -0.05},
}

// orbitSpeck is a speck of dust: where it is round its ring, how large, and how far on in its shimmer.
type orbitSpeck struct {
	angle, size, phase float64
	tone               int
}

// orbitDust is the specks of each ring.
var orbitDust = sync.OnceValue(func() [3][]orbitSpeck {
	random := seeded(orbitDustSeed)
	var dust [3][]orbitSpeck
	for ring, kind := range orbitDustRings {
		for j := range kind.count {
			dust[ring] = append(dust[ring], orbitSpeck{
				angle: (float64(j) + (random()-0.5)*0.8) / float64(kind.count) * 2 * math.Pi,
				size:  1.1 + random()*1.2, phase: random() * 2 * math.Pi, tone: int(random() * 3),
			})
		}
	}
	return dust
})

// orbitCloud is a cloud of light of the sky: where its middle is across the picture (from 0 to 1) and up from the middle of the
// ring (in radii of it), how far its light reaches (dp), how strong it is at its middle, how fast it drifts and how far on in its
// drift it is, which light it is (0 the primary's, 1 the tertiary's, 2 the secondary's) and in which plane (0 behind the ring, 1 the
// foreground nebula, in front of it, which the pointer moves more).
type orbitCloud struct {
	x, up, reach, alpha, rate, phase float64
	tone, plane                      int
}

// orbitClouds spread the sky across the picture, whatever its width: the sides of a wide picture are sky, too.
var orbitClouds = [...]orbitCloud{
	{0.07, 0.20, 78, 0.30, 0.21, 0.4, 1, 0},
	{0.19, -0.34, 66, 0.24, 0.17, 2.1, 0, 0},
	{0.31, 0.38, 58, 0.20, 0.25, 4.0, 2, 0},
	{0.69, -0.36, 60, 0.20, 0.23, 1.3, 2, 0},
	{0.81, 0.32, 70, 0.26, 0.19, 5.2, 0, 0},
	{0.93, -0.22, 80, 0.30, 0.15, 3.3, 1, 0},
	{0.03, -0.05, 96, 0.13, 0.12, 0.9, 0, 1},
	{0.50, -0.46, 110, 0.07, 0.10, 3.9, 2, 1},
	{0.97, 0.12, 96, 0.13, 0.13, 2.7, 1, 1},
}

// The rings of the sky: beaded ellipses round the middle, which spread with the picture. How far across each reaches as a share of
// the half of the picture, and, at the least, in radii of the ring; how flat it is, how much it tilts, and how many beads it has.
var orbitSkyRings = [3]struct {
	share, floor, flat, tilt float64
	beads                    int
}{
	{0.42, 1.75, 0.2, 0.05, 56},
	{0.62, 2.15, 0.19, -0.04, 80},
	{0.82, 2.55, 0.18, 0.03, 104},
}

// orbitMoon is a mover of the sky: the ring that it goes round, where it rests on it (radians round the ellipse, 0 at its right end
// and positive towards the front), how large it is (dp), how fast and how far it drifts along its ring while the picture is awake
// (radians a second, radians), how far on in its drift it is, its shape of the library and its tone.
type orbitMoon struct {
	ring                     int
	angle, size, rate, reach float64
	phase                    float64
	shape, tone              int
}

// orbitMoons are the movers that make the picture at rest more than a ring: they go round their rings while the picture is awake,
// the pointer draws them, a version that comes in sends them off, and each settles back on a spring of its own.
var orbitMoons = [3]orbitMoon{
	{0, 0.9, 12, 0.55, 0.34, 0.5, 0, 0},
	{1, -2.55, 14, 0.42, 0.4, 2.2, 1, 1},
	{2, 2.5, 11, 0.33, 0.3, 4.1, 2, 2},
}

// orbitKick is the speed, in radians a second, that a use that came in throws each moon along its ring with: the one way and the
// other, so that the moons are sent off in different directions and each comes back on its spring.
var orbitKick = [len(orbitMoons)]float64{9, -11, 8}

// orbitEchoSlots are where the tasks of the family that ended before the one that is shown rest: on which ring, and at which angle.
var orbitEchoSlots = [3]struct {
	ring  int
	angle float64
}{{1, 0.35}, {1, 2.85}, {1, -0.6}}

// orbitMoonShapes are the shapes of the moons, of the library.
var orbitMoonShapes = [3]*shapes.Polygon{shapes.ShapeCookie9, shapes.ShapeClover4, shapes.ShapePentagon}

// orbitRingBead is one of the other versions, a bead on the ring that carries nothing: where it rests (radians round the ring), how
// large it is (dp), and how fast it goes round the small ellipse that it sways on, how far along the ring and across it (dp), how
// far on it is, and its tone.
type orbitRingBead struct {
	angle, size, rate, reach, phase float64
	tone                            int
}

// orbitRingBeads are the beads of the ring; none rests where the bead of the task or the seat waits (orbitPort, orbitSeat).
var orbitRingBeads = [10]orbitRingBead{
	{-3.05, 8, 1.15, 5, 0.2, 0},
	{-1.95, 12, 1.55, 4, 1.4, 1},
	{-1.45, 7, 1.9, 5, 2.6, 2},
	{-0.95, 14, 1.3, 4.5, 3.1, 0},
	{-0.35, 8.5, 1.7, 5.5, 4.4, 1},
	{0.2, 11, 1.25, 4, 5.3, 2},
	{1.3, 7, 1.8, 5, 0.9, 1},
	{1.75, 13, 1.35, 4, 2.0, 0},
	{2.35, 8, 1.6, 5, 3.6, 2},
	{2.8, 10, 1.45, 4.5, 4.9, 1},
}

// The places of the story on the ring: where the bead of the task waits, which the middle seat of an orbit trades with on the
// opposite side.
const (
	orbitPort = -2.35
	orbitSeat = orbitPort + math.Pi
)

// orbitSwing is how far, in radians, a bead of the ring swings along the ring, and orbitAcross how much shorter the ellipse that it
// goes round is across the ring than along it.
const (
	orbitSwing  = 0.06
	orbitAcross = 0.55
)

// orbitBeadSway is how far bead i is from its place on the ring at the phase ph of a clock whose energy is e: along the ring and
// across it, outwards, in dp, and how far it swung round the middle, in radians. At energy 0 it is where it rests.
func orbitBeadSway(i int, e, ph float64) (along, across, swing float64) {
	bead := orbitRingBeads[i]
	a := bead.rate*ph + bead.phase
	along = e * bead.reach * math.Cos(a)
	across = e * bead.reach * orbitAcross * math.Sin(a)
	swing = e * orbitSwing * math.Sin(0.37*a+bead.phase)
	return along, across, swing
}

// orbitSpot is where a thing of the ring is at the phase ph, when it rests at the angle m of the ring of radius radius around c, and
// sways by along, across and swing (orbitBeadSway): its place on the ring, moved by its sway.
func orbitSpot(c point, radius float32, m, along, across, swing float64) point {
	u := float64(radius) / 108
	sin, cos := math.Sincos(m + swing)
	r := float64(radius) + across*u
	return point{c.x + float32(r*cos-along*u*sin), c.y + float32(r*sin+along*u*cos)}
}

// orbitSwell is how much the light of the middle of the orbit has swelled at the phase ph, from 0 to 1: a slow wave, which the
// glow behind it and its halo follow.
func orbitSwell(ph float64) float64 { return 0.5 + 0.5*math.Sin(ph*1.75) }

// orbitDark says whether a scheme is a dark one, by how light the ground of the pictures is: the stars of a dark sky are light, and
// those of a light one are of the colours of the scheme. (The web has no theme to ask: it reads the ground, too.)
func orbitDark(ground style.Color) bool {
	return 0.299*float64(ground.R)+0.587*float64(ground.G)+0.114*float64(ground.B) < 128
}

// orbitPull is how far, towards (qx, qy), a mass there draws what is at (x, y), in dp: strength of the way to it at its nearest,
// less as the distance grows (a bell of the width sigma), and none where weight is 0.
func orbitPull(x, y, qx, qy float32, weight, strength, sigma float64) (dx, dy float32) {
	if weight <= 0 {
		return 0, 0
	}
	vx, vy := float64(qx-x), float64(qy-y)
	pull := strength * weight * math.Exp(-(vx*vx+vy*vy)/(2*sigma*sigma))
	return float32(vx * pull), float32(vy * pull)
}

// orbitEllipse is the point at the angle a of the ellipse of radii rx and ry around c, tilted by the angle whose sine and cosine are
// tiltSin and tiltCos, and how far to the front it is (the sine of a: the half under the middle is the front).
func orbitEllipse(c point, rx, ry, a, tiltSin, tiltCos float64) (x, y float32, depth float64) {
	sin, cos := math.Sincos(a)
	px, py := rx*cos, ry*sin
	return c.x + float32(px*tiltCos-py*tiltSin), c.y + float32(px*tiltSin+py*tiltCos), sin
}

// orbitArc is the point at t of the arc from a to b that bulges to one side by bulge of the length of its chord (to the left of the
// way as the eye sees it, with y downwards, for a positive bulge): a curve of the second degree, which at 0 is a and at 1 is b,
// and goes on past them as t does, as a spring that overshoots makes it. It is how the bead of the task and the seat trade places.
func orbitArc(a, b point, bulge, t float64) point {
	dx, dy := float64(b.x-a.x), float64(b.y-a.y)
	cx, cy := float64(a.x)+dx/2+dy*bulge, float64(a.y)+dy/2-dx*bulge
	u := 1 - t
	return point{
		float32(u*u*float64(a.x) + 2*u*t*cx + t*t*float64(b.x)),
		float32(u*u*float64(a.y) + 2*u*t*cy + t*t*float64(b.y)),
	}
}

// The times of what happens once, in seconds after the task ended: the bead that crosses reaches the middle when its spring first
// does (orbitLock), the sky blooms for orbitBloomLen of it, and a flare, a scope that spreads and the pieces of the burst go on
// from there.
const (
	orbitLock     = 0.3
	orbitBloomLen = 0.55
	orbitFlareLen = 0.5
	orbitBurstLen = 1.1
	orbitShakeLen = 0.6
)

// orbitBloomFall is how long after the lock the bloom holds before it falls away.
const orbitBloomFall = 0.26

// orbitBloomAt is how much the sky has bloomed t seconds after the version came in, from 0 to 1 and back to 0: its light rises on
// the default effects spring, holds a moment, and falls on the slow one, which is a bloom of about four tenths of a second above a
// twentieth of its light, on a spring of its own, whatever the sky is made of.
func orbitBloomAt(t float64) float64 {
	t -= orbitLock
	if t <= 0 || t >= orbitBloomLen {
		return 0
	}
	return kit.Expressive.DefaultEffects.Position(t) * (1 - kit.Expressive.SlowEffects.Position(max(t-orbitBloomFall, 0)))
}

// orbitFlareAt is how bright the flare of the lock-in is t seconds after the version came in, from 0 to 1: a sudden light that
// falls away on the slow effects spring.
func orbitFlareAt(t float64) float64 {
	t -= orbitLock
	if t <= 0 || t >= orbitFlareLen {
		return 0
	}
	return kit.Expressive.FastEffects.Position(t*1.6) * (1 - kit.Expressive.SlowEffects.Position(t))
}

// orbitSpreadAt is how far the scope has spread t seconds after the version came in, from 0 at the middle to 1 where it rests,
// on the slow spatial spring, so that it goes a little past and comes back.
func orbitSpreadAt(t float64) float64 {
	t -= orbitLock
	if t <= 0 {
		return 0
	}
	return kit.Expressive.SlowSpatial.Position(t)
}

// The springs of the orbit, all of the motion scheme of the toolkit (kit.Expressive): the pointer's mass follows the pointer a little
// late and past it, and how near it is rises and falls with the pointer's coming and going; the bead of the task crosses and the
// scope follows it, the bead gathers itself while the task runs, the moons are drawn by the pointer and sent off by a version
// that comes in, a shock spreads and settles, and a press makes the middle of the orbit swell and settle.
var (
	orbitFollow = kit.Expressive.SlowSpatial
	orbitNear   = kit.Expressive.DefaultSpatial
	orbitShock  = kit.Expressive.SlowSpatial
	orbitPop    = kit.Expressive.FastSpatial
	orbitCross  = kit.Expressive.SlowSpatial
	orbitReach  = kit.Expressive.SlowSpatial
	orbitGather = kit.Expressive.DefaultSpatial
	orbitMoonSp = kit.Expressive.SlowSpatial
	orbitHome   = kit.Expressive.DefaultSpatial
)

// orbitShockTime is how long a shock spreads before it is gone, orbitShockPace how much slower its spring goes than the scheme's (a
// shock is a slow event: it spreads for most of the time that it lives), and orbitPopTime how long the middle swells at a press.
const (
	orbitShockTime = 900 * time.Millisecond
	orbitShockPace = 0.6
	orbitPopTime   = 700 * time.Millisecond
)

// orbitSpring is a value on a spring: where it is and how fast it goes.
type orbitSpring struct{ x, v float32 }

// step moves the value towards target on sp as far as dt seconds take it, and says whether it rests there.
func (s *orbitSpring) step(sp kit.Spring, target float32, dt float64) (rests bool) {
	s.x, s.v, rests = sp.Step(s.x, s.v, target, dt)
	if rests {
		// A spring that rests is where it was going, to the pixel: the picture at rest is the one that the state of its task
		// composes, whatever moved it there.
		s.x, s.v = target, 0
	}
	return rests
}

// jump puts the value at x, at rest.
func (s *orbitSpring) jump(x float32) { s.x, s.v = x, 0 }

// orbitSky is what an orbit remembers: where the pointer is and what it did, which the events of the element tell (trackOrbit), the
// story of the task (orbitStory), and the tools that its frames draw with, which are kept so that a frame allocates none of its own.
type orbitSky struct {
	// x and y are where the pointer was last over the picture, in dp from its top left corner; set says that it was.
	x, y float32
	set  bool
	// fx and fy are where the pointer's mass is, which follows the pointer on a spring with the velocity vx, vy, and near how near
	// the pointer is to the picture, from 0, away, to 1, over it, on a spring with the velocity nearV.
	fx, fy, vx, vy float32
	near, nearV    float32
	// last is the time of the last frame, and dt the seconds that the frame took, as the springs take them.
	last time.Time
	dt   float64
	// pressed says that the last frame saw the picture pressed, pressedAt when it first did and pressX and pressY where the pointer
	// was then; the time is zero before the first press.
	pressed        bool
	pressedAt      time.Time
	pressX, pressY float32
	// story is what the bead of the task and the seat have done (orbit_story.go).
	story orbitStory
	// moving says that a spring of the story or of the moons did not rest in the last frame, which has the picture ask for another.
	moving bool
	// stops are the stops of the gradients, which the painter copies as a gradient is painted, path the path of the shape of the
	// bead and arcs that of the ring, which the frame fills and strokes again.
	stops [5]ui.GradientStop
	path  ui.Path
	// fill draws the shape of the bead that the sky holds in shape (a closure that is made once: the painter takes one in each
	// frame that the shape is turned, and one that is made in the frame is one more object in it).
	fill  func()
	shape orbitShapeToFill
	// letter and letterFn are the same for the initial of the bead of the task, which is written under a transform.
	letter   orbitLetter
	letterFn func()
}

// orbitShapeToFill is the shape that fill draws: on which painter, of which cubics, where and in which colour.
type orbitShapeToFill struct {
	p      *ui.Painter
	cubics []shapes.Cubic
	rect   ui.Rect
	col    style.Color
}

// fillShape draws the shape that the sky holds in shape.
func (k *orbitSky) fillShape() {
	path := kit.AppendShape(&k.path, k.shape.cubics, k.shape.rect, 0, 1)
	k.shape.p.FillPath(path, k.shape.col)
}

var (
	orbitSkies   = map[weak.Pointer[kit.Awake]]*orbitSky{}
	orbitSkiesMu sync.Mutex
)

// orbitSkyOf is the sky of the orbit whose clock is wake: made at the first frame and let go of with the clock. An orbit that has no
// clock, as a frame that a test draws, has a sky of its own for that frame.
func orbitSkyOf(wake *kit.Awake) *orbitSky {
	if wake == nil {
		return &orbitSky{}
	}
	key := weak.Make(wake)
	orbitSkiesMu.Lock()
	defer orbitSkiesMu.Unlock()
	if sky, ok := orbitSkies[key]; ok {
		return sky
	}
	sky := &orbitSky{}
	orbitSkies[key] = sky
	runtime.AddCleanup(wake, func(key weak.Pointer[kit.Awake]) {
		orbitSkiesMu.Lock()
		delete(orbitSkies, key)
		orbitSkiesMu.Unlock()
	}, key)
	return sky
}

// trackOrbit has the pointer that moves over el tell the orbit of the picture whose clock is wake where it is: the stars and the
// dust are drawn to it, the beads lean to it and the light of what is near it turns to it, which the pointer being over the
// picture alone (Painter.Hovered) cannot tell. It is called once, as the picture of an orbit is built, and takes nothing that the
// element does with the pointer already: OnPointerMove tells where the pointer is and nothing else, and a finger that presses the
// picture still scrolls what holds it.
func trackOrbit(el ui.Element, wake *kit.Awake) {
	if wake == nil {
		return
	}
	sky := orbitSkyOf(wake)
	el.OnPointerMove(func(x, y float32) { sky.x, sky.y, sky.set = x, y, true })
}

// begin steps the sky to a frame at now: the mass of the pointer follows the pointer, how near it is follows whether it is over the
// picture, and a press that begins is noted with where it was. over and pressed are what the painter says of the pointer, c is the
// middle of the orbit, which the mass rests at where the pointer is not known, and r the rectangle of the picture. Where nothing
// moves the mass is at the pointer, and what is near is as near as it should be, at once.
func (k *orbitSky) begin(now time.Time, still, over, pressed bool, c point, r ui.Rect) {
	k.dt = 0
	if !k.last.IsZero() {
		k.dt = min(max(now.Sub(k.last).Seconds(), 0), 0.05)
	}
	k.last = now
	tx, ty := c.x, c.y
	if k.set {
		tx, ty = r.X+min(max(k.x, 0), r.W), r.Y+min(max(k.y, 0), r.H)
	}
	target := kit.Flag(over || pressed)
	if still || k.dt == 0 {
		k.fx, k.fy, k.vx, k.vy = tx, ty, 0, 0
		k.near, k.nearV = target*kit.Flag(!still), 0
	} else {
		k.fx, k.vx, _ = orbitFollow.Step(k.fx, k.vx, tx, k.dt)
		k.fy, k.vy, _ = orbitFollow.Step(k.fy, k.vy, ty, k.dt)
		k.near, k.nearV, _ = orbitNear.Step(k.near, k.nearV, target, k.dt)
	}
	if pressed && !k.pressed && !still {
		k.pressedAt, k.pressX, k.pressY = now, tx, ty
	}
	k.pressed = pressed
	k.moving = false
}
