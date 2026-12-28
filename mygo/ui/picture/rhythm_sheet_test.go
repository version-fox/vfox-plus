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

// The contact sheets of the rhythm, the picture of the removal of a version: what it looks like in each state and moment, in the
// light theme, the dark one and a tinted one, in a wide window and a narrow one. They are for the eyes of whoever changes the
// rhythm, and are written only where VFOX_PLUS_RHYTHM_SHEETS names a directory (docs/en/dev/design-system.md#pictures); the tests
// that hold what they show are rhythm_test.go and rhythm_internal_test.go.
//
//	VFOX_PLUS_RHYTHM_SHEETS=DIR go test ./ui/picture -run TestRhythmContactSheet
//
// VFOX_PLUS_RHYTHM_ONLY (the states), VFOX_PLUS_RHYTHM_MOMENTS, VFOX_PLUS_RHYTHM_LOOKS and VFOX_PLUS_RHYTHM_SIZES name, comma apart,
// the cells that are written: the fewer, the larger to the eye.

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

// rhythmLook is a theme of the sheets: the seed colour of the scheme and whether it is dark.
type rhythmLook struct {
	name string
	seed uint32
	dark bool
}

// rhythmLooks are the themes of the sheets: the colour of the application in the light theme and the dark one, and a green seed that
// tints the scheme another way.
var rhythmLooks = []rhythmLook{{"light", settings.DefaultSeedColor, false}, {"dark", settings.DefaultSeedColor, true}, {"tinted", 0xFF2E7D32, false}}

// rhythmSizes are the windows of the sheets: a wide one and the narrow one of a phone, with the point where the pointer goes in each.
var rhythmSizes = []struct {
	name          string
	width, height float32
	near          mui.Point
}{{"wide", 1280, 300, mui.Point{X: 700, Y: 150}}, {"narrow", 360, 260, mui.Point{X: 190, Y: 120}}}

// removal is a task of the removal of a version.
func removal(task int, sdk, version, status string) scene.Parcel {
	return scene.Parcel{Task: task, Environment: "local", Sdk: sdk, Version: version, Operation: "uninstall", Status: status}
}

// removed is a removal that ended, with what vfox said of it: the line of a version that is gone, or the error of one that could not be.
func removed(task int, sdk, version, status string) scene.Parcel {
	p := removal(task, sdk, version, status)
	switch status {
	case scene.StatusSucceeded:
		p.Line = fmt.Sprintf("Uninstalled %s@%s successfully!", sdk, version)
	case scene.StatusFailed:
		p.Error = fmt.Sprintf("%s@%s is not installed", sdk, version)
	}
	return p
}

// rhythmStates are the removals that the sheets show, each as the family gives them to the picture.
func rhythmStates() []struct {
	name     string
	pipeline scene.Pipeline
} {
	waiting := []scene.Parcel{removal(11, "nodejs", "20.11.1", "queued"), removal(12, "python", "3.12.1", "queued"), removal(13, "ruby", "3.3.0", "queued")}
	history := []scene.Parcel{removed(8, "golang", "1.22.0", "succeeded"), removed(7, "java", "17.0.9", "failed"), removed(6, "ruby", "3.2.2", "succeeded")}
	running := removal(10, "maven", "3.8.9", "running")
	over := func(status string) scene.Pipeline {
		return scene.Pipeline{Ended: append([]scene.Parcel{removed(10, "maven", "3.8.9", status)}, history...)}
	}
	return []struct {
		name     string
		pipeline scene.Pipeline
	}{
		{"idle", scene.Pipeline{}},
		{"queued", scene.Pipeline{Queue: waiting}},
		{"running", scene.Pipeline{Current: &running, Queue: waiting[:2], Ended: history}},
		{"done", over("succeeded")},
		{"failed", over("failed")},
		{"cancelled", over("cancelled")},
		{"alone-running", scene.Pipeline{Current: &running}},
		{"alone-done", scene.Pipeline{Ended: []scene.Parcel{removed(10, "maven", "3.8.9", "succeeded")}}},
		{"alone-failed", scene.Pipeline{Ended: []scene.Parcel{removed(10, "maven", "3.8.9", "failed")}}},
	}
}

// rhythmMoments are the moments of the life of a picture that a sheet shows, in order.
var rhythmMoments = []string{"appears", "awake", "later", "touched", "leaves"}

