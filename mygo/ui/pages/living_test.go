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

// The lists of projects are awake when they are touched (living.go): the rows come in one after the other, a row that comes later
// drops from the button that adds it, the rows after one that goes glide up, the tile of a row breathes while the row is touched,
// turns while it is pressed and shakes once where the project misses tools; and at rest the window asks for nothing, draws nothing
// and makes no layer. The tests step the clock 16 ms at a time, as a display of 60 Hz does.

import (
	"image"
	"maps"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// livingFrame is how long a step of the clock is in these tests.
const livingFrame = 16 * time.Millisecond

// living is a window with a button that adds a project and the list of the rows of the projects that are named, which a signal
// holds, whose tiles shake where the project is said to miss tools.
type living struct {
	tt      *ui.Tester
	env     *kit.Env
	rows    *pages.Rows
	names   *ui.Signal[[]string]
	missing *ui.Signal[map[string]bool]
	add     ui.Element
	clicked []string
}

// livingNames are the names of ten projects of two words each, whose tiles show two letters.
var livingNames = []string{"my-app", "my-api", "web-ui", "web-api", "data-lab", "data-api", "ops-kit", "ops-web", "dev-box", "dev-hub"}

// newLiving makes the window, whose desktop asks for less motion where reduced says so, with the projects of names.
func newLiving(t *testing.T, reduced bool, names ...string) *living {
	t.Helper()
	return newLivingOn(t, reduced, false, names...)
}

// newLivingOn is newLiving for a window that the processor draws where software says so (kit.Env.Software), which it knows as
// its rows are made.
func newLivingOn(t *testing.T, reduced, software bool, names ...string) *living {
	t.Helper()
	loadIcons(t)
	l := &living{}
	env := kit.NewEnv(kit.NewTheme(testSeed, false, false, 1))
	env.Reg.CollectText = true
	env.Software.Set(software)
	l.env = env
	l.tt = ui.NewTesterWith(func() {
		env.Window(func() {
			k := kit.Ctx{Env: env}
			l.names = ui.NewSignalFunc(names, slices.Equal[[]string])
			l.missing = ui.NewSignalFunc(map[string]bool{}, maps.Equal[map[string]bool])
			l.rows = pages.NewRows(k, pages.RowsSpec{Drop: func(any) (ui.Rect, bool) { return l.add.Bounds(), true }})
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), k.Background(k.Colors().Surface), s.Padding(16), s.Gap(16)).Children(func() {
				l.add = kit.Button(k, kit.ButtonSpec{ID: "add", Kind: kit.TonalButton, Label: "Add project", OnClick: func() {}})
				l.rows.List(func() []kit.ListItemSpec {
					var items []kit.ListItemSpec
					for _, name := range l.names.Get() {
						id := "project:" + name
						items = append(items, kit.ListItemSpec{
							ID: id, Title: name, Subtitle: "/work/" + name, OnClick: func() { l.clicked = append(l.clicked, name) },
							Leading: func(func() kit.Color) {
								l.rows.Tile(id, pages.TileSpec{Name: name, Size: 40, Missing: func() bool { return l.missing.Get()[name] }})
							},
						})
					}
					return items
				})
			})
		})
	}, 412, 700, ui.TesterOptions{ReduceMotion: reduced, Preferences: ui.Preferences{ReduceMotion: reduced, TextScale: 1}})
	t.Cleanup(func() {
		checkReactive(t, l.tt)
		l.tt.Close()
	})
	return l
}

// step moves the clock on by n frames of a display of 60 Hz.
func (l *living) step(n int) {
	for range n {
		l.tt.Frame()
	}
}

// top is where the row of the project is drawn, in dp from the top of the window.
func (l *living) top(t *testing.T, name string) float32 {
	t.Helper()
	box, ok := l.tt.Find(name)
	if !ok {
		t.Fatalf("the window does not show %q: %q", name, l.tt.Texts())
	}
	return box.Y
}

// middle is where the middle of the row of the project is drawn, which the pose of a row that grows as it moves does not turn.
func (l *living) middle(t *testing.T, name string) float32 {
	t.Helper()
	box, ok := l.tt.Find(name)
	if !ok {
		t.Fatalf("the window does not show %q: %q", name, l.tt.Texts())
	}
	return box.Center().Y
}

// tops are where the rows of the projects are drawn.
func (l *living) tops(t *testing.T, names []string) []float32 {
	t.Helper()
	tops := make([]float32, len(names))
	for i, name := range names {
		tops[i] = l.top(t, name)
	}
	return tops
}

