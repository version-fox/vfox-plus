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

// The contact sheets of the conveyor: its frames in each state of an installation, in the light theme, the dark one and a tinted
// one, at the width of a desktop and of a phone, as it appears, while it is touched, in the tail after the touch and at rest, as
// an installation ends, and with the pointer in two places and pressing, all through picture.Activity as a window builds it. They
// are what a person looks at to judge the picture, and they are written only where VFOX_PLUS_CONVEYOR_SHEET names a directory:
//
//	VFOX_PLUS_CONVEYOR_SHEET=/tmp/opencode/motion/conveyor/round2/after go test ./ui/picture -run TestTheConveyorContactSheets -v
//
// A directory of an earlier tree and one of this give the sheets that put the two side by side:
//
//	VFOX_PLUS_CONVEYOR_BEFORE=.../before VFOX_PLUS_CONVEYOR_SHEET=.../after go test ./ui/picture -run TestTheConveyorBeforeAndAfter -v
//
// VFOX_PLUS_CONVEYOR_LOOKS, _SIZES and _STATES (lists of names, with commas) choose what is drawn.

import (
	"fmt"
	"image"
	"image/color"
	compose "image/draw"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/assets"
	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/picture"
)

// sheetLooks are the themes that the sheets are drawn in: the default of the application, its dark theme and a tint that a person
// chooses.
var sheetLooks = []struct {
	name string
	dark bool
	seed uint32
}{{"light", false, settings.DefaultSeedColor}, {"dark", true, settings.DefaultSeedColor}, {"tinted", false, 0xFF2E7D32}}

// sheetSizes are the windows: a desktop and a phone, of which the part that the picture is in is kept.
var sheetSizes = []struct {
	name          string
	width, height float32
	crop          int
}{{"w1280", 1280, 800, 302}, {"w360", 360, 800, 262}}

// sheetWanted says whether name is among those that the variable env lists, or whether it lists none.
func sheetWanted(env, name string) bool {
	list := os.Getenv(env)
	if list == "" {
		return true
	}
	for _, one := range strings.Split(list, ",") {
		if strings.TrimSpace(one) == name {
			return true
		}
	}
	return false
}

// sheetFull says whether the sheets of every state with all its moments are written as well as the frames (VFOX_PLUS_CONVEYOR_FULL):
// they are the frames again, side by side, and take as much room as the frames do.
func sheetFull() bool { return os.Getenv("VFOX_PLUS_CONVEYOR_FULL") != "" }

// sheetDir is where the sheets are written, and the test is skipped where there is none.
func sheetDir(t *testing.T) string {
	t.Helper()
	dir := os.Getenv("VFOX_PLUS_CONVEYOR_SHEET")
	if dir == "" {
		t.Skip("VFOX_PLUS_CONVEYOR_SHEET names the directory that the sheets are written to")
	}
	return dir
}

// sheetWindow is a window of width by height dp with what build builds, in the theme of seed, light or dark.
func sheetWindow(t *testing.T, width, height float32, seed uint32, dark bool, build func(k kit.Ctx)) *drawing {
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

// sheetStates are the installations that the conveyor shows, each of which reads differently.
func sheetStates() []struct {
	name     string
	pipeline scene.Pipeline
} {
	older := []scene.Parcel{
		{Task: 8, Sdk: "maven", Version: "3.9.16", Status: "succeeded", Stage: string(vfox.StageInstalled)},
		{Task: 7, Sdk: "golang", Version: "1.25.4", Status: "succeeded", Stage: string(vfox.StageInstalled)},
	}
	queue := []scene.Parcel{{Task: 10, Sdk: "nodejs", Version: "24.11.1", Status: "queued"}, {Task: 11, Sdk: "python", Version: "3.13.9", Status: "queued"}}
	run := func(stage vfox.InstallStage, progress float64) scene.Pipeline {
		current := parcel("running", stage, progress)
		current.Task = 9
		return scene.Pipeline{Current: &current, Queue: queue, Ended: older}
	}
	ended := func(status string, stage vfox.InstallStage, progress float64) scene.Pipeline {
		p := parcel(status, stage, progress)
		p.Task = 9
		return scene.Pipeline{Ended: append([]scene.Parcel{p}, older...)}
	}
	return []struct {
		name     string
		pipeline scene.Pipeline
	}{
		{"empty", scene.Pipeline{}},
		{"queued", scene.Pipeline{Queue: queue, Ended: older}},
		{"resolve", run(vfox.StageResolving, -1)},
		{"download", run(vfox.StageDownloading, 0.42)},
		{"verify", run(vfox.StageVerifying, 1)},
		{"unpack", run(vfox.StageUnpacking, 1)},
		{"done", ended("succeeded", vfox.StageInstalled, 1)},
		{"failed", ended("failed", vfox.StageDownloading, 0.2)},
		{"cancelled", ended("cancelled", vfox.StageVerifying, 1)},
	}
}

// sheetGrab is the part of the window that the picture is in.
func sheetGrab(d *drawing, height int) *image.RGBA {
	img := d.tester.Image()
	bounds := img.Bounds()
	r := image.Rect(0, 0, bounds.Dx(), min(height, bounds.Dy()))
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	compose.Draw(out, out.Bounds(), img, r.Min, compose.Src)
	return out
}

func sheetSave(t *testing.T, path string, img image.Image) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { //nolint:gosec // A folder that the developer asked for, for pictures that are not private.
		t.Fatal(err)
	}
	file, err := os.Create(path) //nolint:gosec // A picture in the folder that the developer named.
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		// A file that was written is not whole if its close failed.
		if err := file.Close(); err != nil {
			t.Error(err)
		}
	}()
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(file, img); err != nil {
		t.Fatal(err)
	}
}

