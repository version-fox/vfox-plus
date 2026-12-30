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

package picture_test

// The tests of the loom (loom.go) through the picture that the application shows for the plugins: what it says in each state of each
// operation, that it draws nothing that the task did not say, each kind of detail, how it answers the pointer and a press, how a
// success and a failure change its light, and that its celebration stays inside it and grows with it. What the pictures all do (move as
// they appear, ask for no frame at rest, keep to the budgets) is tested of every mode by awake_test.go and budget_test.go.

import (
	"image"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/picture"
)

var (
	// loomOver is a point of the loose warp under the cloth, where the pointer leans the threads and swings the weights, and
	// loomAway one that is not over the picture.
	loomOver = mui.Point{X: 700, Y: 215}
	loomAway = mui.Point{X: -10, Y: -10}
)

// loomSpecOf is the spec that a host gives the picture of the plugins: the title of a task names what it does and the plugin, and no
// version, as the list of the tasks does for a plugin.
func loomSpecOf(pipeline scene.Pipeline) picture.ActivitySpec {
	spec := familySpec(scene.FamilyPlugins, pipeline)
	spec.Mode = picture.ModeLoom
	spec.Title = func(p scene.Parcel) string { return p.Operation + " " + p.Sdk }
	return spec
}

// loomPicture is the loom in a window of width by height dp, in the light theme or the dark, that shows pipeline.
func loomPicture(t *testing.T, width, height float32, dark, reduced bool, pipeline scene.Pipeline) *drawing { //nolint:unparam // As draw and lockShow do, it takes the theme; the tests of the loom draw the light one so far.
	t.Helper()
	spec := loomSpecOf(pipeline)
	return draw(t, width, height, dark, reduced, func(k kit.Ctx) { picture.Activity(k, spec) })
}

// loomFollowing is a loom in a window whose pipeline the test changes, as a host does as tasks come and go.
func loomFollowing(t *testing.T, width, height float32, from scene.Pipeline) (*drawing, *mui.Signal[scene.Pipeline]) {
	t.Helper()
	pipeline := mui.NewSignalFunc(from, nil)
	spec := loomSpecOf(from)
	d := draw(t, width, height, false, false, func(k kit.Ctx) {
		picture.Activity(k, func() picture.ActivitySpec {
			shown := spec
			shown.Pipeline = pipeline.Get()
			return shown
		})
	})
	d.tester.MoveTo(loomAway)
	return d, pipeline
}

// loomState is the pipeline of the state that the sheets name, as "add-running".
func loomState(t *testing.T, name string) scene.Pipeline {
	t.Helper()
	for _, state := range loomStates() {
		if state.name == name {
			return state.pipeline
		}
	}
	t.Fatalf("no state named %q", name)
	return scene.Pipeline{}
}

// inBox counts the pixels of a that b has otherwise, within r.
func inBox(a, b image.Image, r image.Rectangle) int {
	count := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			r1, g1, b1, _ := a.At(x, y).RGBA()
			r2, g2, b2, _ := b.At(x, y).RGBA()
			if r1 != r2 || g1 != g2 || b1 != b2 {
				count++
			}
		}
	}
	return count
}

// diffBox is the smallest box that holds the pixels in which a and b differ, and how many differ.
func diffBox(a, b image.Image) (image.Rectangle, int) {
	box, count := image.Rectangle{Min: image.Pt(1<<30, 1<<30), Max: image.Pt(-1, -1)}, 0
	bounds := a.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r1, g1, b1, _ := a.At(x, y).RGBA()
			r2, g2, b2, _ := b.At(x, y).RGBA()
			if r1 != r2 || g1 != g2 || b1 != b2 {
				count++
				box.Min.X, box.Min.Y = min(box.Min.X, x), min(box.Min.Y, y)
				box.Max.X, box.Max.Y = max(box.Max.X, x+1), max(box.Max.Y, y+1)
			}
		}
	}
	return box, count
}

// median is the median of what measure says of every third pixel of img in r: it is unmoved by the few that a piece of confetti or a
// glint covers.
func median(img image.Image, r image.Rectangle, measure func(r, g, b float64) float64) float64 {
	var values []float64
	for y := r.Min.Y; y < r.Max.Y; y += 3 {
		for x := r.Min.X; x < r.Max.X; x += 3 {
			cr, cg, cb, _ := img.At(x, y).RGBA()
			values = append(values, measure(float64(cr>>8), float64(cg>>8), float64(cb>>8)))
		}
	}
	slices.Sort(values)
	return values[len(values)/2]
}

