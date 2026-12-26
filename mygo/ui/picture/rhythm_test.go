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

// The rhythm in a window (docs/en/dev/design-system.md#awake-on-touch): the stage of the removal of a version, where a piece of music
// plays and ends. It is a composition that is finished and alive at rest, which depends on how the removal ended and on nothing that
// touched it; each status of the removal reads at a glance; the picture draws what the application knows of the removal and nothing
// that it does not, and none of the many small details that it has is for nothing; the pointer leans, lights and presses it; the end
// of the piece is played within the tail of the clock; and with less motion nothing moves. What needs no window (the numbers that it
// moves by, its springs, hits, memory and notes) is held in rhythm_internal_test.go, and its cost in rhythm_budget_test.go.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"image"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/picture"
)

// rhythmWidth is how wide the window of these tests is, which is the width of the window of a person's desktop, and the picture is
// rhythmPicture dp high at its top.
const rhythmWidth = 1280

// rhythmWindow is a window with the picture of the rhythm at its top, which follows the pipeline that the test sets.
type rhythmWindow struct {
	*drawing
	pipeline *mui.Signal[scene.Pipeline]
	drawn    *atomic.Int64
	// box is where the picture is.
	box mui.Rect
}

// showRhythm shows the rhythm of pipeline in a window rhythmWidth dp wide, as the spec of a host makes it (modeSpec). A press on the
// picture clicks, as the picture of the overview does.
func showRhythm(t *testing.T, pipeline scene.Pipeline, reduced bool) *rhythmWindow {
	t.Helper()
	return showRhythmOf(t, rhythmWidth, pipeline, false, reduced, func(p scene.Pipeline) picture.ActivitySpec { return modeSpec(picture.ModeRhythm, p) })
}

// showRhythmOf is showRhythm in a window of width dp, light or dark, with the spec that spec makes of the pipeline.
func showRhythmOf(t *testing.T, width float32, pipeline scene.Pipeline, dark, reduced bool, spec func(scene.Pipeline) picture.ActivitySpec) *rhythmWindow {
	t.Helper()
	w := &rhythmWindow{pipeline: mui.NewSignalFunc(pipeline, nil), drawn: picture.Drawings(t)}
	w.drawing = draw(t, width, rhythmPicture+120, dark, reduced, func(k kit.Ctx) {
		picture.Activity(k, func() picture.ActivitySpec {
			s := spec(w.pipeline.Get())
			s.OnClick = func() {}
			return s
		})
	})
	for _, n := range w.env.Reg.Snapshot(w.tester.Frame) {
		if n.Role == kit.RoleButton {
			w.box = n.Rect
		}
	}
	if w.box.W == 0 {
		t.Fatal("the picture is not in the window")
	}
	return w
}

// stage is where the parts of the stage stand in the picture, in dp from the top left corner of the picture.
func (w *rhythmWindow) stage() picture.RhythmStage { return picture.RhythmStageOf(w.box.W, w.box.H, 1) }

// at is the point of the window that is dx and dy dp from the top left corner of the picture.
func (w *rhythmWindow) at(dx, dy float32) mui.Point {
	return mui.Point{X: w.box.X + dx, Y: w.box.Y + dy}
}

// pad is the middle of pad i.
func (w *rhythmWindow) pad(i int) mui.Point {
	r := w.stage().Pads[i]
	return w.at(r.X+r.W/2, r.Y+r.H/2)
}

// see puts the pointer at dx and dy dp from the top left corner of the picture, and tells the picture where it is.
func (w *rhythmWindow) see(dx, dy float32) {
	w.tester.MoveTo(w.at(dx, dy))
	picture.SeePointer(dx, dy)
}

// rest lets the picture come to rest, with the entrance and everything that it set going over.
func (w *rhythmWindow) rest() { w.elapse(2 * (kit.EntranceBurst + kit.DesktopTail)) }

// region is the rectangle of the window of the rectangle r of the picture.
func (w *rhythmWindow) region(r mui.Rect) image.Rectangle {
	return image.Rect(int(w.box.X+r.X), int(w.box.Y+r.Y), int(w.box.X+r.X+r.W), int(w.box.Y+r.Y+r.H))
}

// whole is the rectangle of the window that the picture is.
func (w *rhythmWindow) whole() image.Rectangle { return w.region(mui.Rect{W: w.box.W, H: w.box.H}) }

// rhythmDiffers counts the pixels of box in which a and b differ.
func rhythmDiffers(a, b image.Image, box image.Rectangle) int {
	count := 0
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			r1, g1, b1, _ := a.At(x, y).RGBA()
			r2, g2, b2, _ := b.At(x, y).RGBA()
			if r1 != r2 || g1 != g2 || b1 != b2 {
				count++
			}
		}
	}
	return count
}