func sheetLoad(t *testing.T, path string) *image.RGBA {
	t.Helper()
	file, err := os.Open(path) //nolint:gosec // A picture of an earlier run, in the folder that the developer named.
	if err != nil {
		return nil
	}
	defer func() { _ = file.Close() }()
	img, err := png.Decode(file)
	if err != nil {
		t.Fatal(err)
	}
	out := image.NewRGBA(img.Bounds())
	compose.Draw(out, out.Bounds(), img, img.Bounds().Min, compose.Src)
	return out
}

func sheetLabel(dst *image.RGBA, x, y int, text string) {
	drawer := &font.Drawer{Dst: dst, Src: image.NewUniform(color.RGBA{0xee, 0xee, 0xee, 0xff}), Face: basicfont.Face7x13, Dot: fixed.P(x, y)}
	drawer.DrawString(text)
}

// sheetOf puts the frames in cols columns, each under its label.
func sheetOf(labels []string, frames []*image.RGBA, cols int) *image.RGBA {
	const head, gap = 15, 4
	w, h := 0, 0
	for _, f := range frames {
		if f != nil {
			w, h = max(w, f.Bounds().Dx()), max(h, f.Bounds().Dy())
		}
	}
	rows := (len(frames) + cols - 1) / cols
	out := image.NewRGBA(image.Rect(0, 0, cols*(w+gap), rows*(h+head+gap)))
	compose.Draw(out, out.Bounds(), image.NewUniform(color.RGBA{0x20, 0x20, 0x20, 0xff}), image.Point{}, compose.Src)
	for i, f := range frames {
		x, y := (i%cols)*(w+gap), (i/cols)*(h+head+gap)
		sheetLabel(out, x+3, y+11, labels[i])
		if f != nil {
			compose.Draw(out, image.Rect(x, y+head, x+f.Bounds().Dx(), y+head+f.Bounds().Dy()), f, image.Point{}, compose.Src)
		}
	}
	return out
}

// TestTheConveyorContactSheets writes the frames of each state at the six moments (look-size-state-moment.png), and a sheet of
// the six for each.
func TestTheConveyorContactSheets(t *testing.T) {
	out := sheetDir(t)
	for _, look := range sheetLooks {
		for _, size := range sheetSizes {
			for _, state := range sheetStates() {
				if !sheetWanted("VFOX_PLUS_CONVEYOR_LOOKS", look.name) || !sheetWanted("VFOX_PLUS_CONVEYOR_SIZES", size.name) || !sheetWanted("VFOX_PLUS_CONVEYOR_STATES", state.name) {
					continue
				}
				name := look.name + "-" + size.name + "-" + state.name
				t.Run(name, func(t *testing.T) {
					pipeline := mui.NewSignalFunc(state.pipeline, nil)
					d := sheetWindow(t, size.width, size.height, look.seed, look.dark, func(k kit.Ctx) {
						picture.Activity(k, func() picture.ActivitySpec { return conveyorSpec(pipeline.Get()) })
					})
					var frames []*image.RGBA
					var labels []string
					grab := func(moment, what string) {
						img := sheetGrab(d, size.crop)
						frames, labels = append(frames, img), append(labels, name+" "+moment+" "+what)
						sheetSave(t, filepath.Join(out, "frames", name+"-"+moment+".png"), img)
					}
					at := mui.Point{X: size.width * 0.62, Y: 150}
					d.elapse(250 * time.Millisecond)
					grab("E", "entrance 0.25 s")
					d.elapse(750 * time.Millisecond)
					grab("A", "awake 1.0 s, no pointer")
					d.tester.MoveTo(at)
					d.elapse(500 * time.Millisecond)
					grab("T", "pointer over +0.5 s")
					d.tester.Press(at, 0)
					d.elapse(250 * time.Millisecond)
					grab("P", "pressed +0.25 s")
					d.tester.Release(at)
					d.tester.MoveTo(mui.Point{X: -10, Y: -10})
					d.elapse(700 * time.Millisecond)
					grab("L", "left +0.7 s (tail)")
					d.elapse(8 * time.Second)
					grab("R", "rest +8.7 s")
					cols := 1
					if size.width < 500 {
						cols = 3
					}
					if sheetFull() {
						sheetSave(t, filepath.Join(out, "sheets", name+".png"), sheetOf(labels, frames, cols))
					}
				})
			}
		}
	}
}