// tile is what the tile of the project has of its motion.
func (l *living) tile(t *testing.T, name string) pages.TileState {
	t.Helper()
	state, ok := l.rows.TileOf("project:" + name)
	if !ok {
		t.Fatalf("the row of %q has no tile with a clock", name)
	}
	return state
}

// afterTheTails is how long the window needs, after it was made, for the entrance of its tiles and their tail to be over.
const afterTheTails = kit.AvatarEntrance + kit.DesktopTail + time.Second

// rests holds the window at rest: it asks for no frame, draws none in two seconds, and made no layer since the layers were counted.
func (l *living) rests(t *testing.T, what string, layers int) {
	t.Helper()
	if l.tt.Animating() || l.tt.FrameRequested() {
		t.Errorf("%s: the window still asks for frames (animating %v, frame requested %v)", what, l.tt.Animating(), l.tt.FrameRequested())
	}
	frames := l.tt.Stats().Frames
	l.tt.Advance(time.Second)
	l.tt.Advance(time.Second)
	if got := l.tt.Stats().Frames - frames; got != 0 {
		t.Errorf("%s: %d frames were drawn at rest", what, got)
	}
	if got := l.tt.Stats().Layers - layers; got != 0 {
		t.Errorf("%s: %d layers were made, and none may be: the desktop draws no transition", what, got)
	}
}

func near(a, b, tolerance float32) bool { return math.Abs(float64(a-b)) <= float64(tolerance) }

// The first StaggerMax rows come in, one StaggerStep after another, each StaggerRise dp below its place as it is shown and settling
// on the default spatial spring, no further past its place than that spring goes; the rows after the eighth are in their places from
// the first frame; and the window makes no layer and comes to rest.
func TestTheRowsOfAListComeInOneAfterAnotherOnTheirSpringsAndMakeNoLayer(t *testing.T) {
	want := newLiving(t, true, livingNames...)
	want.tt.Frame()
	place := want.tops(t, livingNames)

	l := newLiving(t, false, livingNames...)
	layers := l.tt.Stats().Layers
	start := l.tops(t, livingNames)
	for i, y := range start {
		rise := float32(0)
		if i < kit.StaggerMax {
			rise = kit.StaggerRise
		}
		if !near(y, place[i]+rise, 0.01) {
			t.Errorf("row %d starts %.2f dp below its place, want %.0f", i, y-place[i], rise)
		}
	}
	path := make([][]float32, len(livingNames))
	for range 90 {
		l.step(1)
		for i, name := range livingNames {
			path[i] = append(path[i], l.top(t, name))
		}
	}
	// The first frame in which each row has left where it started: in order, and about StaggerStep after one another.
	set := make([]int, kit.StaggerMax)
	for i := range set {
		set[i] = -1
		for f, y := range path[i] {
			if math.Abs(float64(y-start[i])) > 0.05 {
				set[i] = f
				break
			}
		}
		if set[i] < 0 {
			t.Fatalf("row %d never left where it started", i)
		}
		if i > 0 {
			gap := time.Duration(set[i]-set[i-1]) * livingFrame //nolint:gosec // The index comes from ranging over set, and i is above 0 here.
			if gap < 0 || gap > 3*livingFrame {
				t.Errorf("row %d set off %v after row %d, and rows set off %v apart", i, gap, i-1, kit.StaggerStep)
			}
		}
		// It comes up to its place and goes past it by the overshoot of its spring at the most.
		lowest := path[i][0]
		for _, y := range path[i] {
			lowest = min(lowest, y)
		}
		if lowest < place[i]-0.05*kit.StaggerRise {
			t.Errorf("row %d goes %.2f dp past its place, and its spring goes %.2f", i, place[i]-lowest, 0.05*kit.StaggerRise)
		}
		if end := path[i][len(path[i])-1]; !near(end, place[i], 0.01) {
			t.Errorf("row %d is %.3f dp from its place after %v", i, end-place[i], 90*livingFrame)
		}
	}
	if end := time.Duration(set[kit.StaggerMax-1]) * livingFrame; end > 400*time.Millisecond {
		t.Errorf("the last row sets off after %v, and the rows are awake for 1.4 s", end)
	}
	for i := kit.StaggerMax; i < len(livingNames); i++ {
		for f, y := range path[i] {
			if !near(y, place[i], 0.01) {
				t.Errorf("row %d takes no part, and is %.2f dp from its place in frame %d", i, y-place[i], f)
			}
		}
	}
	l.tt.Advance(afterTheTails)
	l.rests(t, "the rows have come in", layers)
}

