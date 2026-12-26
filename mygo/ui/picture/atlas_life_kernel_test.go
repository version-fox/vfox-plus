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

// The kernel of the life of the map (atlas_life.go): the functions that say where a pebble lies, how a glint flashes, how far a ring has
// spread and how far an island leans, which the web interface has as atlas-life.ts, with the same numbers. Each is held to a table of
// values, which atlas-life.test.ts holds the web interface to, so that the two draw the same land, and to the properties that make it
// look as it should: bounded, never even in pace, and the same on every run.

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// near says whether two numbers are as near as the table is exact.
func near(a, b, within float64) bool { return math.Abs(a-b) <= within }

func TestTheSeriesThatLayTheLandOutAreTheSameOnEveryRunAndInEveryImplementation(t *testing.T) {
	// Seeds that are names: the web interface hashes the same names, and its test holds them to these numbers.
	for name, want := range map[string]uint32{"atlas specks": 3514363877, "atlas flies": 1433489113, "atlas clouds": 3010752346} {
		if got := kit.StableHash(name); got != want {
			t.Errorf("the hash of %q is %d, not %d", name, got, want)
		}
	}
	for _, c := range []struct {
		seed, i uint32
		want    float64
	}{
		{12345, 0, 0.567123232}, {12345, 1, 0.252592188}, {12345, 2, 0.893978214}, {12345, 3, 0.847504033}, {12345, 4, 0.631985053}, {12345, 5, 0.266530854},
		{4000000000, 0, 0.785181886}, {4000000000, 1, 0.945797312}, {4000000000, 7, 0.453820568}, {4000000000, 100, 0.625920478},
	} {
		if got := lifeUnit(c.seed, c.i); !near(got, c.want, 1e-9) {
			t.Errorf("lifeUnit(%d, %d) is %.9f, not %.9f", c.seed, c.i, got, c.want)
		}
	}
	// A series is spread over the unit interval and not made of one number: 1000 of them fill ten bins, none of them empty or crowded.
	var bins [10]int
	for i := range uint32(1000) {
		v := lifeUnit(specksSeed, i)
		if v < 0 || v >= 1 {
			t.Fatalf("lifeUnit(specks, %d) = %v is outside [0, 1)", i, v)
		}
		bins[int(v*10)]++
	}
	for k, n := range bins {
		if n < 60 || n > 140 {
			t.Errorf("the bin %d of the series of the specks holds %d of 1000 numbers, which is not an even spread: %v", k, n, bins)
		}
	}
	// Two seeds are two series.
	if lifeUnit(specksSeed, 3) == lifeUnit(fliesSeed, 3) {
		t.Error("the specks and the flies lie on the same series")
	}
}

func TestAGlintFlashesQuicklyAndRarely(t *testing.T) {
	for _, c := range []struct{ phase, rate, offset, want float64 }{
		{0, 0.4, 0, 0.125}, {1.3, 0.4, 0.25, 6.1286449e-08}, {2.5, 0.3, 0.7, 0.280379249}, {7.9, 0.4, 0.1, 0.997043012},
	} {
		if got := twinkle(c.phase, c.rate, c.offset); !near(got, c.want, 1e-8) {
			t.Errorf("twinkle(%v, %v, %v) is %.9f, not %.9f", c.phase, c.rate, c.offset, got, c.want)
		}
	}
	bright, most := 0, 0.0
	for i := range 1000 {
		v := twinkle(float64(i)*0.01, glintRate, 0.3)
		if v < 0 || v > 1 {
			t.Fatalf("a glint is %v bright", v)
		}
		if v > 0.5 {
			bright++
		}
		most = max(most, v)
	}
	// It is a cube of a slow wave: it is dim more of the time than it is bright, and it does reach its full light.
	if bright > 400 || most < 0.99 {
		t.Errorf("a glint is bright (over a half) %d times in 1000 and reaches %v at the most", bright, most)
	}
}

