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

package pages_test

// What a row of the list of the tasks does as its task comes, fails and ends (docs/en/dev/design-system.md#the-tasks-and-the-dock): it rises into its
// place and fades in, it shakes once as its task fails, and what shows how far the task has come stays a moment after the task ended. The tests step the clock a frame
// at a time and read the pixels of a window, where a row is a block of one colour.

import (
	"fmt"
	"image"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// liveRow is one row of a window of the rows that Live moves: the block, and whether its task has failed.
type liveRow struct {
	id     int
	failed *ui.Signal[bool]
}

// liveRows is a window of blocks, one for each row, which come after the first frame as the rows of a list that grows do.
type liveRows struct {
	t     *testing.T
	tt    *ui.Tester
	env   *kit.Env
	ids   *ui.Signal[[]int]
	rows  map[int]*liveRow
	ready bool
}

const (
	liveWidth = 240
	liveHigh  = 40
	liveGap   = 10
	liveInset = 16
)

// newLiveRows makes a window of the rows of ids, which are there as the window is first drawn: they do not arrive, as the rows of a page that is shown do not.
// still makes the theme ask for less motion.
func newLiveRows(t *testing.T, still bool, ids ...int) *liveRows {
	t.Helper()
	loadIcons(t)
	env := kit.NewEnv(kit.NewTheme(testSeed, false, still, 1))
	l := &liveRows{t: t, env: env, ids: ui.NewSignalFunc(ids, nil), rows: map[int]*liveRow{}}
	for _, id := range ids {
		l.rows[id] = &liveRow{id: id, failed: ui.NewSignal(false)}
	}
	l.tt = ui.NewTesterWith(func() {
		env.Window(func() {
			k := kit.Ctx{Env: env}
			cs := k.Colors()
			ui.Column().Style(s.Padding(liveInset), s.Gap(liveGap), s.Width(s.Fill), s.Height(s.Fill), k.Background(cs.SurfaceContainerLow)).Children(func() {
				ui.For(l.ids.Get, func(id int) int { return id }, func(id int) {
					row := l.rows[id]
					el := ui.Box().Style(s.Width(liveWidth), s.Height(liveHigh), s.Radius(12), k.Background(cs.Primary))
					pages.Live(k, el, l.ready, row.failed.Get)
					el.Children(func() {})
				})
			})
		})
	}, 320, 260, ui.TesterOptions{})
	t.Cleanup(func() {
		checkReactive(t, l.tt)
		l.tt.Close()
	})
	l.tt.Frame()
	l.ready = true
	return l
}

// add brings the row id to the list, as a task that was queued after the list was shown.
func (l *liveRows) add(id int) {
	l.rows[id] = &liveRow{id: id, failed: ui.NewSignal(false)}
	l.ids.Set(append(append([]int(nil), ui.Untrack(l.ids.Get)...), id))
}

// where is how the block of the row i lies in the last frame: the vertical and the horizontal centre of what differs from the background from a little above the row to
// the bottom of the window, and how much of it there is. It is asked of the last row of the window, whose room below is free for it to rise from.
func (l *liveRows) where(i int) (cx, cy, mass float64) {
	img := l.tt.Image()
	top := liveInset + i*(liveHigh+liveGap)
	r := image.Rect(0, top-liveGap/2, 320, img.Bounds().Max.Y).Intersect(img.Bounds())
	base := img.RGBAAt(4, 4)
	var sx, sy, total float64
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := img.RGBAAt(x, y)
			w := float64(pixChannel(c.R, base.R) + pixChannel(c.G, base.G) + pixChannel(c.B, base.B))
			sx += w * float64(x)
			sy += w * float64(y)
			total += w
		}
	}
	if total == 0 {
		return 0, 0, 0
	}
	// A pixel is lit between its index and the next.
	return sx/total + 0.5, sy/total + 0.5, total
}

func (l *liveRows) step(n int) {
	l.t.Helper()
	for range n {
		l.tt.Frame()
	}
}