// Where the processor draws the window a row that comes in is laid out where it rises from, and no pose moves it (kit.MoveBy): a
// pose is painted point by point over the whole row, which made the frames in which the rows of a list came in cost several times what
// they do. Where a GPU draws the window the rise is a pose, which lays nothing out.
func TestTheRowsOfAListRiseByTheirOffsetWhereTheProcessorDrawsTheWindow(t *testing.T) {
	for _, window := range []struct {
		name     string
		software bool
	}{{"processor", true}, {"GPU", false}} {
		t.Run(window.name, func(t *testing.T) {
			l := newLivingOn(t, false, window.software, livingNames...)
			// A frame after the rows are shown they have set off, or are about to.
			var below, posed [kit.StaggerMax]float32
			for frame := range 90 {
				for i := range kit.StaggerMax {
					drawn, laid, ok := l.rows.RowOf("project:" + livingNames[i])
					if !ok {
						t.Fatalf("the list has no row of %q", livingNames[i])
					}
					if frame == 0 {
						below[i] = laid.Y
					}
					posed[i] = max(posed[i], float32(math.Abs(float64(drawn.Y-laid.Y))))
				}
				l.step(1)
			}
			for i := range kit.StaggerMax {
				_, laid, _ := l.rows.RowOf("project:" + livingNames[i])
				// How far below its place the layout had the row as it was shown.
				offset := below[i] - laid.Y
				switch {
				case window.software && !near(offset, kit.StaggerRise, 0.01):
					t.Errorf("row %d is laid out %.2f dp below its place as it is shown, want %d", i, offset, kit.StaggerRise)
				case window.software && posed[i] > 0.01:
					t.Errorf("row %d is moved %.2f dp by a pose, which the processor paints point by point", i, posed[i])
				case !window.software && !near(offset, 0, 0.01):
					t.Errorf("row %d is laid out %.2f dp from its place as it is shown, and a pose moves it", i, offset)
				case !window.software && !near(posed[i], kit.StaggerRise, 0.01):
					t.Errorf("row %d is moved %.2f dp by its pose at the most, want %d", i, posed[i], kit.StaggerRise)
				}
			}
		})
	}
}

// Where the desktop asks for less motion the rows are in their places in the first frame, the tiles have no clock, and the window
// asks for nothing and makes no layer.
func TestTheRowsAreInPlaceAndTheTilesAreStillWhereTheDesktopAsksForLessMotion(t *testing.T) {
	l := newLiving(t, true, livingNames...)
	layers := l.tt.Stats().Layers
	first := l.tops(t, livingNames)
	l.tt.Frame()
	for i, y := range l.tops(t, livingNames) {
		if !near(y, first[i], 0.01) {
			t.Errorf("row %d moves from %.2f to %.2f", i, first[i], y)
		}
	}
	if _, ok := l.rows.TileOf("project:" + livingNames[0]); ok {
		t.Error("a tile has a clock where nothing moves")
	}
	l.rests(t, "nothing moves", layers)
}

// lowestChange is the lowest line of pixels, counted from the top of the window, in which the picture is not what before was: -1 if
// it is the same.
func lowestChange(before []byte, now *image.RGBA) int {
	lowest := -1
	width := now.Rect.Dx()
	for i := 0; i+3 < len(before); i += 4 {
		if before[i] != now.Pix[i] || before[i+1] != now.Pix[i+1] || before[i+2] != now.Pix[i+2] {
			lowest = max(lowest, i/4/width)
		}
	}
	return lowest
}