func TestARingSpreadsOnASpringAndFadesOnACurveNeverAtAnEvenPace(t *testing.T) {
	for _, c := range []struct{ age, omega, want float64 }{
		{-1, 8, 0}, {0, 8, 0}, {0.1, 8, 0.191207865}, {0.3, 8, 0.691558959}, {0.9, 8, 0.993877996}, {1.5, 5, 0.995298783},
	} {
		if got := settle(c.age, c.omega); !near(got, c.want, 1e-8) {
			t.Errorf("settle(%v, %v) is %.9f, not %.9f", c.age, c.omega, got, c.want)
		}
	}
	for _, c := range []struct{ age, span, want float64 }{
		{-1, 0.9, 1}, {0, 0.9, 1}, {0.3, 0.9, 0.444444444}, {0.6, 0.9, 0.111111111}, {0.9, 0.9, 0}, {2, 0.9, 0},
	} {
		if got := fadeOut(c.age, c.span); !near(got, c.want, 1e-8) {
			t.Errorf("fadeOut(%v, %v) is %.9f, not %.9f", c.age, c.span, got, c.want)
		}
	}
	// A spring that starts from rest starts slowly, speeds up, and then slows as it settles; it never goes past its end: the ring that
	// spreads is never an even pace, and never overshoots the reach that it was given.
	step := func(i int) float64 { return settle(float64(i+1)*0.02, ringOmega) - settle(float64(i)*0.02, ringOmega) }
	fastest, at := 0.0, 0
	for i := range 60 {
		if s := step(i); s > fastest {
			fastest, at = s, i
		}
		if got := settle(float64(i)*0.02, ringOmega); got < 0 || got > 1 {
			t.Fatalf("a ring has gone %v of its way", got)
		}
	}
	if step(0) >= fastest/2 || step(59) >= fastest/2 || at < 3 || at > 20 {
		t.Errorf("a ring spreads %v in its first step, %v in its fastest (the %dth) and %v in its last: that is an even pace, not a spring's", step(0), fastest, at, step(59))
	}
	// A ring is gone by the end of its span, and most of the way there slowly: the first half of its life takes less than a quarter of it.
	if half := fadeOut(ringSpan/2, ringSpan); half < 0.2 || half > 0.3 {
		t.Errorf("a ring has %v of its light left half way through its span", half)
	}
}

func TestWhatRoamsDriftsWithinItsRangeAndNeverStandsStill(t *testing.T) {
	for _, c := range []struct{ seed, phase, x, y float64 }{
		{0.37, 0, 0.789823876, 0.23094087}, {0.37, 12.5, -0.380577115, -0.189615427}, {0.9, 3.3, -0.0152187949, -0.146688984},
	} {
		x, y := roam(c.seed, c.phase)
		if !near(x, c.x, 1e-8) || !near(y, c.y, 1e-8) {
			t.Errorf("roam(%v, %v) is (%.9f, %.9f), not (%.9f, %.9f)", c.seed, c.phase, x, y, c.x, c.y)
		}
	}
	for _, seed := range []float64{0, 0.2, 0.5, 0.77, 0.999} {
		var travelled float64
		px, py := roam(seed, 0)
		for i := 1; i <= 2000; i++ {
			x, y := roam(seed, float64(i)*0.1)
			if math.Abs(x) > 1 || math.Abs(y) > 1 {
				t.Fatalf("a firefly of the seed %v is at (%v, %v), beyond its range", seed, x, y)
			}
			travelled += math.Hypot(x-px, y-py)
			px, py = x, y
		}
		if travelled < 30 {
			t.Errorf("a firefly of the seed %v travelled %v in 200 s, which is to stand still", seed, travelled)
		}
	}
}

func TestACloudThatLeavesTheLandComesBackAtTheOtherSide(t *testing.T) {
	for _, c := range []struct{ v, half, want float64 }{{5.3, 4, -2.7}, {-5.3, 4, 2.7}, {0, 4, 0}, {3.9, 4, 3.9}, {12.1, 4, -3.9}} {
		if got := wrap(c.v, c.half); !near(got, c.want, 1e-9) {
			t.Errorf("wrap(%v, %v) is %v, not %v", c.v, c.half, got, c.want)
		}
	}
	for v := -30.0; v < 30; v += 0.37 {
		if got := wrap(v, 4.5); got < -4.5 || got >= 4.5 {
			t.Fatalf("wrap(%v, 4.5) is %v, outside the land", v, got)
		}
	}
}