// sheetEvents are what happens once, as an installation ends, from the running download: the frames are those of the moments
// after the end that offset lists, in milliseconds.
var sheetEvents = []struct {
	name   string
	via    []string
	to     string
	offset []int
}{
	{"success", []string{"download", "unpack"}, "done", []int{120, 300, 600, 1000, 1600, 2600}},
	{"failure", []string{"download", "verify"}, "failed", []int{120, 300, 600, 1000, 1600, 2600}},
	{"cancel", []string{"download"}, "cancelled", []int{150, 500, 1200}},
}

// TestTheConveyorEventSheets writes the frames of an installation that succeeds, fails and is cancelled (event-name-look-size.png).
func TestTheConveyorEventSheets(t *testing.T) {
	out := sheetDir(t)
	byName := map[string]scene.Pipeline{}
	for _, state := range sheetStates() {
		byName[state.name] = state.pipeline
	}
	for _, look := range sheetLooks {
		for _, size := range sheetSizes {
			for _, event := range sheetEvents {
				if !sheetWanted("VFOX_PLUS_CONVEYOR_LOOKS", look.name) || !sheetWanted("VFOX_PLUS_CONVEYOR_SIZES", size.name) {
					continue
				}
				name := "event-" + event.name + "-" + look.name + "-" + size.name
				t.Run(name, func(t *testing.T) {
					pipeline := mui.NewSignalFunc(byName[event.via[0]], nil)
					d := sheetWindow(t, size.width, size.height, look.seed, look.dark, func(k kit.Ctx) {
						picture.Activity(k, func() picture.ActivitySpec { return conveyorSpec(pipeline.Get()) })
					})
					d.elapse(1500 * time.Millisecond)
					for _, via := range event.via[1:] {
						pipeline.Set(byName[via])
						d.tester.Frame()
						d.elapse(900 * time.Millisecond)
					}
					pipeline.Set(byName[event.to])
					d.tester.Frame()
					var frames []*image.RGBA
					var labels []string
					spent := 0
					for _, at := range event.offset {
						d.elapse(time.Duration(at-spent) * time.Millisecond)
						spent = at
						img := sheetGrab(d, size.crop)
						frames, labels = append(frames, img), append(labels, fmt.Sprintf("%s %s +%d ms", event.name, look.name, at))
						sheetSave(t, filepath.Join(out, "frames", fmt.Sprintf("%s-%d.png", name, at)), img)
					}
					cols := 1
					if size.width < 500 {
						cols = 3
					}
					if sheetFull() {
						sheetSave(t, filepath.Join(out, "sheets", name+".png"), sheetOf(labels, frames, cols))
					}
				})
			}
		}
	}
}

