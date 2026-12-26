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

// The numbers that the conveyor moves by are the same in the web interface (mygo/web/src/conveyor-motion.ts): the tables below
// are held to by this test and by conveyor-motion.test.ts, which has the same numbers, so that the two cannot part.

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

func goldenNear(t *testing.T, name string, got []float64, want []float64) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: %d values, want %d", name, len(got), len(want))
	}
	for i := range got {
		if math.Abs(got[i]-want[i]) > 2e-6 {
			t.Errorf("%s[%d] = %.6f, want %.6f", name, i, got[i], want[i])
		}
	}
}

func TestTheMovementsOfTheConveyorAreTheNumbersOfTheWebInterface(t *testing.T) {
	springs := [3]kit.Spring{{Stiffness: 600, Damping: 0.6}, {Stiffness: 380, Damping: 1}, {Stiffness: 1400, Damping: 0.9}}
	times := []float64{0, 0.02, 0.05, 0.1, 0.2, 0.4, 0.8, 1.6}
	impulses := [3][]float64{
		{0.000000, 0.713368, 0.997903, 0.533314, -0.092995, 0.007011, 0.000001, 0},
		{0.000000, 0.717624, 0.999674, 0.754381, 0.214795, 0.008707, 0.000007, 0},
		{0.000000, 0.951277, 0.787014, 0.200351, -0.000831, 0.000002, 0, 0},
	}
	for i, sp := range springs {
		got := make([]float64, len(times))
		for k, at := range times {
			got[k] = impulse(sp, at)
		}
		goldenNear(t, "impulse", got, impulses[i])
	}
	us := []float64{0, 0.2, 0.35, 0.5, 0.65, 0.8, 1}
	humps, ramps := make([]float64, len(us)), make([]float64, len(us))
	for i, u := range us {
		humps[i], ramps[i] = hump(u, 0.2, 0.8), ramp(u, 0.1, 0.9)
	}
	goldenNear(t, "hump", humps, []float64{0, 0, 0.471397, 1, 0.471397, 0, 0})
	goldenNear(t, "ramp", ramps, []float64{0, 0.042969, 0.231934, 0.5, 0.768066, 0.957031, 1})
	blinks := []float64{}
	for _, u := range []float64{0, 0.05, 0.1, 0.2, 0.3, 0.4, 0.5, 0.6, 0.8} {
		blinks = append(blinks, blink(u))
	}
	goldenNear(t, "blink", blinks, []float64{0, 0.627691, 0.320944, 0.627691, 0, 0.285878, 1, 0.285878, 0})
	goldenNear(t, "swing", []float64{swing(0.3, 0.55, 0), swing(1.7, 1.1, 0.25), swing(12.5, 0.07, 0.4)}, []float64{0.860742, 0.684547, 0.987688})
	goldenNear(t, "hash01", []float64{hash01(0, 11), hash01(1, 11), hash01(7, 12), hash01(15, 71), hash01(100, 73), hash01(3, 61)},
		[]float64{0.167596, 0.428522, 0.661107, 0.979395, 0.857635, 0.351750})
	lifts := []float64{}
	for _, u := range []float64{0, 0.15, 0.3, 0.34, 0.38, 0.42, 0.5, 0.7, 0.99} {
		lifts = append(lifts, stampLift(u, springs[0]))
	}
	goldenNear(t, "stampLift", lifts, []float64{0, 0.31, 0.62, 0.465, 0, 0.169419, 0.032254, 0.001392, 0.000012})
	goldenNear(t, "smooth", []float64{smooth(0), smooth(0.25), smooth(0.5), smooth(0.75), smooth(1)}, []float64{0, 0.15625, 0.5, 0.84375, 1})
}