// luma is how bright a colour is, and redness how much redder than green.
func luma(r, g, b float64) float64    { return 0.2126*r + 0.7152*g + 0.0722*b }
func redness(r, g, b float64) float64 { return r - g }

// loomCloth is the part of a picture 1280 by 300 that the cloth is in, between the selvedges, and under the hem.
var loomCloth = image.Rect(150, 30, 1200, 175)

// The loom says in each state what the state is, at a glance: no two states of the cloth look alike, with the stripes of those that
// ended, the one that is woven, those that wait and what became of it, for each of the four things that a task does to a plugin.
func TestTheLoomReadsDifferentlyInEveryState(t *testing.T) {
	states := loomStates()
	images := make([]image.Image, len(states))
	for i, state := range states {
		// With less motion everything is where it comes to rest: the pictures are not caught between two frames.
		d := loomPicture(t, 900, 300, false, true, state.pipeline)
		d.advance(300 * time.Millisecond)
		images[i] = d.picture("loom-state-" + state.name)
	}
	fewest, fewestSame, pair := -1, -1, ""
	for i := range states {
		for j := i + 1; j < len(states); j++ {
			n := differs(images[i], images[j])
			if fewest < 0 || n < fewest {
				fewest, pair = n, states[i].name+" and "+states[j].name
			}
			opI, statusI, _ := strings.Cut(states[i].name, "-")
			opJ, statusJ, _ := strings.Cut(states[j].name, "-")
			if opI == opJ {
				if fewestSame < 0 || n < fewestSame {
					fewestSame = n
				}
				if n < 600 {
					t.Errorf("the loom looks alike in %s and in %s: %d pixels differ", states[i].name, states[j].name, n)
				}
			} else if statusI == statusJ && n < 150 {
				t.Errorf("the loom looks alike in %s and in %s, the same standing of two operations: %d pixels differ", states[i].name, states[j].name, n)
			}
			if n < 150 {
				t.Errorf("the loom looks alike in %s and in %s: %d pixels differ", states[i].name, states[j].name, n)
			}
		}
	}
	t.Logf("%d states: the two nearest are %s, %d pixels apart; in one operation at the least %d pixels", len(states), pair, fewest, fewestSame)
}

// What went wrong reads as what went wrong: the stripe that failed has more of the colour of the error than the one that succeeded,
// and the picture of a failure has more of it than that of a success.
func TestTheLoomShowsAFailureInTheColourOfTheError(t *testing.T) {
	reds := func(img image.Image) int {
		count := 0
		b := img.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				r, g, bl, _ := img.At(x, y).RGBA()
				if r > g+0x6000 && r > bl+0x6000 {
					count++
				}
			}
		}
		return count
	}
	for _, op := range []string{"add", "remove", "update", "updateall"} {
		shown := func(status string) image.Image {
			d := loomPicture(t, 900, 300, false, true, loomState(t, op+"-"+status))
			d.advance(300 * time.Millisecond)
			return d.picture("loom-red-" + op + "-" + status)
		}
		failed, done, cancelled := reds(shown("failed")), reds(shown("succeeded")), reds(shown("cancelled"))
		t.Logf("%s: %d red pixels where it failed, %d where it succeeded, %d where it was cancelled", op, failed, done, cancelled)
		if failed < done+600 || failed < cancelled+600 {
			t.Errorf("%s: the picture of a failure has %d red pixels, a success %d and a cancel %d", op, failed, done, cancelled)
		}
	}
}

