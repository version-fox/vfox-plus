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

// The parts of the loom (loom*.go) one by one: the springs and what they do at rest, how the pointer reaches the loom, how far the
// threads lean and the ripple of a press goes, which stripes the cloth keeps, where the parts are laid, what the texts are made of,
// and the kinds of detail that the loom draws awake and at rest.

import (
	"io/fs"
	"maps"
	"math"
	"math/bits"
	"runtime"
	"slices"
	"strconv"
	"testing"
	"time"
	"weak"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/assets"
	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// loomClock is a clock that the tests step by hand.
type loomClock struct{ at time.Time }

func (c *loomClock) now() time.Time { return c.at }

func (c *loomClock) step(d time.Duration) time.Time {
	c.at = c.at.Add(d)
	return c.at
}

func newLoomClock() *loomClock { return &loomClock{at: time.Unix(1_000_000, 0)} }

// The springs of the loom go to their targets at once where the picture is at rest, and ask for no frame for them; those that are set
// going in a frame with no energy (the first frame of a touch) go on from it, until they come to rest; and with less motion nothing
// goes on.
func TestTheSpringsOfTheLoomGoToTheirTargetsWhereThePictureRests(t *testing.T) {
	spring := kit.Expressive.FastSpatial
	clock := newLoomClock()
	st := newLoomState()
	st.begin(clock.now(), false, true)
	if got := st.ease(lFly, 1, spring); got != 1 || st.moving {
		t.Errorf("a spring of a picture at rest is at %v and asks for frames: %v", got, st.moving)
	}
	if got := st.ease(lGazeX, 321, spring); got != 321 || st.moving {
		t.Errorf("the pointer's light at rest is at %v, and asks for frames: %v", got, st.moving)
	}
	// What was set going in the first frame of a touch, which has no energy yet, goes on: the stripe of a new task grows from the
	// first frame, and the frames after it have energy.
	st.begin(clock.step(16*time.Millisecond), false, true)
	st.put(lRow, 0)
	frames, moved := 0, 0
	for ; frames < 600; frames++ {
		got := st.ease(lRow, 1, spring)
		if st.moving {
			moved++
		}
		if !st.moving && got == 1 {
			break
		}
		st.begin(clock.step(16*time.Millisecond), false, false)
	}
	if moved < 5 || frames == 600 {
		t.Errorf("the stripe that grows moved for %d frames and did not come to rest (%d)", moved, frames)
	}
	// A spring that was set going in a frame of the picture that is awake, and not come to rest when the picture falls asleep, is at its
	// target in the last frame that it draws, which has no energy: the picture that rests is the same whatever touched it.
	st.begin(clock.step(16*time.Millisecond), false, false)
	st.kick(lBeat, 3)
	st.ease(lBeat, 0, spring)
	st.begin(clock.step(16*time.Millisecond), false, false)
	if got := st.ease(lBeat, 0, spring); got == 0 || !st.moving {
		t.Fatalf("a kicked spring does not move: %v %v", got, st.moving)
	}
	st.begin(clock.step(16*time.Millisecond), false, true)
	if got := st.ease(lBeat, 0, spring); got != 0 || st.moving || st.v[lBeat].v != 0 {
		t.Errorf("a spring that has not come to rest where the picture falls asleep is at %v, with the speed %v, and asks for frames: %v", got, st.v[lBeat].v, st.moving)
	}
	// A kick is a spring that is set going too.
	st.begin(clock.step(16*time.Millisecond), false, true)
	st.kick(lWeight0, 3)
	if x := st.ease(lWeight0, 0, kit.Expressive.SlowSpatial); x == 0 || !st.moving {
		t.Errorf("a kicked spring does not move: %v %v", x, st.moving)
	}
	// With less motion even those that were set going are at their targets at once.
	st.begin(clock.step(16*time.Millisecond), true, false)
	st.put(lRow, 0)
	if got := st.ease(lRow, 1, spring); got != 1 || st.moving {
		t.Errorf("with less motion a spring is at %v and asks for frames %v", got, st.moving)
	}
}

// The light of a success and the wash of a failure have springs of their own, which are not those of the motion scheme: the light of
// a success comes and goes in about half a second, a spring that does not overshoot, and the bead of a line of vfox takes about a
// second to run its way. The numbers are the web interface's too (loom-state.ts).
func TestTheLightSpringsOfTheLoomAreWhatTheyAreSaidToBe(t *testing.T) {
	if glowSpring != (kit.Spring{Damping: 1, Stiffness: 100}) || pulseSpring != (kit.Spring{Damping: 1, Stiffness: 24}) {
		t.Fatalf("the springs of the light are %+v and %+v", glowSpring, pulseSpring)
	}
	// seen is how long a spring that is held at 1 for hold seconds and then let go of is above a third of its peak, stepped finely.
	seen := func(sp kit.Spring, hold float64) (peak float32, long float64) {
		x, v := float32(0), float32(0)
		var series []float32
		for i := 0; i < 2000; i++ {
			target := float32(0)
			if float64(i)*0.001 < hold {
				target = 1
			}
			x, v, _ = sp.Step(x, v, target, 0.001)
			series = append(series, x)
			peak = max(peak, x)
		}
		for _, x := range series {
			if x > peak/3 {
				long += 0.001
			}
		}
		return peak, long
	}
	for _, c := range []struct {
		name        string
		hold        float64
		low, top    float64
		peakAtLeast float32
	}{
		{"the light of a success", glowHold, 0.4, 0.6, 0.5},
		{"the wash of a failure", dimHold, 0.4, 0.6, 0.5},
	} {
		peak, long := seen(glowSpring, c.hold)
		t.Logf("%s peaks at %.2f and is seen for %.2f s", c.name, peak, long)
		if long < c.low || long > c.top {
			t.Errorf("%s is seen for %.2f s, which is not between %v and %v", c.name, long, c.low, c.top)
		}
		if peak < c.peakAtLeast {
			t.Errorf("%s peaks at %.2f: it is not seen", c.name, peak)
		}
	}
}

// What a part is kicked with takes it as far as it is seen: a spring that is given a speed goes only as far as its stiffness lets it, which
// is a fraction of the speed, and the cheer of a success that was not a pixel high did not show.
func TestTheKicksOfTheLoomTakeTheirPartsAsFarAsTheyAreSeen(t *testing.T) {
	// peak is how far spring i goes from its rest, at the most, on sp, given the speed v, stepped finely.
	peak := func(i int, v float32, sp kit.Spring) float32 {
		st := newLoomState()
		st.begin(newLoomClock().now(), false, false)
		st.kick(i, v)
		var most float32
		for range 2000 {
			st.dt = 0.001
			most = max(most, float32(math.Abs(float64(st.ease(i, 0, sp)))))
		}
		return most
	}
	motion := kit.Expressive
	for _, c := range []struct {
		name     string
		got      float32
		low, top float32
		unit     string
	}{
		// The weights are thrown up by 0.8 to 1.2 of what the spring goes.
		{"the cheer of a success", peak(lCheer, cheerKick, motion.DefaultSpatial) * 0.8, 4, 12, "dp up"},
		// The beater is drawn 3.5 dp higher for each unit of its spring (beater), which a press strikes and a failure drops.
		{"the strike of a press", peak(lBeat, strikeKick, motion.FastSpatial) * 3.5, 2, 6, "dp up"},
		{"the drop of a failure", peak(lBeat, -recoilKick, motion.FastSpatial) * 3.5, 3, 8, "dp down"},
		// A weight swings on its cord, as far to the side as the sine of its angle.
		{"the throw of a press", float32(math.Sin(float64(peak(lWeight0, throwKick, motion.SlowSpatial)))) * (cordLength + weightSize/2 - 2), 4, 12, "dp aside"},
	} {
		t.Logf("%s: %.2f %s", c.name, c.got, c.unit)
		if c.got < c.low || c.got > c.top {
			t.Errorf("%s takes its part %.2f %s, which is not between %v and %v", c.name, c.got, c.unit, c.low, c.top)
		}
	}
}

// A step is as long as the time since the frame before, but not longer than a picture that the display paints slowly takes, and the
// first is 0.
func TestTheStepsOfTheSpringsOfTheLoomAreKeptShort(t *testing.T) {
	clock := newLoomClock()
	st := newLoomState()
	st.begin(clock.now(), false, false)
	if st.dt != 0 {
		t.Errorf("the first step is %v s", st.dt)
	}
	st.begin(clock.step(10*time.Second), false, false)
	if st.dt != firstStep.Seconds() {
		t.Errorf("the step after a long time of rest is %v s, not that of the first, %v s", st.dt, firstStep.Seconds())
	}
	st.moving = true
	st.begin(clock.step(10*time.Second), false, false)
	if st.dt != longestStep.Seconds() {
		t.Errorf("the step of a picture that moves is %v s, not at the most %v s", st.dt, longestStep.Seconds())
	}
	st.moving = true
	st.begin(clock.step(7*time.Millisecond), false, false)
	if st.dt != (7 * time.Millisecond).Seconds() {
		t.Errorf("a short step is %v s", st.dt)
	}
}

// The ripple of a press is not left where the clock stopped: at rest it is gone, unless the press is held, which the first frame of a
// touch (it has no energy yet) is.
func TestThePressThatIsOverLeavesNoRippleAtRest(t *testing.T) {
	clock := newLoomClock()
	st := newLoomState()
	st.look.seen = true
	st.begin(clock.step(16*time.Millisecond), false, false)
	if !st.look.seen {
		t.Error("a picture that is awake forgot its press")
	}
	st.begin(clock.step(16*time.Millisecond), false, true)
	if st.look.seen {
		t.Error("a picture at rest remembers a press that is over")
	}
	st.look.seen, st.look.pressed = true, true
	st.begin(clock.step(16*time.Millisecond), false, true)
	if !st.look.seen {
		t.Error("the first frame of a press forgot it")
	}
}

// The pointer that moves over the element, and the one that presses it, tell the loom where they are, and what the element did with
// the pointer before is still done: the pointer over the picture holds its clock.
func TestWatchLoomTellsTheLoomWhereThePointerIsAndWhenItPresses(t *testing.T) {
	clock := newLoomClock()
	wake := kit.NewAwake(kit.AwakeSpec{})
	tester := ui.NewTester(func() {
		el := ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(*ui.Painter, ui.Rect) {})
		(&touch{el: el, wake: wake, now: clock.now}).attach()
		watchLoom(el, wake, clock.now)
	}, 400, 120)
	t.Cleanup(tester.Close)
	tester.Frame()
	st := loomStateOf(wake)
	if st.look.set {
		t.Fatal("the loom knows where a pointer is before there is one")
	}
	tester.MoveTo(ui.Point{X: 120, Y: 40})
	if !st.look.set || st.look.x != 120 || st.look.y != 40 {
		t.Errorf("the loom was told (%v, %v) %v, the pointer is at (120, 40)", st.look.x, st.look.y, st.look.set)
	}
	if !wake.Held(kit.TouchPointer) {
		t.Error("the pointer over the picture does not hold its clock: what the picture did with it before is gone")
	}
	tester.MoveTo(ui.Point{X: 300, Y: 90})
	if st.look.x != 300 || st.look.y != 90 {
		t.Errorf("the loom was told (%v, %v) as the pointer moved to (300, 90)", st.look.x, st.look.y)
	}
	clock.step(time.Second)
	tester.Press(ui.Point{X: 300, Y: 90}, 0)
	if !st.look.pressed || !st.look.seen || st.look.pressX != 300 || st.look.pressY != 90 {
		t.Errorf("a press at (300, 90) is told as %+v", st.look)
	}
	if st.look.pressPhase != wake.Phase(clock.now()) {
		t.Errorf("the press is told at phase %v, the clock is at %v", st.look.pressPhase, wake.Phase(clock.now()))
	}
	tester.Release(ui.Point{X: 300, Y: 90})
	if st.look.pressed {
		t.Error("the loom is still pressed after the release")
	}
	if !st.look.seen {
		t.Error("the ripple of a press that is over is forgotten while the clock still runs")
	}
}