// rhythmWaiting is nothing that is removed, and two removals that wait.
func rhythmWaiting() scene.Pipeline { return scene.Pipeline{Queue: history().Queue} }

// rhythmEnded are the states at which a removal rests, by name.
func rhythmEnded() map[string]scene.Pipeline {
	return map[string]scene.Pipeline{
		"done": *removals(scene.StatusSucceeded), "failed": *removals(scene.StatusFailed), "cancelled": *removals(scene.StatusCancelled), "waiting": rhythmWaiting(),
	}
}

// What the picture shows at rest does not depend on what touched it, nor on how it came to be at rest: the pointer that was over it, the
// press on it, the entrance, a removal that ran before and the notes, the last chord, the stutter and the sparks that it ended with leave
// nothing of themselves. It is the same picture each time, which only the state of the removal makes.
func TestTheRhythmAtRestIsTheSameWhateverTouchedItAndHoweverItCameThere(t *testing.T) {
	for name, pipeline := range rhythmEnded() {
		t.Run(name, func(t *testing.T) {
			quiet := showRhythm(t, pipeline, false)
			quiet.rest()
			want := quiet.picture("rhythm-rest-quiet-" + name)
			touched := showRhythm(t, pipeline, false)
			touched.elapse(time.Second)
			g := touched.stage()
			touched.see(g.Pads[1].X+g.Pads[1].W/2, g.Pads[1].Y)
			touched.elapse(700 * time.Millisecond)
			touched.tester.Press(touched.pad(1), 0)
			touched.elapse(300 * time.Millisecond)
			touched.tester.Release(touched.pad(1))
			touched.elapse(2 * time.Second)
			touched.tester.MoveTo(mui.Point{X: -10, Y: -10})
			touched.rest()
			if n := differs(want, touched.picture("rhythm-rest-touched-"+name)); n != 0 {
				t.Errorf("%d pixels of the picture at rest depend on what touched it", n)
			}
			// A removal that ran and ended: its notes rise on, its last chord, its stutter or its pause play, and then it is that picture.
			if name == "waiting" {
				return
			}
			ran := showRhythm(t, history(), false)
			ran.elapse(3 * time.Second)
			ran.see(300, 120)
			ran.elapse(500 * time.Millisecond)
			ran.pipeline.Set(pipeline)
			ran.tester.Frame()
			ran.elapse(400 * time.Millisecond)
			ran.tester.MoveTo(mui.Point{X: -10, Y: -10})
			ran.rest()
			if n := differs(want, ran.picture("rhythm-rest-ran-"+name)); n != 0 {
				t.Errorf("%d pixels of the picture at rest depend on the removal that ran before it", n)
			}
		})
	}
}

// Each status reads at a glance: the removal that runs, the one that ended well, the one that failed, the one that was cancelled and
// what waits are pictures of their own, which differ in far more than a glow or a letter, and the one that failed is red where the others
// are not.
func TestTheStatesOfTheRhythmReadAtAGlance(t *testing.T) {
	images := map[string]image.Image{}
	var box image.Rectangle
	for name, pipeline := range rhythmEnded() {
		w := showRhythm(t, pipeline, false)
		w.rest()
		images[name] = w.picture("rhythm-glance-" + name)
		box = w.whole()
	}
	running := showRhythm(t, history(), false)
	running.elapse(2500 * time.Millisecond)
	images["running"] = running.picture("rhythm-glance-running")
	names := []string{"running", "done", "failed", "cancelled", "waiting"}
	for i, a := range names {
		for _, b := range names[i+1:] {
			// A hundredth of the picture: far more than a glow or a letter.
			n, least := rhythmDiffers(images[a], images[b], box), box.Dx()*box.Dy()/100
			t.Logf("%s and %s differ in %d pixels of %d (at least %d)", a, b, n, box.Dx()*box.Dy(), least)
			if n < least {
				t.Errorf("%s and %s differ in only %d pixels, which is under %d", a, b, n, least)
			}
		}
	}
	// Red is a pixel whose red is far above its green and blue (a warm surface is not).
	red := func(img image.Image) int {
		count := 0
		for y := box.Min.Y; y < box.Max.Y; y++ {
			for x := box.Min.X; x < box.Max.X; x++ {
				r, g, b, _ := img.At(x, y).RGBA()
				if r > g+0x3800 && r > b+0x3800 {
					count++
				}
			}
		}
		return count
	}
	failed, others := red(images["failed"]), max(red(images["running"]), red(images["done"]), red(images["cancelled"]), red(images["waiting"]))
	t.Logf("red pixels: failed %d, running %d, done %d, cancelled %d, waiting %d", failed, red(images["running"]), red(images["done"]), red(images["cancelled"]), red(images["waiting"]))
	// The other removals that ended stand beside the one that plays, and one of them failed: the red of the removal that failed is on
	// top of what they have.
	if failed < 2000 || failed < 2*others {
		t.Errorf("the removal that failed has %d red pixels, the others at most %d", failed, others)
	}
}

