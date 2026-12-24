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

// The life of the map (docs/en/dev/design-system.md#awake-on-touch): the small movers that make its landscape look lived in while
// the map is awake, each with a phase of its own, and that are parked in a calm composition when it is not. All of them are a
// function of what the clock of the map gives (its energy, from 0 to 1, and its phase in seconds), of the springs of the map
// (the pointer that leans an island, leads the fireflies and lights the land, the lineage that glows) and of a few events with a
// birth time (a press, a state that changed). Nothing here asks for a frame of its own: the map asks for them while it is awake.
//
// What is drawn stays cheap on the processor, where a turned shape costs many times an upright one (river.go): it is upright
// discs and rectangles, which the toolkit draws with no mask, and, for the islands that breathe, a path of a fixed place under
// one transform, whose mask never changes. Nothing is allocated in a frame once the map has seen its nodes: the paths, the lists
// and the springs are kept between frames. The web interface draws the same in atlas-life.ts, with the numbers of this file,
// which a test holds to those of that one.

import (
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// The numbers of the life of the map, which atlas-life.ts has by the same names (in capitals, with underscores).
const (
	// lifeReach is how far from the pointer, in dp, an island, a firefly and the light of the pointer feel it; lifeLean is how far an
	// island leans towards it at the most, and lifeBob how far an island floats up and down over its place at full energy.
	lifeReach = 170
	lifeLean  = 3.2
	lifeBob   = 2.2
	// bobPeriod is how long an island takes to float up and down, in seconds of the phase.
	bobPeriod = 3.1
	// popLift is how much larger an island grows as its state changes, at the most, before it settles.
	popLift = 0.3
	// lanternRate is how far along its river a lantern drifts in a second of the phase, as a part of the river, and lanterns is how
	// many drift on a river (one on a crowded map).
	lanternRate = 0.045
	lanterns    = 2
	// glints is how many glints a river has, each twinkling at glintRate times a second of the phase.
	glints    = 3
	glintRate = 0.4
	// flies is how many fireflies hover over the land, and crowdFlies how many over a crowded one.
	flies      = 12
	crowdFlies = 9
	// specks is how many pebbles and tufts the land has, and crowdSpecks how many a crowded one has.
	specks      = 56
	crowdSpecks = 60
	// tuftSway is how far, in dp, the tip of a tuft swings at full energy.
	tuftSway = 1.7
	// ripples is how many dots a ring of the water has.
	ripples = 10
	// ringSlots is how many rings of events (a press, a state that changed) the map keeps, ringSpan how long one lasts in seconds,
	// and ringReach how far one spreads, in dp.
	ringSlots = 12
	ringSpan  = 0.9
	ringReach = 72
	// ringOmega is the stiffness of the spring that spreads a ring: it is the critically damped spring of settle.
	ringOmega = 8
	// shiverReach is how far, in dp, the dashed outline of a missing version trembles at full energy.
	shiverReach = 0.8
	// cloudShadows is how many cloud shadows cross the land, followed by one patch of light.
	cloudShadows = 2
	cloudCount   = cloudShadows + 1
	// cloudShade and cloudLight are how dark the middle of one of the soft discs that a shadow is made of is, and how light the middle
	// of one of the patch of light, and cloudTint how much of the primary role the shadows take on a light ground (a shadow of grey on
	// warm ground reads as dirt, one of the colour of the ground a little darker as shade).
	cloudShade = 0.075
	cloudLight = 0.07
	cloudTint  = 0.5
	// cloudRound is how thin a cloud is at the thinnest, as a part of its length: a view that is nearly level with the land makes an
	// ellipse of it that is longer than the discs of the chain reach, which would be a string of dots, so it is as thick as the discs need.
	cloudRound = 0.23
	// cloudAwake is the energy of the map from which the clouds are there in full: below it they fade, and at rest they are gone.
	cloudAwake = 0.4
	// lightLayers is how many layers the light of the pointer is drawn in, and lightReach how far, in dp, the widest of them spreads.
	lightLayers = 8
	lightReach  = 64
)

// cloudPuffs are the soft discs that a cloud is made of, one after the other along the longer side of its ellipse: where each is from the
// middle of the cloud, as parts of its half length (x) and of its half breadth (y), and how large it is, as a part of the half breadth
// (r). They are larger in the middle than at the ends, and a little off the line, so that the outline of a cloud is uneven.
var cloudPuffs = [7]struct{ x, y, r float32 }{
	{-0.8, 0.1, 0.825}, {-0.54, -0.12, 1.2}, {-0.22, 0.15, 1.5}, {0.08, -0.1, 1.65}, {0.38, 0.12, 1.425}, {0.66, -0.14, 1.125}, {0.88, 0.06, 0.75},
}

// cloudFalloff is how strong a disc of a cloud is from its middle (at 0) to its edge (at 1), as parts of its strength in the middle: the
// smooth step from 1 down to 0, which leaves no edge to show where a layer of a lower strength would leave a step.
var cloudFalloff = [4]struct{ at, strength float32 }{{0, 1}, {0.33, 0.745}, {0.66, 0.268}, {1, 0}}

// The seeds of the series that lay the land out, which are those of names so that the web interface has the same ones.
var (
	specksSeed = kit.StableHash("atlas specks")
	fliesSeed  = kit.StableHash("atlas flies")
	cloudsSeed = kit.StableHash("atlas clouds")
)

// lifeUnit is the number i of the series of a seed, from 0 up to 1: the same on every run and in every implementation (the web
// interface has it as lifeUnit), so that the land is laid out the same everywhere.
func lifeUnit(seed, i uint32) float64 {
	x := seed + i*0x9E3779B9
	x ^= x >> 16
	x *= 0x7feb352d
	x ^= x >> 15
	x *= 0x846ca68b
	x ^= x >> 16
	return float64(x) / 4294967296
}

// twinkle is how bright a glint is at a phase, from 0 to 1: a quick flash, rare, as a cube of a slow wave is.
func twinkle(phase, rate, offset float64) float64 {
	s := 0.5 + 0.5*math.Sin(2*math.Pi*(phase*rate+offset))
	return s * s * s
}

// settle is how far a ring that spreads on a critically damped spring of stiffness omega has gone after age seconds, from 0 to 1:
// slowly as it starts, then fast, then more and more slowly as it settles, never at an even pace and never past its end.
func settle(age, omega float64) float64 {
	if age <= 0 {
		return 0
	}
	u := omega * age
	return 1 - (1+u)*math.Exp(-u)
}

// fadeOut is how much of a ring that lasts span seconds is left after age seconds, from 1 to 0, on a curve that goes slower at the end.
func fadeOut(age, span float64) float64 {
	if age <= 0 {
		return 1
	}
	if age >= span {
		return 0
	}
	u := 1 - age/span
	return u * u
}

// roam is where something that drifts is at a phase, from -1 to 1 in each of two directions, with a seed from 0 to 1 of its own.
func roam(seed, phase float64) (x, y float64) {
	x = (math.Sin(phase*0.31+seed*2*math.Pi) + 0.5*math.Sin(phase*0.77+seed*3.1)) / 1.5
	y = (math.Cos(phase*0.27+seed*4.2) + 0.5*math.Cos(phase*0.69+seed*2.3)) / 1.5
	return
}

// wrap is v brought into the span from -half to half by going round, as a cloud that leaves the land at one side comes back at the other.
func wrap(v, half float64) float64 {
	span := 2 * half
	return math.Mod(math.Mod(v+half, span)+span, span) - half
}

// leanOf is how far, as a vector of the length of the lean that it comes to at the most, an island at distance from the pointer
// leans, from the pointer to it: none beyond lifeReach, and as the square of how near it is within.
func leanOf(dx, dy float32) (x, y float32) {
	d := float32(math.Hypot(float64(dx), float64(dy)))
	if d >= lifeReach || d < 0.001 {
		return 0, 0
	}
	near := 1 - d/lifeReach
	w := near * near * lifeLean / d
	return dx * w, dy * w
}

// groundAt is the point of the ground that the point (x, y) of the window shows: the inverse of camera.at for the ground.
func (c camera) groundAt(x, y float32) ground {
	u, v := float64(x-c.cx)/float64(c.scale), float64(y-c.cy)/float64(c.scale)
	z1 := -v / c.sinP
	return ground{u*c.cosY - z1*c.sinY, u*c.sinY + z1*c.cosY}
}

// isDark is whether a palette is of a dark theme: its surface is as dark as that. The small detail of the map is drawn in the other
// colours of the palette there, which show where the light ones do not.
func isDark(cs *kit.Palette) bool {
	return int(cs.Surface.R)+int(cs.Surface.G)+int(cs.Surface.B) < 330
}

// speck is a pebble or a tuft on the land.
type speck struct {
	at    ground
	size  float32
	tuft  bool
	phase float64
}

// fly is a firefly, which hovers around its home and follows the pointer as a leader.
type fly struct {
	home   ground
	seed   float64
	follow sprung
}

// cloud is a shadow of a cloud that crosses the land, or a patch of light.
type cloud struct {
	x, z, rx, rz, speed float64
}

// lifeNode is what the map remembers of a node: the hash of its name, its phase, how far it leans, and how far it popped as its state
// changed.
type lifeNode struct {
	seed  uint32
	phase float64
	lean  [2]sprung
	pop   sprung
	state scene.NodeState
	known bool
	// at is where the node was last placed in the window, which the pointer leans it from.
	body point
}

// lifeLink is what the map remembers of a river: how far it glows as one of the lineage of what is lit, and the seconds that its
// lanterns were hurried by, which they keep.
type lifeLink struct {
	glow  sprung
	boost float64
}

// linkSeed is the seed of a river and the link that it was made for.
type linkSeed struct {
	from, to string
	value    float64
	known    bool
}

// ring is a ring of the water that an event sent out: where, when and of what colour.
type ring struct {
	at    ground
	born  time.Time
	state scene.NodeState
	live  bool
}

// lifeState is what the life of a map keeps between its frames.
type lifeState struct {
	// signature is what the specks and the fireflies were laid out for.
	signature uint64
	specks    []speck
	flies     []fly
	sky       [cloudCount]cloud
	nodes     map[string]*lifeNode
	links     []lifeLink
	seeds     []linkSeed
	hashes    map[string]uint32
	rings     [ringSlots]ring
	next      int
	// light is how far the pointer lights the land, and lean where the clouds lean to it (-1 to 1 on each side).
	light sprung
	lean  [2]sprung
	// The frame being drawn: the energy and the phase of the clock, whether the pointer leads, and where it is, in the window and on
	// the ground.
	e       float32
	phase   float64
	touched bool
	pointer point
	lead    ground
	// The island that is being drawn, for the function that the transform calls.
	p      *ui.Painter
	shape  ui.Path
	colour style.Color
	paint  func()
	// stops are the colours of the soft disc of a cloud that is being drawn, kept so that a frame does not make them again.
	stops [len(cloudFalloff)]ui.GradientStop
}

func newLife() *lifeState {
	l := &lifeState{nodes: map[string]*lifeNode{}, hashes: map[string]uint32{}}
	l.paint = func() { l.p.FillPath(&l.shape, l.colour) }
	return l
}

// hash is the stable hash of a name, kept so that a frame does not make it again (it allocates).
func (l *lifeState) hash(name string) uint32 {
	h, ok := l.hashes[name]
	if !ok {
		h = kit.StableHash(name)
		l.hashes[name] = h
	}
	return h
}

// linkSeed is the seed of the river of the link i, from 0 to 10, which the map keeps while the link is the one that it was made for.
func (l *lifeState) linkSeed(i int, link scene.Link) float64 {
	for len(l.seeds) <= i {
		l.seeds = append(l.seeds, linkSeed{})
	}
	k := &l.seeds[i]
	if !k.known || k.from != link.From || k.to != link.To {
		*k = linkSeed{from: link.From, to: link.To, value: float64(kit.StableHash(link.From+" "+link.To)%1000) / 100, known: true}
	}
	return k.value
}

// node is what the map remembers of the node with an id, which it makes as the node is first seen.
func (l *lifeState) node(id string) *lifeNode {
	n, ok := l.nodes[id]
	if !ok {
		seed := l.hash(id)
		n = &lifeNode{seed: seed, phase: kit.BreathPhase(seed)}
		l.nodes[id] = n
	}
	return n
}

// approach moves v on sp to target, as springs.to does for a value of a name, and says to the springs of the map that something
// moves while it does, so that the map is painted again.
func (l *lifeState) approach(s *springs, v *sprung, target float32, sp kit.Spring) float32 {
	if v.x == target && v.v == 0 {
		return target
	}
	if s.still {
		v.x, v.v = target, 0
		return target
	}
	var rests bool
	v.x, v.v, rests = sp.Step(v.x, v.v, target, s.dt)
	if !rests {
		s.moving = true
	}
	return v.x
}

// press sends a ring out from the point of the window where the map was pressed.
func (l *lifeState) press(cam camera, at point, now time.Time) {
	l.send(cam.groundAt(at.x, at.y), scene.StateReady, now)
}

// send puts a ring on the water at a place of the ground, in the colour of a state: the ready, as a press is, the installing and the
// missing.
func (l *lifeState) send(at ground, state scene.NodeState, now time.Time) {
	l.rings[l.next] = ring{at: at, born: now, state: state, live: true}
	l.next = (l.next + 1) % ringSlots
}

// lay places the pebbles, the tufts, the fireflies and the clouds on the land, for the nodes that stand on it and its size, once: a
// map of the same nodes lays them where they were.
func (l *lifeState) lay(a *atlas) {
	nodes := a.spec.Map.Nodes
	sig := uint64(len(nodes))<<48 ^ math.Float64bits(a.halfWidth())>>4 ^ math.Float64bits(a.halfDepth())>>9
	if a.crowd != nil {
		sig ^= 1 << 60
	}
	for _, n := range nodes {
		sig = sig*1099511628211 ^ uint64(l.hash(n.ID))
	}
	if sig == l.signature && l.specks != nil {
		return
	}
	l.signature = sig
	half, depth := a.halfWidth(), a.halfDepth()
	count, many := specks, flies
	if a.crowd != nil {
		count, many = crowdSpecks, crowdFlies
	}
	// Where a pebble may not lie: near a node or near a river, which would show under the water.
	free := func(at ground) bool {
		for _, n := range nodes {
			f := a.foot(n)
			if math.Hypot(f.x-at.x, (f.z-at.z)*1.6) < 0.55 {
				return false
			}
		}
		for _, link := range a.spec.Map.Links {
			from, fine := a.nodes[link.To]
			to, found := a.nodes[link.From]
			if !fine || !found {
				continue
			}
			p, q := a.foot(from), a.foot(to)
			if apart(at, p, q) < 0.2 {
				return false
			}
		}
		return true
	}
	l.specks = l.specks[:0]
	for i := uint32(0); len(l.specks) < count && i < uint32(count)*6; i++ {
		at := ground{(lifeUnit(specksSeed, i*5) - 0.5) * 1.84 * half, (lifeUnit(specksSeed, i*5+1) - 0.5) * 1.84 * depth}
		if !free(at) {
			continue
		}
		l.specks = append(l.specks, speck{
			at: at, size: 1.5 + 1.1*float32(lifeUnit(specksSeed, i*5+2)), tuft: lifeUnit(specksSeed, i*5+3) < 0.3, phase: lifeUnit(specksSeed, i*5+4) * 2 * math.Pi,
		})
	}
	l.flies = l.flies[:0]
	for i := uint32(0); i < uint32(many); i++ {
		l.flies = append(l.flies, fly{home: ground{(lifeUnit(fliesSeed, i*2) - 0.5) * 1.7 * half, (lifeUnit(fliesSeed, i*2+1) - 0.5) * 1.6 * depth}, seed: lifeUnit(fliesSeed, i+97)})
	}
	for i := range l.sky {
		u := uint32(i) * 5
		l.sky[i] = cloud{
			x: (lifeUnit(cloudsSeed, u) - 0.5) * 2 * half, z: (lifeUnit(cloudsSeed, u+1) - 0.5) * depth,
			rx: 0.6 + 0.35*lifeUnit(cloudsSeed, u+2), rz: 0.3 + 0.14*lifeUnit(cloudsSeed, u+3), speed: 0.035 + 0.03*lifeUnit(cloudsSeed, u+4),
		}
	}
}

// apart is how far a point of the ground is from the segment between two others.
func apart(at, p, q ground) float64 {
	dx, dz := q.x-p.x, q.z-p.z
	length := dx*dx + dz*dz
	t := 0.0
	if length > 0 {
		t = math.Min(math.Max(((at.x-p.x)*dx+(at.z-p.z)*dz)/length, 0), 1)
	}
	return math.Hypot(at.x-(p.x+t*dx), at.z-(p.z+t*dz))
}

// begin steps the springs of the life of the map for a frame, with the clock of the map, and notes what changed since the last: a
// state, which sends a ring out and makes its island pop, and a press.
func (l *lifeState) begin(a *atlas, cam camera, p *ui.Painter) {
	l.p = p
	spring := a.moving
	l.e, l.phase = a.energy, a.flow
	l.lay(a)
	if len(l.links) != len(a.spec.Map.Links) {
		l.links = append(l.links[:0], make([]lifeLink, len(a.spec.Map.Links))...)
	}
	m := a.memory
	// The pointer leads where it is over the map, and the map is not turned: a frame of a map that turns is as light as it can be.
	l.touched = m != nil && m.over && !a.calm && !a.light && !a.still
	l.pointer = point{}
	if m != nil {
		l.pointer = point{m.pointer.X, m.pointer.Y}
	}
	l.lead = cam.groundAt(l.pointer.x, l.pointer.y)
	now := p.Now()
	if m != nil && m.pressedAt != nil && !a.still {
		l.press(cam, point{m.pressedAt.X, m.pressedAt.Y}, now)
	}
	l.approach(spring, &l.light, kit.Flag(l.touched), kit.Expressive.DefaultEffects)
	px, pz := float32(0), float32(0)
	if l.touched {
		px, pz = min(max((l.pointer.x-cam.cx)/(cam.scale*float32(a.halfWidth())), -1), 1), min(max((l.pointer.y-cam.cy)/(cam.scale*2), -1), 1)
	}
	l.approach(spring, &l.lean[0], px, kit.Expressive.SlowSpatial)
	l.approach(spring, &l.lean[1], pz, kit.Expressive.SlowSpatial)
	reach := float64(lifeReach) / float64(cam.scale)
	for i := range l.flies {
		f := &l.flies[i]
		w := float32(0)
		if l.touched {
			w = float32(math.Max(0, 1-math.Hypot(f.home.x-l.lead.x, (f.home.z-l.lead.z)*1.6)/(reach*1.5)))
		}
		l.approach(spring, &f.follow, w, kit.Expressive.DefaultSpatial)
	}
	for _, n := range a.spec.Map.Nodes {
		ln := l.node(n.ID)
		if ln.known && ln.state != n.State && !a.still {
			l.send(a.foot(n), n.State, now)
			ln.pop.x, ln.pop.v = 1, 0
			spring.moving = true
		}
		ln.state, ln.known = n.State, true
		var tx, ty float32
		if l.touched {
			tx, ty = leanOf(l.pointer.x-ln.body.x, l.pointer.y-ln.body.y)
		}
		l.approach(spring, &ln.lean[0], tx, kit.Expressive.FastSpatial)
		l.approach(spring, &ln.lean[1], ty, kit.Expressive.FastSpatial)
		l.approach(spring, &ln.pop, 0, kit.Expressive.FastSpatial)
	}
	for i := range a.spec.Map.Links {
		link := a.spec.Map.Links[i]
		lit := a.lit != "" && a.lineage[link.From] && a.lineage[link.To]
		k := &l.links[i]
		glow := l.approach(spring, &k.glow, kit.Flag(lit), kit.Expressive.DefaultEffects)
		k.boost += spring.dt * float64(l.e) * float64(glow) * 1.4
	}
}

// pose is how an island that leans, floats, breathes and pops is drawn: how much larger than itself, how far turned in degrees, and
// how far moved, in dp, which is a multiple of a quarter of a dp, as that is the grain of the masks that the toolkit keeps of what it
// draws (docs/en/dev/memory.md#motion-and-memory). An island at rest has the pose that it was drawn in, with the growth of its node.
type pose struct {
	k, turn, dx, dy float32
}

// quarter is v rounded to a quarter.
func quarter(v float32) float32 { return float32(math.Round(float64(v)*4)) / 4 }

// poseOf is the pose of the island of the node n, grown by k as the node appears and is pointed at, which the node draws with its
// shape if it breathes (a path of the shape library does, a project that is a square does not). It is where the node was drawn that the
// pointer leans it from.
func (l *lifeState) poseOf(a *atlas, n scene.Node, at point, k float32, breathes bool) pose {
	out := pose{k: k}
	ln := l.node(n.ID)
	ln.body = at
	if a.still {
		return out
	}
	out.dx, out.dy = quarter(ln.lean[0].x), quarter(ln.lean[1].x)
	// The island floats up and down, which the shadow on its pool answers.
	out.dy = quarter(out.dy - float32(math.Sin(2*math.Pi*(l.phase/bobPeriod+ln.phase/6)))*lifeBob*l.e)
	if breathes {
		scale, turn := kit.Breath(float64(l.e), l.phase+ln.phase)
		out.k, out.turn = k*float32(scale), float32(turn*180/math.Pi)
	}
	out.k *= 1 + popLift*ln.pop.x
	return out
}

// moved is the place of the body of an island of pose o that stands at at.
func (o pose) moved(at point) point { return point{at.x + o.dx, at.y + o.dy} }

// swell is how much larger than itself the pool of a node is: it swells with the water, a little, and a little behind its island. A map
// that has no life (nil) has none.
func (l *lifeState) swell(n scene.Node) float64 {
	if l == nil || l.e <= 0 {
		return 1
	}
	scale, _ := kit.Breath(float64(l.e), l.phase+l.node(n.ID).phase+2.1)
	return 1 + (scale-1)*0.5
}

// glimmer is how much of the colour of the primary role the contour i of the land takes, from 0 to 0.35: they glimmer one after
// another, from the edge of the land to the top of its hill, with the energy of the map.
func (l *lifeState) glimmer(i int) float32 {
	if l == nil || l.e <= 0 {
		return 0
	}
	return 0.35 * l.e * float32(0.5+0.5*math.Sin(2*math.Pi*(l.phase*0.12-float64(i)*0.22)))
}

// floated is how far, from -1 to 1, the island of a node is over its rest, which its contact shadow answers.
func (l *lifeState) floated(a *atlas, n scene.Node) float32 {
	if a.light || a.still || a.memory == nil {
		return 0
	}
	ln := l.node(n.ID)
	return float32(math.Sin(2*math.Pi*(l.phase/bobPeriod+ln.phase/6))) * l.e
}

// posed draws a shape of the shape library, size across, centred at at, in pose o: a path of the place that it has at rest, so
// that the mask of it is the same in every frame, under one transform. A shape at rest is drawn as it was, upright.
func (l *lifeState) posed(p *ui.Painter, cubics []shapes.Cubic, at point, size float32, col style.Color, o pose) {
	if col.A == 0 || size <= 0 || o.k <= 0 {
		return
	}
	kit.AppendShape(&l.shape, cubics, ui.Rect{X: at.x - size/2, Y: at.y - size/2, W: size, H: size}, 0, 1)
	l.p, l.colour = p, col
	if o == (pose{k: 1}) {
		p.FillPath(&l.shape, col)
		return
	}
	turned(p, ui.Scaling(o.k, o.k).Then(ui.Rotation(o.turn)).Then(ui.Translation(o.dx, o.dy)), at.x, at.y, l.paint)
}

// rimmed draws an island of the shape library as posed does, in the colour of its role, with a rim of light on the side that the light
// comes from: the shape in a lighter colour, and over it the shape in its own, a dp lower and to the right, which leaves the lighter edge
// of the first at the top left.
func (l *lifeState) rimmed(p *ui.Painter, cubics []shapes.Cubic, at point, size float32, col style.Color, o pose) {
	l.posed(p, cubics, at, size, mix(col, white, 0.4), o)
	l.posed(p, cubics, point{at.x + 0.9, at.y + 1}, size, col, o)
}

// texture draws the pebbles and the tufts of the land, which sway where the water flows.
func (l *lifeState) texture(p *ui.Painter, cam camera, cs *kit.Palette, land style.Color) {
	pebble := mix(land, cs.OutlineVariant, 0.5)
	blade := mix(land, cs.Tertiary, 0.55)
	tip := mix(land, cs.Tertiary, 0.8)
	for i := range l.specks {
		s := &l.specks[i]
		at := cam.at(s.at.x, 0, s.at.z)
		if !s.tuft {
			p.Fill(ui.Rect{X: at.x - s.size/2, Y: at.y - s.size*0.35, W: s.size, H: s.size * 0.7}, pebble, s.size*0.35)
			continue
		}
		// Three blades, whose tips swing, each as the others do not.
		for k, h := range [3]float32{3.4, 5, 3.8} {
			sway := float32(float64(l.e) * math.Sin(l.phase*1.3+s.phase+float64(k)*0.9) * tuftSway)
			x := at.x + float32(k-1)*1.7
			p.Fill(ui.Rect{X: x - 0.55, Y: at.y - h, W: 1.1, H: h}, blade, 0.55)
			disc(p, point{x + sway, at.y - h}, 1.5, tip)
		}
	}
}

// clouds draws the shadows of the clouds that cross the land, and a patch of light, which the pointer pulls the other way, as a
// cloud that is high over the land shows to a viewer who moves.
func (l *lifeState) clouds(p *ui.Painter, a *atlas, cam camera, cs *kit.Palette) {
	// The clouds come with the land: they are not there as the map is made, which they would blot, and they are gone as the map rests,
	// which they would leave with a smudge.
	rise := float32(min(max((a.reveal-0.3)/0.7, 0), 1)) * min(l.e/cloudAwake, 1)
	// A calm map, the map of every plugin on the processor, has none: it has no light of the pointer, no lean and no ring either, as a
	// frame of it takes 27 ms there already and its clouds, which cross its land for the 1.15 s of its entrance only, would take 1.5 ms of
	// each (twenty-one gradients of a land that is tall as its rows need).
	if rise <= 0 || a.calm {
		return
	}
	half := a.halfWidth()
	shade := mix(black, cs.Primary, cloudTint)
	light := white
	// On a dark ground the shadows and the light need more to show, the shadows are black, and the light is warm, of the colour of the
	// primary role, not grey.
	dim := float32(1)
	if isDark(cs) {
		dim = 1.7
		shade, light = black, mix(cs.Primary, white, 0.5)
	}
	for i := range l.sky {
		c := &l.sky[i]
		x := wrap(c.x+l.phase*c.speed*(1+0.4*float64(i))-float64(l.lean[0].x)*0.5*float64(1+i), half+c.rx)
		z := c.z + float64(l.lean[1].x)*0.25*float64(1+i)
		// A cloud thins as it nears the edge of the land and is gone at it, so that none lies over the surface beside the land.
		fade := float32(min(max((half-0.3*c.rx-math.Abs(x))/c.rx, 0), 1))
		fade *= fade * (3 - 2*fade)
		at := cam.at(x, 0, z)
		hx := cam.scale * float32(math.Hypot(c.rx*cam.cosY, c.rz*cam.sinY))
		hy := cam.scale * float32(cam.sinP*math.Hypot(c.rx*cam.sinY, c.rz*cam.cosY))
		colour, alpha := shade, cloudShade*dim*fade*rise
		if i >= cloudShadows {
			colour, alpha = light, cloudLight*dim*fade*rise
		}
		if alpha < 0.002 {
			continue
		}
		l.cloud(p, at, hx, hy, colour, alpha)
	}
}

// cloud draws a cloud of the half length hx and the half breadth hy around at in a chain of soft discs, each as strong as alpha in its
// middle and none at its edge: the middle of the cloud is deeper than its ends, there is no edge of it to show, and its outline is uneven.
func (l *lifeState) cloud(p *ui.Painter, at point, hx, hy float32, colour style.Color, alpha float32) {
	// The chain lies along the longer side of the ellipse that the cloud shows, which a view from the side of the land can make the
	// vertical one.
	long, short, upright := hx, hy, hy > hx
	if upright {
		long, short = hy, hx
	}
	short = max(short, cloudRound*long)
	if short < 1 {
		return
	}
	for i, f := range cloudFalloff {
		l.stops[i] = ui.GradientStop{Color: colour.Alpha(alpha * f.strength), At: f.at}
	}
	for _, puff := range cloudPuffs {
		x, y := at.x+puff.x*long, at.y+puff.y*short
		if upright {
			x, y = at.x+puff.y*short, at.y+puff.x*long
		}
		r := puff.r * short
		p.FillRadialGradient(ui.Rect{X: x - r, Y: y - r, W: 2 * r, H: 2 * r}, ui.RadialGradient{Stops: l.stops[:], Radius: r}, r)
	}
}

// contact draws the shadow that each island throws on its pool: smaller and paler as the island floats up.
func (l *lifeState) contact(p *ui.Painter, a *atlas, cam camera, n scene.Node) {
	if n.Kind == scene.KindVersion {
		return
	}
	grown := min(a.appear(n), 1)
	if grown <= 0 {
		return
	}
	at := a.foot(n)
	c := cam.at(at.x, riverRise, at.z)
	size := float32(nodeSize)
	if a.crowd != nil {
		size = crowdSize
	}
	lift := l.floated(a, n)
	w := size * 0.56 * grown * (1 - 0.1*lift)
	h := w * 0.46
	fade := a.looks[n.ID].fade
	alpha := 0.2 * (1 - 0.6*fade) * (1 - 0.3*lift) * grown
	p.Fill(ui.Rect{X: c.x - w*0.7, Y: c.y - h*0.7, W: w * 1.4, H: h * 1.4}, black.Alpha(alpha*0.4), h*0.7)
	p.Fill(ui.Rect{X: c.x - w/2, Y: c.y - h/2, W: w, H: h}, black.Alpha(alpha), h/2)
}

// ring draws a ring of dots on the ground around c, its radius a part of reach from 0 to 1 and its dots as bright as alpha, with the
// ellipse that the view makes of a circle of the ground.
func (l *lifeState) ring(p *ui.Painter, cam camera, c point, radius, alpha float32, col style.Color, dots int) {
	if alpha < 0.02 || radius <= 0 {
		return
	}
	d := 1.6 + 0.9*alpha
	for i := range dots {
		sin, cos := math.Sincos(2 * math.Pi * float64(i) / float64(dots))
		disc(p, point{c.x + radius*float32(cos), c.y + radius*float32(sin)*float32(cam.sinP)}, d, col.Alpha(alpha))
	}
}

// events draws the rings that a press and a change of state sent out, which spread on a spring and fade.
func (l *lifeState) events(p *ui.Painter, cam camera, cs *kit.Palette, now time.Time) {
	for i := range l.rings {
		r := &l.rings[i]
		if !r.live {
			continue
		}
		age := now.Sub(r.born).Seconds()
		if age >= ringSpan {
			r.live = false
			continue
		}
		col := cs.Primary
		switch r.state {
		case scene.StateInstalling:
			col = cs.Tertiary
		case scene.StateMissing:
			col = cs.Error
		}
		c := cam.at(r.at.x, riverRise, r.at.z)
		for k := range 2 {
			delay := float64(k) * 0.12
			radius := float32(settle(age-delay, ringOmega)) * ringReach * (1 - 0.35*float32(k))
			l.ring(p, cam, c, radius, float32(fadeOut(age-delay, ringSpan))*0.9, col, 14)
		}
	}
}

// pointerLight lights the land around the pointer, in layers that are each smaller and as bright again.
func (l *lifeState) pointerLight(p *ui.Painter, cam camera, cs *kit.Palette) {
	light := l.light.x
	if light < 0.02 {
		return
	}
	col := mix(cs.Primary, cs.Tertiary, 0.3)
	for k := range lightLayers {
		radius := lightReach * (1 - 0.8*float32(k)/lightLayers)
		h := radius * float32(cam.sinP+0.25)
		p.Fill(ui.Rect{X: l.pointer.x - radius, Y: l.pointer.y - h, W: 2 * radius, H: 2 * h}, col.Alpha(light*(0.014+0.0045*float32(k))), h)
	}
}

// fireflies draws the fireflies that hover over the land, glowing as the map is awake, and that gather around the pointer as it leads
// them. They are gone as the map rests.
func (l *lifeState) fireflies(p *ui.Painter, a *atlas, cam camera, cs *kit.Palette) {
	e := l.e
	if e < 0.02 || a.reveal < 0.7 {
		return
	}
	// On a light ground a pale core would not show: it is the darker colour of the role there.
	core := mix(cs.Tertiary, white, 0.55)
	if !isDark(cs) {
		core = mix(cs.Tertiary, black, 0.15)
	}
	glow := cs.Tertiary
	for i := range l.flies {
		f := &l.flies[i]
		wx, wz := roam(f.seed, l.phase)
		home := ground{f.home.x + wx*0.35, f.home.z + wz*0.3}
		// Round the pointer, on a loop of its own, as a flock round its leader.
		turn := 2*math.Pi*f.seed + l.phase*(0.7+0.5*f.seed)
		sin, cos := math.Sincos(turn)
		round := ground{l.lead.x + cos*0.55*(0.6+f.seed), l.lead.z + sin*0.4*(0.6+f.seed)}
		k := float64(f.follow.x)
		at := cam.at(home.x+(round.x-home.x)*k, 0.28+0.08*math.Sin(l.phase*1.1+f.seed*6), home.z+(round.z-home.z)*k)
		b := e * float32(0.55+0.45*twinkle(l.phase, 0.3, f.seed))
		disc(p, at, 8, glow.Alpha(0.1*b))
		disc(p, at, 4.4, glow.Alpha(0.18*b))
		disc(p, at, 1.9, core.Alpha(0.95*b))
	}
}

// water draws what is on the water of the rivers: the lanterns that drift down them, the glints that twinkle on them, the rings that
// spread where they reach a pool, the sparks at the front of an installation and the heat over a bed that is dry.
func (l *lifeState) water(p *ui.Painter, a *atlas, cam camera, cs *kit.Palette) {
	if a.reveal < 0.5 {
		return
	}
	for i := range a.drawn {
		s := &a.drawn[i]
		switch {
		case s.link.State == scene.StateMissing:
			l.heat(p, s, cs)
		case s.front > 0.02 && (!s.quiet || s.related):
			link := &l.links[s.index]
			l.glints(p, s)
			l.mouth(p, cam, s)
			l.lanterns(p, a, s, link, cs)
			if s.link.State == scene.StateInstalling && s.front < 1 {
				l.spark(p, s, cs)
			}
		}
	}
}

// lanterns draws the lanterns on a river, a little apart: each drifts at its own pace along the part of it that has water, with a wake
// behind it, bobbing, and glows more where the river is of the lineage of what is lit.
func (l *lifeState) lanterns(p *ui.Painter, a *atlas, s *stream, link *lifeLink, cs *kit.Palette) {
	count := lanterns
	if a.crowd != nil {
		count = 1
	}
	glow := link.glow.x
	hull := s.hues.deep
	wake := s.hues.light
	lamp := mix(cs.Tertiary, white, 0.7)
	for k := range count {
		speed := lanternRate * (1 + 0.21*float64(k))
		t := float32(frac(s.seed*0.37+float64(k)/float64(count)+(l.phase+link.boost)*speed)) * s.front
		at, normal, half := s.water.span(t)
		ahead, _, _ := s.water.span(min(t+0.03, 1))
		dx, dy := ahead.x-at.x, ahead.y-at.y
		along := float32(math.Hypot(float64(dx), float64(dy)))
		if along < 0.001 {
			continue
		}
		dx, dy = dx/along, dy/along
		lane := float32(0.3 * (1 - 2*float64(k%2)))
		bob := float32(math.Sin(l.phase*2.1+s.seed+float64(k))) * 0.5 * l.e
		c := point{at.x + normal.x*half*lane, at.y + normal.y*half*lane + bob}
		size := min(max(half*2/9, 0.55), 1)
		if a.crowd != nil {
			disc(p, c, 7*size, cs.Tertiary.Alpha(0.2+0.2*glow))
			disc(p, c, 3*size, lamp)
			continue
		}
		// A wake of light behind it, its reflection under it, a glow round it, and the lantern: a warm body with a bright core.
		disc(p, point{c.x - dx*4.4*size, c.y - dy*4.4*size}, 2.6*size, wake.Alpha(0.5))
		disc(p, point{c.x - dx*8.4*size, c.y - dy*8.4*size}, 1.8*size, wake.Alpha(0.3))
		p.Fill(ui.Rect{X: c.x - 3.4*size, Y: c.y + 2.2*size, W: 6.8 * size, H: 2 * size}, hull.Alpha(0.3), size)
		disc(p, c, 13*size, cs.Tertiary.Alpha(0.07+0.13*glow+0.07*l.e))
		p.Fill(ui.Rect{X: c.x - 3.2*size, Y: c.y - 2*size, W: 6.4 * size, H: 4.6 * size}, cs.Tertiary, 2.2*size)
		disc(p, point{c.x, c.y - 0.5*size}, 2.6*size, lamp)
	}
}

// glints draws the glints on a river: a cross of light that flashes at a phase of its own. A river that rests keeps one of three, dim.
func (l *lifeState) glints(p *ui.Painter, s *stream) {
	spark := mix(white, s.hues.light, 0.2)
	for k := range glints {
		u := (float64(k) + 0.15 + 0.7*lifeUnit(uint32(s.seed*100), uint32(k))) / glints
		at, normal, half := s.water.span(float32(u) * s.front)
		off := float32(lifeUnit(uint32(s.seed*100), uint32(k)+9)-0.5) * 1.2 * half
		b := float32(twinkle(l.phase, glintRate, lifeUnit(uint32(s.seed*100), uint32(k)+5)))
		rest := float32(0)
		if k == 0 {
			rest = 0.3
		}
		b = rest + (b-rest)*l.e
		if b < 0.06 {
			continue
		}
		c := point{at.x + normal.x*off, at.y + normal.y*off}
		arm := 1.4 + 1.9*b
		disc(p, c, 5.5, s.hues.deep.Alpha(0.14*b))
		p.Fill(ui.Rect{X: c.x - arm, Y: c.y - 0.5, W: 2 * arm, H: 1}, spark.Alpha(0.95*b), 0.5)
		p.Fill(ui.Rect{X: c.x - 0.5, Y: c.y - arm, W: 1, H: 2 * arm}, spark.Alpha(0.95*b), 0.5)
	}
}

// mouth draws the rings that spread where a river reaches its pool, one after another.
func (l *lifeState) mouth(p *ui.Painter, cam camera, s *stream) {
	if l.e < 0.05 || s.front < 0.98 {
		return
	}
	age := frac(l.phase*0.28 + s.seed*0.1)
	radius := float32(settle(age, 5)) * 20
	l.ring(p, cam, s.water.at[riverSteps], radius, float32(fadeOut(age, 1))*0.5*l.e, s.hues.deep, 8)
}

// spark draws the bright point at the front of the water of an installation, which pulses.
func (l *lifeState) spark(p *ui.Painter, s *stream, cs *kit.Palette) {
	at, _, _ := s.water.span(s.front)
	pulse := float32(0.5 + 0.5*math.Sin(l.phase*5+s.seed))
	disc(p, at, 9+4*pulse, cs.Tertiary.Alpha(0.2))
	disc(p, at, 3.6, mix(cs.Tertiary, white, 0.5))
}

// heat draws the haze that rises over a dry bed: motes of the colour of the error that go up and fade, a few of them, while the map is
// awake.
func (l *lifeState) heat(p *ui.Painter, s *stream, cs *kit.Palette) {
	if l.e < 0.05 {
		return
	}
	for k := range 3 {
		u := float32(0.2 + 0.28*float64(k))
		at, _, _ := s.water.span(u)
		rise := float32(frac(l.phase*0.22 + s.seed*0.3 + float64(k)/3))
		alpha := float32(math.Sin(math.Pi*float64(rise))) * 0.5 * l.e
		sway := float32(math.Sin(float64(rise)*7+float64(k)+s.seed)) * 2
		disc(p, point{at.x + sway, at.y - rise*16}, 2.2+1.4*rise, cs.Error.Alpha(alpha))
	}
}

// bubbles draws the bubbles that rise from the pool of a node that installs.
func (l *lifeState) bubbles(p *ui.Painter, a *atlas, cam camera, cs *kit.Palette, n scene.Node) {
	if n.State != scene.StateInstalling || n.Kind == scene.KindProject || n.Kind == scene.KindGlobal {
		return
	}
	f := a.foot(n)
	at := cam.at(f.x, riverRise, f.z)
	seed := float64(l.node(n.ID).seed%1000) / 1000
	for k := range 4 {
		age := float32(frac(l.phase*0.55 + float64(k)/4 + seed))
		x := at.x + float32(math.Sin(float64(age)*6+seed*9+float64(k)))*4
		disc(p, point{x, at.y - age*22}, 1.8+1.4*age, mix(cs.Tertiary, white, 0.5).Alpha((1-age)*0.8*(0.3+0.7*l.e)))
	}
}

// beat is how much larger than itself the badge of a missing project is, which pulses while the map is awake.
func (l *lifeState) beat(at point) float32 {
	if l == nil || l.e <= 0 {
		return 1
	}
	return 1 + 0.14*l.e*float32(math.Sin(l.phase*6+float64(at.x)*0.1))
}

// shiver is how far the dashed outline of a missing version is off the pill, in dp, at a phase: it trembles, quickly, and at rest it is still.
func (l *lifeState) shiver(at point) (x, y float32) {
	if l == nil || l.e <= 0 {
		return 0, 0
	}
	seed := float64(at.x)*0.37 + float64(at.y)*0.53
	return float32(math.Sin(l.phase*47+seed)) * shiverReach * l.e, float32(math.Cos(l.phase*39+seed*1.7)) * shiverReach * 0.6 * l.e
}