// How far the loose warp leans: away from the pointer, as far as the pointer is near it, and not at all where it is far, above or
// below it; with the clock as far as the picture is awake, and in the ripple of a press that dies away.
func TestTheLooseWarpLeansAwayFromThePointerAndRipplesWithAPress(t *testing.T) {
	fresh := func() *loomScene {
		return &loomScene{st: newLoomState(), presence: 1, gazeX: 400, gazeY: 150, beaterY: 100, tieY: 200, pressAge: 99}
	}
	sc := fresh()
	left, right, under := sc.sway(0, 350), sc.sway(0, 450), sc.sway(0, 400)
	if left >= 0 || right <= 0 || under <= 0 {
		t.Errorf("the warp does not lean away from the pointer: %v left of it, %v right of it, %v under it", left, right, under)
	}
	if math.Abs(float64(left+right)) > 1e-4 {
		t.Errorf("the lean is not as far on one side as on the other: %v and %v", left, right)
	}
	if sc.sway(0, 500) != 0 || sc.sway(0, 300) != 0 || sc.sway(0, 900) != 0 {
		t.Errorf("the warp leans where the pointer is not near: %v %v", sc.sway(0, 500), sc.sway(0, 300))
	}
	if near, far := sc.sway(0, 440), sc.sway(0, 480); math.Abs(float64(near)) <= math.Abs(float64(far)) {
		t.Errorf("the nearer thread leans less: %v at 40, %v at 80", near, far)
	}
	// Above and below the pointer, as far as the middle of the fan from it.
	for _, y := range []float32{0, 300} {
		sc.gazeY = y
		if got := sc.sway(0, 440); got != 0 {
			t.Errorf("the warp leans with the pointer at the height %v: %v", y, got)
		}
	}
	sc = fresh()
	sc.presence = 0
	if got := sc.sway(0, 440); got != 0 {
		t.Errorf("the warp leans with no pointer: %v", got)
	}
	// The clock: as far as the picture is awake, and to rest at 0.
	sc.phase, sc.e = 0.5, 1
	full := sc.sway(2, 440)
	sc.e = 0.5
	if half := sc.sway(2, 440); math.Abs(float64(half)-float64(full)/2) > 1e-5 || full == 0 {
		t.Errorf("the sway of the clock is %v at full energy and %v at half of it", full, half)
	}
	sc.e = 0
	if got := sc.sway(2, 440); got != 0 {
		t.Errorf("the warp sways at rest: %v", got)
	}
	// The ripple of a press: out from where it was, dying away, and gone when it is over.
	reach := func(age float64) float64 {
		sc := fresh()
		sc.presence, sc.pressX, sc.pressAge = 0, 400, age
		most := 0.0
		for x := float32(300); x < 700; x++ {
			most = math.Max(most, math.Abs(float64(sc.sway(0, x))))
		}
		return most
	}
	if a, b, c := reach(0.2), reach(1.0), reach(1.7); !(a > b && b > c && c > 0) {
		t.Errorf("the ripple does not die away: %v at 0.2 s, %v at 1 s and %v at 1.7 s", a, b, c)
	}
	if got := reach(1.8); got != 0 {
		t.Errorf("the ripple of a press that is 1.8 s old is %v", got)
	}
}