func TestAnIslandLeansTowardsThePointerWithinItsReachAndMoreTheNearerItIs(t *testing.T) {
	for _, c := range []struct{ dx, dy, x, y float32 }{
		{30, 40, 0.9566782, 1.275571}, {100, 0, 0.5425605, 0}, {0, 0, 0, 0}, {200, 10, 0, 0}, {-60, 80, -0.3255363, 0.4340484}, {0, -10, 0, -2.834602},
	} {
		x, y := leanOf(c.dx, c.dy)
		if !near(float64(x), float64(c.x), 1e-5) || !near(float64(y), float64(c.y), 1e-5) {
			t.Errorf("leanOf(%v, %v) is (%v, %v), not (%v, %v)", c.dx, c.dy, x, y, c.x, c.y)
		}
	}
	last := float32(-1)
	for d := float32(lifeReach - 1); d > 1; d -= 7 {
		x, y := leanOf(d, 0)
		if y != 0 || x <= 0 || x > lifeLean {
			t.Fatalf("an island %v away leans (%v, %v): not towards the pointer, or by more than %v", d, x, y, float32(lifeLean))
		}
		if x <= last {
			t.Fatalf("an island %v away leans %v, which is not more than the one that is farther (%v)", d, x, last)
		}
		last = x
	}
	if x, y := leanOf(float32(lifeReach), 0); x != 0 || y != 0 {
		t.Errorf("an island at the reach of the pointer leans (%v, %v)", x, y)
	}
}

func TestAPointOfTheWindowIsTheGroundThatTheViewShowsThere(t *testing.T) {
	for _, yaw := range []float32{0, 0.4, -1.1, 2.5} {
		a := &atlas{spec: AtlasSpec{}, pitch: atlasPitch, yaw: yaw, text: 1}
		cam := a.view(ui.Rect{W: 900, H: 400})
		for _, g := range []ground{{0, 0}, {1.5, -0.8}, {-3, 1}, {2.2, 2.4}} {
			at := cam.at(g.x, 0, g.z)
			back := cam.groundAt(at.x, at.y)
			if !near(back.x, g.x, 1e-3) || !near(back.z, g.z, 1e-3) {
				t.Errorf("the ground (%v, %v), which the view of yaw %v shows at (%v, %v), is taken for (%v, %v)", g.x, g.z, yaw, at.x, at.y, back.x, back.z)
			}
		}
	}
}

func TestAMotionOfAQuarterOfADpKeepsTheMasksOfThePathsFewAndTheSameInEveryFrame(t *testing.T) {
	for _, c := range []struct{ v, want float32 }{{1.13, 1.25}, {-0.38, -0.5}, {0.125, 0.25}, {2.6, 2.5}, {0, 0}} {
		if got := quarter(c.v); got != c.want {
			t.Errorf("quarter(%v) is %v, not %v", c.v, got, c.want)
		}
	}
	for v := float32(-5); v < 5; v += 0.013 {
		got := quarter(v)
		if math.Abs(float64(got-v)) > 0.125+1e-6 || got*4 != float32(math.Round(float64(got*4))) {
			t.Fatalf("quarter(%v) is %v, which is not the quarter that is nearest", v, got)
		}
	}
}

func TestTheDistanceOfAPointFromASegment(t *testing.T) {
	for _, c := range []struct {
		at, p, q ground
		want     float64
	}{
		{ground{1, 1}, ground{0, 0}, ground{2, 0}, 1}, {ground{-1, 0}, ground{0, 0}, ground{2, 0}, 1}, {ground{3, 4}, ground{0, 0}, ground{0, 0}, 5},
		{ground{1, 0}, ground{0, 0}, ground{2, 0}, 0},
	} {
		if got := apart(c.at, c.p, c.q); !near(got, c.want, 1e-9) {
			t.Errorf("apart(%v, %v, %v) is %v, not %v", c.at, c.p, c.q, got, c.want)
		}
	}
}