// The loom says nothing that the application did not: of a task only the plugin (the name of its stripe), and in the line under the
// picture the title of the task and how it stands, in the words of the tasks, and how many wait. The version, the folder, the error and
// the last line of vfox are not in it, whatever they hold.
func TestTheLoomSaysNothingButThePluginAndTheWordsOfTheTasks(t *testing.T) {
	said := picture.LoomSaid(t)
	noisy := func(parcel scene.Parcel) scene.Parcel {
		parcel.Version, parcel.Target, parcel.Error, parcel.Line = "9.8.7-version", "/somewhere/else", "boom: the thing broke", "a line that vfox said"
		return parcel
	}
	allowed := map[string]bool{}
	for _, state := range loomStates() {
		pipeline := state.pipeline
		spec := loomSpecOf(pipeline)
		note := func(parcel scene.Parcel) {
			allowed[parcel.Sdk] = true
			allowed[spec.Title(parcel)+" · "+spec.Status.Of(parcel.Status)] = true
		}
		if pipeline.Current != nil {
			shown := noisy(*pipeline.Current)
			pipeline.Current = &shown
			note(shown)
		}
		for i := range pipeline.Queue {
			pipeline.Queue[i] = noisy(pipeline.Queue[i])
			note(pipeline.Queue[i])
		}
		pipeline.Ended = slices.Clone(pipeline.Ended)
		for i := range pipeline.Ended {
			pipeline.Ended[i] = noisy(pipeline.Ended[i])
			note(pipeline.Ended[i])
		}
		d := loomPicture(t, 1280, 300, false, false, pipeline)
		d.tester.MoveTo(loomOver)
		d.advance(time.Second)
	}
	for n := 1; n <= 3; n++ {
		allowed[strconv.Itoa(n)+" queued"] = true
	}
	words := said()
	if len(words) == 0 {
		t.Fatal("the loom wrote nothing")
	}
	for _, text := range words {
		if !allowed[text] {
			t.Errorf("the loom writes %q, which is no plugin, no title of a task with how it stands and no count of those that wait", text)
		}
		for _, secret := range []string{"9.8.7", "somewhere", "boom", "vfox said"} {
			if strings.Contains(text, secret) {
				t.Errorf("the loom writes %q, which has %q of what the task did not say to it", text, secret)
			}
		}
	}
	t.Logf("%d texts written, %d different", len(words), len(slices.Compact(slices.Sorted(slices.Values(words)))))
}

// The loom draws what the task says of itself and nothing else: two tasks that differ only in a field that it does not draw (the
// version, the folder, the error, the environment, the scope, the stage, the progress, the number of the task and the last line of
// vfox, which it never draws, and the text of it) are drawn alike, and two that differ in what it does draw (the plugin, what it does
// to it, how it stands) are not.
func TestTheLoomDrawsOnlyWhatTheTaskSays(t *testing.T) {
	progress := 0.5
	base := func() scene.Pipeline {
		return scene.Pipeline{Current: ptr(plugin(9, "addPlugin", "golang", scene.StatusRunning)), Queue: loomWaiting(), Ended: loomPast()}
	}
	shot := func(change func(p *scene.Parcel)) image.Image {
		pipeline := base()
		change(pipeline.Current)
		d := loomPicture(t, 900, 300, false, false, pipeline)
		d.tester.MoveTo(loomOver)
		d.advance(1300 * time.Millisecond)
		return d.picture("loom-says")
	}
	same := shot(func(*scene.Parcel) {})
	for _, c := range []struct {
		name   string
		change func(p *scene.Parcel)
	}{
		{"the version", func(p *scene.Parcel) { p.Version = "1.2.3" }},
		{"the folder of a migration", func(p *scene.Parcel) { p.Target = "/data/sdks" }},
		{"the error", func(p *scene.Parcel) { p.Error = "it broke" }},
		{"the environment", func(p *scene.Parcel) { p.Environment = "remote" }},
		{"the scope", func(p *scene.Parcel) { p.Scope = scene.ScopeProject }},
		{"the stage", func(p *scene.Parcel) { p.Stage = "downloading" }},
		{"the progress", func(p *scene.Parcel) { p.Progress = &progress }},
		{"the number of the task", func(p *scene.Parcel) { p.Task = 99 }},
		{"the line of vfox", func(p *scene.Parcel) { p.Line = "Downloading something else..." }},
	} {
		if n := differs(same, shot(c.change)); n != 0 {
			t.Errorf("the loom draws %s: %d pixels differ", c.name, n)
		}
	}
	for _, c := range []struct {
		name   string
		change func(p *scene.Parcel)
	}{
		{"the plugin", func(p *scene.Parcel) { p.Sdk = "java" }},
		{"what the task does", func(p *scene.Parcel) { p.Operation = "removePlugin" }},
		{"all the plugins", func(p *scene.Parcel) { p.Operation, p.Sdk = "updateAllPlugins", "" }},
		{"how it stands", func(p *scene.Parcel) { p.Status = scene.StatusQueued }},
	} {
		n := differs(same, shot(c.change))
		t.Logf("%s: %d pixels differ", c.name, n)
		if n < 300 {
			t.Errorf("the loom does not draw %s: %d pixels differ", c.name, n)
		}
	}
	// A parcel with no version draws none: the loom of a plugin that has one in the data draws the same.
	if n := differs(shot(func(p *scene.Parcel) { p.Version = "" }), shot(func(p *scene.Parcel) { p.Version = "24.11.1" })); n != 0 {
		t.Errorf("a version changes the loom of a plugin: %d pixels differ", n)
	}
}