// The movements of the room as an installation ends and as the picture comes in are the same in the web interface: the springs that
// step to their place, the swell of light for a version that landed, the three flickers of a failure, the jolt of the room, and the
// entrance of a part of it, with the springs of the Expressive scheme (fast 800 at 0.6, default 380 at 0.8, slow 200 at 0.8).
func TestTheMovementsOfTheRoomAreTheNumbersOfTheWebInterface(t *testing.T) {
	motion := kit.NewTheme(0xFF2E7D32, false, false, 1).Motion
	springs := [3]kit.Spring{{Stiffness: 600, Damping: 0.6}, {Stiffness: 380, Damping: 1}, {Stiffness: 1400, Damping: 0.9}}
	times := []float64{0, 0.02, 0.05, 0.1, 0.2, 0.4, 0.8, 1.6}
	steps := [3][]float64{
		{0.000000, 0.097676, 0.434107, 0.927563, 1.065529, 0.997858, 1.000008, 1.000000},
		{0.000000, 0.058857, 0.254927, 0.580114, 0.900713, 0.996386, 0.999997, 1.000000},
		{0.000000, 0.179593, 0.593597, 0.931017, 1.001475, 0.999998, 1.000000, 1.000000},
	}
	for i, sp := range springs {
		got := make([]float64, len(times))
		for k, at := range times {
			got[k] = springStep(sp, at)
		}
		goldenNear(t, "springStep", got, steps[i])
	}
	ts := []float64{-0.1, 0, 0.04, 0.1, 0.2, 0.4, 0.7, 1.2, 1.59, 1.6, 2}
	pulse, swell := make([]float64, len(ts)), make([]float64, len(ts))
	for i, at := range ts {
		pulse[i], swell[i] = roomPulse(springs[0], springs[1], 0.12, at), roomSwell(&motion, at)
	}
	goldenNear(t, "roomPulse", pulse, []float64{0, 0, 0.312445, 0.927563, 0.603646, 0.025378, 0.000114, 0, 0, 0, 0})
	goldenNear(t, "roomSwell", swell, []float64{0, 0, 0.387553, 1.011091, 0.684444, 0.009293, -0.001542, -0.000003, 0, 0, 0})
	flickers := []float64{}
	for _, at := range []float64{0, 0.04, 0.08, 0.16, 0.3, 0.4, 0.5, 0.68, 0.9, 1.5} {
		flickers = append(flickers, roomFlicker(&motion, at))
	}
	goldenNear(t, "roomFlicker", flickers, []float64{0, 0.387553, 0.837954, 0.129619, 0, 0.761905, 0, 0.670363, 0.00001, 0})
	jolts := []float64{}
	for _, at := range []float64{-0.1, 0, 0.03, 0.08, 0.2, 0.5, 1.1, 1.2, 1.5} {
		x, y := roomJolt(at)
		jolts = append(jolts, x, y)
	}
	goldenNear(t, "roomJolt", jolts, []float64{0, 0, 0, 0, 0.812682, -0.132640, -0.624394, 0.227331, -0.055125, 0.037800, -0.025829, -0.027523,
		-0.001869, -0.000983, 0, 0, 0, 0})
	ages := []float64{0, 0.1, 0.3, 0.6, 1.0, 1.29, 1.3, 5}
	enters, impulses := make([]float64, len(ages)), make([]float64, len(ages))
	for i, age := range ages {
		enters[i], impulses[i] = entry(motion.FastSpatial, age, 0.18), entryImpulse(motion.DefaultSpatial, age, 0.2)
	}
	goldenNear(t, "entry", enters, []float64{0, 0, 1.078342, 1.000847, 0.999999, 1, 1, 1})
	goldenNear(t, "entryImpulse", impulses, []float64{0, 0, 0.760797, -0.007676, 0.000001, 0, 0, 0})
}

// The gears are driven as the web interface drives them: the same steps of 16 ms, the same energy, the same teeth.
func TestTheGearsTurnAsTheGearsOfTheWebInterfaceDo(t *testing.T) {
	st := &conveyorState{}
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	want := map[int]float64{10: 0.88, 59: 5.192, 80: 6.761093, 100: 7.931944, 130: 8, 159: 8, 160: 8, 200: 8}
	got := map[int]float64{}
	for i := 0; i <= 200; i++ {
		e := 0.0
		switch {
		case i < 60:
			e = 1
		case i < 160:
			e = math.Exp(-float64(i-60) * 0.08)
		}
		d := st.turnGears(t0.Add(time.Duration(i)*16*time.Millisecond), e)
		if _, ok := want[i]; ok {
			got[i] = d
		}
	}
	for i, w := range want {
		if math.Abs(got[i]-w) > 2e-6 {
			t.Errorf("the gears are at %.6f teeth at step %d, want %.6f", got[i], i, w)
		}
	}
}