// A row that comes after the list was shown leaves the button that adds a project and drops into its place on the default spatial
// spring, growing as it goes, past its place by the overshoot of that spring at the most; the room that it takes grows from nothing:
// the row after it goes down with it. The frame that lays it out draws nothing of it, where it is not yet known that it leaves from
// the button. It makes no layer.
func TestARowThatComesLaterDropsFromTheButtonIntoItsPlace(t *testing.T) {
	l := newLiving(t, false, livingNames[:3]...)
	l.tt.Advance(afterTheTails)
	button, _ := l.tt.Find("Add project")
	layers := l.tt.Stats().Layers
	before := slices.Clone(l.tt.Image().Pix)
	l.names.Set(livingNames[:4])
	l.step(1)
	// The row that was the last is not the last now, and its corners are those of a row in the middle: that is all that this frame
	// changes, above where the new row ends.
	lowest := lowestChange(before, l.tt.Image())
	var path []float32
	for range 90 {
		l.step(1)
		if box, ok := l.tt.Find(livingNames[3]); ok {
			path = append(path, box.Center().Y)
		}
	}
	if len(path) < 60 {
		t.Fatalf("the new row was seen in %d frames only", len(path))
	}
	end := path[len(path)-1]
	l.tt.Advance(2 * time.Second)
	if place := l.middle(t, livingNames[3]); !near(place, end, 0.01) || place < button.Y+100 {
		t.Fatalf("the new row is at %.2f after 90 frames and at %.2f at rest, below the button at %.2f", end, place, button.Y)
	}
	if box, _ := l.tt.Find(livingNames[3]); float32(lowest) >= box.Y {
		t.Errorf("the frame that lays the new row out draws something of it, at %d dp, where its place is at %.1f, before it leaves the button", lowest, box.Y)
	}
	// It starts at the button, which is above its place: where the button is, and not where the row ends.
	if start := path[0]; start > button.Center().Y+(end-button.Center().Y)/2 {
		t.Errorf("the new row is first seen at %.1f, nearer its place at %.1f than the button at %.1f", start, end, button.Center().Y)
	}
	// It goes down to its place, past it by the overshoot of its spring at the most, 1.5 % of its way, and the bounce of the room.
	way := end - path[0]
	for f, y := range path {
		if y > end+0.03*way+1 {
			t.Errorf("frame %d: the new row is at %.1f, %.1f dp past its place at %.1f", f, y, y-end, end)
		}
		if f > 0 && y < path[f-1]-1 && path[f-1] < end-1 {
			t.Errorf("frame %d: the new row went back up on its way, from %.1f to %.1f", f, path[f-1], y)
		}
	}
	l.rests(t, "the new row has come in", layers)
}

// A row that goes collapses out, on the default spatial spring, and the rows after it glide up to their places; they make no layer.
func TestARowThatGoesCollapsesOutAndTheRowsAfterItGlideUp(t *testing.T) {
	l := newLiving(t, false, livingNames[:4]...)
	l.tt.Advance(afterTheTails)
	layers := l.tt.Stats().Layers
	from := l.top(t, livingNames[3])
	l.names.Set([]string{livingNames[0], livingNames[2], livingNames[3]})
	var path []float32
	for range 90 {
		l.step(1)
		path = append(path, l.top(t, livingNames[3]))
	}
	end := path[len(path)-1]
	if from-end < 40 {
		t.Fatalf("the row after the one that went is at %.1f, from %.1f: it did not glide up", end, from)
	}
	between := 0
	for f, y := range path {
		if y > from+0.5 || y < end-0.03*(from-end)-1 {
			t.Errorf("frame %d: the row after is at %.1f, outside its way from %.1f to %.1f", f, y, from, end)
		}
		if y < from-1 && y > end+1 {
			between++
		}
		if f > 0 && y > path[f-1]+1 && path[f-1] > end+1 {
			t.Errorf("frame %d: the row after went back down on its way, from %.1f to %.1f", f, path[f-1], y)
		}
	}
	if between < 3 {
		t.Errorf("the row after was seen on its way in %d frames only", between)
	}
	if l.tt.HasExactText(livingNames[1]) {
		t.Errorf("the row that went is still listed after it collapsed: %q", l.tt.Texts())
	}
	l.rests(t, "the row has gone", layers)
}