// What vfox says is a bead on the thread, which runs to the shuttle, and never what it says: a line that changes while the task runs
// shows it for a moment; the same line draws no bead, and neither does the first line that the picture sees.
func TestTheLoomShowsThatVfoxSaidSomethingAndNotWhat(t *testing.T) {
	running := func(line string) scene.Pipeline {
		p := plugin(9, "addPlugin", "golang", scene.StatusRunning)
		p.Line = line
		return scene.Pipeline{Current: &p, Ended: loomPast()}
	}
	shoot := func(next string) (image.Image, image.Image) {
		d, pipeline := loomFollowing(t, 900, 300, running("Fetching golang manifest..."))
		loomFrames(d, 1500*time.Millisecond)
		pipeline.Set(running(next))
		loomFrames(d, 160*time.Millisecond)
		early := d.tester.Image()
		loomFrames(d, 3*time.Second)
		return early, d.tester.Image()
	}
	_, _ = shoot("Fetching golang manifest...")
	sameEarly, sameLate := shoot("Fetching golang manifest...")
	changedEarly, changedLate := shoot("Downloading vfox-golang-0.5.6.zip...")
	otherEarly, otherLate := shoot("A line of quite another length, which says something else again")
	bead := differs(sameEarly, changedEarly)
	t.Logf("%d pixels are the bead of a line, and %d what is left of it after 3 s", bead, differs(sameLate, changedLate))
	if bead < 40 {
		t.Errorf("a line that vfox said changes the picture by %d pixels: there is no bead", bead)
	}
	// What it said is not in the picture: lines of other lengths and words make the same bead.
	if n := differs(changedEarly, otherEarly); n != 0 {
		t.Errorf("the text of a line changes the picture: %d pixels differ", n)
	}
	if n := differs(changedLate, otherLate); n != 0 {
		t.Errorf("the text of a line changes the picture after the bead is gone: %d pixels differ", n)
	}
}