// rhythmEvents are the events that a sheet shows: a removal that ends, as it ends, at the moments that follow it.
var rhythmEvents = map[string]struct {
	from, to string
}{"event-success": {"running", "succeeded"}, "event-failure": {"running", "failed"}, "event-cancel": {"running", "cancelled"}, "event-start": {"queued", "running"}}

// rhythmEventMoments are the moments after an event, in ms.
var rhythmEventMoments = []int{40, 150, 320, 600, 1000, 1500, 2300, 5000}

// rhythmSheetWindow is a window of the theme and the size given, with the picture of the rhythm for what spec follows.
func rhythmSheetWindow(t *testing.T, size struct {
	name          string
	width, height float32
	near          mui.Point
}, look rhythmLook, build func(k kit.Ctx)) *drawing {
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
	env := kit.NewEnv(kit.NewTheme(look.seed, look.dark, false, 1))
	env.Reg.CollectText = true
	tester := mui.NewTesterWith(func() {
		env.Window(func() {
			k := kit.Ctx{Env: env}
			mui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), k.Background(k.Colors().Surface)).Children(func() { build(k) })
		})
	}, size.width, size.height, mui.TesterOptions{Preferences: mui.Preferences{TextScale: 1}})
	d := &drawing{t: t, env: env, tester: tester}
	t.Cleanup(d.close)
	tester.Frame()
	return d
}

// rhythmSheetDir is the directory that the sheets are written to; the test is skipped without one.
func rhythmSheetDir(t *testing.T) string {
	t.Helper()
	dir := os.Getenv("VFOX_PLUS_RHYTHM_SHEETS")
	if dir == "" {
		t.Skip("VFOX_PLUS_RHYTHM_SHEETS names the directory that the contact sheets of the rhythm are written to")
	}
	return dir
}

// rhythmChosen is what the variable names, comma apart, or all of them where it names nothing.
func rhythmChosen(variable string, all []string) []string {
	if named := os.Getenv(variable); named != "" {
		return strings.Split(named, ",")
	}
	return all
}

// writeRhythmPNG writes img as dir/name.png.
func writeRhythmPNG(t *testing.T, dir, name string, img image.Image) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o750); err != nil { //nolint:gosec // The directory is the choice of whoever looks.
		t.Fatal(err)
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".png"), encoded.Bytes(), 0o600); err != nil { //nolint:gosec // Likewise.
		t.Fatal(err)
	}
}

// rhythmCell is a frame of a contact sheet.
type rhythmCell struct {
	name string
	img  image.Image
}

// stackRhythm puts the cells in one column (a wide picture) or one row (a narrow one), with a grey line between them.
func stackRhythm(cells []rhythmCell, vertical bool) image.Image {
	const gap = 6
	if len(cells) == 0 {
		return image.NewRGBA(image.Rect(0, 0, 1, 1))
	}
	w, h := cells[0].img.Bounds().Dx(), cells[0].img.Bounds().Dy()
	cols, rows := len(cells), 1
	if vertical {
		cols, rows = 1, len(cells)
	}
	sheet := image.NewRGBA(image.Rect(0, 0, cols*(w+gap)+gap, rows*(h+gap)+gap))
	imgdraw.Draw(sheet, sheet.Bounds(), &image.Uniform{C: color.RGBA{R: 128, G: 128, B: 128, A: 255}}, image.Point{}, imgdraw.Src)
	for i, cell := range cells {
		at := image.Pt(gap, gap+i*(h+gap))
		if !vertical {
			at = image.Pt(gap+i*(w+gap), gap)
		}
		imgdraw.Draw(sheet, image.Rectangle{Min: at, Max: at.Add(image.Pt(w, h))}, cell.img, cell.img.Bounds().Min, imgdraw.Src)
	}
	return sheet
}