// The end of the piece is played, and is not the same picture at every moment: the last chord of a removal that ended well, the stutter of
// one that failed and the pause of one that was cancelled each have a beginning, a middle and a rest, which differ.
func TestTheEndOfThePieceIsPlayedAndIsNotOneMoment(t *testing.T) {
	for _, status := range []string{scene.StatusSucceeded, scene.StatusFailed, scene.StatusCancelled} {
		t.Run(status, func(t *testing.T) {
			shots := map[string]image.Image{}
			var box image.Rectangle
			for _, at := range []time.Duration{100 * time.Millisecond, 350 * time.Millisecond, 700 * time.Millisecond, 1200 * time.Millisecond, 6 * time.Second} {
				w := showRhythm(t, history(), false)
				w.elapse(2500 * time.Millisecond)
				w.pipeline.Set(*removals(status))
				w.tester.Frame()
				w.elapse(at)
				shots[at.String()] = w.picture("rhythm-end-" + status + "-" + at.String())
				box = w.whole()
			}
			rest := shots["6s"]
			var last int
			for _, at := range []string{"100ms", "350ms", "700ms", "1.2s"} {
				n := rhythmDiffers(shots[at], rest, box)
				t.Logf("%s: %s after the end differs from the rest in %d pixels", status, at, n)
				if n < 600 {
					t.Errorf("%s: %s after the end the picture is already at rest: %d pixels differ", status, at, n)
				}
				last = n
			}
			// The motion of the end is over within the tail: what is left at 1.2 s is much less than what the end began with.
			first := rhythmDiffers(shots["100ms"], rest, box)
			if last > first/2 {
				t.Errorf("%s: the end has gone %d pixels of %d from where it rests after 1.2 s", status, last, first)
			}
			for _, pair := range [][2]string{{"100ms", "350ms"}, {"350ms", "700ms"}, {"700ms", "1.2s"}} {
				if n := rhythmDiffers(shots[pair[0]], shots[pair[1]], box); n < 400 {
					t.Errorf("%s: the picture at %s and at %s is the same but for %d pixels", status, pair[0], pair[1], n)
				}
			}
		})
	}
}

// A removal that waits plays no music: with the picture awake, its stage murmurs where that of a removal that runs dances. The bars at
// the far end of the stage, where no lane stands, move between two moments, though far less for the removal that waits than for the one
// that runs.
func TestAStageThatWaitsMurmursWhereAStageThatRunsDances(t *testing.T) {
	moved := func(name string, pipeline scene.Pipeline) int {
		// The entrance holds the energy at full from 0.3 s to 1.15 s, so that the two moments differ in the dance and not in the tint
		// that the energy gives to the bars as it eases off.
		w := showRhythm(t, pipeline, false)
		w.elapse(700 * time.Millisecond)
		before := w.picture("rhythm-murmur-" + name + "-a")
		w.elapse(300 * time.Millisecond)
		after := w.picture("rhythm-murmur-" + name + "-b")
		g := w.stage()
		// No lane stands over the bars to the right of the cards that wait, and the speaker is beyond them.
		far := w.region(mui.Rect{X: g.Main.X + g.Main.W + 2*(g.CardW+g.Gap) + 30, Y: g.Head, W: g.Speaker * 1.8, H: g.High})
		if far.Dx() < 60 {
			t.Fatalf("the part of the stage that is looked at is %d dp wide", far.Dx())
		}
		return rhythmDiffers(before, after, far)
	}
	runs, waits := moved("runs", history()), moved("waits", rhythmWaiting())
	t.Logf("the bars at the far end move in %d pixels for a removal that runs and in %d for one that waits", runs, waits)
	if waits == 0 {
		t.Error("the stage of a removal that waits does not move at all while the picture is awake")
	}
	if waits*10 > runs*7 {
		t.Errorf("the stage of a removal that waits moves in %d pixels, which is not far less than the %d of one that runs", waits, runs)
	}
}