func TestTheThemeOfAPaletteIsToldFromItsSurface(t *testing.T) {
	for _, dark := range []bool{false, true} {
		for _, seed := range []uint32{settings.DefaultSeedColor, 0xFF2E7D32, 0xFF1565C0} {
			cs := kit.PaletteFor(seed, dark)
			if isDark(&cs) != dark {
				t.Errorf("the palette of %08x, dark %v, is told for dark %v", seed, dark, isDark(&cs))
			}
		}
	}
}

// land is a map of a few nodes in a row, and an atlas that shows it, whose pebbles and tufts lay themselves out.
func landOf(nodes ...scene.Node) *atlas {
	m := scene.Map{Nodes: nodes}
	for i := 1; i < len(nodes); i++ {
		m.Links = append(m.Links, scene.Link{From: nodes[i-1].ID, To: nodes[i].ID, State: scene.StateReady})
	}
	a := &atlas{spec: AtlasSpec{Map: m}, pitch: atlasPitch, text: 1, nodes: map[string]scene.Node{}}
	for _, n := range nodes {
		a.nodes[n.ID] = n
	}
	return a
}

func TestThePebblesTheTuftsAndTheFirefliesAreLaidOutOnceAndKeepOffTheNodesAndTheRivers(t *testing.T) {
	a := landOf(
		scene.Node{ID: "global", Kind: scene.KindGlobal, Layer: 0, X: -0.7},
		scene.Node{ID: "version:java@21", Kind: scene.KindVersion, Layer: 1, X: -0.3, Z: 0.5},
		scene.Node{ID: "plugin:java", Kind: scene.KindPlugin, Layer: 2, X: 0.4},
	)
	l := newLife()
	l.lay(a)
	if len(l.specks) < specks*3/4 || len(l.specks) > specks {
		t.Fatalf("the land has %d pebbles and tufts, of the %d that it is to have", len(l.specks), specks)
	}
	if len(l.flies) != flies {
		t.Fatalf("the land has %d fireflies, of the %d that it is to have", len(l.flies), flies)
	}
	tufts := 0
	half, depth := a.halfWidth(), a.halfDepth()
	for _, s := range l.specks {
		if math.Abs(s.at.x) > half || math.Abs(s.at.z) > depth {
			t.Errorf("a speck lies at (%v, %v), off the land", s.at.x, s.at.z)
		}
		for _, n := range a.spec.Map.Nodes {
			f := a.foot(n)
			if math.Hypot(f.x-s.at.x, (f.z-s.at.z)*1.6) < 0.55 {
				t.Errorf("a speck lies at (%v, %v), on the node %s", s.at.x, s.at.z, n.ID)
			}
		}
		for _, link := range a.spec.Map.Links {
			if d := apart(s.at, a.foot(a.nodes[link.To]), a.foot(a.nodes[link.From])); d < 0.2 {
				t.Errorf("a speck lies at (%v, %v), %v from the river %s to %s, which would show under its water", s.at.x, s.at.z, d, link.From, link.To)
			}
		}
		if s.tuft {
			tufts++
		}
	}
	if tufts == 0 || tufts == len(l.specks) {
		t.Errorf("%d of %d specks are tufts: the land has only one kind of detail", tufts, len(l.specks))
	}
	// The same nodes lay the same land, and it is laid once: the lists are the ones of the first time.
	first := append([]speck(nil), l.specks...)
	l.lay(a)
	for i := range first {
		if first[i] != l.specks[i] {
			t.Fatalf("the speck %d moved as the map was laid out again", i)
		}
	}
	again := newLife()
	again.lay(landOf(a.spec.Map.Nodes...))
	for i := range first {
		if first[i] != again.specks[i] {
			t.Fatalf("the speck %d lies elsewhere on another run", i)
		}
	}
	// Other nodes lay another land; a crowded map lays a land of its own.
	var more []scene.Node
	for i := range 14 {
		more = append(more, scene.Node{ID: "plugin:" + string(rune('a'+i)), Kind: scene.KindPlugin, Layer: scene.Layer(i % 3), X: float64(i)/7 - 1, Z: float64(i%2) - 0.5})
	}
	l.lay(landOf(more...))
	if len(l.specks) == 0 || slices.Equal(l.specks, first) {
		t.Error("a map of other nodes was laid out as the first was")
	}
	crowded := landOf(a.spec.Map.Nodes...)
	crowded.crowd = &arrangement{feet: map[string]ground{}, halfD: 3}
	for i, n := range crowded.spec.Map.Nodes {
		crowded.crowd.feet[n.ID] = ground{float64(i) - 1, 0}
	}
	c := newLife()
	c.lay(crowded)
	if len(c.flies) != crowdFlies {
		t.Errorf("a crowded land has %d fireflies, not %d", len(c.flies), crowdFlies)
	}
	if len(c.specks) > crowdSpecks {
		t.Errorf("a crowded land has %d specks, more than the %d that it may", len(c.specks), crowdSpecks)
	}
	for i := range c.sky {
		cl := c.sky[i]
		if cl.rx <= 0 || cl.rz <= 0 || cl.speed <= 0 || math.Abs(cl.x) > crowded.halfWidth() || math.Abs(cl.z) > crowded.halfDepth() {
			t.Errorf("the cloud %d is not on the land: %+v", i, cl)
		}
	}
}

