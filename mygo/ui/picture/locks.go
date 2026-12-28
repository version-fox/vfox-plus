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

// The locks are the picture of the migration (vfox migrate), the move of the installed versions from one folder to another: a
// flight of canal locks that lowers boats from the upper basin, the old folder, to the lower one, the new folder, where a plaque
// on the wall says which folder that is. The boats carry crates that are no version in particular: the picture is told no more of
// a migration than that it runs and how it ended (docs/en/dev/design-system.md#the-pictures-of-the-functions), and it shows no
// progress, no stage and no count.
//
//   - While it runs the locks are at work, in a cycle that goes round until the task ends: a boat waits at a gate, the chamber
//     fills, the gate lowers, the boat glides in, the gate rises, the chamber drains, and on to the next (locks_cycle.go). Two
//     boats are at it, half a lap apart. The cycle claims no progress: it is as long as the work.
//   - Where it succeeded, the boats lie in the lower basin, moored, the flag stands at the top of its mast and the bunting hangs,
//     the upper basin is empty and calm, and a ring of light spreads from the plaque.
//   - Where it failed, a gate has jammed half way, tilted, with a lamp that warns above it and water that leaks through; the
//     chamber behind it stopped half way down, with a boat in it that leans. The error that vfox said is written under the picture.
//   - Where it was cancelled, the gates are shut, the boats lie where they started and a barrier is down across the first gate.
//   - Where it waits, crates wait on the quay by the first gate and a lamp is lit. Where there is no task, the canal is quiet.
//
// The landscape is drawn in layers from the far to the near: the sky with the sun or the moon, the hills, the bank with the
// keeper's house, the walls of the chambers with the water in front of them, the towers with the gates and their lamps, the boats
// with their wakes and their reflections, and the reeds and the ground in front. What moves by itself moves only while the picture
// is awake, by the clock of kit.Awake: sway(amplitude, hz, offset) is amplitude·energy·sin(2π·phase·hz + offset), which is nothing
// at rest. What answers the story or a touch is on the springs of lockState (locks_state.go), and the pointer is where watchLocks
// tells that it is. Shapes are rounded boxes alone, upright and without gradients or paths: the painter turns them into the fewest
// and the cheapest of operations, and a frame allocates nothing of its own.
//
// locks_cycle.go is the cycle, locks_world.go the landscape and the walls, locks_gate.go the towers, gates and lamps,
// locks_water.go the water and what lives in it, and locks_boat.go the boats.