// The end is over within the tail of the clock, where the picture is what it is at rest, whatever it is that ended.
func TestTheEndOfThePieceIsOverWithinTheTail(t *testing.T) {
	for _, status := range []string{scene.StatusSucceeded, scene.StatusFailed, scene.StatusCancelled} {
		t.Run(status, func(t *testing.T) {
			at := func(after time.Duration) (image.Image, image.Rectangle) {
				w := showRhythm(t, history(), false)
				w.elapse(2500 * time.Millisecond)
				w.pipeline.Set(*removals(status))
				w.tester.Frame()
				w.elapse(after)
				return w.picture("rhythm-over-" + status + "-" + after.String()), w.whole()
			}
			rest, box := at(8 * time.Second)
			// The clock is awake for a grace and the tail after the end, and its energy is gone a little after: at 2.4 s nothing moves.
			late, _ := at(2400 * time.Millisecond)
			n := rhythmDiffers(late, rest, box)
			t.Logf("%s: %d pixels differ 2.4 s after the end", status, n)
			if n > 120 {
				t.Errorf("%s: %d pixels differ 2.4 s after the end from the picture at rest", status, n)
			}
		})
	}
}

// The picture draws what the application knows of the removals, and nothing that it does not: where a plugin, a version, how it stands, the
// last line or the error of a removal differ the picture differs, and where only what the picture does not draw differs (the task, the
// environment, the target, the scope, the stage, the progress, an error of a removal that did not fail, or what a removal that is not
// the one that plays said last) it is the same picture, pixel for pixel.
func TestTheRhythmDrawsWhatTheParcelSaidAndNothingThatItDidNot(t *testing.T) {
	base := func() scene.Pipeline {
		main := scene.Parcel{Task: 21, Environment: "local", Sdk: "maven", Version: "3.9.9", Operation: "uninstall", Status: scene.StatusSucceeded, Line: "Uninstalled maven@3.9.9 successfully!"}
		failed := scene.Parcel{Task: 20, Environment: "local", Sdk: "golang", Version: "1.24.0", Operation: "uninstall", Status: scene.StatusFailed, Error: "golang@1.24.0 is not installed"}
		waits := scene.Parcel{Task: 22, Environment: "local", Sdk: "nodejs", Version: "22.1.0", Operation: "uninstall", Status: scene.StatusQueued}
		return scene.Pipeline{Queue: []scene.Parcel{waits}, Ended: []scene.Parcel{main, failed}}
	}
	// The spec is that of the family as a host makes it, which does not clear the stage and the progress as modeSpec does.
	spec := func(p scene.Pipeline) picture.ActivitySpec {
		s := familySpec(scene.FamilyUninstall, p)
		s.Mode = picture.ModeRhythm
		return s
	}
	shown := func(mutate func(p *scene.Pipeline)) (image.Image, image.Rectangle) {
		p := base()
		if mutate != nil {
			mutate(&p)
		}
		w := showRhythmOf(t, rhythmWidth, p, false, false, spec)
		w.rest()
		return w.picture("rhythm-honest"), w.whole()
	}
	want, box := shown(nil)
	progress := 0.5
	drawn := map[string]func(p *scene.Pipeline){
		"the plugin of the removal that plays": func(p *scene.Pipeline) { p.Ended[0].Sdk = "ruby" },
		"its version":                          func(p *scene.Pipeline) { p.Ended[0].Version = "3.9.10" },
		"how it stands":                        func(p *scene.Pipeline) { p.Ended[0].Status = scene.StatusCancelled },
		"the last line that vfox said":         func(p *scene.Pipeline) { p.Ended[0].Line = "Uninstalled" },
		"the plugin of a removal that ended":   func(p *scene.Pipeline) { p.Ended[1].Sdk = "ruby" },
		"the version of a removal that ended":  func(p *scene.Pipeline) { p.Ended[1].Version = "1.24.1" },
		"how a removal that ended stands":      func(p *scene.Pipeline) { p.Ended[1].Status = scene.StatusSucceeded },
		"the plugin of a removal that waits":   func(p *scene.Pipeline) { p.Queue[0].Sdk = "python" },
		"the version of a removal that waits":  func(p *scene.Pipeline) { p.Queue[0].Version = "22.1.1" },
		"a second removal that waits": func(p *scene.Pipeline) {
			p.Queue = append(p.Queue, scene.Parcel{Task: 23, Sdk: "rust", Version: "1.80", Status: scene.StatusQueued})
		},
		"a removal that ended earlier": func(p *scene.Pipeline) {
			p.Ended = append(p.Ended, scene.Parcel{Task: 19, Sdk: "zig", Version: "0.13", Status: scene.StatusSucceeded})
		},
		"what vfox said of a failure (it failed)": func(p *scene.Pipeline) {
			p.Ended[0].Status, p.Ended[0].Error = scene.StatusFailed, "maven@3.9.9 is not installed"
		},
		"that the removal that plays runs": func(p *scene.Pipeline) { p.Current = &p.Ended[0]; p.Current.Status = scene.StatusRunning },
	}
	for _, name := range slices.Sorted(maps.Keys(drawn)) {
		got, _ := shown(drawn[name])
		n := rhythmDiffers(want, got, box)
		t.Logf("%s: %d pixels differ", name, n)
		if n < 20 {
			t.Errorf("the picture does not draw %s: %d pixels differ", name, n)
		}
	}
	undrawn := map[string]func(p *scene.Pipeline){
		"the task":        func(p *scene.Pipeline) { p.Ended[0].Task, p.Ended[1].Task, p.Queue[0].Task = 91, 92, 93 },
		"the environment": func(p *scene.Pipeline) { p.Ended[0].Environment, p.Queue[0].Environment = "wsl", "wsl" },
		"the target":      func(p *scene.Pipeline) { p.Ended[0].Target = "/data/sdks" },
		"the scope":       func(p *scene.Pipeline) { p.Ended[0].Scope = scene.ScopeGlobal },
		"the stage":       func(p *scene.Pipeline) { p.Ended[0].Stage, p.Ended[1].Stage = "downloading", "verifying" },
		"the progress":    func(p *scene.Pipeline) { p.Ended[0].Progress, p.Ended[1].Progress = &progress, &progress },
		"an error of a removal that did not fail": func(p *scene.Pipeline) { p.Ended[0].Error = "something that vfox did not say" },
		"what a removal that ended said last":     func(p *scene.Pipeline) { p.Ended[1].Line, p.Ended[1].Error = "another line", "another error" },
		"what a removal that waits said":          func(p *scene.Pipeline) { p.Queue[0].Line, p.Queue[0].Error = "waiting", "never" },
	}
	for _, name := range slices.Sorted(maps.Keys(undrawn)) {
		got, _ := shown(undrawn[name])
		if n := rhythmDiffers(want, got, box); n != 0 {
			t.Errorf("the picture draws %s, which it does not know: %d pixels differ", name, n)
		}
	}
	// And of a removal that failed, the error is drawn in the place of the line.
	failed := func(error string) image.Image {
		got, _ := shown(func(p *scene.Pipeline) { p.Ended[0].Status, p.Ended[0].Error = scene.StatusFailed, error })
		return got
	}
	if n := rhythmDiffers(failed("maven@3.9.9 is not installed"), failed("something else"), box); n < 20 {
		t.Errorf("the picture does not draw the error of a failure: %d pixels differ", n)
	}
}