// The tile of a row breathes while the pointer is on the row: its breath is bounded by the energy of its clock (6 % of the size and 3°
// at full strength), the clock is at full strength a few frames after the pointer comes, it leans out of its row (rises and swells,
// and its shadow grows), and the tile of another row does none of it. Once the tail is over it is the shape that was drawn, its loop
// of frames has stopped, and the window asks for nothing, with the pointer still on the row, where it stays leaning.
func TestTheTileOfARowBreathesWhileThePointerIsOnTheRowAndRestsAfterTheTail(t *testing.T) {
	l := newLiving(t, false, livingNames[:3]...)
	l.tt.Advance(afterTheTails)
	layers := l.tt.Stats().Layers
	for _, name := range livingNames[:3] {
		if state := l.tile(t, name); state.Swell != 1 || state.Drift != 0 || state.X != 0 || state.Turn != 0 || state.Lean != 0 || state.Runs {
			t.Fatalf("the tile of %q is not the shape that was drawn at rest: %+v", name, state)
		}
	}
	if l.tt.FrameRequested() {
		t.Fatal("a window at rest asks for a frame")
	}
	if err := l.tt.Hover(livingNames[1]); err != nil {
		t.Fatal(err)
	}
	full, moved := false, false
	for f := range 120 {
		l.step(1)
		state := l.tile(t, livingNames[1])
		if state.Swell < 1 || state.Swell-1 > kit.BreathScale*state.Energy+1e-4 || math.Abs(float64(state.Drift)) > kit.BreathTurn*180/math.Pi*float64(state.Energy)+1e-3 {
			t.Errorf("frame %d: the tile is %.4f as large and turned %.3f° at an energy of %.3f: it swells by 6%% and drifts by 3° at the most, as it is awake", f, state.Swell, state.Drift, state.Energy)
		}
		full = full || state.Energy >= 0.999
		moved = moved || state.Swell != 1 || state.Drift != 0
		if f == 9 && state.Energy < 0.95 {
			t.Errorf("the clock of the tile is at %.2f ten frames after the pointer came onto its row", state.Energy)
		}
		if f == 40 && state.Lean < 0.95 {
			t.Errorf("the tile leans by %.2f of the way %v after the pointer came onto its row", state.Lean, 40*livingFrame)
		}
		if other := l.tile(t, livingNames[0]); other.Energy != 0 || other.Swell != 1 || other.Lean != 0 {
			t.Fatalf("frame %d: the tile of a row that the pointer is not on is awake or leans: %+v", f, other)
		}
	}
	if !full || !moved {
		t.Errorf("the clock of the tile reached full strength: %v, the tile breathed: %v", full, moved)
	}
	l.tt.Advance(kit.AwakeGrace + kit.DesktopTail)
	if state := l.tile(t, livingNames[1]); state.Swell != 1 || state.Drift != 0 || state.Runs || state.Lean != 1 {
		t.Errorf("the tile is %+v once the tail is over, with the pointer still on its row: it rests leaning", state)
	}
	l.rests(t, "the tail is over", layers)
	if err := l.tt.Hover("Add project"); err != nil {
		t.Fatal(err)
	}
	l.tt.Advance(time.Second)
	if state := l.tile(t, livingNames[1]); state.Lean != 0 || state.Swell != 1 {
		t.Errorf("the tile of the row that the pointer left is %+v: it does not lean", state)
	}
}

// The tail of the tile of a row is the desktop's, 2 s after the grace of the touch: it is awake after a second and at rest before 2.5 s.
func TestTheTileOfARowBreathesForTheTailOfTheDesktopAndNoLonger(t *testing.T) {
	l := newLiving(t, false, livingNames[:2]...)
	l.tt.Advance(afterTheTails)
	if err := l.tt.Hover(livingNames[1]); err != nil {
		t.Fatal(err)
	}
	var energies []float32
	for range int((kit.AwakeGrace + kit.DesktopTail + 300*time.Millisecond) / livingFrame) {
		l.step(1)
		energies = append(energies, l.tile(t, livingNames[1]).Energy)
	}
	if e := energies[int(time.Second/livingFrame)]; e < 0.05 {
		t.Errorf("the clock of the tile is at %.3f a second after the pointer came onto its row", e)
	}
	if e := energies[len(energies)-1]; e != 0 {
		t.Errorf("the clock of the tile is at %.3f %v after the pointer came onto its row: the tail is %v", e, time.Duration(len(energies))*livingFrame, kit.DesktopTail)
	}
	for f := 1; f < len(energies); f++ {
		if f > 20 && energies[f] > energies[f-1] {
			t.Errorf("the energy rose from %.3f to %.3f in frame %d, as the tail goes down", energies[f-1], energies[f], f)
		}
	}
}

// The tiles are awake as the page is shown, for the entrance burst and the tail after it, and then rest: the window asks for nothing.
func TestTheTilesOfARowBreatheAsTheyComeAndRestAfterTheirTail(t *testing.T) {
	l := newLiving(t, false, livingNames[:3]...)
	full := false
	for range int((kit.AvatarEntrance + 300*time.Millisecond) / livingFrame) {
		l.step(1)
		full = full || l.tile(t, livingNames[0]).Energy == 1
	}
	if !full {
		t.Error("the tile of the first row is not awake as the page is shown")
	}
	l.tt.Advance(afterTheTails)
	if l.tt.Animating() || l.tt.FrameRequested() {
		t.Error("the window still asks for frames once the entrance and the tail are over")
	}
}

// The keyboard wakes the tile of the row that takes the focus, for the tail.
func TestTheTileOfARowWakesWhereTheKeyboardTakesTheFocusToTheRow(t *testing.T) {
	l := newLiving(t, false, livingNames[:3]...)
	l.tt.Advance(afterTheTails)
	if err := l.tt.Focus(livingNames[2]); err != nil {
		t.Fatal(err)
	}
	l.step(10)
	if state := l.tile(t, livingNames[2]); state.Energy < 0.95 || !state.Runs {
		t.Errorf("the tile of the row that has the focus is %+v ten frames after it took it", state)
	}
	if state := l.tile(t, livingNames[0]); state.Energy != 0 {
		t.Errorf("the tile of another row is awake: %+v", state)
	}
	l.tt.Advance(afterTheTails)
	l.rests(t, "the tail is over", l.tt.Stats().Layers)
}