// A bump is 1 at its middle, 0 from its radius on and smooth between, and the sine of the clock is that of its phase.
func TestTheBumpAndTheSineOfTheLoomAreWhatTheyAreCalled(t *testing.T) {
	if loomBell(0, 100) != 1 || loomBell(100, 100) != 0 || loomBell(250, 100) != 0 {
		t.Errorf("the bump is %v at 0, %v at its radius and %v beyond", loomBell(0, 100), loomBell(100, 100), loomBell(250, 100))
	}
	last := float32(1)
	for d := float32(1); d < 100; d++ {
		if now := loomBell(d, 100); now >= last || now <= 0 {
			t.Fatalf("the bump is %v at %v after %v", now, d, last)
		}
		last = loomBell(d, 100)
	}
	for _, c := range []struct {
		phase, hz, offset, want float64
	}{{0, 1, 0, 0}, {0.25, 1, 0, 1}, {0.5, 1, 0, 0}, {0.75, 1, 0, -1}, {0, 2, math.Pi / 2, 1}} {
		if got := float64(loomSine(c.phase, c.hz, c.offset)); math.Abs(got-c.want) > 1e-6 {
			t.Errorf("sin of %+v is %v", c, got)
		}
	}
	// The smooth step is 0 below its start, 1 above its end and half in the middle, and the hash is the same each time and between 0 and
	// 1: the web interface has the same numbers (loom-state.ts), which the tests of both check.
	if loomSmooth(-1) != 0 || loomSmooth(2) != 1 || loomSmooth(0.5) != 0.5 {
		t.Errorf("the smooth step is %v, %v and %v", loomSmooth(-1), loomSmooth(2), loomSmooth(0.5))
	}
	for i := range 64 {
		if h := loomHash(i, 71); h < 0 || h >= 1 || h != loomHash(i, 71) {
			t.Fatalf("the hash of %d is %v", i, h)
		}
	}
	if loomHash(1, 71) == loomHash(2, 71) || loomHash(1, 71) == loomHash(1, 72) {
		t.Error("the hash does not tell its numbers or its salts apart")
	}
}