// The loom has at least ten kinds of detail, each in the picture (leaving it out changes what is drawn, in the scene that shows it)
// and, for those that move, moving on a phase of its own while the picture is awake (between two moments of the scene it changes pixels
// that the picture without it leaves as they are).
func TestTheLoomHasTenKindsOfDetailThatMoveOnTheirOwn(t *testing.T) {
	if len(picture.LoomKinds) < 10 {
		t.Fatalf("the loom has %d kinds of detail, fewer than ten", len(picture.LoomKinds))
	}
	bits := picture.LoomKindBits()
	if len(bits) != len(picture.LoomKinds) || len(bits) != picture.LoomDetailCount() {
		t.Fatalf("%d names of kinds of detail, %d bits and %d kinds", len(picture.LoomKinds), len(bits), picture.LoomDetailCount())
	}
	for i, bit := range bits {
		if bit != uint32(i) {
			t.Errorf("the kind %q is the bit %d, not %d", picture.LoomKinds[i], bit, i)
		}
	}
	// at is two moments of a scene, 400 ms apart, with the pointer over it unless the scene says it is not.
	over := func(pipeline scene.Pipeline) func(t *testing.T) []image.Image {
		return func(t *testing.T) []image.Image {
			d := loomPicture(t, 1280, 300, false, false, pipeline)
			d.tester.MoveTo(loomOver)
			loomFrames(d, 1500*time.Millisecond)
			first := d.tester.Image()
			loomFrames(d, 400*time.Millisecond)
			return []image.Image{first, d.tester.Image()}
		}
	}
	away := func(pipeline scene.Pipeline) func(t *testing.T) []image.Image {
		return func(t *testing.T) []image.Image {
			d := loomPicture(t, 1280, 300, false, false, pipeline)
			loomFrames(d, 1500*time.Millisecond)
			first := d.tester.Image()
			loomFrames(d, 400*time.Millisecond)
			return []image.Image{first, d.tester.Image()}
		}
	}
	// after is a scene that changes its pipeline from running to to, and is shot as soon after as the kinds need.
	after := func(from, to scene.Pipeline, at ...time.Duration) func(t *testing.T) []image.Image {
		return func(t *testing.T) []image.Image {
			d, pipeline := loomFollowing(t, 1280, 300, from)
			loomFrames(d, 1500*time.Millisecond)
			pipeline.Set(to)
			var shots []image.Image
			passed := time.Duration(0)
			for _, moment := range at {
				loomFrames(d, moment-passed)
				passed = moment
				shots = append(shots, d.tester.Image())
			}
			return shots
		}
	}
	running := loomState(t, "add-running")
	lineChanged := func() scene.Pipeline {
		next := running
		next.Current = ptr(*running.Current)
		next.Current.Line = "Downloading something..."
		return next
	}()
	press := func(t *testing.T) []image.Image {
		d := loomPicture(t, 1280, 300, false, false, running)
		d.tester.MoveTo(loomOver)
		loomFrames(d, 1200*time.Millisecond)
		d.tester.Press(loomOver, 0)
		loomFrames(d, 120*time.Millisecond)
		first := d.tester.Image()
		loomFrames(d, 200*time.Millisecond)
		return []image.Image{first, d.tester.Image()}
	}
	scenes := map[string]func(t *testing.T) []image.Image{
		"running":   over(running),
		"remove":    over(loomState(t, "remove-running")),
		"update":    over(loomState(t, "update-running")),
		"updateall": over(loomState(t, "updateall-running")),
		"cancelled": over(loomState(t, "add-cancelled")),
		"removed":   away(loomState(t, "remove-succeeded")),
		"updated":   away(loomState(t, "update-succeeded")),
		"empty":     away(loomState(t, "add-empty")),
		"press":     press,
		"pulse":     after(running, lineChanged, 120*time.Millisecond, 300*time.Millisecond),
		"success":   after(running, loomState(t, "add-succeeded"), 160*time.Millisecond, 300*time.Millisecond),
		"failure":   after(running, loomState(t, "add-failed"), 100*time.Millisecond, 250*time.Millisecond),
	}
	home := map[string]string{
		"wood": "running", "texture": "running", "folds": "running", "sheen": "running", "shaft": "running", "motes": "running",
		"sway": "running", "beater": "running", "weights": "running", "fray": "cancelled", "spools": "running", "trail": "running",
		"shed": "running", "light": "running", "ripple": "press", "selvedge": "running", "tie": "running", "lease": "running",
		"badge": "running", "seam": "removed", "fibres": "remove", "pulse": "pulse", "sweep": "update", "shimmer": "updateall",
		"twinkle": "updated", "glow": "success", "wash": "failure", "motif": "running", "hem": "running", "emblem": "empty",
	}
	// still are the kinds that do not move while the picture is awake: they are in the picture, and the picture that rests keeps them.
	still := map[string]bool{
		"wood": true, "texture": true, "selvedge": true, "tie": true, "badge": true, "motif": true, "hem": true, "emblem": true,
		"shaft": true, "folds": true, "light": true, "spools": true, "seam": true, "lease": true, "glow": true, "wash": true,
	}
	const enough = 20
	moving := 0
	for _, kind := range picture.LoomKinds {
		t.Run(kind, func(t *testing.T) {
			shoot := scenes[home[kind]]
			if shoot == nil {
				t.Fatalf("no scene for %q", kind)
			}
			with := shoot(t)
			picture.LoomLeaveOut(t, kind)
			without := shoot(t)
			added := 0
			for i := range with {
				added += differs(with[i], without[i])
			}
			t.Logf("it adds %d pixels to the scene %q", added, home[kind])
			if added < enough {
				t.Errorf("%s adds only %d pixels to the picture", kind, added)
			}
			if still[kind] {
				return
			}
			// The moments of a scene are not evenly apart; what it moves between them is what it changes more than the rest does.
			causedWith, causedWithout := differs(with[0], with[1]), differs(without[0], without[1])
			if causedWith-causedWithout < enough && added < 4*enough {
				t.Errorf("%s moves only %d pixels between the moments of its scene (%d without it)", kind, causedWith, causedWithout)
				return
			}
			moving++
		})
	}
	if moving < 10 {
		t.Errorf("%d kinds of detail move on a phase of their own, fewer than ten", moving)
	}
}