// A row that comes after the list was shown rises into its place and fades in: it begins below its place and clear, comes up and lands, and does it on springs, so that
// what it covers grows to the whole of it, and not at a rate that does not change.
func TestARowThatComesAfterTheListWasShownRisesIntoItsPlaceAndFadesIn(t *testing.T) {
	l := newLiveRows(t, false, 1)
	l.step(60)
	_, _, restMass := l.where(0)
	l.add(2)
	l.tt.Frame()
	l.step(1)
	_, y0, m0 := l.where(1)
	t.Logf("as it begins the row is %.1f dp below its place and shows %.0f%% of itself", y0-float64(liveInset+liveHigh+liveGap+liveHigh/2), 100*m0/restMass)
	if want := float64(liveInset + liveHigh + liveGap + liveHigh/2); m0 > 0 && math.Abs((y0-want)-pages.RowRise*0.8) > 5 {
		t.Errorf("the row that comes is at %.1f dp where it will be %.1f: it should begin about %d dp below its place", y0, want, pages.RowRise)
	}
	if m0 > 0.5*restMass {
		t.Errorf("the row that comes shows %.0f%% of what it will show as it begins: it should be clear", 100*m0/restMass)
	}
	var ys, ms []float64
	for range 50 {
		l.tt.Frame()
		_, y, m := l.where(1)
		ys, ms = append(ys, y), append(ms, m)
	}
	place := float64(liveInset+liveHigh+liveGap) + liveHigh/2.0
	if got := ys[len(ys)-1]; math.Abs(got-place) > 0.3 {
		t.Errorf("the row that came is %.2f dp from its place after 800 ms", got-place)
	}
	if got := ms[len(ms)-1]; math.Abs(got-restMass) > 0.02*restMass {
		t.Errorf("the row that came shows %.0f of what a row shows (%.0f) after 800 ms", got, restMass)
	}
	// It rises: where it is at the beginning is below where it is later.
	if !(ys[2] > ys[10] && ys[10] > place-1) {
		t.Errorf("the row does not come up to its place: it is at %.1f, %.1f and then %.1f dp from the top (its place %.1f)", ys[2], ys[10], ys[len(ys)-1], place)
	}
	// It fades in on a spring, and not at a steady rate: the share that is shown after the first quarter of the time it takes is more than a quarter of the whole.
	if ms[9] < 0.25*restMass {
		t.Errorf("the row shows %.0f%% of itself after 160 ms: a spring should have brought it further", 100*ms[9]/restMass)
	}
	// And it comes to rest: no frame after it.
	before := l.tt.Stats().Frames
	l.step(120)
	if got := l.tt.Stats().Frames - before; got != 0 || l.tt.Animating() || l.tt.FrameRequested() {
		t.Errorf("the row that came draws %d frames in two seconds after it is in its place; it asks for a frame: %v, animates: %v", got, l.tt.FrameRequested(), l.tt.Animating())
	}
}

// The rows that the page was shown with do not rise: they are in their place as the first frame is drawn, and nothing moves.
func TestTheRowsThatTheListWasShownWithAreInTheirPlace(t *testing.T) {
	l := newLiveRows(t, false, 1, 2)
	_, y, m := l.where(1)
	l.step(60)
	_, y2, m2 := l.where(1)
	if math.Abs(y-y2) > 0.01 || math.Abs(m-m2) > 0.001*m {
		t.Errorf("a row that the list was shown with moved from %.2f dp to %.2f dp, from a mass of %.0f to %.0f", y, y2, m, m2)
	}
}

// With less motion a row that comes is in its place at once, and no frame follows it.
func TestWithLessMotionARowThatComesIsInItsPlaceAtOnce(t *testing.T) {
	l := newLiveRows(t, true, 1)
	l.step(10)
	_, _, restMass := l.where(0)
	l.add(2)
	l.tt.Frame()
	_, y, m := l.where(1)
	place := float64(liveInset+liveHigh+liveGap) + liveHigh/2.0
	if math.Abs(y-place) > 0.01 || math.Abs(m-restMass) > 0.01*restMass {
		t.Errorf("with less motion the row that came is at %.2f dp (its place: %.2f) with %.0f of %.0f", y, place, m, restMass)
	}
	before := l.tt.Stats().Frames
	l.step(60)
	if got := l.tt.Stats().Frames - before; got != 0 {
		t.Errorf("with less motion the row that came draws %d more frames", got)
	}
}