// sheetDiff amplifies |a-b| six times, and counts the pixels that differ.
func sheetDiff(a, b *image.RGBA) (*image.RGBA, int) {
	r := a.Bounds()
	out := image.NewRGBA(r)
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c1, c2 := a.RGBAAt(x, y), b.RGBAAt(x, y)
			m := max(abs(int(c1.R)-int(c2.R)), abs(int(c1.G)-int(c2.G)), abs(int(c1.B)-int(c2.B)))
			if m > 0 {
				n++
			}
			v := uint8(max(0, min(255, m*6)))
			out.SetRGBA(x, y, color.RGBA{v, v, v, 255})
		}
	}
	return out, n
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// TestTheConveyorPointerSheets writes what the pointer does, as a window builds the picture (picture.Activity): two windows with
// the same history and the pointer at 18 % and at 82 % of the width, and one with a press, with the difference between them.
func TestTheConveyorPointerSheets(t *testing.T) {
	out := sheetDir(t)
	byName := map[string]scene.Pipeline{}
	for _, state := range sheetStates() {
		byName[state.name] = state.pipeline
	}
	for _, look := range sheetLooks {
		for _, size := range sheetSizes {
			for _, state := range []string{"download", "done"} {
				if !sheetWanted("VFOX_PLUS_CONVEYOR_LOOKS", look.name) || !sheetWanted("VFOX_PLUS_CONVEYOR_SIZES", size.name) {
					continue
				}
				name := "touch-" + look.name + "-" + size.name + "-" + state
				t.Run(name, func(t *testing.T) {
					run := func(at mui.Point, press bool) *image.RGBA {
						pipeline := mui.NewSignalFunc(byName[state], nil)
						d := sheetWindow(t, size.width, size.height, look.seed, look.dark, func(k kit.Ctx) {
							picture.Activity(k, func() picture.ActivitySpec { return conveyorSpec(pipeline.Get()) })
						})
						d.elapse(900 * time.Millisecond)
						d.tester.MoveTo(mui.Point{X: size.width * 0.5, Y: 150})
						d.elapse(300 * time.Millisecond)
						d.tester.MoveTo(at)
						d.elapse(500 * time.Millisecond)
						if press {
							d.tester.Press(at, 0)
							d.elapse(200 * time.Millisecond)
						}
						return sheetGrab(d, size.crop)
					}
					left := run(mui.Point{X: size.width * 0.18, Y: 200}, false)
					right := run(mui.Point{X: size.width * 0.82, Y: 200}, false)
					pressed := run(mui.Point{X: size.width * 0.82, Y: 200}, true)
					between, n := sheetDiff(left, right)
					ring, m := sheetDiff(right, pressed)
					total := left.Bounds().Dx() * left.Bounds().Dy()
					t.Logf("%s: the pointer at the left and at the right differ on %d px (%.1f %%), a press on %d px (%.1f %%)", name, n, 100*float64(n)/float64(total), m, 100*float64(m)/float64(total))
					cols := 1
					if size.width < 500 {
						cols = 3
					}
					sheetSave(t, filepath.Join(out, "sheets", name+".png"), sheetOf(
						[]string{"pointer at 18 %", "pointer at 82 %", "|diff| x6", "pointer at 82 % + press", "|press - hover| x6"},
						[]*image.RGBA{left, right, between, pressed, ring}, cols))
					for i, img := range []*image.RGBA{left, right, pressed} {
						sheetSave(t, filepath.Join(out, "frames", fmt.Sprintf("%s-%s.png", name, []string{"left", "right", "pressed"}[i])), img)
					}
				})
			}
		}
	}
}

// sheetHalf is img at half its size, each pixel the mean of four: for a sheet of many frames that is to be seen at once.
func sheetHalf(img *image.RGBA) *image.RGBA {
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx()/2, b.Dy()/2))
	for y := range out.Bounds().Dy() {
		for x := range out.Bounds().Dx() {
			var sum [4]int
			for _, d := range [4][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
				c := img.RGBAAt(b.Min.X+2*x+d[0], b.Min.Y+2*y+d[1])
				sum[0], sum[1], sum[2], sum[3] = sum[0]+int(c.R), sum[1]+int(c.G), sum[2]+int(c.B), sum[3]+int(c.A)
			}
			out.SetRGBA(x, y, color.RGBA{uint8(sum[0] / 4), uint8(sum[1] / 4), uint8(sum[2] / 4), uint8(sum[3] / 4)}) //nolint:gosec // The mean of four bytes is a byte.
		}
	}
	return out
}