func TestTheSmallDetailOfAMapIsStillAtRestAndBoundedWhileItIsAwake(t *testing.T) {
	l := newLife()
	l.e, l.phase = 0, 12.3
	if l.glimmer(0) != 0 || l.glimmer(3) != 0 {
		t.Error("a contour glimmers at rest")
	}
	if l.swell(scene.Node{ID: "x"}) != 1 || l.beat(point{3, 4}) != 1 {
		t.Error("a pool swells or a badge beats at rest")
	}
	if x, y := l.shiver(point{3, 4}); x != 0 || y != 0 {
		t.Errorf("the outline of a missing version trembles at rest: (%v, %v)", x, y)
	}
	// A map that has no life (it has not been drawn yet) has none of it at all.
	var none *lifeState
	if none.glimmer(1) != 0 || none.swell(scene.Node{}) != 1 || none.beat(point{}) != 1 {
		t.Error("a map without life glimmers, swells or beats")
	}
	// Awake, each is bounded, and each moves.
	l.e = 1
	lo, hi := map[string]float64{}, map[string]float64{}
	record := func(name string, v float64) {
		if _, seen := lo[name]; !seen {
			lo[name], hi[name] = v, v
		}
		lo[name], hi[name] = math.Min(lo[name], v), math.Max(hi[name], v)
	}
	for i := range 600 {
		l.phase = float64(i) * 0.05
		for k := range 4 {
			g := float64(l.glimmer(k))
			if g < 0 || g > 0.35+1e-6 {
				t.Fatalf("a contour takes %v of the primary colour, which is more than 0.35", g)
			}
			record("glimmer", g)
		}
		record("swell", l.swell(scene.Node{ID: "plugin:java"}))
		record("beat", float64(l.beat(point{100, 100})))
		x, y := l.shiver(point{100, 100})
		if math.Abs(float64(x)) > shiverReach+1e-6 || math.Abs(float64(y)) > shiverReach+1e-6 {
			t.Fatalf("the outline trembles by (%v, %v), more than %v", x, y, float64(shiverReach))
		}
		record("shiver", float64(x))
	}
	for name, least := range map[string]float64{"glimmer": 0.1, "swell": 0.01, "beat": 0.1, "shiver": 0.1} {
		if hi[name]-lo[name] < least {
			t.Errorf("%s moves by only %v while the map is awake, where it should by %v", name, hi[name]-lo[name], least)
		}
	}
	if lo["swell"] < 0.95 || hi["swell"] > 1.1 || lo["beat"] < 0.85 || hi["beat"] > 1.15 {
		t.Errorf("the pool swells from %v to %v and the badge beats from %v to %v", lo["swell"], hi["swell"], lo["beat"], hi["beat"])
	}
}