// The picture says nothing in words of its own: every text that it writes is data (the plugin, the version, the line and the error), the
// words of the status or the chip of those that wait, which the host gives it. None is a literal of the picture: the check reads its
// source, as the words that a picture paints are not in what the window says of itself.
func TestTheRhythmWritesNoWordOfItsOwn(t *testing.T) {
	files, err := filepath.Glob("rhythm*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("the files of the rhythm are not found: %v", err)
	}
	// What writes a text: its first argument is the text.
	writes := map[string]bool{"label": true, "say": true, "mono": true, "span": true, "write": false, "fit": true, "text": true, "textWithin": true}
	checked := 0
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(parsed, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || !writes[sel.Sel.Name] {
				return true
			}
			checked++
			if lit, ok := call.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
				t.Errorf("%s writes the word %s of its own", file, lit.Value)
			}
			return true
		})
	}
	if checked < 8 {
		t.Errorf("only %d calls that write a text were found in %v", checked, files)
	}
	if _, err := os.Stat("rhythm.go"); err != nil {
		t.Error(err)
	}
}

// rhythmMoment is the picture of the window at a moment that shows one of the kinds of detail: a removal that runs for a while, one that
// ended and is at rest, or a press on a pad of one that runs.
func rhythmMoment(t *testing.T, name string) image.Image {
	t.Helper()
	w := showRhythm(t, history(), false)
	w.elapse(2500 * time.Millisecond)
	switch name {
	case "running":
	case "pressed":
		g := w.stage()
		w.see(g.Pads[1].X+g.Pads[1].W/2, g.Pads[1].Y)
		w.tester.Press(w.pad(1), 0)
		w.elapse(130 * time.Millisecond)
	case "done":
		w.pipeline.Set(*removals(scene.StatusSucceeded))
		w.tester.Frame()
		w.rest()
	default:
		t.Fatalf("there is no moment named %q", name)
	}
	return w.picture("rhythm-moment-" + name)
}