// monogramBox is where the letters of the tile of the project are drawn, which the pose of the tile moves, scales and turns.
func (l *living) monogramBox(t *testing.T, name string) ui.Rect {
	t.Helper()
	box, ok := l.tt.Find(core.ProjectMonogram(name))
	if !ok {
		t.Fatalf("the window shows no tile of %q: %q", name, l.tt.Texts())
	}
	return box
}

// poseOf reads how far the pose turned and scaled the letters of a tile from the box that holds them. The box of a rectangle that was
// w wide and h high at rest, turned by t and scaled by s, is s·(w·cos t + h·sin t) wide and s·(h·cos t + w·sin t) high, so that
// (W−H)/(W+H) = (w−h)/(w+h)·tan(45° − t), which does not depend on s, and s follows from W+H. The turn is in degrees.
func poseOf(box ui.Rect, w, h float32) (turn, scale float64) {
	k := float64(w-h) / float64(w+h)
	t := math.Pi/4 - math.Atan(float64(box.W-box.H)/float64(box.W+box.H)/k)
	return t * 180 / math.Pi, float64(box.W+box.H) / (float64(w+h) * (math.Cos(t) + math.Sin(t)))
}

// While its row is pressed the tile turns by 12° and sinks to 92 % of its size, on the fast spatial spring, which overshoots a
// little; it springs back as the press ends, and the window comes to rest. The press is a touch of the row, which has the tile breathe
// (its swell and its drift come over the pose of the press, as the tests of the breath say), so that the pose of the press is what is
// left of the box once the breath is taken off it: the turn less the drift, the scale over the swell.
func TestTheTileOfARowTurnsAndSinksWhileTheRowIsPressed(t *testing.T) {
	l := newLiving(t, false, livingNames[:2]...)
	l.tt.Advance(afterTheTails)
	layers := l.tt.Stats().Layers
	row, _ := l.tt.Find(livingNames[0])
	at := row.Center()
	// The pointer comes onto the row, and its tile leans: that is where the tile is as the press begins.
	l.tt.MoveTo(at)
	l.tt.Advance(afterTheTails)
	rest := l.monogramBox(t, livingNames[0])
	if turn, scale := poseOf(rest, rest.W, rest.H); math.Abs(turn) > 0.01 || math.Abs(scale-1) > 0.0001 {
		t.Fatalf("the letters of the tile are turned by %.3f° and scaled by %.4f at rest, which the reading of the pose says of a tile that is not", turn, scale)
	}
	l.tt.PressButton(at, 0, 1)
	var turns, scales []float64
	for range 40 {
		l.step(1)
		state := l.tile(t, livingNames[0])
		turn, scale := poseOf(l.monogramBox(t, livingNames[0]), rest.W, rest.H)
		turns, scales = append(turns, turn-float64(state.Drift)), append(scales, scale/float64(state.Swell))
	}
	turn, scale := turns[len(turns)-1], scales[len(scales)-1]
	if math.Abs(turn-pages.TilePressTurn) > 0.3 || math.Abs(scale-pages.TilePressScale) > 0.01 {
		t.Errorf("the letters of the tile are turned by %.2f° and at %.1f%% while it is pressed, without its breath: turned by %d° and at %.0f%% they should be",
			turn, scale*100, pages.TilePressTurn, pages.TilePressScale*100)
	}
	// The fast spatial spring overshoots: the turn goes past 12° on its way, and the size below 92 %, and both come back.
	farthest, least := slices.Max(turns), slices.Min(scales)
	t.Logf("the press turned the letters by %.2f° (%.2f° at the most) and sank them to %.3f of their size (%.3f at the least)", turn, farthest, scale, least)
	if farthest < turn+0.2 || least > scale-0.002 {
		t.Errorf("the tile does not overshoot as it turns and sinks: it turns by %.2f° at the most and %.2f° at the end, and it is %.3f of its size at the least and %.3f at the end",
			farthest, turn, least, scale)
	}
	l.tt.ReleaseButton(at, 0)
	l.tt.Advance(2 * time.Second)
	if back := l.monogramBox(t, livingNames[0]); !near(back.H, rest.H, 0.05) || !near(back.W, rest.W, 0.05) {
		t.Errorf("the tile is %.2f by %.2f dp once the press ended, from %.2f by %.2f", back.W, back.H, rest.W, rest.H)
	}
	l.tt.Advance(afterTheTails)
	l.rests(t, "the press has ended", layers)
	if len(l.clicked) != 1 || l.clicked[0] != livingNames[0] {
		t.Errorf("the press that turned the tile did not click its row: %q", l.clicked)
	}
}