func TestAnIslandIsPosedByItsLeanItsFloatItsBreathAndItsPop(t *testing.T) {
	n := scene.Node{ID: "plugin:java", Kind: scene.KindPlugin}
	awake := func(energy float32, phase float64) (*lifeState, *atlas) {
		l := newLife()
		l.e, l.phase = energy, phase
		return l, &atlas{spec: AtlasSpec{}, text: 1}
	}
	// Still, an island is as it was drawn, wherever the pointer is.
	l, a := awake(1, 5)
	a.still = true
	l.node(n.ID).lean[0].x = 3
	if got := l.poseOf(a, n, point{10, 10}, 1.2, true); got != (pose{k: 1.2}) {
		t.Errorf("an island is posed %+v while the map is still", got)
	}
	// At rest it is where it was, upright and the size of its node; what it leans is a spring that has gone to rest.
	l, a = awake(0, 5)
	if got := l.poseOf(a, n, point{10, 10}, 1, true); got != (pose{k: 1}) {
		t.Errorf("an island is posed %+v at rest", got)
	}
	// Awake it floats, leans, breathes and pops: each within its range, on a quarter of a dp.
	var seen struct{ dxs, dys, ks, turns map[float32]bool }
	seen.dxs, seen.dys, seen.ks, seen.turns = map[float32]bool{}, map[float32]bool{}, map[float32]bool{}, map[float32]bool{}
	for i := range 400 {
		l, a = awake(1, float64(i)*0.07)
		ln := l.node(n.ID)
		ln.lean[0].x, ln.lean[1].x = lifeLean, -lifeLean
		o := l.poseOf(a, n, point{10, 10}, 1, true)
		if o.dx != quarter(o.dx) || o.dy != quarter(o.dy) {
			t.Fatalf("an island is moved by (%v, %v), which is not a multiple of a quarter of a dp", o.dx, o.dy)
		}
		leans := quarter(lifeLean)
		if o.dx != leans || o.dy > -leans+lifeBob+0.25 || o.dy < -leans-lifeBob-0.25 {
			t.Fatalf("an island that leans by (%v, %v) and floats by up to %v is moved by (%v, %v)", leans, -leans, float32(lifeBob), o.dx, o.dy)
		}
		if o.k < 0.9 || o.k > 1.15 || math.Abs(float64(o.turn)) > 12 {
			t.Fatalf("an island breathes to the size %v and turns %v degrees, which is more than a breath", o.k, o.turn)
		}
		seen.dys[o.dy], seen.ks[o.k], seen.turns[o.turn] = true, true, true
	}
	if len(seen.dys) < 5 || len(seen.ks) < 20 || len(seen.turns) < 20 {
		t.Errorf("an island floated to %d places, breathed to %d sizes and turned to %d angles in 400 frames, which is hardly at all", len(seen.dys), len(seen.ks), len(seen.turns))
	}
	// A project does not breathe: it is a square of its own and is not turned or made larger by a breath.
	l, a = awake(1, 3.3)
	if o := l.poseOf(a, scene.Node{ID: "project:/x", Kind: scene.KindProject}, point{1, 1}, 1, false); o.k != 1 || o.turn != 0 {
		t.Errorf("a project breathed: %+v", o)
	}
	// And a node whose state changed pops, from the larger size, down.
	l, a = awake(0, 0)
	l.node(n.ID).pop.x = 1
	if o := l.poseOf(a, n, point{1, 1}, 1, true); math.Abs(float64(o.k)-(1+popLift)) > 1e-6 {
		t.Errorf("an island that popped is %v the size of its node, not %v", o.k, 1+float32(popLift))
	}
}

func TestTheRingsOfTheMapAreKeptInASlotEachAndTheOldestGoesFirst(t *testing.T) {
	l := newLife()
	start := time.Unix(1700000000, 0)
	for i := range ringSlots + 3 {
		l.send(ground{float64(i), 0}, scene.StateReady, start.Add(time.Duration(i)*time.Second))
	}
	live, oldest := 0, math.Inf(1)
	for _, r := range l.rings {
		if r.live {
			live++
		}
		oldest = math.Min(oldest, r.at.x)
	}
	if live != ringSlots || oldest != 3 {
		t.Errorf("%d rings are kept, of which the oldest was sent as the %dth: the 3 oldest should have gone", live, int(oldest))
	}
}