import (
	"math"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

const (
	// lockPier is how wide a tower is, in dp, and lockLeaf how wide the leaf of a gate that stands in it.
	lockPier = 22
	lockLeaf = 10
	// lockMargin is how far the coping of the walls stands over the highest water, in dp.
	lockMargin = 12
	// lockMaxN is the most chambers that a flight has, lockGates the most gates, lockBodies the most bodies of water (the two
	// basins and the chambers) and lockBoats how many boats are at work.
	lockMaxN   = 3
	lockGates  = lockMaxN + 1
	lockBodies = lockMaxN + 2
	lockBoats  = 2
	// lockNarrow is the width in dp under which a flight has two chambers, and not three.
	lockNarrow = 560
	// lockHop is how long a boat takes to go from one body of water to the next, in seconds, and lockStart how many hops of its
	// lap the cycle is at when the clock begins, which is the moment that a picture that does not move shows.
	lockHop   = 2.4
	lockStart = 1.55
	// lockLife is how long a ripple lasts, in seconds of the phase of the clock.
	lockLife = 1.4
)

// lockSky is how much of the colour of the horizon each of the bands of the sky has, from the top of the picture to the bank.
var lockSky = [...]float32{0, 0.03, 0.07, 0.12, 0.18, 0.25, 0.33, 0.42, 0.52, 0.63}

// lockGeom is where the parts of the locks stand, in dp of the window.
type lockGeom struct {
	r ui.Rect
	// n is how many chambers the flight has; narrow says that the picture is a narrow one.
	n      int
	narrow bool
	// top is the room over the picture for its chips, soil the room under the water for the ground, floor where the water ends,
	// coping where the walls end, and highest how deep the highest water is.
	top, soil, floor, coping, highest float32
	// level is how deep the water stands where a gate holds it: level[0] in the upper basin, level[n] in the lower, and a chamber
	// i between level[i-1], where it is full, and level[i], where it is drained.
	level [lockMaxN + 1]float32
	// pier is where the tower of each gate stands, basin how wide the water of each basin is, chamber how wide that of a chamber
	// is, and boat how wide a boat is.
	pier                 [lockGates]float32
	basin, chamber, boat float32
	// spot is where a boat waits in each body of water, homeB where the second boat lies in the upper basin and dockB in the lower.
	spot         [lockBodies]float32
	homeB, dockB float32
	// jam is the gate that jams where the task failed: the boat is in the chamber before it.
	jam int
}

// edge is where the water of body i lies, from the left to the right: the upper basin is 0, the chambers follow, and the lower
// basin is n+1.
func (g *lockGeom) edge(i int) (x0, x1 float32) {
	x0, x1 = g.r.X, g.r.X+g.r.W
	if i > 0 {
		x0 = g.pier[i-1] + lockPier/2 - 1
	}
	if i <= g.n {
		x1 = g.pier[i] - lockPier/2 + 1
	}
	return x0, x1
}

// lockGeometry is where everything stands in the picture.
func (s *painting) lockGeometry() lockGeom {
	f, r := s.f, s.r
	g := lockGeom{r: r, n: 3, narrow: r.W < lockNarrow}
	if g.narrow {
		g.n = 2
	}
	g.top = (labelRoom + 16) * f.text
	g.soil = 26 * f.text
	g.floor = r.Y + r.H - g.soil
	g.highest = min(max(r.H-g.top-g.soil-lockMargin-100, 70), 130)
	g.coping = g.floor - g.highest - lockMargin
	low := min(max(g.highest*0.28, 24), 38)
	for k := 0; k <= g.n; k++ {
		g.level[k] = low + (g.highest-low)*(1-float32(k)/float32(g.n))
	}
	g.basin = min(max(r.W*0.19, 52), 250)
	g.chamber = (r.W - 2*g.basin - float32(g.n+1)*lockPier) / float32(g.n)
	g.boat = min(max(g.chamber*0.34, 40), 62)
	first := r.X + g.basin + lockPier/2
	for j := 0; j <= g.n; j++ {
		g.pier[j] = first + float32(j)*(g.chamber+lockPier)
	}
	g.spot[0] = g.pier[0] - lockPier/2 - g.boat*0.62 - 6
	for i := 1; i <= g.n; i++ {
		g.spot[i] = (g.pier[i-1] + g.pier[i]) / 2
	}
	g.spot[g.n+1] = g.pier[g.n] + lockPier/2 + g.boat*0.62 + 6
	g.homeB = max(g.spot[0]-g.boat, r.X+g.boat*0.55)
	g.dockB = min(g.spot[g.n+1]+g.boat, r.X+r.W-g.boat*0.55-4)
	g.jam = (g.n + 1) / 2
	return g
}

// lockLook is where the pointer is, as a frame of the locks sees it.
type lockLook struct {
	// held says that the pointer is over the picture or presses it, known that where it is is known (watchLocks), and press that it
	// pressed since the frame before, at (px, py) where that is known.
	held, known, press bool
	x, y, px, py       float32
}

// lockColours are the colours that the parts of the locks are drawn in, by the roles of the theme.
type lockColours struct {
	page, horizon, light                   style.Color
	hillFar, hillMid, hillNear, tree, leaf style.Color
	grass, grassLit, soil                  style.Color
	stone, stoneLit, stoneDark, mortar     style.Color
	coping, damp, moss, mossLit            style.Color
	houseWall, roof, door, window          style.Color
	bird, wing, beak                       style.Color
	reed, reedLit, reedHead                style.Color
	lampOff, sun, wood, woodLit            style.Color
	hullA, hullB                           style.Color
	cool, bush                             style.Color
}

// lockScene is the locks as one frame draws them: what the painting says, where everything stands and how the story and the touch
// changed it.
type lockScene struct {
	*painting
	st     *lockState
	g      lockGeom
	look   lockLook
	motion *kit.MotionScheme
	c      lockColours
	night  bool
	// tau is the phase of the clock in radians.
	tau float64
	// run, done, fail and halt are how far the task runs, succeeded, failed and was cancelled, queue how far tasks wait and flag how
	// high the flag stands: the springs of the story.
	run, done, fail, halt, queue, flag float32
	// sign is how far the plaque swung and puff how much smoke the chimney puffed, which are knocked whether or not they are drawn.
	sign, puff float32
	// glow is how brightly the pointer shines, and glowX and glowY are where its light is.
	glow, glowX, glowY float32
	// fill is how full each chamber is (from 1) and open how far each gate is lowered, swell how far the water of the two basins
	// was lifted, surf where the surface of each body of water is and water its colour.
	fill  [lockMaxN + 1]float32
	open  [lockGates]float32
	swell [2]float32
	surf  [lockBodies]float32
	water [lockBodies]style.Color
	// parX and parY are where the pointer leans the far layers of the landscape, from -1 to 1.
	parX, parY float32
	// wispX and wispY are where the insect that follows the pointer is, in dp from its perch.
	wispX, wispY float32
	// lamp is how brightly each lamp shines, from 0, and colour the colour of its light.
	lamp   [lockLamps]float32
	colour [lockLamps]style.Color
	// cyc is the cycle of the locks as it stands at this moment of the clock, and poses the boats that are drawn.
	cyc   lockCycle
	poses [lockPoses]lockPose
	boats int
}

// sway is how far a part that moves by itself is from where it rests, at the phase of the clock: amplitude·energy·sin(2π·phase·hz +
// offset), which is nothing where the picture rests and with less motion.
func (l *lockScene) sway(amplitude float32, hz, offset float64) float32 {
	if l.f.still || l.f.energy <= 0 {
		return 0
	}
	return amplitude * l.f.energy * float32(math.Sin(l.tau*hz+offset))
}

// lockNoise is a number from 0 to 1 that i and salt make, the same in every frame and in the web interface: the places of what is
// scattered.
func lockNoise(i, salt int) float32 {
	h := uint32(i)*2654435761 + uint32(salt)*40503 + 0x9E3779B9 //nolint:gosec // A hash wraps by design: it takes the low 32 bits, as the web interface does.
	h ^= h >> 15
	h *= 2246822519
	h ^= h >> 13
	h *= 3266489917
	h ^= h >> 16
	return float32(h&0xFFFFFF) / 16777216
}

// lockUnit is v held between 0 and 1.
func lockUnit(v float32) float32 { return min(max(v, 0), 1) }

// lockSmooth eases from 0 to 1 as u goes from 0 to 1.
func lockSmooth(u float64) float64 {
	u = min(max(u, 0), 1)
	return u * u * (3 - 2*u)
}

// lockDot fills the circle of radius r at (x, y).
func lockDot(p *ui.Painter, x, y, r float32, c style.Color) {
	p.Fill(ui.Rect{X: x - r, Y: y - r, W: 2 * r, H: 2 * r}, c, r)
}

// locks draws the locks.
func (s *painting) locks() {
	l := lockScene{painting: s, st: lockStateOf(s.f.wake)}
	l.prepare()
	l.sky()
	l.hills()
	l.bank()
	l.house()
	for i := range l.g.n + 2 {
		l.wall(i)
	}
	for k := 0; k <= l.g.n; k++ {
		l.tower(k)
	}
	for i := range l.g.n + 2 {
		l.pool(i)
	}
	l.culverts()
	for j := 0; j <= l.g.n; j++ {
		l.gate(j)
	}
	l.lamps()
	l.barrier()
	l.moored()
	l.vessels()
	l.crates()
	l.flags()
	l.plaque()
	l.birds()
	l.ground()
	l.reeds()
	l.wisp()
	l.halo()
	l.words()
	if l.st.moving && !s.f.still {
		s.p.RepaintNext()
	}
}

// prepare steps what the locks remember to this frame, and works out where everything stands.
func (l *lockScene) prepare() {
	s, f, st := l.painting, l.f, l.st
	l.motion = &s.theme.Motion
	l.night = s.theme.Dark
	l.tau = 2 * math.Pi * s.spin
	st.begin(s.now, f.still, f.energy)
	l.g = s.lockGeometry()
	l.palette()
	l.story()
	l.touch()
	l.lights()
	l.fleet()
}

// lockBlue is the blue of water, which a theme without a blue of its own is drawn towards.
var lockBlue = style.Color{R: 0x2f, G: 0x86, B: 0xb4, A: 0xff}

// lockHue is the hue of c in degrees, and -1 for a colour that has none.
func lockHue(c style.Color) float64 {
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	hi, lo := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	d := hi - lo
	if d < 0.04 {
		return -1
	}
	var h float64
	switch hi {
	case r:
		h = math.Mod((g-b)/d, 6)
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	h *= 60
	if h < 0 {
		h += 360
	}
	return h
}

// lockCool is the colour of the theme that is nearest to the blue of water: the primary, the secondary or the tertiary colour,
// by their hues. A theme of blues has its own; a theme of oranges has the green of its tertiary colour.
func lockCool(cs *kit.Palette) style.Color {
	best, nearest := cs.Primary, 360.0
	for _, c := range [3]style.Color{cs.Primary, cs.Secondary, cs.Tertiary} {
		h := lockHue(c)
		if h < 0 {
			continue
		}
		d := math.Abs(h - 215)
		if d > 180 {
			d = 360 - d
		}
		if d < nearest {
			best, nearest = c, d
		}
	}
	// Water is blue where the theme has none: the colour is drawn towards it by how far the nearest hue is from it.
	return mix(best, lockBlue, min(float32(nearest)/50, 1)*0.65)
}

// palette is the colours of the parts, by the roles of the theme.
func (l *lockScene) palette() {
	cs, c := l.cs, &l.c
	c.page = cs.SurfaceContainerLow
	c.horizon = mix(cs.SecondaryContainer, cs.TertiaryContainer, 0.35)
	c.light = mix(cs.Surface, white, 0.5)
	c.cool = lockCool(cs)
	c.hillFar = mix(c.horizon, c.cool, 0.34)
	c.hillMid = mix(c.page, cs.Tertiary, 0.3)
	c.hillNear = mix(c.page, cs.Tertiary, 0.48)
	c.tree = shade(mix(c.hillNear, cs.Tertiary, 0.55), 0.1)
	c.leaf = mix(c.tree, c.light, 0.2)
	c.bush = shade(mix(c.hillNear, cs.Tertiary, 0.7), 0.04)
	c.grass = mix(c.page, cs.Tertiary, 0.6)
	c.grassLit = mix(c.grass, c.light, 0.3)
	c.soil = shade(mix(cs.SurfaceContainerHigh, cs.Secondary, 0.25), 0.1)
	c.stone = mix(cs.SurfaceContainerHighest, cs.OutlineVariant, 0.5)
	c.stoneLit = mix(c.stone, c.light, 0.35)
	c.stoneDark = shade(c.stone, 0.22)
	c.mortar = shade(c.stone, 0.34)
	c.coping = mix(c.stone, c.light, 0.2)
	c.damp = shade(mix(cs.OutlineVariant, c.cool, 0.3), 0.3)
	c.moss = mix(cs.Tertiary, cs.Secondary, 0.35)
	c.mossLit = mix(c.moss, c.light, 0.3)
	c.houseWall = mix(cs.SurfaceContainerHighest, cs.TertiaryContainer, 0.5)
	c.roof = shade(mix(cs.Secondary, cs.Error, 0.35), 0.1)
	c.door = shade(mix(cs.Secondary, cs.Tertiary, 0.3), 0.3)
	c.window = cs.PrimaryFixedDim
	c.bird = mix(cs.OnSurface, cs.Secondary, 0.35)
	c.wing = mix(c.bird, c.light, 0.3)
	c.beak = cs.Tertiary
	c.reed = shade(mix(cs.Tertiary, cs.Secondary, 0.45), 0.08)
	c.reedLit = mix(c.reed, c.light, 0.25)
	c.reedHead = shade(cs.Secondary, 0.35)
	c.lampOff = mix(cs.Outline, cs.SurfaceContainerHigh, 0.5)
	c.sun = cs.PrimaryFixedDim
	c.wood = shade(mix(cs.Secondary, cs.Tertiary, 0.3), 0.2)
	c.woodLit = mix(c.wood, c.light, 0.25)
	c.hullA = mix(mix(cs.OnPrimaryContainer, cs.Primary, 0.3), c.page, 0.1)
	c.hullB = mix(mix(cs.OnSecondaryContainer, cs.Secondary, 0.3), c.page, 0.1)
}

// story moves the springs of the story to the task that is shown, and works out how full each chamber is, how far each gate is
// lowered and where the water stands. Where the task runs, the water and the gates are those of the cycle; where it does not, they
// are where it left them: shut, and drained, but where a gate jammed.
func (l *lockScene) story() {
	s, f, st, m, g := l.painting, l.f, l.st, l.motion, &l.g
	l.run = st.ease(lkRun, kit.Flag(f.running), m.DefaultEffects)
	l.done = st.ease(lkDone, kit.Flag(f.done), m.DefaultEffects)
	l.fail = st.ease(lkFail, kit.Flag(f.failed), m.DefaultEffects)
	l.halt = st.ease(lkHalt, kit.Flag(f.cancelled), m.DefaultEffects)
	l.queue = st.ease(lkQueue, kit.Flag(len(f.spec.Pipeline.Queue) > 0 && f.spec.Queued != nil), m.DefaultEffects)
	l.flag = st.ease(lkFlag, kit.Flag(f.done), m.DefaultSpatial)
	l.sign = st.ease(lkSign, 0, m.FastSpatial)
	l.puff = st.ease(lkHouse, 0, m.DefaultSpatial)
	phase := s.spin
	if f.still {
		phase = 0
	}
	l.cycle(phase)
	for i := 1; i <= g.n; i++ {
		target := l.run * l.cyc.fill[i]
		if i == g.jam {
			target += (1 - l.run) * l.fail * 0.5
		}
		l.fill[i] = st.ease(lkFill+i-1, target, m.DefaultSpatial)
	}
	for j := 0; j <= g.n; j++ {
		target := l.run * l.cyc.open[j]
		if j == g.jam {
			target += (1 - l.run) * l.fail * 0.42
		}
		l.open[j] = st.ease(lkOpen+j, target, m.FastSpatial)
	}
	for k := range 2 {
		l.swell[k] = st.ease(lkSwell+k, 0, m.DefaultSpatial)
	}
	// Where the task ended, the water sloshes as the gates settle.
	if !st.rest && !st.fresh {
		if f.failed && !st.failed {
			st.kick(lkFill+g.jam-1, 4)
			st.kick(lkOpen+g.jam, 90)
		}
		if f.done && !st.done {
			st.kick(lkSwell+1, 90)
			st.kick(lkSign, 120)
			st.kick(lkHouse, 80)
		}
	}
	st.failed, st.done = f.failed, f.done
	l.levels()
}

// levels works out where the surface of the water of each body is, and its colour.
func (l *lockScene) levels() {
	g, cs := &l.g, l.cs
	l.surf[0] = g.floor - g.level[0] - l.swell[0]
	for i := 1; i <= g.n; i++ {
		depth := g.level[i] + (g.level[i-1]-g.level[i])*l.fill[i]
		l.surf[i] = g.floor - max(depth, 10)
	}
	l.surf[g.n+1] = g.floor - g.level[g.n] - l.swell[1]
	ground := cs.SurfaceContainerLow
	for i := range g.n + 2 {
		colour := mix(ground, l.c.cool, 0.5+0.12*l.run)
		colour = mix(colour, mix(ground, cs.Tertiary, 0.55), 0.35*l.done)
		switch i {
		case g.jam:
			colour = mix(colour, mix(ground, cs.Error, 0.24), l.fail)
		case g.jam + 1:
			colour = mix(colour, mix(ground, cs.Error, 0.1), l.fail)
		}
		l.water[i] = colour
	}
}

// touch tells what the pointer did since the last frame, and has what answers it answer: the reeds and the gates are knocked, the
// birds hop, the lamps shine and the water rings. Where the picture rests, there is nothing to tell.
func (l *lockScene) touch() {
	s, f, st, g := l.painting, l.f, l.st, &l.g
	look := &l.look
	*look = lockLook{}
	held := !st.rest && f.wake != nil && f.wake.Held(kit.TouchPointer)
	down := held && s.p.Pressed()
	pressed := st.pressed
	st.pressed = false
	look.held = held
	if held && st.seen {
		look.known, look.x, look.y = true, g.r.X+st.x, g.r.Y+st.y
	}
	look.press = held && (pressed || down && !st.down)
	if look.press {
		switch {
		case pressed:
			look.px, look.py = g.r.X+st.pressX, g.r.Y+st.pressY
		case look.known:
			look.px, look.py = look.x, look.y
		default:
			look.px, look.py = g.r.X+g.r.W/2, g.floor-12
		}
	}
	enter := held && !st.held
	st.held, st.down = held, down
	// The far layers lean with the pointer, and the insect comes to it.
	parX, parY, wispX, wispY := float32(0), float32(0), float32(0), float32(0)
	if look.known {
		parX = min(max((look.x-g.r.X)/g.r.W*2-1, -1), 1)
		parY = min(max((look.y-g.r.Y)/g.r.H*2-1, -1), 1)
		hx, hy := l.wispHome()
		wispX, wispY = look.x-hx-14, look.y-hy-16
	}
	l.parX = st.ease(lkParX, parX, l.motion.DefaultSpatial)
	l.parY = st.ease(lkParY, parY, l.motion.DefaultSpatial)
	l.wispX = st.ease(lkWispX, wispX, l.motion.FastSpatial)
	l.wispY = st.ease(lkWispY, wispY, l.motion.FastSpatial)
	// The light that it carries comes to where it is, at once where it was not shining, and goes out where it was.
	if look.known && st.v[lkGlow].x < 0.03 {
		st.v[lkGlowX], st.v[lkGlowY] = sprung{x: look.x}, sprung{x: look.y}
	}
	gx, gy := st.v[lkGlowX].x, st.v[lkGlowY].x
	if look.known {
		gx, gy = look.x, look.y
	}
	l.glow = st.ease(lkGlow, kit.Flag(look.known), l.motion.DefaultEffects)
	l.glowX = st.ease(lkGlowX, gx, l.motion.FastSpatial)
	l.glowY = st.ease(lkGlowY, gy, l.motion.FastSpatial)
	// The birds hop as the pointer comes near them, as a gate beside them moves, and, where it is not known where the pointer is,
	// one after the other as it comes.
	for i := range lockBirds {
		bx, by := l.birdAt(i)
		near := look.known && math.Hypot(float64(look.x-bx), float64(look.y-by+6)) < 58
		hop := near && !st.near[i]
		st.near[i] = near
		if enter && !look.known {
			st.from[i], st.until[i] = st.t+0.07*float64(i), st.t+0.07*float64(i)+0.24
		}
		if look.press && math.Hypot(float64(look.px-bx), float64(look.py-by)) < 170 {
			hop = true
		}
		if hop && st.t >= st.until[i] {
			st.from[i], st.until[i] = st.t, st.t+0.24
		}
	}
	// The pointer rings the water where it passes.
	if look.known {
		for i := range g.n + 2 {
			x0, x1 := g.edge(i)
			if look.x > x0 && look.x < x1 && look.y > l.surf[i]-14 && look.y < g.floor &&
				(!st.dropSet || math.Hypot(float64(look.x-st.dropX), float64(look.y-st.dropY)) > 18) {
				st.drop(look.x, l.surf[i], 16, f.phase, false)
				st.dropX, st.dropY, st.dropSet = look.x, look.y, true
			}
		}
	}
	if !look.press {
		return
	}
	// A press splashes in the water that it lands in, and its shock goes through all the water: the chambers slosh, the reeds lean
	// away, the gates swing, the lamps flash, the boats dip, the plaque swings and the chimney puffs.
	for i := range g.n + 2 {
		x0, x1 := g.edge(i)
		if look.px > x0 && look.px < x1 && look.py > l.surf[i]-14 && look.py < g.floor {
			st.drop(look.px, l.surf[i], 64, f.phase, true)
			st.drop(look.px, l.surf[i], 36, f.phase+0.18, false)
		}
	}
	for i := 1; i <= g.n; i++ {
		dx := math.Abs(float64(g.spot[i] - look.px))
		st.kick(lkFill+i-1, float32(math.Max(0, 1-dx/420))*5)
	}
	for k := range 2 {
		st.kick(lkSwell+k, float32(math.Max(0, 1-math.Abs(float64(g.spot[k*(g.n+1)]-look.px))/420))*160)
	}
	for c := range lockClumps {
		x, _ := l.reedAt(c)
		if dx := x - look.px; math.Abs(float64(dx)) < 150 {
			st.kick(lkReed+c, float32(math.Copysign(1, float64(dx)))*(1-float32(math.Abs(float64(dx)))/150)*520)
		}
	}
	for j := 0; j <= g.n; j++ {
		if dx := g.pier[j] - look.px; math.Abs(float64(dx)) < 110 {
			st.kick(lkKnock+j, float32(math.Copysign(1, float64(dx)))*(1-float32(math.Abs(float64(dx)))/110)*150)
		}
	}
	for k := range lockLamps {
		lx, _ := l.lampAt(k)
		if dx := math.Abs(float64(lx - look.px)); dx < 170 {
			st.kick(lkLamp+k, (1-float32(dx)/170)*170)
		}
	}
	for b := range lockBoats {
		bx := g.spot[0]
		if b == 1 {
			bx = g.homeB
		}
		if math.Abs(float64(look.px-bx)) < 360 {
			st.kick(lkLift+b, 200)
			st.kick(lkSag+b, 320)
		}
	}
	st.kick(lkSign, 160*float32(math.Copysign(1, float64(look.px-g.r.X-g.r.W/2))))
	st.kick(lkHouse, 90)
}

// wispHome is where the insect that follows the pointer perches: on the tip of a reed.
func (l *lockScene) wispHome() (x, y float32) {
	x, height := l.reedAt(2)
	return x, l.g.floor - height - 2
}

// reedAt is where the clump c of reeds stands and how high it is.
func (l *lockScene) reedAt(c int) (x, height float32) {
	g := &l.g
	x = g.r.X + g.r.W*(float32(c)+0.5)/lockClumps + (lockNoise(c, 40)-0.5)*g.r.W*0.04
	return x, min(max(g.highest*0.3, 22), 42) * (0.82 + 0.3*lockNoise(c, 41))
}

// birdAt is where bird i stands: on its tower, on the right of its cap, as the lamp stands on the left.
func (l *lockScene) birdAt(i int) (x, y float32) {
	return l.g.pier[min(i, l.g.n)] + 8, l.g.coping - 12
}

// lampAt is where the post of lamp k stands: the lamp of a gate on the left of its tower, where the wheel of the gate leaves
// room, and the lamp of the keeper at his door.
func (l *lockScene) lampAt(k int) (x, y float32) {
	g := &l.g
	if k >= lockGates {
		hx, _ := l.houseAt()
		return hx - 16*l.houseScale(), g.coping - 6
	}
	return g.pier[min(k, g.n)] - 6, g.coping - 12
}

// lights works out how brightly each lamp shines and in which colour: the lamp of a gate shines as its gate is open, and warns
// where it jammed, and the lamp of the first tower says that tasks wait.
func (l *lockScene) lights() {
	cs, st, g := l.cs, l.st, &l.g
	for k := range lockLamps {
		var lit float32
		colour := l.c.lampOff
		pulse := float32(0)
		switch {
		case k == 0:
			colour = mix(colour, cs.Secondary, l.queue)
			lit = l.queue*0.95 + 0.25*l.halt
			colour = mix(colour, cs.OnSurfaceVariant, l.halt*(1-l.queue))
		case k >= lockGates:
			colour = mix(colour, l.c.window, 1)
			lit = 0.55
		case k <= g.n:
			colour = mix(mix(colour, cs.Primary, lockUnit(l.open[k])), cs.Tertiary, l.done)
			lit = max(lockUnit(l.open[k])*0.9, l.done*0.55)
			if k == g.jam {
				colour = mix(colour, cs.Error, l.fail)
				lit = max(lit, l.fail)
				pulse = l.sway(0.3, 1.4, float64(k)) * l.fail
			}
		}
		target := float32(0)
		lx, _ := l.lampAt(k)
		switch {
		case l.look.known:
			if d := float32(math.Abs(float64(lx - l.look.x))); d < 130 {
				target = 0.55 * (1 - d/130)
			}
		case l.look.held:
			target = 0.2
		}
		boost := st.ease(lkLamp+k, target, l.motion.FastEffects)
		l.lamp[k] = max(0.2+0.8*lit+pulse+boost, 0)
		l.colour[k] = colour
	}
}

// words writes what the picture says: how the task stands, how many wait, the folder that the versions go to and, where it
// failed, what vfox said of it.
func (l *lockScene) words() {
	s, g := l.painting, &l.g
	r := g.r
	y := r.Y + g.top/2 + 2
	l.status(r.X+12, y)
	s.queued(r.X+r.W-12, y)
	l.failure()
	s.burst(point{(g.pier[g.n] + r.X + r.W) / 2, g.coping - 28}, 120)
}

// status draws the chip that says how the task stands, in the words of the tasks, with the icon of what became of it.
func (l *lockScene) status(x, y float32) {
	s, f, cs, p := l.painting, l.f, l.cs, l.p
	if !f.has {
		return
	}
	word := f.spec.Status.Of(f.parcel.Status)
	if word == "" {
		return
	}
	name := "moveVersions"
	switch {
	case f.failed:
		name = "error"
	case f.done:
		name = "check"
	case f.cancelled:
		name = "cancel"
	}
	background := mix(mix(mix(cs.PrimaryContainer, cs.TertiaryContainer, l.done), cs.ErrorContainer, l.fail), cs.SurfaceContainerHighest, l.halt)
	foreground := mix(mix(mix(cs.OnPrimaryContainer, cs.OnTertiaryContainer, l.done), cs.OnErrorContainer, l.fail), cs.OnSurfaceVariant, l.halt)
	span := ui.Span{Text: word, Style: style.Of(style.Font(kit.UIFamilies), style.FontSize(12*f.text), style.FontWeight(700))}
	w, h := measure(p, span)
	size := 16 * f.text
	box := ui.Rect{X: x, Y: y - max(h, 23*f.text)/2, W: 8 + size + 6 + w + 12, H: max(h, 23*f.text)}
	if room := s.beside(l.g.r.X+l.g.r.W-12) - x; box.W > room && room > 0 {
		box.W = room
	}
	p.Fill(box, background, box.H/2)
	icon(p, name, box.X+8+size/2, y, size, foreground)
	write(p, span, box.X+8+size+6, y-h/2, foreground)
}

// failure writes what vfox said of a task that failed, as short data in the ground under the water: the first line of it, in a
// pill, cut to fit.
func (l *lockScene) failure() {
	f, cs, p, g := l.f, l.cs, l.p, &l.g
	if !f.failed || f.parcel.Error == "" || l.fail < 0.02 {
		return
	}
	line, _, _ := strings.Cut(f.parcel.Error, "\n")
	span := ui.Span{Text: line, Style: style.Of(style.Font(kit.MonoFamilies), style.FontSize(11*f.text))}
	room := g.r.W - 56
	w, h := measure(p, span)
	if w > room {
		span.Text = shorten(line, max(int(float32(len([]rune(line)))*room/w)-1, 4))
		w, h = measure(p, span)
	}
	height := max(h+8, 20*f.text)
	box := ui.Rect{X: g.r.X + (g.r.W-w-20)/2, Y: g.floor + (g.soil-height)/2 + 1, W: w + 20, H: height}
	p.Fill(box, cs.ErrorContainer.Alpha(l.fail), height/2)
	write(p, span, box.X+10, box.Y+(height-h)/2, cs.OnErrorContainer.Alpha(l.fail))
}

// lockMiddle is text cut in its middle, where a folder says what it is, so that it is at most room wide as it is set with face:
// the start of the path and its end are left, and the middle is an ellipsis.
func lockMiddle(p *ui.Painter, text string, face ui.Span, room float32) ui.Span {
	face.Text = text
	if w, _ := measure(p, face); w <= room {
		return face
	}
	runes := []rune(text)
	low, high := 3, len(runes)-1
	for low < high {
		keep := (low + high + 1) / 2
		head := (keep + 1) / 2
		face.Text = string(runes[:head]) + "…" + string(runes[len(runes)-(keep-head):])
		if w, _ := measure(p, face); w <= room {
			low = keep
		} else {
			high = keep - 1
		}
	}
	head := (low + 1) / 2
	face.Text = string(runes[:min(head, len(runes))]) + "…" + string(runes[max(len(runes)-(low-head), 0):])
	return face
}