// shake follows the tile of the project in each frame, and says where the shake pulled it.
func (l *living) shake(t *testing.T, name string, frames int) (xs, turns []float32) {
	t.Helper()
	for range frames {
		l.step(1)
		state := l.tile(t, name)
		xs, turns = append(xs, state.X), append(turns, state.Turn)
	}
	return xs, turns
}

// The tile of a project that misses tools shakes once as the page is shown, after its row has settled: it is pulled to one side, to the
// other and back, a little less each time, on the fast spatial spring, no further than ShakeReach and ShakeTurn; and then it rests,
// at 0, asking for no frame. The tile of a project that misses nothing does not shake.
func TestTheTileOfAProjectThatMissesToolsShakesOnceAndRests(t *testing.T) {
	l := newLiving(t, false, livingNames[:3]...)
	// What vfox says is known as the page is made: the second project misses tools.
	l.missing.Set(map[string]bool{livingNames[1]: true})
	xs, turns := l.shake(t, livingNames[1], 120)
	first, last, flips := -1, -1, 0
	farthest, farthestTurn := float32(0), float32(0)
	for f := range xs {
		if xs[f] != 0 || turns[f] != 0 {
			if first < 0 {
				first = f
			}
			last = f
		}
		farthest, farthestTurn = max(farthest, float32(math.Abs(float64(xs[f])))), max(farthestTurn, float32(math.Abs(float64(turns[f]))))
		if f > 0 && xs[f] != 0 && xs[f-1] != 0 && (xs[f] > 0) != (xs[f-1] > 0) {
			flips++
		}
	}
	if first < 0 {
		t.Fatal("the tile of the project that misses tools did not shake")
	}
	if farthest < 0.5*pages.ShakeReach || farthest > 1.3*pages.ShakeReach || farthestTurn < 0.5*pages.ShakeTurn || farthestTurn > 1.3*pages.ShakeTurn {
		t.Errorf("the shake pulled the tile %.2f dp and turned it %.2f°: up to %d dp and %d° is what it does", farthest, farthestTurn, pages.ShakeReach, pages.ShakeTurn)
	}
	if flips < 2 {
		t.Errorf("the tile crossed its place %d times in the shake: it is pulled to one side, to the other and back", flips)
	}
	if began := time.Duration(first) * livingFrame; began < 400*time.Millisecond {
		t.Errorf("the tile shook %v after the project was said to miss tools, before its row had settled", began)
	}
	if lasted := time.Duration(last-first) * livingFrame; lasted > 1500*time.Millisecond {
		t.Errorf("the shake lasted %v", lasted)
	}
	for _, name := range []string{livingNames[0], livingNames[2]} {
		if state := l.tile(t, name); state.X != 0 || state.Turn != 0 {
			t.Errorf("the tile of %q shakes, and the project misses nothing: %+v", name, state)
		}
	}
	l.tt.Advance(afterTheTails)
	if state := l.tile(t, livingNames[1]); state.X != 0 || state.Turn != 0 || state.Runs {
		t.Errorf("the tile is %+v once the shake is over", state)
	}
	// Once it has rested it does not shake again, by itself.
	l.rests(t, "the shake is over", l.tt.Stats().Layers)
}

// A project that comes to miss tools while the page is shown shakes as it does; one that stops does not, and the one that keeps
// missing them does not shake again.
func TestTheTileOfAProjectShakesWhenItComesToMissToolsAndNotWhenItStops(t *testing.T) {
	l := newLiving(t, false, livingNames[:2]...)
	l.tt.Advance(afterTheTails)
	shook := func(frames int) bool {
		xs, _ := l.shake(t, livingNames[0], frames)
		for _, x := range xs {
			if x != 0 {
				return true
			}
		}
		return false
	}
	l.missing.Set(map[string]bool{livingNames[0]: true})
	if !shook(100) {
		t.Error("the tile of a project that came to miss tools did not shake")
	}
	l.missing.Set(map[string]bool{livingNames[0]: true, livingNames[1]: false})
	if shook(60) {
		t.Error("the tile shakes as another project is said to miss nothing")
	}
	l.missing.Set(map[string]bool{})
	if shook(60) {
		t.Error("the tile shakes as the project comes to miss nothing")
	}
	l.tt.Advance(afterTheTails)
	l.rests(t, "the shakes are over", l.tt.Stats().Layers)
}