// The motion of the small detail, at a few places of its clock: the table is the one that atlas-life.test.ts holds the web interface to,
// so that an island leans, a pool swells, a badge beats and an outline trembles as far on both.
func TestTheMotionOfTheSmallDetailIsTheOneOfTheTable(t *testing.T) {
	l := newLife()
	for _, c := range []struct {
		e, phase float32
		want     [4]float64
	}{
		{1, 3.7, [4]float64{0.2353125, 0.34767, 0.1793978, 0.003978078}},
		{0.5, 10, [4]float64{0.1707174, 0.07653334, 0.0001726613, 0.06573963}},
	} {
		l.e, l.phase = c.e, float64(c.phase)
		for i, want := range c.want {
			if got := float64(l.glimmer(i)); !near(got, want, 1e-6) {
				t.Errorf("glimmer(%d) at the energy %v and the phase %v is %.7f, not %.7f", i, c.e, c.phase, got, want)
			}
		}
	}
	for _, c := range []struct{ e, phase, x, want float64 }{{1, 2.2, 100, 0.8690706}, {0.5, 7.1, 37, 1.051366}} {
		l.e, l.phase = float32(c.e), c.phase
		if got := float64(l.beat(point{float32(c.x), 0})); !near(got, c.want, 1e-6) {
			t.Errorf("beat at the energy %v, the phase %v and x %v is %.7f, not %.7f", c.e, c.phase, c.x, got, c.want)
		}
	}
	for _, c := range []struct{ e, phase, x, y, wx, wy float64 }{{0.8, 1.9, 100, 100, -0.1454187, 0.2370919}, {1, 0.3, 12.5, 40, 0.6343936, 0.2807021}} {
		l.e, l.phase = float32(c.e), c.phase
		x, y := l.shiver(point{float32(c.x), float32(c.y)})
		if !near(float64(x), c.wx, 1e-6) || !near(float64(y), c.wy, 1e-6) {
			t.Errorf("shiver at the energy %v, the phase %v and (%v, %v) is (%.7f, %.7f), not (%.7f, %.7f)", c.e, c.phase, c.x, c.y, x, y, c.wx, c.wy)
		}
	}
	for _, c := range []struct {
		e, phase float64
		id       string
		want     float64
	}{{1, 4, "plugin:java", 1.00543517}, {0.6, 9.2, "global", 1.00559275}} {
		l.e, l.phase = float32(c.e), c.phase
		if got := l.swell(scene.Node{ID: c.id}); !near(got, c.want, 1e-7) {
			t.Errorf("swell of %s at the energy %v and the phase %v is %.9f, not %.9f", c.id, c.e, c.phase, got, c.want)
		}
	}
	for _, c := range []struct {
		e, phase       float64
		id             string
		lx, ly, pop, k float32
		breathes       bool
		want           pose
	}{
		{1, 2.5, "plugin:java", 1.2, -0.8, 0.3, 1, true, pose{k: 1.106008, turn: -1.670346, dx: 1.25, dy: 0.5}},
		{0.4, 7.7, "global", 0, 0, 0, 1.18, true, pose{k: 1.183308, turn: 0.2565647, dx: 0, dy: 0.5}},
		{1, 1.1, "project:/x", 2.9, 3.3, 0, 1, false, pose{k: 1, dx: 3, dy: 3}},
	} {
		l := newLife()
		l.e, l.phase = float32(c.e), c.phase
		ln := l.node(c.id)
		ln.lean[0].x, ln.lean[1].x, ln.pop.x = c.lx, c.ly, c.pop
		got := l.poseOf(&atlas{text: 1}, scene.Node{ID: c.id}, point{10, 10}, c.k, c.breathes)
		if !near(float64(got.k), float64(c.want.k), 1e-5) || !near(float64(got.turn), float64(c.want.turn), 1e-5) || got.dx != c.want.dx || got.dy != c.want.dy {
			t.Errorf("the island %s at the energy %v and the phase %v is posed %+v, not %+v", c.id, c.e, c.phase, got, c.want)
		}
	}
}