// The weights hang under the middles of their bundles of the warp, one beside the other, from the left to the right.
func TestTheWeightsHangUnderTheirBundles(t *testing.T) {
	sc := &loomScene{x0: 100, cw: 600, xEnd: 700, weights: 8}
	last := sc.x0
	for i := range sc.weights {
		x := sc.weightX(i)
		if x <= last || x >= sc.xEnd {
			t.Errorf("the weight %d hangs at %v, after the one at %v and before %v", i, x, last, sc.xEnd)
		}
		last = x
	}
	if mirrored := sc.weightX(0) - sc.x0; math.Abs(float64(sc.xEnd-sc.weightX(sc.weights-1)-mirrored)) > 1e-4 {
		t.Errorf("the weights do not hang as far from the one edge as from the other")
	}
}

// loomThemeColours are the colours of the default theme, for the scenes that a test makes by hand.
func loomThemeColours() *kit.Palette {
	theme := kit.NewTheme(settings.DefaultSeedColor, false, false, 1)
	return &theme.Colors
}

// loomHistory is a pipeline of a plugin that is added, three tasks that ended before it and two that wait; the ended come newest first,
// as a pipeline has them.
func loomHistory() scene.Pipeline {
	plugin := func(task int, operation, sdk, status string) scene.Parcel {
		return scene.Parcel{Task: task, Operation: operation, Sdk: sdk, Status: status}
	}
	running := plugin(9, "addPlugin", "java", scene.StatusRunning)
	return scene.Pipeline{
		Current: &running,
		Queue:   []scene.Parcel{plugin(10, "removePlugin", "nodejs", scene.StatusQueued), plugin(11, "updatePlugin", "python", scene.StatusQueued)},
		Ended: []scene.Parcel{
			plugin(8, "updateAllPlugins", "", scene.StatusSucceeded), plugin(7, "removePlugin", "golang", scene.StatusFailed),
			plugin(6, "addPlugin", "nodejs", scene.StatusCancelled),
		},
	}
}