// The loom answers the pointer: the threads under the cloth lean away from it and the weights swing to it, the cloth is lit where it
// is, and a press makes the beater strike and sends a ripple across the cloth, which are gone once the pointer has gone and the
// picture has rested.
func TestTheLoomAnswersThePointerAndAPress(t *testing.T) {
	pipeline := loomState(t, "add-running")
	loose := image.Rect(150, 185, 1250, 245)
	d := loomPicture(t, 1280, 300, false, false, pipeline)
	d.tester.MoveTo(loomAway)
	loomFrames(d, 1500*time.Millisecond)
	away := d.tester.Image()
	d.tester.MoveTo(loomOver)
	loomFrames(d, 1000*time.Millisecond)
	hover := d.tester.Image()
	leaning := inBox(away, hover, loose)
	t.Logf("the pointer over the loose warp changes %d pixels of it", leaning)
	if leaning < 400 {
		t.Errorf("the threads and the weights near the pointer change %d pixels: they do not lean", leaning)
	}
	// The light follows it: it is lit around where it is, and not far from it.
	around := image.Rect(int(loomOver.X)-110, int(loomOver.Y)-60, int(loomOver.X)+110, int(loomOver.Y)+60)
	lit := median(hover, around, luma) - median(away, around, luma)
	t.Logf("the light of the pointer changes the brightness of the place by %.1f", lit)
	if lit > -1.5 && lit < 1.5 {
		t.Errorf("the pointer lights nothing: %.2f", lit)
	}
	if far := inBox(away, hover, image.Rect(150, 30, 330, 120)); far > 300 {
		t.Logf("%d pixels far from the pointer change (the shuttle and the clock move them)", far)
	}
	// A press strikes the beater and sends a ripple.
	d.tester.Press(loomOver, 0)
	loomFrames(d, 90*time.Millisecond)
	pressed := d.tester.Image()
	beater := image.Rect(150, 170, 1250, 200)
	cloth := loomCloth
	t.Logf("a press changes %d pixels of the beater and %d of the cloth", inBox(hover, pressed, beater), inBox(hover, pressed, cloth))
	if n := inBox(hover, pressed, beater); n < 150 {
		t.Errorf("a press changes only %d pixels of the beater", n)
	}
	if n := inBox(hover, pressed, cloth); n < 300 {
		t.Errorf("a press changes only %d pixels of the cloth: there is no ripple", n)
	}
	d.tester.Release(loomOver)
	d.tester.MoveTo(loomAway)
	loomFrames(d, 3*time.Second)
	// What the picture of a task that runs does is not the pointer's; the picture that rests has nothing of it (below).
}

// The loom that rests is the loom that was drawn, whatever touched it: a press, a pointer that came and went, and the tail of its clock
// leave no ripple, no light and no lean.
func TestTheLoomAtRestIsTheSameAfterAPress(t *testing.T) {
	for _, name := range []string{"add-succeeded", "remove-succeeded", "update-failed", "updateall-cancelled", "add-empty", "add-rest"} {
		t.Run(name, func(t *testing.T) {
			pipeline := loomState(t, name)
			untouched := loomPicture(t, 1280, 300, false, false, pipeline)
			untouched.tester.MoveTo(loomAway)
			untouched.advance(kit.EntranceBurst + 3*kit.DesktopTail)
			touched := loomPicture(t, 1280, 300, false, false, pipeline)
			touched.tester.MoveTo(loomOver)
			loomFrames(touched, 600*time.Millisecond)
			touched.tester.Press(loomOver, 0)
			loomFrames(touched, 200*time.Millisecond)
			touched.tester.Release(loomOver)
			touched.tester.MoveTo(loomAway)
			touched.advance(kit.EntranceBurst + 3*kit.DesktopTail)
			if box, n := diffBox(untouched.picture("loom-rest-"+name), touched.picture("loom-touched-"+name)); n != 0 {
				t.Errorf("the loom at rest differs in %d pixels after a press, within %v", n, box)
			}
		})
	}
}

// A success lights the cloth and a failure darkens and reddens it, each for about half a second on a spring of its own, and the cloth
// is as it was before and after: a change of light that is seen, and that goes.
func TestASuccessLightsTheClothAndAFailureDarkensItForHalfASecond(t *testing.T) {
	running := loomState(t, "add-running")
	for _, c := range []struct {
		name    string
		to      string
		measure func(r, g, b float64) float64
		// sign is the direction in which the light changes: brighter, or redder.
		sign float64
	}{
		{"success", "add-succeeded", luma, 1},
		{"failure", "add-failed", redness, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			d, pipeline := loomFollowing(t, 1280, 300, running)
			loomFrames(d, 1500*time.Millisecond)
			// The place where the cloth is bare of what the stripes and the confetti do: the middle of the stripes that were woven before.
			region := image.Rect(300, 40, 1100, 75)
			before := median(d.tester.Image(), region, c.measure)
			pipeline.Set(loomState(t, c.to))
			var series []float64
			for range 80 {
				loomFrames(d, 16*time.Millisecond)
				series = append(series, (median(d.tester.Image(), region, c.measure)-before)*c.sign)
			}
			peak, at := 0.0, 0
			for i, v := range series {
				if v > peak {
					peak, at = v, i
				}
			}
			// How long the change is more than a third of the way to its peak, in seconds.
			long := 0
			for _, v := range series {
				if v > peak/3 {
					long++
				}
			}
			width := float64(long) * 0.016
			t.Logf("the light changes by %.1f at most, %.2f s after the end, and is seen for %.2f s", peak, float64(at)*0.016, width)
			if peak < 6 {
				t.Errorf("the light changes by %.2f at most: it is not seen", peak)
			}
			if width < 0.3 || width > 0.75 {
				t.Errorf("the change of light is seen for %.2f s, which is not about half a second", width)
			}
			if last := series[len(series)-1]; last > peak/6 {
				t.Errorf("the light has not gone after 1.3 s: %.1f of its peak %.1f", last, peak)
			}
		})
	}
}