// Each of the kinds of detail that the picture has is drawn: with it left out, the picture of the moment that shows it is not the same.
// A detail that nothing shows would be work for nothing, and each is left out by itself, so that a detail that hides behind another
// cannot be taken for one that shows.
func TestEachDetailOfTheRhythmIsDrawnAndShowsWhenLeftOut(t *testing.T) {
	moments := map[string]string{
		"wash": "running", "afterglow": "done", "staff": "done", "skyline": "running", "caps": "running", "reflections": "running", "truss": "running",
		"beams": "running", "pools": "running", "curtains": "running", "speakers": "running", "cards": "running", "ladders": "running", "pads": "running",
		"lamps": "running", "conductor": "running", "baton": "running", "rest": "done", "notes": "running", "motes": "running", "sparks": "pressed",
		"footlights": "running", "leds": "running",
	}
	if got, want := slices.Sorted(maps.Keys(moments)), slices.Sorted(slices.Values(picture.RhythmKinds)); !slices.Equal(got, want) {
		t.Fatalf("the kinds of detail that are tested are %v, and the picture has %v", got, want)
	}
	if len(picture.RhythmKinds) < 10 {
		t.Fatalf("the picture has only %d kinds of detail", len(picture.RhythmKinds))
	}
	full := map[string]image.Image{}
	for _, moment := range []string{"running", "done", "pressed"} {
		full[moment] = rhythmMoment(t, moment)
	}
	box := image.Rect(0, 0, rhythmWidth, rhythmPicture)
	for _, kind := range picture.RhythmKinds {
		t.Run(kind, func(t *testing.T) {
			picture.RhythmLeaveOut(t, kind)
			left := rhythmMoment(t, moments[kind])
			n := rhythmDiffers(full[moments[kind]], left, box)
			t.Logf("without the %s (%s): %d pixels differ", kind, moments[kind], n)
			if n < 8 {
				t.Errorf("the picture is the same without its %s: %d pixels differ", kind, n)
			}
		})
	}
}

// The pointer leans the conductor toward it, lights the short lane that it is over, and lifts the bars near it: put over the first short
// lane at the left and over the first at the right, the conductor looks the other way, the short lane that it is over is lit and the
// other is not, and the bars stand higher where it is.
func TestThePointerLeansAndLightsTheRhythm(t *testing.T) {
	for _, name := range []string{"running", "cancelled"} {
		pipeline := history()
		if name == "cancelled" {
			pipeline = rhythmEnded()["cancelled"]
		}
		t.Run(name, func(t *testing.T) {
			seen := func(x, y float32) (image.Image, *rhythmWindow) {
				w := showRhythm(t, pipeline, false)
				w.rest()
				w.see(x, y)
				w.elapse(500 * time.Millisecond)
				return w.picture("rhythm-pointer"), w
			}
			g := picture.RhythmStageOf(rhythmWidth, rhythmPicture, 1)
			at := func(r mui.Rect) (float32, float32) { return r.X + r.W/2, r.Y + r.H/2 }
			lx, ly := at(g.CardRect0)
			rx, ry := at(g.CardRect1)
			left, w := seen(lx, ly)
			right, _ := seen(rx, ry)
			whole := w.whole()
			if n := rhythmDiffers(left, right, whole); n < whole.Dx()*whole.Dy()/2000 {
				t.Errorf("the picture is the same whether the pointer is at the left or at the right: %d pixels differ", n)
			}
			// The conductor looks the other way.
			c := mui.Rect{X: g.Conductor[0] - g.ConductorSize, Y: g.Conductor[1] - g.ConductorSize, W: 2 * g.ConductorSize, H: 2 * g.ConductorSize}
			n := rhythmDiffers(left, right, w.region(c))
			t.Logf("%s: the conductor differs in %d pixels", name, n)
			if n < 30 {
				t.Errorf("the conductor looks alike at the left and at the right: %d pixels differ", n)
			}
			// The short lane that the pointer is over lights, and the one at the other side, which it is far from, does not: the lane at the
			// left is lit where the pointer is over it, and is not where the pointer is at the right. A lane that the pointer is over is
			// lit in its rim, which is wider than its box by four.
			lane := g.CardRect0
			lane.X, lane.Y, lane.W, lane.H = lane.X-8, lane.Y-8, lane.W+16, lane.H+16
			n = rhythmDiffers(left, right, w.region(lane))
			t.Logf("%s: the first short lane at the left differs in %d pixels", name, n)
			if n < 100 {
				t.Errorf("the short lane that the pointer is over does not light: %d pixels differ", n)
			}
			// The bars near it lift: with the pointer in the room between the speaker and the outermost short lane at the left, the bars of
			// that room stand higher than with the pointer at the other side.
			room := mui.Rect{X: g.Curtain + g.Speaker, Y: g.Foot - g.MaxBar, W: g.CardRect0.X - float32(g.Sides-1)*(g.CardW+g.Gap) - g.Curtain - g.Speaker - 4, H: g.MaxBar}
			if room.W < 20 {
				t.Fatalf("the room between the speaker and the short lanes is %v wide at the left", room.W)
			}
			near, _ := seen(room.X+room.W/2, room.Y+room.H/2)
			far, _ := seen(rhythmWidth-room.X-room.W/2, room.Y+room.H/2)
			n = rhythmDiffers(near, far, w.region(room))
			t.Logf("%s: the bars at the left differ in %d pixels", name, n)
			if n < 100 {
				t.Errorf("the bars at the left stand alike whether the pointer is there or at the other side: %d pixels differ", n)
			}
		})
	}
}