// loomFrameOf is the frame of a pipeline that a test draws by hand, with the words that a host gives.
func loomFrameOf(pipeline scene.Pipeline) *frame {
	shown, has := pipeline.Shown()
	return &frame{
		spec: ActivitySpec{
			Pipeline: pipeline,
			Title:    func(p scene.Parcel) string { return p.Operation + " " + p.Sdk },
			Status:   StatusWords{Queued: "Queued", Running: "Running", Done: "Done", Failed: "Failed", Cancelled: "Cancelled"},
			Queued:   func(n int) string { return strconv.Itoa(n) + " waiting" },
		},
		parcel: shown, has: has, running: shown.Status == scene.StatusRunning, still: true, text: 1,
	}
}

// loomRowsOf are the tasks of the stripes that a scene collected, from the top; 0 is the cloth that was woven before.
func loomRowsOf(sc *loomScene) []int {
	var tasks []int
	for i := range sc.rowsN {
		tasks = append(tasks, sc.rows[i].parcel.Task)
	}
	return tasks
}

// The cloth keeps the newest of those that ended that it has the room for, the oldest at the top, with the task that is shown as its
// last stripe and the cloth that was woven before above them; where that task has ended it is the newest of them and has no stripe of
// its own besides.
func TestTheStripesOfTheClothAreTheNewestThatFit(t *testing.T) {
	pipeline := loomHistory()
	for fit, want := range map[int][]int{1: {9}, 2: {8, 9}, 3: {7, 8, 9}, 4: {6, 7, 8, 9}, 6: {0, 0, 6, 7, 8, 9}} {
		sc := &loomScene{f: loomFrameOf(pipeline), cs: loomThemeColours(), st: newLoomState(), rowsN: fit}
		sc.collect()
		if got := loomRowsOf(sc); !slices.Equal(got, want) {
			t.Errorf("with room for %d stripes the cloth has %v, not %v", fit, got, want)
		}
		if !sc.rows[fit-1].shown {
			t.Errorf("with room for %d stripes the one that is shown is not the last", fit)
		}
		for i := range fit - 1 {
			if sc.rows[i].shown {
				t.Errorf("with room for %d stripes the stripe %d is shown, and it is not the last", fit, i)
			}
		}
		// What no task has is the cloth that was woven before: it is known as no stripe is.
		for i := range fit {
			if (sc.rows[i].parcel.Task == 0) == sc.rows[i].known {
				t.Errorf("with room for %d stripes the stripe %d is known as %v, with the task %d", fit, i, sc.rows[i].known, sc.rows[i].parcel.Task)
			}
		}
	}
	finished := scene.Pipeline{Ended: append([]scene.Parcel{{Task: 9, Operation: "addPlugin", Sdk: "java", Status: scene.StatusSucceeded}}, pipeline.Ended...)}
	sc := &loomScene{f: loomFrameOf(finished), cs: loomThemeColours(), st: newLoomState(), rowsN: 3}
	sc.collect()
	if got := loomRowsOf(sc); !slices.Equal(got, []int{7, 8, 9}) {
		t.Errorf("the cloth of a task that has ended has %v, not [7 8 9]", got)
	}
	empty := &loomScene{f: &frame{}, cs: loomThemeColours(), st: newLoomState(), rowsN: 4}
	empty.collect()
	if got := loomRowsOf(empty); !slices.Equal(got, []int{0, 0, 0, 0}) || empty.rows[3].known {
		t.Errorf("a loom with nothing to show has the stripes %v, the last of them known: %v", got, empty.rows[3].known)
	}
	// The height of a stripe is what the story says: slim where it is woven, a seam where it was taken out, none where it waits.
	for _, c := range []struct {
		op     loomOp
		status string
		want   float32
	}{
		{opAdd, scene.StatusRunning, 0.72}, {opAdd, scene.StatusSucceeded, 1}, {opRemove, scene.StatusRunning, 1},
		{opRemove, scene.StatusSucceeded, 0.25}, {opUpdate, scene.StatusRunning, 1}, {opUpdateAll, scene.StatusFailed, 0.72},
		{opAdd, scene.StatusQueued, 0}, {opRemove, scene.StatusCancelled, 1},
	} {
		if got := loomHeight(c.op, c.status); got != c.want {
			t.Errorf("the stripe of %d that is %s is %v high, not %v", c.op, c.status, got, c.want)
		}
	}
}