// The picture at rest is the same whatever touched it, so the gears of a picture that rests are at a tooth, whichever tooth it is,
// whatever the energy was before: for any history of it, they never go back, and they come to a whole tooth as the energy goes.
func TestTheGearsComeToAToothWhateverTheEnergyWas(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 11)) //nolint:gosec // The histories of the test only have to be many and the same in each run, not secret.
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for trial := range 300 {
		st := &conveyorState{}
		now := t0
		last := 0.0
		e := rng.Float64()
		for range 100 + rng.IntN(300) {
			now = now.Add(time.Duration(8+rng.IntN(40)) * time.Millisecond)
			e = min(max(e+(rng.Float64()-0.5)*0.4, 0), 1)
			d := st.turnGears(now, e)
			if d < last-1e-9 {
				t.Fatalf("trial %d: the gears turned back, from %.4f to %.4f", trial, last, d)
			}
			last = d
		}
		// The energy of the clock eases away and ends at 0.
		for i := range 400 {
			now = now.Add(16 * time.Millisecond)
			e *= 0.97
			if i > 300 {
				e = 0
			}
			d := st.turnGears(now, e)
			if d < last-1e-9 {
				t.Fatalf("trial %d: the gears turned back as they stopped", trial)
			}
			last = d
		}
		if last != math.Round(last) {
			t.Fatalf("trial %d: the gears rest at %.4f teeth, which is not a tooth", trial, last)
		}
	}
}

// Where nothing moves the gears are at a tooth at once.
func TestTheGearsOfAPictureThatStandsStillAreAtATooth(t *testing.T) {
	st := &conveyorState{still: true}
	st.drive = 3.4
	if got := st.turnGears(time.Now(), 0); got != 3 {
		t.Errorf("the gears of a still picture are at %v, want 3", got)
	}
}

// A blow's answer comes back: the springs of a hop, a stamp and a press end where they began, so that nothing that they started
// is left in the picture at rest.
func TestWhatABlowStartsEndsWhereItBegan(t *testing.T) {
	for _, sp := range []kit.Spring{{Stiffness: 600, Damping: 0.6}, {Stiffness: 380, Damping: 1}, {Stiffness: 1400, Damping: 0.9}, kit.Expressive.FastSpatial, kit.Expressive.DefaultSpatial} {
		if got := impulse(sp, 0); got != 0 {
			t.Errorf("%v: the answer before the blow is %v", sp, got)
		}
		if got := impulse(sp, -1); got != 0 {
			t.Errorf("%v: the answer before the blow is %v", sp, got)
		}
		peak := 0.0
		for i := 1; i <= 400; i++ {
			peak = max(peak, math.Abs(impulse(sp, float64(i)*0.005)))
		}
		if math.Abs(peak-1) > 0.02 {
			t.Errorf("%v: the first swing reaches %.3f, want 1", sp, peak)
		}
		if got := math.Abs(impulse(sp, 6)); got > 1e-3 {
			t.Errorf("%v: the answer is still %.5f six seconds after the blow", sp, got)
		}
	}
	// The stamp is over the parcel before it falls, below it never by more than a hair, and is at the top of its cycle where it
	// begins.
	sp := kit.Expressive.FastSpatial
	for u := 0.0; u <= 1; u += 0.01 {
		if lift := stampLift(u, sp); lift < -0.04-1e-9 || lift > stampUp+1e-9 {
			t.Errorf("the stamp is at %.3f at %.2f of its cycle", lift, u)
		}
	}
	if stampLift(0, sp) != 0 || stampLift(stampHit, sp) != 0 {
		t.Error("the stamp starts and strikes at the parcel")
	}
}

func TestEachMoverHasABeatOfItsOwn(t *testing.T) {
	// The small movers each have a lane, a phase and a size of their own: the numbers that make them are spread, the same in each
	// call, and no two movers share one.
	seen := map[float64]bool{}
	for i := range 64 {
		v := hash01(i, 11)
		if v < 0 || v >= 1 {
			t.Fatalf("hash01(%d) = %v, not in [0, 1)", i, v)
		}
		if again := hash01(i, 11); again != v {
			t.Fatalf("hash01(%d) is %v, then %v", i, v, again)
		}
		if seen[v] {
			t.Errorf("hash01 gives %v to two movers", v)
		}
		seen[v] = true
	}
	if hash01(5, 11) == hash01(5, 12) {
		t.Error("the same mover has the same number for two things")
	}
	// A beat is a sine of the phase of the clock by its own hertz and offset: movers with another hertz are not in step.
	steps := 0
	for ph := 0.0; ph < 20; ph += 0.05 {
		if math.Abs(swing(ph, 0.55, 0)-swing(ph, 0.62, 0)) > 0.3 {
			steps++
		}
	}
	if steps < 20 {
		t.Errorf("two movers of the beats 0.55 and 0.62 are far apart in only %d of 400 steps", steps)
	}
}