// A press on the picture is seen at once, in the pads that it sends down and the sparks that it throws, and is over within the tail:
// the picture is what it was after it.
func TestAPressOnTheRhythmMovesItsPadsAtOnceAndIsOverWithinTheTail(t *testing.T) {
	w := showRhythm(t, rhythmEnded()["done"], false)
	w.rest()
	before := w.picture("rhythm-press-before")
	g := w.stage()
	pads := mui.Rect{X: g.Pads[0].X - 8, Y: g.Pads[0].Y - 70, W: g.Pads[3].X + g.Pads[3].W - g.Pads[0].X + 16, H: g.Pads[0].H + 70}
	w.see(g.Pads[1].X+g.Pads[1].W/2, g.Pads[1].Y)
	w.tester.Press(w.pad(1), 0)
	w.elapse(100 * time.Millisecond)
	during := w.picture("rhythm-press-during")
	n, least := rhythmDiffers(before, during, w.region(pads)), 500
	t.Logf("%d pixels of the pads change within 100 ms of a press (at least %d)", n, least)
	if n < least {
		t.Errorf("%d pixels of the pads and what is over them change within 100 ms of a press, not even %d", n, least)
	}
	w.elapse(300 * time.Millisecond)
	w.tester.Release(w.pad(1))
	w.tester.MoveTo(mui.Point{X: -10, Y: -10})
	w.elapse(kit.DesktopTail + 2*time.Second)
	if n := differs(before, w.picture("rhythm-press-after")); n != 0 {
		t.Errorf("%d pixels differ after the press is over and the tail is out", n)
	}
	if drew := frames(w.drawing, w.drawn, 10*time.Second); drew != 0 {
		t.Errorf("the picture drew %d frames in 10 s at rest after the press", drew)
	}
}

// The press goes out from the pad that is nearest to the pointer, so that the pads near the pointer answer first: the pointer lies over a
// pad until what it set going is over, and a press is felt by that pad within a few frames, and by the pad at the other end of the row after
// the wave has gone across.
func TestAPressOnTheRhythmGoesOutFromThePadNearestThePointer(t *testing.T) {
	moved := func(pad int, after time.Duration) (near, far int) {
		w := showRhythm(t, rhythmEnded()["cancelled"], false)
		w.rest()
		g := w.stage()
		w.see(g.Pads[pad].X+g.Pads[pad].W/2, g.Pads[pad].Y+g.Pads[pad].H/2)
		w.elapse(1500 * time.Millisecond)
		before := w.picture("rhythm-origin-before")
		w.tester.Press(w.pad(pad), 0)
		w.elapse(after)
		during := w.picture("rhythm-origin-during")
		area := func(i int) image.Rectangle {
			r := g.Pads[i]
			return w.region(mui.Rect{X: r.X - 2, Y: r.Y - 2, W: r.W + 4, H: r.H + 4})
		}
		other := padCountOfTheRhythm - 1
		if pad != 0 {
			other = 0
		}
		return rhythmDiffers(before, during, area(pad)), rhythmDiffers(before, during, area(other))
	}
	for _, pad := range []int{0, padCountOfTheRhythm - 1} {
		near, far := moved(pad, 50*time.Millisecond)
		t.Logf("a press at pad %d changes %d pixels at its pad within 50 ms, %d at the far end", pad, near, far)
		if near < 150 || near < 2*far {
			t.Errorf("a press at pad %d changes %d pixels at its pad within 50 ms and %d at the far end", pad, near, far)
		}
		// Within 300 ms the wave has gone across the row of the pads: the far end moves too.
		near, far = moved(pad, 300*time.Millisecond)
		t.Logf("a press at pad %d changes %d pixels at its pad within 300 ms, %d at the far end", pad, near, far)
		if far < 100 {
			t.Errorf("the far end of the row of the pads is the same 300 ms after a press at pad %d: %d pixels differ", pad, far)
		}
	}
}