// The row of a task that fails shakes once: it is pulled to the one side and to the other, each time less, and comes to rest where it was, and no frame follows it.
// The row of a task that was made failed does not shake.
func TestTheRowOfATaskThatFailsShakesOnceAndRests(t *testing.T) {
	l := newLiveRows(t, false, 1)
	l.step(30)
	base, _, _ := l.where(0)
	for range 20 {
		l.tt.Frame()
		if x, _, _ := l.where(0); math.Abs(x-base) > 0.05 {
			t.Fatalf("the row is pulled to %.2f from %.2f before its task failed", x, base)
		}
	}
	l.rows[1].failed.Set(true)
	var xs []float64
	for range 60 {
		l.tt.Frame()
		x, _, _ := l.where(0)
		xs = append(xs, x-base)
	}
	least, most := slices.Min(xs), slices.Max(xs)
	if most < 1 || least > -1 {
		t.Errorf("the row swung from %.2f to %.2f dp: it should be pulled to both sides by one dp or more", least, most)
	}
	if most > 2*pages.RowShake || least < -2*pages.RowShake {
		t.Errorf("the row swung from %.2f to %.2f dp: no kick is more than %d dp", least, most, pages.RowShake)
	}
	// The swings die out: the last 300 ms hold none of the size of the first 300 ms.
	first, last := 0.0, 0.0
	for i, x := range xs {
		if i < 19 {
			first = math.Max(first, math.Abs(x))
		}
		if i >= len(xs)-19 {
			last = math.Max(last, math.Abs(x))
		}
	}
	if last > 0.1*first || last > 0.1 {
		t.Errorf("the swings do not die out: %.2f dp in the first 300 ms, %.2f dp in the last 300 ms", first, last)
	}
	before := l.tt.Stats().Frames
	l.step(120)
	if got := l.tt.Stats().Frames - before; got != 0 || l.tt.Animating() || l.tt.FrameRequested() {
		t.Errorf("the row draws %d frames in two seconds after it shook once; it asks for a frame: %v, animates: %v", got, l.tt.FrameRequested(), l.tt.Animating())
	}
	// It shakes once, and not again as the failure is said again or the task is retried and fails: a failure that is already there does not shake it.
	l.rows[1].failed.Set(true)
	l.step(10)
	if got := l.tt.Stats().Frames - before; got != 0 {
		t.Errorf("the row shook again when what it knew did not change: %d frames", got)
	}
}

// With less motion the row of a task that fails does not shake.
func TestWithLessMotionTheRowOfATaskThatFailsStandsStill(t *testing.T) {
	l := newLiveRows(t, true, 1)
	l.step(10)
	base, _, _ := l.where(0)
	l.rows[1].failed.Set(true)
	for range 40 {
		l.tt.Frame()
		if x, _, _ := l.where(0); math.Abs(x-base) > 0.01 {
			t.Fatalf("with less motion the row of a task that failed is pulled to %.2f from %.2f", x, base)
		}
	}
}

// lingerWindow is a window that shows a word for as long as what Linger makes of a signal is true.
func lingerWindow(t *testing.T, still bool, hold time.Duration, active *ui.Signal[bool]) *ui.Tester {
	t.Helper()
	loadIcons(t)
	env := kit.NewEnv(kit.NewTheme(testSeed, false, still, 1))
	env.Reg.CollectText = true
	tt := ui.NewTesterWith(func() {
		env.Window(func() {
			k := kit.Ctx{Env: env}
			cs := k.Colors()
			lingering := pages.Linger(k, active.Get, hold)
			ui.Column().Style(s.Padding(8)).Children(func() {
				ui.Show(lingering, func() { kit.Label(k, "lingers", kit.Type(kit.BodyMedium), cs.OnSurface) })
			})
		})
	}, 200, 80, ui.TesterOptions{})
	t.Cleanup(func() {
		checkReactive(t, tt)
		tt.Close()
	})
	tt.Frame()
	return tt
}

