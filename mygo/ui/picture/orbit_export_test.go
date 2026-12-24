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

// What the tests of the orbit (orbit_test.go) reach of it: its numbers, which the web interface draws with too, the sky that a
// picture remembers, the story of its task, and the kinds of detail that it can leave out.

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// OrbitKinds are the names of the kinds of detail of the orbit, in the order of their bits.
var OrbitKinds = []string{
	"nebula", "pointer", "clouds", "stars", "glints", "dust", "rings", "moons", "beads", "track", "satellites", "echoes", "traveller",
	"scope", "flare", "bloom", "halo", "corona", "seed",
}

// OrbitLeaveOut has the orbit leave out the kind of detail named, until the test ends.
func OrbitLeaveOut(t testing.TB, name string) {
	t.Helper()
	for i, kind := range OrbitKinds {
		if kind == name {
			orbitOff.Store(1 << i)
			t.Cleanup(func() { orbitOff.Store(0) })
			return
		}
	}
	t.Fatalf("the orbit has no kind of detail named %q", name)
}

// OrbitRestore has the orbit draw every kind of detail again.
func OrbitRestore() { orbitOff.Store(0) }

// OrbitKindBits is the kinds of detail as the orbit numbers them, to check that the names above are those that it has.
func OrbitKindBits() []uint32 {
	return []uint32{
		uint32(orbitKindNebula), uint32(orbitKindPointer), uint32(orbitKindClouds), uint32(orbitKindStars), uint32(orbitKindGlints),
		uint32(orbitKindDust), uint32(orbitKindRings), uint32(orbitKindMoons), uint32(orbitKindBeads), uint32(orbitKindTrack),
		uint32(orbitKindSatellites), uint32(orbitKindEchoes), uint32(orbitKindTraveller), uint32(orbitKindScope), uint32(orbitKindFlare),
		uint32(orbitKindBloom), uint32(orbitKindHalo), uint32(orbitKindCorona), uint32(orbitKindSeed),
	}
}

// OrbitDepth is the shape of the stars of depth i: how many, how large and how much more, how bright, the parallax, the drift and
// how much they twinkle.
func OrbitDepth(i int) [7]float64 {
	k := orbitDepths[i]
	return [7]float64{float64(k.count), k.size, k.spread, k.alpha, k.parallax, k.drift, k.twinkle}
}

// OrbitStarRow is a star of the orbit as a row of numbers, in the order of its fields.
func OrbitStarRow(i int) [6]float64 {
	s := orbitSkyStars()[i]
	return [6]float64{s.x, s.y, s.size, s.phase, float64(s.depth), float64(s.tone)}
}

// OrbitStarCount is how many stars the orbit has.
func OrbitStarCount() int { return len(orbitSkyStars()) }

// OrbitSpeckRow is a speck of the ring ring of the dust of the orbit as a row of numbers.
func OrbitSpeckRow(ring, i int) [4]float64 {
	s := orbitDust()[ring][i]
	return [4]float64{s.angle, s.size, s.phase, float64(s.tone)}
}

// OrbitSpeckCount is how many specks the ring ring of dust holds.
func OrbitSpeckCount(ring int) int { return len(orbitDust()[ring]) }

// OrbitDustRings is how many rings of dust the orbit has.
func OrbitDustRings() int { return len(orbitDustRings) }

// OrbitDustRing is the shape of the ring ring of dust: how far across and up it reaches in radii of the ring, how many specks it
// holds, how far it sways and how much it tilts.
func OrbitDustRing(ring int) [5]float64 {
	k := orbitDustRings[ring]
	return [5]float64{k.rx, k.ry, float64(k.count), k.sway, k.tilt}
}

// OrbitCloudCount is how many clouds of light the orbit has, and OrbitCloudRow one of them as a row of numbers.
func OrbitCloudCount() int { return len(orbitClouds) }

// OrbitCloudRow is cloud i: where, how far up, how far it reaches, how strong, how fast, how far on, its tone and its plane.
func OrbitCloudRow(i int) [8]float64 {
	c := orbitClouds[i]
	return [8]float64{c.x, c.up, c.reach, c.alpha, c.rate, c.phase, float64(c.tone), float64(c.plane)}
}

// OrbitSkyRing is the shape of ring i of the sky: its share of the half of the picture, its floor in radii of the ring, how flat it
// is, how much it tilts and how many beads it has.
func OrbitSkyRing(i int) [5]float64 {
	k := orbitSkyRings[i]
	return [5]float64{k.share, k.floor, k.flat, k.tilt, float64(k.beads)}
}

// OrbitMoonRow is moon i: its ring, where it rests, how large it is, how fast and how far it drifts, how far on it is, its shape
// and its tone.
func OrbitMoonRow(i int) [8]float64 {
	m := orbitMoons[i]
	return [8]float64{float64(m.ring), m.angle, m.size, m.rate, m.reach, m.phase, float64(m.shape), float64(m.tone)}
}

// OrbitMoonCount is how many moons there are.
func OrbitMoonCount() int { return len(orbitMoons) }

