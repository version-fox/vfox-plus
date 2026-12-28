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

// The contact sheets of the orbit: what the picture looks like in each state and moment, in the light theme, the dark one and a
// tinted one, in a wide window and a narrow one. They are for the eyes of whoever changes the orbit, and they are written only
// where VFOX_PLUS_ORBIT_SHEETS names a directory (docs/en/dev/design-system.md#pictures); a test that has the frames of them
// checked is orbit_test.go.

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	imgdraw "image/draw"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/assets"
	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/picture"
)

// orbitSeeds are the seed colours of the themes of the sheets: the colour of the application, and a green one that tints the
// scheme another way.
var orbitSeeds = map[string]uint32{"orange": settings.DefaultSeedColor, "green": 0xFF2E7D32}

// orbitWindow is draw with the seed colour of the scheme given.
func orbitWindow(t *testing.T, width, height float32, dark bool, seed uint32, build func(k kit.Ctx)) *drawing {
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
	env := kit.NewEnv(kit.NewTheme(seed, dark, false, 1))
	env.Reg.CollectText = true
	tester := mui.NewTesterWith(func() {
		env.Window(func() {
			k := kit.Ctx{Env: env}
			mui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), k.Background(k.Colors().Surface)).Children(func() { build(k) })
		})
	}, width, height, mui.TesterOptions{Preferences: mui.Preferences{TextScale: 1}})
	d := &drawing{t: t, env: env, tester: tester}
	t.Cleanup(d.close)
	tester.Frame()
	return d
}

// orbitCell is a frame of a contact sheet.
type orbitCell struct {
	name string
	img  image.Image
}

// writeOrbitSheet writes the cells in rows of cols, each cropped to the middle of the picture that the orbit draws in, under dir/name.png,
// and the order of the cells in dir/name.txt, one line each.
func writeOrbitSheet(t *testing.T, dir, name string, cols int, cells []orbitCell) {
	t.Helper()
	if len(cells) == 0 {
		return
	}
	const gap = 6
	bounds := cells[0].img.Bounds()
	// The orbit lives in the middle of a wide picture: the rest is the surface.
	crop := bounds
	if bounds.Dx() > 700 && os.Getenv("VFOX_PLUS_ORBIT_FULL") == "" {
		mid := (bounds.Min.X + bounds.Max.X) / 2
		crop = image.Rect(mid-340, bounds.Min.Y, mid+340, bounds.Max.Y)
	}
	rows := (len(cells) + cols - 1) / cols
	sheet := image.NewRGBA(image.Rect(0, 0, cols*(crop.Dx()+gap)+gap, rows*(crop.Dy()+gap)+gap))
	imgdraw.Draw(sheet, sheet.Bounds(), &image.Uniform{C: color.RGBA{R: 128, G: 128, B: 128, A: 255}}, image.Point{}, imgdraw.Src)
	var order strings.Builder
	for i, cell := range cells {
		at := image.Pt(gap+(i%cols)*(crop.Dx()+gap), gap+(i/cols)*(crop.Dy()+gap))
		imgdraw.Draw(sheet, image.Rectangle{Min: at, Max: at.Add(crop.Size())}, cell.img, crop.Min, imgdraw.Src)
		fmt.Fprintf(&order, "%d,%d\t%s\n", i%cols, i/cols, cell.name)
	}
	if err := os.MkdirAll(dir, 0o750); err != nil { //nolint:gosec // The directory is the choice of whoever looks.
		t.Fatal(err)
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, sheet); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".png"), encoded.Bytes(), 0o600); err != nil { //nolint:gosec // Likewise.
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".txt"), []byte(order.String()), 0o600); err != nil { //nolint:gosec // Likewise.
		t.Fatal(err)
	}
}

// orbitSheetDir is the directory that the sheets are written to; the test is skipped without one.
func orbitSheetDir(t *testing.T) string {
	t.Helper()
	dir := os.Getenv("VFOX_PLUS_ORBIT_SHEETS")
	if dir == "" {
		t.Skip("VFOX_PLUS_ORBIT_SHEETS names the directory that the contact sheets of the orbit are written to")
	}
	return dir
}

// orbitUse is a task of the use or of the unuse of a version, as the list of the tasks has it: an unuse has no version, which vfox
// does not say of it.
func orbitUse(task int, operation, sdk, version, scope, status string) scene.Parcel {
	return scene.Parcel{Task: task, Environment: "local", Sdk: sdk, Version: version, Operation: operation, Scope: scope, Status: status}
}