// What shows how far a task has come is there as long as the task runs, stays for the time that it is told to once the task has ended, and goes. A task that ends and starts
// again before the time is over keeps it.
func TestWhatShowsHowFarATaskHasComeStaysAMomentAfterTheTaskEnded(t *testing.T) {
	active := ui.NewSignal(false)
	tt := lingerWindow(t, false, time.Second, active)
	if shows(tt, "lingers") {
		t.Fatal("what was never active is shown")
	}
	active.Set(true)
	tt.Frame()
	if !shows(tt, "lingers") {
		t.Fatal("what is active is not shown")
	}
	active.Set(false)
	for range 30 {
		tt.Frame()
	}
	if !shows(tt, "lingers") {
		t.Errorf("it went within 500 ms of the end of the task, which it stays for a second after")
	}
	// The task starts again before the time is over: it is shown for another full time after the next end.
	active.Set(true)
	for range 30 {
		tt.Frame()
	}
	active.Set(false)
	for range 45 {
		tt.Frame()
	}
	if !shows(tt, "lingers") {
		t.Errorf("a task that started again and ended 720 ms ago has no more to show: the time begins again at each end")
	}
	for range 40 {
		tt.Frame()
	}
	if shows(tt, "lingers") {
		t.Errorf("it is still shown 1.3 seconds after the task ended, a second is its time")
	}
	// Nothing is left to wait for.
	before := tt.Stats().Frames
	for range 120 {
		tt.Frame()
	}
	if got := tt.Stats().Frames - before; got != 0 || tt.Timers() != 0 {
		t.Errorf("after it went %d frames were drawn, and %d timers are set", got, tt.Timers())
	}
}

// With less motion it is shown while the task is active, and goes with it.
func TestWithLessMotionWhatShowsHowFarATaskHasComeGoesWithTheTask(t *testing.T) {
	active := ui.NewSignal(true)
	tt := lingerWindow(t, true, time.Second, active)
	if !shows(tt, "lingers") {
		t.Fatal("what is active is not shown")
	}
	active.Set(false)
	tt.Frame()
	tt.Frame()
	if shows(tt, "lingers") {
		t.Errorf("with less motion it stays after the task ended")
	}
}

// glideList is a window with a list that is made as the list of the tasks is: a header, which is its first row, and a row of a task for each of the others, whose
// place Live moves as the task comes. The rows glide to their places (pages.RowGlide) or do not, so that a test reads the one list against the other.
type glideList struct {
	tt  *ui.Tester
	env *kit.Env
	ids *ui.Signal[[]int]
}

// glideHigh is how high a row of the list is, in dp, as a row of a task is about, with the room around it.
const glideHigh = 72

// newGlideList makes the window of a list of the rows of ids, whose first is the header: they are there as the window is first drawn, and a row that is made after
// it is a task that came, as in the application (newcomers). still makes the theme ask for less motion.
func newGlideList(t *testing.T, glide, still bool, ids ...int) *glideList {
	t.Helper()
	g := &glideList{ids: ui.NewSignalFunc(ids, nil)}
	g.tt, g.env = motionWindow(t, still, 1, 412, 700, func(k kit.Ctx) {
		known := map[int]bool{}
		for _, id := range ui.Untrack(g.ids.Get) {
			known[id] = true
		}
		shown := false
		ui.OnFrame(func(ui.Frame) bool {
			shown = true
			return false
		})
		arrives := func(id int) bool {
			if !shown || known[id] {
				return false
			}
			known[id] = true
			return true
		}
		// No task fails here; Live follows a signal, as it does a task, and a test of the rules of the signals would find a row that follows none.
		failed := ui.NewSignal(false)
		list := ui.List(g.ids, func(id int) int { return id }, func(id int, _ ui.ListRow) {
			row := ui.Row().Style(s.Height(glideHigh), s.Width(s.Fill), s.Padding(16), s.Align(s.Center)).Children(func() {
				kit.Label(k, func() string { return fmt.Sprintf("task %d", id) }, kit.Type(kit.BodyLarge), k.Colors().OnSurface)
			})
			if id != 0 {
				pages.Live(k, row, arrives(id), failed.Get)
			}
		}).Style(s.Width(s.Fill), s.Height(600))
		if glide {
			list.MoveAnimation(pages.RowGlide(k))
		}
	})
	g.tt.Frame()
	g.tt.Advance(time.Second)
	return g
}

// frame draws the next frame and says where the rows that are in view are: the top of the line of each, by its ID.
func (g *glideList) frame() map[int]float32 {
	places := map[int]float32{}
	for _, n := range g.env.Reg.Snapshot(func() { g.tt.Frame() }) {
		if rest, ok := strings.CutPrefix(n.Text, "task "); ok && n.Role == kit.RoleText {
			if id, err := strconv.Atoi(rest); err == nil {
				places[id] = n.El.Bounds().Y
			}
		}
	}
	return places
}

// glideChange is a change of the list of the tasks: the rows that it has before and after, the rows whose places change, which are the ones that glide, and the row
// that is made by it, if there is one, which rises and fades in as Live has it and is given nothing of the glide of the rows beside it. together says that the
// rows that glide go the same way, so that they move as one.
type glideChange struct {
	name          string
	before, after []int
	moved         []int
	comes         int
	together      bool
}