// The cloth has the stripes that the picture has the room for, two at the least where it has not, and the places of those that wait
// under them, up to three.
func TestTheLoomLaysOutAsManyStripesAsTheHeightHasRoomFor(t *testing.T) {
	for _, c := range []struct {
		name                string
		width, height, text float32
		rows, ghosts        int
	}{
		{"wide", 900, 300, 1, 6, 2},
		{"narrow", 340, 260, 1.3, 4, 2},
		{"too low", 900, 120, 1, 2, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			pipeline := loomHistory()
			clock := newLoomClock()
			st := newLoomState()
			st.begin(clock.now(), true, false)
			f := loomFrameOf(pipeline)
			f.text = c.text
			sc := &loomScene{f: f, cs: loomThemeColours(), st: st, r: ui.Rect{W: c.width, H: c.height}, t: c.text}
			sc.lay()
			if sc.rowsN != c.rows || sc.ghosts != c.ghosts {
				t.Errorf("%d stripes and %d places of those that wait, not %d and %d", sc.rowsN, sc.ghosts, c.rows, c.ghosts)
			}
			if sc.named != (c.width >= narrowPicture) {
				t.Errorf("the names of the stripes are %v at %v dp", sc.named, c.width)
			}
			if sc.fellY <= sc.hangY || sc.beaterY <= sc.fellY || sc.floorY <= sc.tieY || sc.hangY <= sc.beamY {
				t.Errorf("the beam is at %v, the cloth hangs from %v to %v, the beater is at %v, the weights are tied at %v above the floor at %v",
					sc.beamY, sc.hangY, sc.fellY, sc.beaterY, sc.tieY, sc.floorY)
			}
			if sc.xEnd <= sc.x0 || sc.cols < 16 || sc.weights < 3 || sc.weights > maxWeights {
				t.Errorf("the warp has %d threads and %d weights, from %v to %v", sc.cols, sc.weights, sc.x0, sc.xEnd)
			}
			// The cloth is as wide as the picture lets it be: the loom is the only picture that fills the width.
			if sc.x0 < c.width*0.01 && sc.x0 != 0 || sc.cw < (c.width-sc.x0)*0.7 {
				t.Errorf("the cloth is %v wide of the %v of the picture, from %v", sc.cw, c.width, sc.x0)
			}
		})
	}
	// The places of those that wait are three at the most, however many wait.
	many := loomHistory()
	for i := range 6 {
		many.Queue = append(many.Queue, scene.Parcel{Task: 20 + i, Operation: "addPlugin", Sdk: "ruby", Status: scene.StatusQueued})
	}
	sc := &loomScene{f: loomFrameOf(many), cs: loomThemeColours(), st: newLoomState(), r: ui.Rect{W: 900, H: 300}, t: 1}
	sc.lay()
	if sc.ghosts != maxGhosts {
		t.Errorf("%d places for the %d that wait, not %d", sc.ghosts, len(many.Queue), maxGhosts)
	}
}

// A task that comes while the picture is on has a stripe that grows from nothing on its spring, and the stripe of the first task that
// the picture shows, or of one that is drawn where nothing moves, is whole at once.
func TestTheStripeOfANewTaskGrowsFromNothing(t *testing.T) {
	grown := func(still, second bool) float32 {
		st := newLoomState()
		st.begin(newLoomClock().now(), still, false)
		f := loomFrameOf(loomHistory())
		f.still = still
		sc := &loomScene{f: f, cs: loomThemeColours(), st: st, r: ui.Rect{W: 900, H: 300}, t: 1}
		sc.lay()
		if second {
			f.parcel.Task = 12
			sc.lay()
		}
		return st.v[lRow].x
	}
	if got := grown(false, false); got != 1 {
		t.Errorf("the stripe of the first task is %v grown", got)
	}
	if got := grown(false, true); got != 0 {
		t.Errorf("the stripe of a task that follows is %v grown as it comes", got)
	}
	if got := grown(true, true); got != 1 {
		t.Errorf("the stripe of a task that follows is %v grown where nothing moves", got)
	}
}