// OrbitKickOf is the speed that a use that came in throws moon i with, and OrbitEchoSlot where echo i rests: its ring and its angle.
func OrbitKickOf(i int) float64 { return orbitKick[i] }

// OrbitEchoSlot is where the echo i rests: its ring and its angle.
func OrbitEchoSlot(i int) (ring int, angle float64) {
	return orbitEchoSlots[i].ring, orbitEchoSlots[i].angle
}

// OrbitEchoSlots is how many echoes there are room for.
func OrbitEchoSlots() int { return len(orbitEchoSlots) }

// OrbitRingBeadRow is bead i of the ring: where it rests, how large it is, how fast and how far it sways, how far on it is and its tone.
func OrbitRingBeadRow(i int) [6]float64 {
	b := orbitRingBeads[i]
	return [6]float64{b.angle, b.size, b.rate, b.reach, b.phase, float64(b.tone)}
}

// OrbitRingBeadCount is how many beads of other versions the ring has.
func OrbitRingBeadCount() int { return len(orbitRingBeads) }

// OrbitPlaces are the angles of the places of the story on the ring: where the bead of the task waits and where the seat steps out to.
func OrbitPlaces() (port, seat float64) { return orbitPort, orbitSeat }

// OrbitBeadSwayOf is how far bead i is from its place at the phase ph of a clock of energy e (orbitBeadSway).
func OrbitBeadSwayOf(i int, e, ph float64) (along, across, swing float64) {
	return orbitBeadSway(i, e, ph)
}

// OrbitSpotOf is where a thing of the ring is (orbitSpot).
func OrbitSpotOf(cx, cy, radius float32, m, along, across, swing float64) (x, y float32) {
	at := orbitSpot(point{cx, cy}, radius, m, along, across, swing)
	return at.x, at.y
}

// OrbitEllipseOf is orbitEllipse.
func OrbitEllipseOf(cx, cy float32, rx, ry, a, tiltSin, tiltCos float64) (x, y float32, depth float64) {
	return orbitEllipse(point{cx, cy}, rx, ry, a, tiltSin, tiltCos)
}

// OrbitArcOf is orbitArc.
func OrbitArcOf(ax, ay, bx, by float32, bulge, t float64) (x, y float32) {
	at := orbitArc(point{ax, ay}, point{bx, by}, bulge, t)
	return at.x, at.y
}

// OrbitSwellOf is orbitSwell.
func OrbitSwellOf(ph float64) float64 { return orbitSwell(ph) }

// OrbitPullOf is orbitPull.
func OrbitPullOf(x, y, qx, qy float32, weight, strength, sigma float64) (dx, dy float32) {
	return orbitPull(x, y, qx, qy, weight, strength, sigma)
}

// OrbitDarkOf says whether the ground of a colour is dark (orbitDark).
func OrbitDarkOf(r, g, b uint8) bool { return orbitDark(style.Color{R: r, G: g, B: b, A: 255}) }

// OrbitWrapOf is orbitWrap, OrbitMoonTargetOf orbitMoonTarget and OrbitLungeOf orbitLunge.
func OrbitWrapOf(a float64) float64 { return orbitWrap(a) }

// OrbitMoonTargetOf is orbitMoonTarget.
func OrbitMoonTargetOf(angle, towards, weight float64) float32 {
	return orbitMoonTarget(angle, towards, weight)
}

// OrbitLungeOf is orbitLunge.
func OrbitLungeOf(t float64) float64 { return orbitLunge(t) }

// OrbitTimes are the times of what happens once, in seconds after the task ended: the lock-in, and how long the bloom, the flare and
// the shake last.
func OrbitTimes() map[string]float64 {
	return map[string]float64{"lock": orbitLock, "bloom": orbitBloomLen, "flare": orbitFlareLen, "burst": orbitBurstLen, "shake": orbitShakeLen}
}

// OrbitBloomAtOf, OrbitFlareAtOf and OrbitSpreadAtOf are the curves of the arrival.
func OrbitBloomAtOf(t float64) float64 { return orbitBloomAt(t) }

// OrbitFlareAtOf is orbitFlareAt.
func OrbitFlareAtOf(t float64) float64 { return orbitFlareAt(t) }

// OrbitSpreadAtOf is orbitSpreadAt.
func OrbitSpreadAtOf(t float64) float64 { return orbitSpreadAt(t) }

// OrbitSprings are the springs of the orbit, by what they move.
func OrbitSprings() map[string]kit.Spring {
	return map[string]kit.Spring{
		"follow": orbitFollow, "near": orbitNear, "shock": orbitShock, "pop": orbitPop, "cross": orbitCross, "reach": orbitReach,
		"gather": orbitGather, "moon": orbitMoonSp, "home": orbitHome,
	}
}

// OrbitSkies is how many skies the orbits that live have.
func OrbitSkies() int {
	orbitSkiesMu.Lock()
	defer orbitSkiesMu.Unlock()
	return len(orbitSkies)
}

// OrbitSkyFor makes (or finds) the sky of the clock wake.
func OrbitSkyFor(wake *kit.Awake) { orbitSkyOf(wake) }