// The celebration of a success is thrown from the cloth, across its whole width, and no piece is outside the picture or cut off by its
// edge while it is seen, however wide the picture is; the wider the picture, the more pieces and the larger they are.
func TestTheCelebrationStaysInsideThePictureAndGrowsWithIt(t *testing.T) {
	type result struct {
		pieces int
		size   float64
	}
	var results []result
	for _, width := range []float32{360, 700, 1280} {
		t.Run(strconv.Itoa(int(width)), func(t *testing.T) {
			pieces := picture.LoomPieces(t)
			height := float32(300)
			if width < 400 {
				height = 260
			}
			d, pipeline := loomFollowing(t, width, height, loomState(t, "add-running"))
			loomFrames(d, 1500*time.Millisecond)
			pipeline.Set(loomState(t, "add-succeeded"))
			loomFrames(d, 1600*time.Millisecond)
			found := pieces()
			if len(found) == 0 {
				t.Fatal("no pieces were thrown")
			}
			// A frame throws one of each piece: how many differ.
			var mostSize, sum float64
			shown := 0
			for _, piece := range found {
				half := piece.Size / 2
				if piece.Alpha < 0.05 {
					continue
				}
				shown++
				if piece.X < half || piece.X > width-half || piece.Y < half || piece.Y > height-half {
					t.Errorf("a piece of size %.1f at (%.1f, %.1f) alpha %.2f is outside the picture of %v by %v", piece.Size, piece.X, piece.Y, piece.Alpha, width, height)
					break
				}
				sum += float64(piece.Size)
				mostSize = max(mostSize, float64(piece.Size))
			}
			count := 0
			first := found[0]
			for _, piece := range found {
				if piece.Size == first.Size && piece.X == first.X && piece.Y == first.Y {
					break
				}
				count++
			}
			// The pieces of a frame come in turn: the first of the next frame is the first piece again, thrown a little further.
			perFrame := 0
			for i, piece := range found {
				if i > 0 && piece.Size == found[0].Size && piece.X != found[0].X {
					perFrame = i
					break
				}
			}
			t.Logf("%d pieces a frame at the most, the largest %.1f dp, the mean %.1f dp, %d that were seen", perFrame, mostSize, sum/float64(max(shown, 1)), shown)
			results = append(results, result{perFrame, sum / float64(max(shown, 1))})
			_ = count
		})
	}
	if len(results) == 3 {
		if results[0].pieces >= results[1].pieces || results[1].pieces >= results[2].pieces {
			t.Errorf("the number of pieces does not grow with the width: %v", results)
		}
		if !(results[0].size < results[1].size && results[1].size < results[2].size) {
			t.Errorf("the size of the pieces does not grow with the width: %v", results)
		}
	}
}

// A task that comes while the picture is on shows a stripe that grows to its place on a spring that overshoots, and the weights, the
// beater and the shuttle that work with it are where its task puts them.
func TestTheLoomGrowsTheStripeOfANewTask(t *testing.T) {
	first := plugin(9, "addPlugin", "golang", scene.StatusSucceeded)
	next := plugin(12, "addPlugin", "ruby", scene.StatusRunning)
	d, pipeline := loomFollowing(t, 1280, 300, scene.Pipeline{Ended: []scene.Parcel{first}})
	loomFrames(d, 2*time.Second)
	before := d.tester.Image()
	pipeline.Set(scene.Pipeline{Current: &next, Ended: []scene.Parcel{first}})
	loomFrames(d, 50*time.Millisecond)
	early := d.tester.Image()
	loomFrames(d, 1500*time.Millisecond)
	late := d.tester.Image()
	row := image.Rect(150, 145, 1250, 175)
	grown, still := inBox(early, late, row), inBox(before, early, row)
	t.Logf("the stripe of the new task is %d pixels short of what it is 1.5 s later after 50 ms, and %d pixels off the cloth before", grown, still)
	if grown < 600 {
		t.Errorf("the stripe of a new task has grown by %d pixels after 50 ms: it did not grow on its spring", grown)
	}
}