// A window that is hidden or that the system does not draw as active stops what moves at once, and asks for no frame once its springs
// have settled; the clock of the tile stays where it was, and goes on from there when the window is back.
func TestTheTileOfARowStopsAtOnceWhereTheWindowIsHiddenOrNotActiveAndGoesOnWhenItIsBack(t *testing.T) {
	for name, away := range map[string]struct{ leave, back func(*ui.Tester) }{
		"not active": {func(tt *ui.Tester) { tt.SetWindowActive(false) }, func(tt *ui.Tester) { tt.SetWindowActive(true) }},
		"hidden":     {func(tt *ui.Tester) { tt.SetWindowHidden(true) }, func(tt *ui.Tester) { tt.SetWindowHidden(false) }},
	} {
		t.Run(name, func(t *testing.T) {
			l := newLiving(t, false, livingNames[:2]...)
			l.tt.Advance(afterTheTails)
			if err := l.tt.Hover(livingNames[1]); err != nil {
				t.Fatal(err)
			}
			l.step(10)
			away.leave(l.tt)
			l.step(2)
			stopped := l.tile(t, livingNames[1])
			if stopped.Energy < 0.5 || stopped.Runs {
				t.Fatalf("the tile is %+v as the window is left: awake, with its loop stopped, is what it is", stopped)
			}
			// What was settling settles, in a second and a half; nothing is drawn after. The wait is in the steps of a display: a hidden
			// window that waits in one step is drawn once or twice as it ends.
			wait := int(3 * time.Second / livingFrame)
			for range wait {
				l.tt.Advance(livingFrame)
			}
			frames := l.tt.Stats().Frames
			for range wait {
				l.tt.Advance(livingFrame)
			}
			if got := l.tt.Stats().Frames - frames; got != 0 || l.tt.FrameRequested() || l.tt.Animating() {
				t.Errorf("%d frames were drawn in the three seconds that the window was away (frame requested %v, animating %v)", got, l.tt.FrameRequested(), l.tt.Animating())
			}
			if state := l.tile(t, livingNames[1]); state.Energy != stopped.Energy || state.Phase != stopped.Phase {
				t.Errorf("the clock of the tile went on while the window was away: %+v, from %+v", state, stopped)
			}
			away.back(l.tt)
			l.step(2)
			if state := l.tile(t, livingNames[1]); !state.Runs || state.Phase == stopped.Phase {
				t.Errorf("the tile did not go on once the window was back: %+v, from %+v", state, stopped)
			}
			l.tt.Advance(afterTheTails)
			l.rests(t, "the window is back and the tail is over", l.tt.Stats().Layers)
		})
	}
}

// The numbers of the motion of the projects are those of the web interface (mygo/web/src/project-motion.ts), which does the same on
// the same springs.
func TestTheNumbersOfTheMotionOfTheProjectsAreTheWebInterfaces(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "..", "web", "src", "project-motion.ts"))
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]float64{}
	for _, match := range regexp.MustCompile(`(?m)^export const ([A-Z_]+) = (-?[0-9.]+);`).FindAllStringSubmatch(string(source), -1) {
		value, err := strconv.ParseFloat(match[2], 64)
		if err != nil {
			t.Fatalf("%s is no number: %v", match[1], err)
		}
		found[match[1]] = value
	}
	for name, want := range map[string]float64{
		"TILE_LEAN_SCALE":  pages.TileLeanScale,
		"TILE_PRESS_SCALE": pages.TilePressScale,
		"TILE_PRESS_TURN":  pages.TilePressTurn,
		"SHAKE_REACH":      pages.ShakeReach,
		"SHAKE_TURN":       pages.ShakeTurn,
		"SHAKE_STEP":       float64(pages.ShakeStep / time.Millisecond),
		"DROP_SCALE":       pages.DropScale,
		"DROP_RISE":        pages.DropRise,
	} {
		if got, ok := found[name]; !ok || math.Abs(got-want) > 1e-12 {
			t.Errorf("%s is %v in project-motion.ts and %v in living.go", name, got, want)
		}
	}
	list := regexp.MustCompile(`(?m)^export const SHAKE_KICKS[^=]*= \[([^\]]*)\];`).FindStringSubmatch(string(source))
	if list == nil {
		t.Fatal("project-motion.ts has no SHAKE_KICKS")
	}
	kicks := strings.Split(list[1], ",")
	if len(kicks) != len(pages.ShakeKicks) {
		t.Fatalf("the shake has %d kicks in project-motion.ts and %d in living.go", len(kicks), len(pages.ShakeKicks))
	}
	for i, text := range kicks {
		got, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
		if err != nil || math.Abs(got-float64(pages.ShakeKicks[i])) > 1e-6 {
			t.Errorf("the kick %d of the shake is %q in project-motion.ts and %v in living.go", i, text, pages.ShakeKicks[i])
		}
	}
}