// OrbitPointAll tells every sky that the pointer is at (x, y) of its picture, as the events of the element of each do, and says how
// many skies there were to tell.
func OrbitPointAll(x, y float32) int {
	orbitSkiesMu.Lock()
	defer orbitSkiesMu.Unlock()
	for _, sky := range orbitSkies {
		sky.x, sky.y, sky.set = x, y, true
	}
	return len(orbitSkies)
}

// OrbitPointerOf is where the sky of the clock wake knows that the pointer was, and whether it knows.
func OrbitPointerOf(wake *kit.Awake) (x, y float32, set bool) {
	sky := orbitSkyOf(wake)
	return sky.x, sky.y, sky.set
}

// TrackOrbit is trackOrbit.
func TrackOrbit(el ui.Element, wake *kit.Awake) { trackOrbit(el, wake) }

// OrbitSkyRig is a sky that a test steps by hand, a frame of 16 ms at a time.
type OrbitSkyRig struct {
	sky *orbitSky
	now time.Time
}

// OrbitSkyReading is what a sky says after a frame.
type OrbitSkyReading struct {
	FX, FY, Near       float32
	PressedAt          time.Time
	PressX, PressY     float32
	PointerX, PointerY float32
}

// NewOrbitSkyRig is a sky of its own, whose picture is 400 by 300 dp, with the first frame at a time that is not zero.
func NewOrbitSkyRig() *OrbitSkyRig {
	return &OrbitSkyRig{sky: &orbitSky{}, now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
}

// Point tells the sky that the pointer is at (x, y), as the events of the element do.
func (g *OrbitSkyRig) Point(x, y float32) { g.sky.x, g.sky.y, g.sky.set = x, y, true }

// Frame steps the sky by a frame of 16 ms, with the picture still, or with the pointer over it or pressing it.
func (g *OrbitSkyRig) Frame(still, over, pressed bool) OrbitSkyReading {
	g.now = g.now.Add(16 * time.Millisecond)
	g.sky.begin(g.now, still, over, pressed, point{200, 150}, ui.Rect{W: 400, H: 300})
	return OrbitSkyReading{FX: g.sky.fx, FY: g.sky.fy, Near: g.sky.near, PressedAt: g.sky.pressedAt, PressX: g.sky.pressX, PressY: g.sky.pressY,
		PointerX: g.sky.x, PointerY: g.sky.y}
}

// Now is the time of the last frame.
func (g *OrbitSkyRig) Now() time.Time { return g.now }

// OrbitStoryRig is the story of a task that a test steps by hand, a frame of 16 ms at a time, with the pipeline that each frame says.
type OrbitStoryRig struct {
	sky *orbitSky
	now time.Time
	ph  float64
}

// OrbitStoryReading is what the story says after a frame: where the springs of the trade of places are, and who is in the cast.
type OrbitStoryReading struct {
	Travel, Scope, Gather, Off float32
	Moons                      [3]float32
	Moving                     bool
	Has, Waiting, Unuse        bool
	ScopeKind                  int
	Seated                     bool
	Others, Echoes             int
	Task                       int
	EndedSet                   bool
}

// NewOrbitStoryRig is a story of its own, with the first frame at a time that is not zero.
func NewOrbitStoryRig() *OrbitStoryRig {
	return &OrbitStoryRig{sky: &orbitSky{}, now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
}

// Frame steps the story by a frame of 16 ms, which advances the clock by as much, in a picture whose pipeline is pipeline, with the
// picture still or not.
func (g *OrbitStoryRig) Frame(pipeline scene.Pipeline, still bool) OrbitStoryReading {
	g.now = g.now.Add(16 * time.Millisecond)
	g.ph += 0.016
	g.sky.begin(g.now, still, false, false, point{200, 150}, ui.Rect{W: 400, H: 300})
	f := &frame{spec: ActivitySpec{Pipeline: pipeline}}
	f.parcel, f.has = pipeline.Shown()
	cast := orbitCastOf(f)
	moving := g.sky.story.step(g.sky, cast, still, g.ph, g.now)
	st := &g.sky.story
	// The moons are stepped by the view of the picture, which the rig makes as much of as they need.
	view := orbitView{sky: g.sky, story: st, cast: cast, r: ui.Rect{W: 400, H: 300}, c: point{200, 150}, radius: 80, u: 80.0 / 108, q: point{200, 150}}
	if view.stepMoons(still) {
		moving = true
	}
	return OrbitStoryReading{
		Travel: st.travel.x, Scope: st.scope.x, Gather: st.gather.x, Off: st.off.x,
		Moons:  [3]float32{st.moons[0].x, st.moons[1].x, st.moons[2].x},
		Moving: moving, Has: cast.has, Waiting: cast.waiting, Unuse: cast.unuse, ScopeKind: int(cast.scope), Seated: cast.seated,
		Others: len(cast.others), Echoes: len(cast.echoes), Task: st.task, EndedSet: !st.endedAt.IsZero(),
	}
}

// Since is how long ago the task ended, in seconds, as the story has it at the time of the last frame.
func (g *OrbitStoryRig) Since() float64 { return orbitSince(g.now, g.sky.story.endedAt) }

// Now is the time of the last frame.
func (g *OrbitStoryRig) Now() time.Time { return g.now }