// What the texts are made of is built once and kept: the names of the stripes, the line under the picture and the chip that says how
// many wait are built again only where what they say changes, and allocate nothing otherwise.
func TestTheTextsOfTheLoomAreBuiltOnceAndKept(t *testing.T) {
	st := newLoomState()
	if name := st.nameOf("java"); name != "java" {
		t.Errorf("the name of a stripe is %q", name)
	}
	if long := st.nameOf("a-plugin-with-a-very-long-name"); len([]rune(long)) > 16 {
		t.Errorf("the name of a stripe is %q, which is longer than its column", long)
	}
	if allocated := testing.AllocsPerRun(20, func() { _ = st.nameOf("java") }); allocated != 0 {
		t.Errorf("a name that was built allocates %v objects", allocated)
	}
	for i := range 200 {
		st.nameOf("sdk" + string(rune('a'+i%26)) + string(rune('a'+i/26)))
	}
	if len(st.names) > 65 {
		t.Errorf("the names pile up: %d are kept", len(st.names))
	}
	f := loomFrameOf(loomHistory())
	sc := &loomScene{s: &painting{f: f}, f: f, st: st}
	if text := sc.footText(); text != "addPlugin java · Running" {
		t.Errorf("the line under the picture says %q", text)
	}
	if allocated := testing.AllocsPerRun(20, func() { _ = sc.footText() }); allocated != 0 {
		t.Errorf("the line under the picture allocates %v objects where nothing changed", allocated)
	}
	// A line that vfox said, and the version, the error and the folder that the parcel holds, are not in it.
	f.parcel.Line, f.parcel.Version, f.parcel.Error, f.parcel.Target = "Downloading something...", "9.9.9", "it broke", "/somewhere"
	if text := sc.footText(); text != "addPlugin java · Running" {
		t.Errorf("the line under the picture says %q of a task that holds more than it says", text)
	}
	f.parcel.Status, f.running = scene.StatusFailed, false
	if text := sc.footText(); text != "addPlugin java · Failed" {
		t.Errorf("the line under the picture says %q of a task that failed", text)
	}
	f.parcel.Operation, f.parcel.Sdk = "updateAllPlugins", ""
	if text := sc.footText(); text != "updateAllPlugins  · Failed" {
		t.Errorf("the line under the picture says %q of the task that updates them all", text)
	}
	f.spec.Status.Failed = "Échoué"
	if text := sc.footText(); text != "updateAllPlugins  · Échoué" {
		t.Errorf("the line under the picture says %q after the language changed", text)
	}
	if text, ok := sc.chipOf(); !ok || text != "2 waiting" {
		t.Errorf("the chip says %q (%v)", text, ok)
	}
	if allocated := testing.AllocsPerRun(20, func() { _, _ = sc.chipOf() }); allocated != 0 {
		t.Errorf("the chip allocates %v objects where nothing changed", allocated)
	}
	f.spec.Pipeline.Queue = f.spec.Pipeline.Queue[:1]
	if text, _ := sc.chipOf(); text != "1 waiting" {
		t.Errorf("the chip says %q after one of those that waited went", text)
	}
	f.spec.Pipeline.Queue = nil
	if text, ok := sc.chipOf(); ok || text != "" {
		t.Errorf("the chip says %q where none wait", text)
	}
}

// loomWindow is a window that shows the picture of spec, with the icons, as the harness of the other tests does.
func loomWindow(t *testing.T, width, height float32, reduced bool, spec ActivitySpec) *ui.Tester {
	t.Helper()
	table, err := assets.Files.ReadFile("icons.json")
	if err != nil {
		t.Fatal(err)
	}
	icons, err := fs.Sub(assets.Files, "icons")
	if err != nil {
		t.Fatal(err)
	}
	if err := kit.LoadIcons(table, icons); err != nil {
		t.Fatal(err)
	}
	env := kit.NewEnv(kit.NewTheme(settings.DefaultSeedColor, false, false, 1))
	tester := ui.NewTesterWith(func() {
		env.Window(func() {
			k := kit.Ctx{Env: env}
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), k.Background(k.Colors().Surface)).Children(func() { Activity(k, spec) })
		})
	}, width, height, ui.TesterOptions{ReduceMotion: reduced, Preferences: ui.Preferences{ReduceMotion: reduced, TextScale: 1}})
	t.Cleanup(tester.Close)
	tester.Frame()
	return tester
}