// orbitEarlier are the tasks of the family that ended before the one that is shown, newest first, which are small in the sky.
var orbitEarlier = []scene.Parcel{
	orbitUse(8, "use", "maven", "3.9.16", scene.ScopeGlobal, scene.StatusSucceeded),
	orbitUse(7, "unuse", "golang", "", scene.ScopeProject, scene.StatusFailed),
	orbitUse(6, "use", "nodejs", "22.21.1", scene.ScopeProject, scene.StatusCancelled),
}

// orbitStates are the tasks that the sheets show, each by what the orbit says of them: the use or the unuse of a version, waiting,
// running, and ended in each way, for the user and for one folder.
func orbitStates() []struct {
	name     string
	pipeline scene.Pipeline
} {
	queue := []scene.Parcel{
		orbitUse(10, "use", "nodejs", "24.11.1", scene.ScopeGlobal, scene.StatusQueued),
		orbitUse(11, "use", "python", "3.13.9", scene.ScopeProject, scene.StatusQueued),
		orbitUse(12, "use", "golang", "1.25.4", scene.ScopeGlobal, scene.StatusQueued),
	}
	running := func(parcel scene.Parcel) scene.Pipeline {
		return scene.Pipeline{Current: &parcel, Queue: queue[:2], Ended: orbitEarlier}
	}
	ended := func(parcel scene.Parcel) scene.Pipeline {
		return scene.Pipeline{Ended: append([]scene.Parcel{parcel}, orbitEarlier...)}
	}
	return []struct {
		name     string
		pipeline scene.Pipeline
	}{
		{"idle", scene.Pipeline{}},
		{"queued", scene.Pipeline{Queue: queue}},
		{"running", running(orbitUse(9, "use", "java", "21-tem", scene.ScopeGlobal, scene.StatusRunning))},
		{"project", running(orbitUse(9, "use", "java", "21-tem", scene.ScopeProject, scene.StatusRunning))},
		{"unuse", running(orbitUse(9, "unuse", "java", "", scene.ScopeGlobal, scene.StatusRunning))},
		{"done", ended(orbitUse(9, "use", "java", "21-tem", scene.ScopeGlobal, scene.StatusSucceeded))},
		{"doneProject", ended(orbitUse(9, "use", "java", "21-tem", scene.ScopeProject, scene.StatusSucceeded))},
		{"unuseDone", ended(orbitUse(9, "unuse", "java", "", scene.ScopeGlobal, scene.StatusSucceeded))},
		{"noScope", ended(orbitUse(9, "use", "java", "21-tem", "", scene.StatusSucceeded))},
		{"failed", ended(orbitUse(9, "use", "java", "21-tem", scene.ScopeGlobal, scene.StatusFailed))},
		{"cancelled", ended(orbitUse(9, "use", "java", "21-tem", scene.ScopeProject, scene.StatusCancelled))},
	}
}

// orbitSpec is the picture of the orbit for a pipeline: the picture of the family of the use, with the titles and the words of the
// tasks.
func orbitSpec(pipeline scene.Pipeline) picture.ActivitySpec {
	return familySpec(scene.FamilyUse, pipeline)
}

// orbitSizes are the windows of the sheets: a wide one and the narrow one of a phone, and the point of each where the pointer
// goes, on a body of the orbit.
var orbitSizes = []struct {
	name          string
	width, height float32
	near          mui.Point
}{{"wide", 1280, 300, mui.Point{X: 640 + 118, Y: 118}}, {"narrow", 360, 260, mui.Point{X: 180 + 84, Y: 100}}}

// orbitMoments are the moments of the life of the orbit that a sheet shows, in order.
var orbitMoments = []string{"appears", "awake", "later", "touched", "leaves"}

// orbitChosen is what VFOX_PLUS_ORBIT_ONLY (the states) and VFOX_PLUS_ORBIT_MOMENTS (the moments) name, comma apart: the cells of
// the sheet that are written, which are all of them where they name nothing. A sheet of a few cells is larger to the eye.
func orbitChosen(variable string, all []string) []string {
	if named := os.Getenv(variable); named != "" {
		return strings.Split(named, ",")
	}
	return all
}