// The rhythm in each state, at the moments of its life: as it appears, a little later, at rest, under the pointer and as the pointer
// leaves it. Each theme and size is a directory; each state a sheet of the moments, and every cell is a picture of its own.
func TestRhythmContactSheetOfTheStates(t *testing.T) {
	dir := rhythmSheetDir(t)
	moments := rhythmChosen("VFOX_PLUS_RHYTHM_MOMENTS", rhythmMoments)
	var all []string
	for _, state := range rhythmStates() {
		all = append(all, state.name)
	}
	for _, look := range rhythmLooks {
		if !slices.Contains(rhythmChosen("VFOX_PLUS_RHYTHM_LOOKS", []string{look.name}), look.name) {
			continue
		}
		for _, size := range rhythmSizes {
			if !slices.Contains(rhythmChosen("VFOX_PLUS_RHYTHM_SIZES", []string{size.name}), size.name) {
				continue
			}
			for _, state := range rhythmStates() {
				if !slices.Contains(rhythmChosen("VFOX_PLUS_RHYTHM_ONLY", all), state.name) {
					continue
				}
				t.Run(look.name+"/"+size.name+"/"+state.name, func(t *testing.T) {
					spec := familySpec(scene.FamilyUninstall, state.pipeline)
					d := rhythmSheetWindow(t, size, look, func(k kit.Ctx) { picture.Activity(k, spec) })
					var cells []rhythmCell
					for _, moment := range moments {
						switch moment {
						case "appears":
							d.elapse(120 * time.Millisecond)
						case "awake":
							d.elapse(780 * time.Millisecond)
						case "later":
							d.elapse(6 * time.Second)
						case "touched":
							d.tester.MoveTo(size.near)
							d.elapse(700 * time.Millisecond)
						case "leaves":
							d.tester.MoveTo(mui.Point{X: -10, Y: -10})
							d.elapse(500 * time.Millisecond)
						default:
							t.Fatalf("no moment %q", moment)
						}
						img := d.tester.Image()
						cells = append(cells, rhythmCell{moment, img})
						writeRhythmPNG(t, filepath.Join(dir, look.name+"-"+size.name, "cells"), state.name+"-"+moment, img)
					}
					writeRhythmPNG(t, filepath.Join(dir, look.name+"-"+size.name), state.name, stackRhythm(cells, size.width > 700))
				})
			}
		}
	}
}

// A removal that ends, or that starts, at the moments that follow: the picture of what happens once.
func TestRhythmContactSheetOfTheEvents(t *testing.T) {
	dir := rhythmSheetDir(t)
	var all []string
	for name := range rhythmEvents {
		all = append(all, name)
	}
	slices.Sort(all)
	states := map[string]scene.Pipeline{}
	for _, state := range rhythmStates() {
		states[state.name] = state.pipeline
	}
	for _, look := range rhythmLooks {
		if !slices.Contains(rhythmChosen("VFOX_PLUS_RHYTHM_LOOKS", []string{look.name}), look.name) {
			continue
		}
		for _, size := range rhythmSizes {
			if !slices.Contains(rhythmChosen("VFOX_PLUS_RHYTHM_SIZES", []string{size.name}), size.name) {
				continue
			}
			for _, name := range rhythmChosen("VFOX_PLUS_RHYTHM_EVENTS", all) {
				event := rhythmEvents[name]
				t.Run(look.name+"/"+size.name+"/"+name, func(t *testing.T) {
					history := states["running"].Ended
					queue := states["running"].Queue
					running := removal(10, "maven", "3.8.9", "running")
					start := scene.Pipeline{Current: &running, Queue: queue, Ended: history}
					if event.from == "queued" {
						start = scene.Pipeline{Queue: append([]scene.Parcel{removal(10, "maven", "3.8.9", "queued")}, queue...), Ended: history}
					}
					pipeline := mui.NewSignalFunc(start, nil)
					d := rhythmSheetWindow(t, size, look, func(k kit.Ctx) {
						picture.Activity(k, func() picture.ActivitySpec { return familySpec(scene.FamilyUninstall, pipeline.Get()) })
					})
					d.elapse(4 * time.Second)
					switch event.to {
					case "running":
						now := removal(10, "maven", "3.8.9", "running")
						pipeline.Set(scene.Pipeline{Current: &now, Queue: queue, Ended: history})
					default:
						pipeline.Set(scene.Pipeline{Queue: queue, Ended: append([]scene.Parcel{removed(10, "maven", "3.8.9", event.to)}, history...)})
					}
					d.tester.Frame()
					var cells []rhythmCell
					at := 0
					for _, ms := range rhythmEventMoments {
						d.elapse(time.Duration(ms-at) * time.Millisecond)
						at = ms
						img := d.tester.Image()
						cells = append(cells, rhythmCell{fmt.Sprintf("%dms", ms), img})
						writeRhythmPNG(t, filepath.Join(dir, look.name+"-"+size.name, "cells"), fmt.Sprintf("%s-%04d", name, ms), img)
					}
					writeRhythmPNG(t, filepath.Join(dir, look.name+"-"+size.name), name, stackRhythm(cells, size.width > 700))
				})
			}
		}
	}
}