var glideChanges = []glideChange{
	{"a row comes above the others", []int{0, 1, 2, 3, 4}, []int{0, 9, 1, 2, 3, 4}, []int{1, 2, 3, 4}, 9, true},
	{"a row goes", []int{0, 1, 2, 3, 4}, []int{0, 2, 3, 4}, []int{2, 3, 4}, 0, true},
	{"a row moves up the list", []int{0, 1, 2, 3, 4}, []int{0, 4, 1, 2, 3}, []int{1, 2, 3, 4}, 0, false},
}

// The rows below a row that comes give way to it, those below a row that goes come up into its room, and a row that moves in the order goes to its place: each over
// several frames, on a spring that goes a little past the place and settles, and not in one frame as they do without RowGlide. The glide is a pose and makes no layer, so
// that the list makes as many layers as the same list without it, and it comes to rest: no frame follows it and no timer is set.
func TestTheRowsOfTheListOfTheTasksGlideToTheirPlacesAsRowsComeGoAndMove(t *testing.T) {
	const frames = 60
	for _, c := range glideChanges {
		t.Run(c.name, func(t *testing.T) {
			plain, glide := newGlideList(t, false, false, c.before...), newGlideList(t, true, false, c.before...)
			start := glide.frame()
			for id, y := range plain.frame() {
				if math.Abs(float64(y-start[id])) > 0.01 {
					t.Fatalf("the rows are not where the other list has them before they change: %d at %v and %v", id, start[id], y)
				}
			}
			layers := [2]int{plain.tt.Stats().Layers, glide.tt.Stats().Layers}
			plain.ids.Set(c.after)
			glide.ids.Set(c.after)
			var jumped, glided []map[int]float32
			for range frames {
				jumped = append(jumped, plain.frame())
				glided = append(glided, glide.frame())
			}
			end := glided[frames-1]
			var inBetween, settledAt int
			var overshoot float64
			for _, id := range c.moved {
				way := float64(end[id] - start[id])
				if math.Abs(way) < 1 {
					t.Fatalf("the row %d does not change its place, which is %v: the change does not move it", id, start[id])
				}
				// Without the glide the row is in its place in the frame that shows the change.
				if got := jumped[0][id]; math.Abs(float64(got-end[id])) > 0.5 {
					t.Errorf("row %d: without the glide it is at %v in the first frame, and its place is %v: the list is not the plain one", id, got, end[id])
				}
				// With it, the row shows where it showed, and goes from there to where the plain list has it.
				if got := glided[0][id]; math.Abs(float64(got-start[id])) > 0.5 {
					t.Errorf("row %d: it is at %v in the first frame, where it was at %v: it should begin where it showed", id, got, start[id])
				}
				if got := glided[frames-1][id]; math.Abs(float64(got-jumped[frames-1][id])) > 0.2 {
					t.Errorf("row %d comes to %v, where the plain list has it at %v", id, got, jumped[frames-1][id])
				}
				prev, rowBetween, peak := 0.0, 0, 0.0
				for i, places := range glided {
					p := float64(places[id]-start[id]) / way
					if p < -0.01 {
						t.Errorf("row %d, frame %d: it is %.0f%% of its way, which is before where it began", id, i, 100*p)
					}
					if p < prev-0.03 {
						t.Errorf("row %d, frame %d: it went back from %.0f%% to %.0f%% of its way", id, i, 100*prev, 100*p)
					}
					if p > 0.1 && p < 0.9 {
						rowBetween++
					}
					if math.Abs(float64(places[id]-end[id])) > 1 {
						settledAt = max(settledAt, i+1)
					}
					peak, prev = max(peak, p), p
				}
				if rowBetween < 4 {
					t.Errorf("row %d was seen between a tenth and nine tenths of its way in %d frames only: it should take several", id, rowBetween)
				}
				if peak > 1.05 {
					t.Errorf("row %d goes %.0f%% of its way, past its place by more than the little that the spring has it go", id, 100*peak)
				}
				inBetween = max(inBetween, rowBetween)
				overshoot = max(overshoot, (peak-1)*math.Abs(way))
			}
			if c.together {
				for i, places := range glided {
					lo, hi := math.Inf(1), math.Inf(-1)
					for _, id := range c.moved {
						off := float64(places[id] - end[id])
						lo, hi = math.Min(lo, off), math.Max(hi, off)
					}
					if hi-lo > 0.6 {
						t.Errorf("frame %d: the rows that give way are %.1f dp apart from one another's way: they should move as one", i, hi-lo)
					}
				}
			}
			if c.comes != 0 {
				for i := range frames {
					if got, want := glided[i][c.comes], jumped[i][c.comes]; math.Abs(float64(got-want)) > 0.01 {
						t.Errorf("frame %d: the row that comes is at %v, where it is at %v in the plain list: it is given the glide of the rows beside it", i, got, want)
					}
				}
			}
			if made, plainMade := glide.tt.Stats().Layers-layers[1], plain.tt.Stats().Layers-layers[0]; made != plainMade {
				t.Errorf("the glide made %d layers, and the same list that jumps made %d: the glide of a row is a pose, which makes none", made, plainMade)
			}
			t.Logf("%s: the rows are in their places after %d frames, %d of them in between, past them by at most %.1f dp", c.name, settledAt, inBetween, overshoot)
			frames0 := glide.tt.Stats().Frames
			glide.tt.Advance(time.Second)
			glide.tt.Advance(time.Second)
			if got := glide.tt.Stats().Frames - frames0; got != 0 || glide.tt.Animating() || glide.tt.FrameRequested() || glide.tt.Timers() != 0 {
				t.Errorf("after the rows are in their places %d frames are drawn in two seconds, the window asks for a frame: %v, animates: %v, and %d timers are set",
					got, glide.tt.FrameRequested(), glide.tt.Animating(), glide.tt.Timers())
			}
		})
	}
}