// padCountOfTheRhythm is how many pads the main lane has.
const padCountOfTheRhythm = 4

// With less motion nothing moves, and nothing that touches the picture makes it: it asks for no frame, is the same picture at any
// moment, and a pointer and a press leave it as it is.
func TestTheRhythmWithLessMotionDoesNotMoveOrAskForFrames(t *testing.T) {
	pipelines := rhythmEnded()
	pipelines["running"] = history()
	for name, pipeline := range pipelines {
		t.Run(name, func(t *testing.T) {
			w := showRhythm(t, pipeline, true)
			w.elapse(300 * time.Millisecond)
			first := w.picture("rhythm-reduced-first-" + name)
			if got := frames(w.drawing, w.drawn, 5*time.Second); got != 0 {
				t.Errorf("the picture drew %d frames in 5 s with less motion", got)
			}
			if n := differs(first, w.picture("rhythm-reduced-later-"+name)); n != 0 {
				t.Errorf("%d pixels move with less motion", n)
			}
			g := w.stage()
			w.see(g.Pads[2].X+g.Pads[2].W/2, g.Pads[2].Y)
			w.tester.Press(w.pad(2), 0)
			w.elapse(200 * time.Millisecond)
			w.tester.Release(w.pad(2))
			w.elapse(time.Second)
			if n := differs(first, w.picture("rhythm-reduced-touched-"+name)); n != 0 {
				t.Errorf("%d pixels change as the pointer and a press touch a picture of less motion", n)
			}
		})
	}
}

// While the picture runs, each part of the stage moves by itself in the place where it lives: the bars, the cones of the speakers, the
// pads, the beams of the rig, the ladders of the lane and the conductor. At rest none of them does, and the bars are where the end of the
// piece left them.
func TestEachPartOfTheRhythmMovesWhileItRunsAndNoneAtRest(t *testing.T) {
	w := showRhythm(t, history(), false)
	w.elapse(2 * time.Second)
	g := w.stage()
	first := w.picture("rhythm-parts-first")
	w.elapse(430 * time.Millisecond)
	later := w.picture("rhythm-parts-later")
	parts := map[string]mui.Rect{
		"the bars":      {X: g.Curtain + g.Speaker + 4, Y: g.Foot - g.MaxBar, W: g.CardRect0.X - g.Curtain - g.Speaker - 40, H: g.MaxBar},
		"a speaker":     {X: g.Curtain * 0.7, Y: g.Foot - 8 - 150, W: g.Speaker, H: 150},
		"the pads":      {X: g.Pads[0].X, Y: g.Pads[0].Y - 4, W: g.Pads[3].X + g.Pads[3].W - g.Pads[0].X, H: g.Pads[0].H + 8},
		"the ladders":   g.Ladder,
		"the conductor": {X: g.Conductor[0] - g.ConductorSize, Y: g.Conductor[1] - g.ConductorSize, W: 2 * g.ConductorSize, H: 2 * g.ConductorSize},
		"the beams":     {X: g.CX - 300, Y: g.Head + 20, W: 120, H: g.CardRect0.Y - g.Head - 30},
	}
	for _, name := range slices.Sorted(maps.Keys(parts)) {
		n := rhythmDiffers(first, later, w.region(parts[name]))
		t.Logf("%s: %d pixels move in 430 ms", name, n)
		if n < 20 {
			t.Errorf("%s does not move while the removal runs: %d pixels", name, n)
		}
	}
	// At rest, none of them.
	done := showRhythm(t, rhythmEnded()["done"], false)
	done.rest()
	rested := done.picture("rhythm-parts-rest-first")
	done.elapse(430 * time.Millisecond)
	if n := differs(rested, done.picture("rhythm-parts-rest-later")); n != 0 {
		t.Errorf("%d pixels move at rest", n)
	}
}

// The five icons of the stories are icons of the interface, and no two stories have the same one.
func TestTheStoriesOfTheRhythmHaveIconsOfTheInterface(t *testing.T) {
	w := showRhythm(t, history(), false)
	_ = w
	seen := map[string]bool{}
	for _, name := range picture.RhythmIcons() {
		if !kit.HasIcon(name) {
			t.Errorf("the icon %q is not one of the interface", name)
		}
		if seen[name] {
			t.Errorf("two stories have the icon %q", name)
		}
		seen[name] = true
	}
	if len(seen) != 5 {
		t.Errorf("the stories have %d icons, want 5", len(seen))
	}
}