// The orbit in each state, at the moments of its life: as it appears, a little later, at rest or as the installation goes on, under the pointer
// and as the pointer leaves it. Each theme and size is a sheet.
func TestOrbitContactSheetOfTheStates(t *testing.T) {
	dir := orbitSheetDir(t)
	moments := orbitChosen("VFOX_PLUS_ORBIT_MOMENTS", orbitMoments)
	var names []string
	for _, state := range orbitStates() {
		names = append(names, state.name)
	}
	only := orbitChosen("VFOX_PLUS_ORBIT_ONLY", names)
	suffix := ""
	if len(only) != len(names) || len(moments) != len(orbitMoments) {
		suffix = "-chosen"
	}
	for _, theme := range []struct {
		name string
		dark bool
		seed string
	}{{"light", false, "orange"}, {"dark", true, "orange"}, {"tinted", false, "green"}} {
		for _, size := range orbitSizes {
			var cells []orbitCell
			for _, state := range orbitStates() {
				if !slices.Contains(only, state.name) {
					continue
				}
				spec := orbitSpec(state.pipeline)
				d := orbitWindow(t, size.width, size.height, theme.dark, orbitSeeds[theme.seed], func(k kit.Ctx) { picture.Activity(k, spec) })
				keep := func(moment string) {
					if slices.Contains(moments, moment) {
						cells = append(cells, orbitCell{state.name + " " + moment, d.tester.Image()})
					}
				}
				d.elapse(250 * time.Millisecond)
				keep("appears")
				d.elapse(650 * time.Millisecond)
				keep("awake")
				d.elapse(kit.EntranceBurst + 2*kit.DesktopTail)
				keep("later")
				d.tester.MoveTo(size.near)
				d.elapse(500 * time.Millisecond)
				keep("touched")
				d.tester.MoveTo(mui.Point{X: -10, Y: -10})
				d.elapse(500 * time.Millisecond)
				keep("leaves")
				d.close()
			}
			writeOrbitSheet(t, dir, "states-"+theme.name+"-"+size.name+suffix, len(moments), cells)
		}
	}
}

// The moments of a task that ends: a use that came in for the user and for one folder, an unuse that let go, one that failed and one
// that was cancelled, each from the task that runs.
func TestOrbitContactSheetOfTheEvents(t *testing.T) {
	dir := orbitSheetDir(t)
	states := map[string]scene.Pipeline{}
	for _, state := range orbitStates() {
		states[state.name] = state.pipeline
	}
	for _, theme := range []struct {
		name string
		dark bool
	}{{"light", false}, {"dark", true}} {
		for _, size := range orbitSizes {
			var cells []orbitCell
			for _, event := range []struct {
				name     string
				from, to string
			}{
				{"use", "running", "done"},
				{"project", "project", "doneProject"},
				{"unuse", "unuse", "unuseDone"},
				{"failed", "running", "failed"},
				{"cancelled", "running", "cancelled"},
			} {
				if only := os.Getenv("VFOX_PLUS_ORBIT_EVENTS"); only != "" && !slices.Contains(strings.Split(only, ","), event.name) {
					continue
				}
				pipeline := mui.NewSignalFunc(states[event.from], nil)
				d := orbitWindow(t, size.width, size.height, theme.dark, settings.DefaultSeedColor, func(k kit.Ctx) {
					picture.Activity(k, func() picture.ActivitySpec { return orbitSpec(pipeline.Get()) })
				})
				d.elapse(2 * time.Second)
				pipeline.Set(states[event.to])
				d.tester.Frame()
				for _, after := range []time.Duration{120, 300, 450, 600, 800, 1100, 1700, 4000} {
					d.elapse(after*time.Millisecond - orbitShown(&cells, event.name))
					cells = append(cells, orbitCell{fmt.Sprintf("%s +%dms", event.name, after), d.tester.Image()})
				}
				d.close()
			}
			cols := 8
			if size.width > 700 && os.Getenv("VFOX_PLUS_ORBIT_FULL") != "" {
				// The whole width of a wide picture is a cell of its own.
				cols = 2
			}
			writeOrbitSheet(t, dir, "events-"+theme.name+"-"+size.name, cols, cells)
		}
	}
}

// orbitShown is how much of the time since the event the cells of it show already, so that the cells of an event are at
// the times that they say.
func orbitShown(cells *[]orbitCell, event string) time.Duration {
	var last time.Duration
	for _, cell := range *cells {
		if !strings.HasPrefix(cell.name, event+" +") {
			continue
		}
		var ms int
		if _, err := fmt.Sscanf(strings.TrimPrefix(cell.name, event+" +"), "%dms", &ms); err == nil {
			last = time.Duration(ms) * time.Millisecond
		}
	}
	return last
}