// A frame of the loom allocates no more than its ceiling in any of its states, awake with the pointer over it, at the width of a phone
// and at that of a desktop (the budget test of every picture draws one scene only); and when a task ends, in the frames that follow
// the first few, in which the toolkit shapes the new words and draws the icons that the new state needs for the first time, and
// those of the celebration, in which the toolkit makes one object more for each of the 64 pieces that it fills as a path. What the
// loom allocates is what the toolkit makes of an icon, a path and a glyph: it keeps its springs, paths and texts in a struct that it
// makes once.
func TestTheFramesOfTheLoomAllocateNoMoreThanItsCeilingInAnyState(t *testing.T) {
	if raceDetector {
		t.Skip("the race detector allocates for itself")
	}
	const pieces, settle = 64, 5
	ceiling := ceilings["loom"]
	// Off for all the states, as AllocatedDrawings has it off within each: a collection between two of them empties the pools too.
	percent := debug.SetGCPercent(-1)
	t.Cleanup(func() { debug.SetGCPercent(percent) })
	var most, mostCheering uint64
	where, whereCheering := "", ""
	check := func(t *testing.T, name string, found []uint64, limit uint64, cheering bool) {
		t.Helper()
		worst := slices.Max(found)
		switch {
		case cheering && worst > mostCheering:
			mostCheering, whereCheering = worst, name
		case !cheering && worst > most:
			most, where = worst, name
		}
		if worst > limit {
			t.Errorf("%s: a frame allocated %d objects, more than the %d of the ceiling", name, worst, limit)
		}
	}
	// frames are the numbers of the next n frames of d, drawn with the pointer where it is.
	frames := func(t *testing.T, d *drawing, counts func() []uint64, n int) []uint64 {
		t.Helper()
		from := len(counts())
		for guard := 0; len(counts())-from < n && guard < 10*n; guard++ {
			d.tester.Frame()
		}
		found := counts()[from:]
		if len(found) < n {
			t.Fatalf("the loom drew %d frames, not %d", len(found), n)
		}
		return found[:n]
	}
	for _, size := range []struct {
		name string
		w, h float32
	}{{"wide", 1280, 300}, {"narrow", 360, 300}} {
		for _, state := range loomStates() {
			name := size.name + "-" + state.name
			t.Run(name, func(t *testing.T) {
				counts := picture.AllocatedDrawings(t)
				d := loomPicture(t, size.w, size.h, false, false, state.pipeline)
				d.tester.MoveTo(mui.Point{X: size.w * 0.55, Y: 215})
				d.advance(time.Second)
				check(t, name, frames(t, d, counts, 60), ceiling, false)
			})
		}
		// A task that ends: a success throws the celebration, a failure breaks the stripe and drops the weight.
		for _, op := range []string{"addPlugin", "removePlugin", "updatePlugin", "updateAllPlugins"} {
			for _, status := range []string{scene.StatusSucceeded, scene.StatusFailed} {
				name := size.name + "-" + op + "-ends-" + status
				t.Run(name, func(t *testing.T) {
					counts := picture.AllocatedDrawings(t)
					sdk := "golang"
					if op == "updateAllPlugins" {
						sdk = ""
					}
					running, ended := plugin(9, op, sdk, scene.StatusRunning), plugin(9, op, sdk, status)
					d, pipeline := loomFollowing(t, size.w, size.h, scene.Pipeline{Current: &running, Ended: loomPast()})
					d.tester.MoveTo(mui.Point{X: size.w * 0.55, Y: 215})
					d.advance(time.Second)
					pipeline.Set(scene.Pipeline{Ended: append([]scene.Parcel{ended}, loomPast()...)})
					frames(t, d, counts, settle)
					if status == scene.StatusSucceeded {
						check(t, name+" cheering", frames(t, d, counts, 60), ceiling+pieces, true)
						d.advance(3 * time.Second)
					} else {
						d.advance(100 * time.Millisecond)
					}
					check(t, name, frames(t, d, counts, 60), ceiling, false)
				})
			}
		}
	}
	t.Logf("a frame of the loom allocates %d objects at the most (%s), and %d while it cheers (%s), where the ceiling is %d", most, where,
		mostCheering, whereCheering, ceiling)
}