// sheetScenarios are the frames that the sheets of before and after put side by side: what each shows, the file of its frame, in the
// directory of frames, by the look and the size that it is drawn in.
var sheetScenarios = []struct{ name, file string }{
	{"rest", "%s-done-R"}, {"awake", "%s-done-A"}, {"empty", "%s-empty-R"}, {"queued", "%s-queued-R"}, {"resolve", "%s-resolve-A"},
	{"running", "%s-download-A"}, {"verify", "%s-verify-A"}, {"unpack", "%s-unpack-A"}, {"touched", "%s-download-T"},
	{"pressed", "%s-download-P"}, {"tail", "%s-download-L"}, {"failed", "%s-failed-R"}, {"cancelled", "%s-cancelled-R"},
	{"success-120", "event-success-%s-120"}, {"success-300", "event-success-%s-300"}, {"success-600", "event-success-%s-600"},
	{"success-1000", "event-success-%s-1000"}, {"success-2600", "event-success-%s-2600"},
	{"failure-120", "event-failure-%s-120"}, {"failure-300", "event-failure-%s-300"}, {"failure-600", "event-failure-%s-600"},
	{"failure-1000", "event-failure-%s-1000"}, {"failure-2600", "event-failure-%s-2600"},
	{"cancel-500", "event-cancel-%s-500"}, {"cancel-1200", "event-cancel-%s-1200"},
	{"left", "touch-%s-download-left"}, {"right", "touch-%s-download-right"}, {"press", "touch-%s-download-pressed"},
}

// TestTheConveyorBeforeAndAfter puts the frames of two directories side by side: a sheet for each scenario (contact/name-look-size.png,
// the earlier tree above or left of the later one), and for each look and size one with the main ones at half the size
// (contact/digest-look-size.png).
func TestTheConveyorBeforeAndAfter(t *testing.T) {
	out := sheetDir(t)
	before := os.Getenv("VFOX_PLUS_CONVEYOR_BEFORE")
	if before == "" {
		t.Skip("VFOX_PLUS_CONVEYOR_BEFORE names the directory of the earlier frames")
	}
	for _, look := range sheetLooks {
		for _, size := range sheetSizes {
			if !sheetWanted("VFOX_PLUS_CONVEYOR_LOOKS", look.name) || !sheetWanted("VFOX_PLUS_CONVEYOR_SIZES", size.name) {
				continue
			}
			prefix := look.name + "-" + size.name
			var digestLabels []string
			var digest []*image.RGBA
			for _, scenario := range sheetScenarios {
				file := fmt.Sprintf(scenario.file, prefix) + ".png"
				was, now := sheetLoad(t, filepath.Join(before, "frames", file)), sheetLoad(t, filepath.Join(out, "frames", file))
				if was == nil || now == nil {
					continue
				}
				labels := []string{"before " + scenario.name + " " + prefix, "after " + scenario.name + " " + prefix}
				cols := 1
				if size.width < 500 {
					cols = 2
				}
				sheetSave(t, filepath.Join(out, "contact", scenario.name+"-"+prefix+".png"), sheetOf(labels, []*image.RGBA{was, now}, cols))
				switch scenario.name {
				case "rest", "running", "success-600", "failure-600", "pressed", "right":
					digestLabels = append(digestLabels, labels...)
					digest = append(digest, sheetHalf(was), sheetHalf(now))
				}
			}
			if len(digest) > 0 {
				cols := 2
				if size.width > 500 {
					cols = 2
				}
				sheetSave(t, filepath.Join(out, "contact", "digest-"+prefix+".png"), sheetOf(digestLabels, digest, cols))
			}
		}
	}
}

// TestTheConveyorCrop writes a part of a frame, enlarged: VFOX_PLUS_CROP is "in.png,out.png,x0,y0,x1,y1,zoom", the corners in the
// pixels of the frame. It is for looking at what is small.
func TestTheConveyorCrop(t *testing.T) {
	spec := os.Getenv("VFOX_PLUS_CROP")
	if spec == "" {
		t.Skip("VFOX_PLUS_CROP names the frame, the file, the corners and the zoom")
	}
	var in, out string
	var x0, y0, x1, y1, zoom int
	parts := strings.Split(spec, ",")
	if len(parts) != 7 {
		t.Fatalf("VFOX_PLUS_CROP is %q, want in.png,out.png,x0,y0,x1,y1,zoom", spec)
	}
	in, out = parts[0], parts[1]
	if _, err := fmt.Sscanf(strings.Join(parts[2:], " "), "%d %d %d %d %d", &x0, &y0, &x1, &y1, &zoom); err != nil {
		t.Fatal(err)
	}
	img := sheetLoad(t, in)
	if img == nil {
		t.Fatalf("no frame %s", in)
	}
	dst := image.NewRGBA(image.Rect(0, 0, (x1-x0)*zoom, (y1-y0)*zoom))
	for y := range dst.Bounds().Dy() {
		for x := range dst.Bounds().Dx() {
			dst.SetRGBA(x, y, img.RGBAAt(x0+x/zoom, y0+y/zoom))
		}
	}
	sheetSave(t, out, dst)
}