// loomsNow is the states of the looms that are alive, by their clocks.
func loomsNow() map[weak.Pointer[kit.Awake]]*loomState {
	loomStatesMu.Lock()
	defer loomStatesMu.Unlock()
	return maps.Clone(loomStates)
}

// loomSince is the state of the loom that a window made after before was taken.
func loomSince(t *testing.T, before map[weak.Pointer[kit.Awake]]*loomState) *loomState {
	t.Helper()
	var found *loomState
	for key, st := range loomsNow() {
		if _, old := before[key]; !old {
			if found != nil {
				t.Fatal("two looms came up where one window was opened")
			}
			found = st
		}
	}
	if found == nil {
		t.Fatal("the window made no loom")
	}
	return found
}

// loomSpec is the loom of a pipeline, as the application names it.
func loomSpec(pipeline scene.Pipeline) ActivitySpec {
	spec := loomFrameOf(pipeline).spec
	spec.ID, spec.Mode, spec.Description = "loom", ModeLoom, "Adding java"
	return spec
}

// What the loom remembers is found by the clock of its picture and let go of with it: the pictures that were closed leave nothing behind,
// which is the memory of a window that was open for long.
func TestTheMemoryOfTheLoomIsLetGoOfWithThePicture(t *testing.T) {
	collected := func(want int) int {
		for range 50 {
			runtime.GC()
			if len(loomsNow()) <= want {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		return len(loomsNow())
	}
	base := collected(0)
	for range 4 {
		func() {
			window := loomWindow(t, 600, 260, false, loomSpec(loomHistory()))
			window.Advance(300 * time.Millisecond)
			if got := len(loomsNow()); got < base+1 {
				t.Errorf("a window that draws a loom has %d memories of looms, which is none of its own", got)
			}
			window.Close()
		}()
	}
	if got := collected(base); got > base+1 {
		t.Errorf("4 looms that were closed left %d memories behind", got-base)
	}
}

// While it is awake the loom draws ten kinds of detail at the least, and a press adds the ripple; at rest it draws only the kinds that
// are there where nothing moves, which the awake loom draws too, and none that needs the pointer, the clock or a change of state.
func TestTheLoomDrawsTenKindsOfDetailAwakeAndTheOnesThatStandStillAtRest(t *testing.T) {
	names := func(kinds uint32) []string {
		var list []string
		for i := range detailCount {
			if kinds&(1<<i) != 0 {
				list = append(list, LoomKinds[i])
			}
		}
		return list
	}
	before := loomsNow()
	awake := loomWindow(t, 1280, 300, false, loomSpec(loomHistory()))
	awakeState := loomSince(t, before)
	awake.MoveTo(ui.Point{X: 700, Y: 215})
	var kinds uint32
	for range 40 {
		awake.Advance(50 * time.Millisecond)
		kinds |= awakeState.drawn
	}
	if n := bits.OnesCount32(kinds); n < 10 {
		t.Errorf("the awake loom draws %d kinds of detail: %v", n, names(kinds))
	}
	// A press adds the ripple that it sends through the threads.
	awake.Press(ui.Point{X: 700, Y: 215}, 0)
	awake.Advance(100 * time.Millisecond)
	if awakeState.drawn&(1<<detailRipple) == 0 {
		t.Errorf("the loom draws no ripple after a press: %v", names(awakeState.drawn))
	}
	awake.Release(ui.Point{X: 700, Y: 215})
	kinds |= awakeState.drawn

	before = loomsNow()
	rested := loomWindow(t, 1280, 300, true, loomSpec(loomHistory()))
	restState := loomSince(t, before)
	var rest uint32
	for range 10 {
		rested.Advance(100 * time.Millisecond)
		rest |= restState.drawn
	}
	if rest&^kinds != 0 {
		t.Errorf("the loom at rest draws kinds of detail that the awake one does not: %v", names(rest&^kinds))
	}
	for _, kind := range []loomDetail{detailLight, detailRipple, detailPulse, detailGlow, detailWash, detailShed} {
		if rest&(1<<kind) != 0 {
			t.Errorf("the loom at rest draws the detail %q, which needs the pointer, the clock or a change of state", LoomKinds[kind])
		}
	}
	if n := bits.OnesCount32(rest); n < 8 {
		t.Errorf("the loom at rest draws %d kinds of detail: %v", n, names(rest))
	}
	t.Logf("awake: %v\nat rest: %v", names(kinds), names(rest))
}