// A scroll is not animated: the rows are at the places that it brings them to in the frame that shows it, as in the list that does not glide. A Position transition of the rows,
// which comes to mind first, glides every placement of a row, a scroll as well, so that the rows trail the wheel for some eight frames; the glide of the list follows a change of
// its items alone.
func TestTheRowsOfTheListOfTheTasksDoNotTrailAScroll(t *testing.T) {
	ids := make([]int, 20)
	for i := range ids {
		ids[i] = i
	}
	plain, glide := newGlideList(t, false, false, ids...), newGlideList(t, true, false, ids...)
	for _, to := range []float32{150, 150, -200} {
		point := ui.Point{X: 200, Y: 300}
		plain.tt.Scroll(point, 0, to)
		glide.tt.Scroll(point, 0, to)
		for i := range 8 {
			want, got := plain.frame(), glide.frame()
			if len(got) < 5 {
				t.Fatalf("the list shows %d rows after the scroll", len(got))
			}
			for id, y := range want {
				if math.Abs(float64(got[id]-y)) > 0.01 {
					t.Fatalf("scroll by %v, frame %d: row %d is at %v, where the list that does not glide has it at %v: the rows trail the scroll", to, i, id, got[id], y)
				}
			}
		}
	}
}

// With less motion the rows are in their places in the frame that shows the change, the row that comes too, and no frame follows it: the engine puts the rows in their places
// at once where the window asks for less motion, which the setting of the application does as well as the desktop (kit.Env.Window).
func TestWithLessMotionTheRowsOfTheListOfTheTasksAreInTheirPlacesAtOnce(t *testing.T) {
	for _, c := range glideChanges {
		t.Run(c.name, func(t *testing.T) {
			plain, glide := newGlideList(t, false, true, c.before...), newGlideList(t, true, true, c.before...)
			glide.frame()
			plain.ids.Set(c.after)
			glide.ids.Set(c.after)
			want, got := plain.frame(), glide.frame()
			for _, id := range c.after {
				if math.Abs(float64(got[id]-want[id])) > 0.01 {
					t.Errorf("row %d is at %v in the first frame, where it is at %v at rest: with less motion it is in its place at once", id, got[id], want[id])
				}
			}
			before := glide.tt.Stats().Frames
			for range 60 {
				glide.tt.Frame()
			}
			if drawn := glide.tt.Stats().Frames - before; drawn != 0 || glide.tt.Animating() || glide.tt.FrameRequested() {
				t.Errorf("with less motion %d frames follow the change, and the window asks for a frame: %v, animates: %v", drawn, glide.tt.FrameRequested(), glide.tt.Animating())
			}
		})
	}
}
