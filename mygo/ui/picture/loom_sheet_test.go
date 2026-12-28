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

// The contact sheets of the loom: the frames of each state of it, in the light theme, the dark one and a tinted one, at the
// width of a desktop and of a phone, as it appears, while it is touched, in the tail after the touch, and at rest. They are
// what a person looks at to judge the picture, and they are written only where VFOX_PLUS_LOOM_SHEET names a directory:
//
//	VFOX_PLUS_LOOM_SHEET=/tmp/opencode/motion/loom/after go test ./ui/picture -run TestTheLoomContactSheets -v

import (
	"bytes"
	"image"
	compose "image/draw"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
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

// loomSeeds are the colours that the sheets are drawn in: the default of the application and two that a person chooses.
var loomSeeds = []struct {
	name string
	seed uint32
}{{"orange", settings.DefaultSeedColor}, {"blue", 0xFF1E6FD9}, {"green", 0xFF2E8B57}}

// loomWindow is a window of width by height dp with what build builds, in the theme of seed, light or dark, with the text
// scaled by text.
func loomWindow(t *testing.T, width, height float32, seed uint32, dark, reduced bool, text float32, build func(k kit.Ctx)) *drawing {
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
	env := kit.NewEnv(kit.NewTheme(seed, dark, false, text))
	env.Reg.CollectText = true
	tester := mui.NewTesterWith(func() {
		env.Window(func() {
			k := kit.Ctx{Env: env}
			mui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), k.Background(k.Colors().Surface)).Children(func() { build(k) })
		})
	}, width, height, mui.TesterOptions{ReduceMotion: reduced, Preferences: mui.Preferences{ReduceMotion: reduced, TextScale: text}})
	d := &drawing{t: t, env: env, tester: tester}
	t.Cleanup(d.close)
	tester.Frame()
	return d
}

// plugin is a task of the family of the plugins: what it does to the plugin named, and how it stands.
func plugin(task int, operation, sdk, status string) scene.Parcel {
	line := ""
	if status == scene.StatusRunning {
		line = "Fetching " + sdk + " manifest..."
	}
	return scene.Parcel{Task: task, Environment: "local", Sdk: sdk, Operation: operation, Status: status, Line: line}
}

// loomState is a pipeline that the loom shows and what the sheets call it.
type loomShown struct {
	name     string
	pipeline scene.Pipeline
}

// loomPast is the tasks of the plugins that ended before, the newest first.
func loomPast() []scene.Parcel {
	return []scene.Parcel{
		plugin(6, "removePlugin", "java", scene.StatusSucceeded),
		plugin(5, "updatePlugin", "nodejs", scene.StatusFailed),
		plugin(4, "addPlugin", "python", scene.StatusSucceeded),
	}
}

// loomWaiting is the tasks of the plugins that wait.
func loomWaiting() []scene.Parcel {
	return []scene.Parcel{plugin(10, "addPlugin", "maven", scene.StatusQueued), plugin(11, "updatePlugin", "golang", scene.StatusQueued)}
}

// loomGroups are the states that the loom shows, by what the task of the plugin does: each reads differently.
func loomGroups() map[string][]loomShown {
	groups := map[string][]loomShown{}
	for _, op := range []struct{ group, operation, sdk string }{
		{"add", "addPlugin", "golang"}, {"remove", "removePlugin", "golang"}, {"update", "updatePlugin", "golang"},
		{"updateall", "updateAllPlugins", ""},
	} {
		now := func(status string) *scene.Parcel {
			p := plugin(9, op.operation, op.sdk, status)
			return &p
		}
		ended := func(status string) []scene.Parcel {
			return append([]scene.Parcel{plugin(9, op.operation, op.sdk, status)}, loomPast()...)
		}
		group := []loomShown{
			{"running", scene.Pipeline{Current: now(scene.StatusRunning), Queue: loomWaiting(), Ended: loomPast()}},
			{"succeeded", scene.Pipeline{Ended: ended(scene.StatusSucceeded)}},
			{"failed", scene.Pipeline{Ended: ended(scene.StatusFailed)}},
			{"cancelled", scene.Pipeline{Ended: ended(scene.StatusCancelled)}},
		}
		if op.group == "add" {
			group = append([]loomShown{{"queued", scene.Pipeline{Current: now(scene.StatusQueued), Queue: loomWaiting()}}}, group...)
			group = append(group, loomShown{"empty", scene.Pipeline{}}, loomShown{"rest", scene.Pipeline{Ended: loomPast()}})
		}
		groups[op.group] = group
	}
	return groups
}

// loomStates are all the states of the groups, in the order of the groups.
func loomStates() []loomShown {
	var all []loomShown
	groups := loomGroups()
	for _, name := range []string{"add", "remove", "update", "updateall"} {
		for _, state := range groups[name] {
			state.name = name + "-" + state.name
			all = append(all, state)
		}
	}
	return all
}

// halve is img at half the size.
func halve(img image.Image) *image.RGBA {
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx()/2, b.Dy()/2))
	for y := range out.Bounds().Dy() {
		for x := range out.Bounds().Dx() {
			var r, g, bl, a uint32
			for _, o := range [][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
				cr, cg, cb, ca := img.At(b.Min.X+2*x+o[0], b.Min.Y+2*y+o[1]).RGBA()
				r, g, bl, a = r+cr, g+cg, bl+cb, a+ca
			}
			out.Pix[out.PixOffset(x, y)+0], out.Pix[out.PixOffset(x, y)+1] = uint8(r>>10), uint8(g>>10)
			out.Pix[out.PixOffset(x, y)+2], out.Pix[out.PixOffset(x, y)+3] = uint8(bl>>10), uint8(a>>10)
		}
	}
	return out
}

// writeSheet saves img as name.png in dir.
func writeSheet(t *testing.T, dir, name string, img image.Image) {
	t.Helper()
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o750); err != nil { //nolint:gosec // The folder that VFOX_PLUS_LOOM_SHEET names for the sheets.
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".png"), encoded.Bytes(), 0o600); err != nil { //nolint:gosec // A sheet in the folder that the developer named.
		t.Fatal(err)
	}
}

// stack puts the images one under the other, the first at the top.
func stack(images ...image.Image) *image.RGBA {
	width, height := 0, 0
	for _, img := range images {
		width, height = max(width, img.Bounds().Dx()), height+img.Bounds().Dy()+4
	}
	out := image.NewRGBA(image.Rect(0, 0, width, height))
	compose.Draw(out, out.Bounds(), image.Black, image.Point{}, compose.Src)
	y := 0
	for _, img := range images {
		compose.Draw(out, image.Rect(0, y, img.Bounds().Dx(), y+img.Bounds().Dy()), img, img.Bounds().Min, compose.Src)
		y += img.Bounds().Dy() + 4
	}
	return out
}

// side puts the images one beside the other, the first at the left.
func side(images ...image.Image) *image.RGBA {
	width, height := 0, 0
	for _, img := range images {
		width, height = width+img.Bounds().Dx()+4, max(height, img.Bounds().Dy())
	}
	out := image.NewRGBA(image.Rect(0, 0, width, height))
	compose.Draw(out, out.Bounds(), image.Black, image.Point{}, compose.Src)
	x := 0
	for _, img := range images {
		compose.Draw(out, image.Rect(x, 0, x+img.Bounds().Dx(), img.Bounds().Dy()), img, img.Bounds().Min, compose.Src)
		x += img.Bounds().Dx() + 4
	}
	return out
}

// The frames of every state: as the picture appears, while the pointer is over it, a moment after the pointer left, and at rest.
func TestTheLoomContactSheets(t *testing.T) {
	dir := os.Getenv("VFOX_PLUS_LOOM_SHEET")
	if dir == "" {
		t.Skip("VFOX_PLUS_LOOM_SHEET names the directory that the contact sheets of the loom are written to")
	}
	if raceDetector {
		t.Skip("the race detector draws many times slower")
	}
	sizes := []struct {
		name          string
		width, height float32
		over          mui.Point
	}{{"wide", 1280, 300, mui.Point{X: 760, Y: 150}}, {"narrow", 360, 260, mui.Point{X: 200, Y: 130}}}
	groups := loomGroups()
	for _, size := range sizes {
		for _, look := range loomSeeds {
			for _, dark := range []bool{false, true} {
				theme := "light"
				if dark {
					theme = "dark"
				}
				for _, group := range []string{"add", "remove", "update", "updateall"} {
					var rows []image.Image
					for _, state := range groups[group] {
						// The colours that a person chooses are looked at in the states that show most of them.
						if look.seed != settings.DefaultSeedColor && state.name != "running" && state.name != "failed" {
							continue
						}
						if only := os.Getenv("VFOX_PLUS_LOOM_ONLY"); only != "" && !strings.Contains(group+"-"+state.name, only) {
							continue
						}
						spec := familySpec(scene.FamilyPlugins, state.pipeline)
						spec.Mode = picture.ModeLoom
						d := loomWindow(t, size.width, size.height, look.seed, dark, false, 1, func(k kit.Ctx) { picture.Activity(k, spec) })
						d.tester.MoveTo(mui.Point{X: -10, Y: -10})
						loomFrames(d, 300*time.Millisecond)
						entrance := d.tester.Image()
						d.tester.MoveTo(size.over)
						loomFrames(d, 1200*time.Millisecond)
						touched := d.tester.Image()
						d.tester.MoveTo(mui.Point{X: -10, Y: -10})
						loomFrames(d, 500*time.Millisecond)
						leaving := d.tester.Image()
						// What runs does not rest: the others do, once their tail is over.
						loomFrames(d, 6*time.Second)
						rest := d.tester.Image()
						name := size.name + "-" + look.name + "-" + theme + "-" + group + "-" + state.name
						writeSheet(t, dir, name, stack(side(halveIf(entrance, size.width > 600), halveIf(touched, size.width > 600)),
							side(halveIf(leaving, size.width > 600), halveIf(rest, size.width > 600))))
						rows = append(rows, side(halveIf(touched, size.width > 600), halveIf(rest, size.width > 600)))
						// A person looks at a frame in its own size, and at the parts of it that are small a little closer.
						if os.Getenv("VFOX_PLUS_LOOM_FULL") != "" && look.seed == settings.DefaultSeedColor {
							writeSheet(t, dir, "full-"+name+"-touched", touched)
							writeSheet(t, dir, "full-"+name+"-rest", rest)
							if size.width > 600 {
								writeSheet(t, dir, "zoom-"+name+"-touched-left", zoomed(touched, image.Rect(0, 0, 440, 300), 2))
								writeSheet(t, dir, "zoom-"+name+"-touched-right", zoomed(touched, image.Rect(840, 0, 1280, 300), 2))
							}
						}
					}
					if len(rows) > 0 {
						writeSheet(t, dir, "all-"+size.name+"-"+look.name+"-"+theme+"-"+group, stack(rows...))
					}
				}
			}
		}
	}
}

// loomFrames lets d pass for by, a frame of 60 Hz at a time, as a screen paints them: the springs of the loom are stepped by what they see.
// Advance(0) is one frame, which moves the clock on by the 16 ms of a refresh (a longer Advance ends with such a frame as well, which
// would make each step of the 16 ms twice as long).
func loomFrames(d *drawing, by time.Duration) {
	const refresh = 16 * time.Millisecond
	for n := (by + refresh - 1) / refresh; n > 0; n-- {
		d.tester.Advance(0)
	}
}

// The moments that the stills do not show: a press that is held and let go, a success and a failure as they happen, and the stripe of
// a new task as it grows, for each of the operations. Each row is the same moment at four times of it.
func TestTheLoomMomentSheets(t *testing.T) {
	dir := os.Getenv("VFOX_PLUS_LOOM_SHEET")
	if dir == "" {
		t.Skip("VFOX_PLUS_LOOM_SHEET names the directory that the contact sheets of the loom are written to")
	}
	if raceDetector {
		t.Skip("the race detector draws many times slower")
	}
	groups := loomGroups()
	pick := func(group, name string) scene.Pipeline {
		for _, state := range groups[group] {
			if state.name == name {
				return state.pipeline
			}
		}
		t.Fatalf("no state %s of %s", name, group)
		return scene.Pipeline{}
	}
	for _, group := range []string{"add", "remove", "update", "updateall"} {
		running := pick(group, "running")
		succeeded, failed := pick(group, "succeeded"), pick(group, "failed")
		next := plugin(12, "addPlugin", "ruby", scene.StatusRunning)
		arrived := scene.Pipeline{Current: &next, Ended: append([]scene.Parcel{*running.Current}, running.Ended...)}
		arrived.Ended[0].Status = scene.StatusSucceeded
		for _, size := range []struct {
			name          string
			width, height float32
			over          mui.Point
		}{{"wide", 1280, 300, mui.Point{X: 760, Y: 160}}, {"narrow", 360, 260, mui.Point{X: 200, Y: 130}}} {
			for _, dark := range []bool{false, true} {
				theme := "light"
				if dark {
					theme = "dark"
				}
				shot := func(d *drawing) image.Image { return halveIf(d.tester.Image(), size.width > 600) }
				// A window whose pipeline is changed by the test.
				show := func(from scene.Pipeline) (*drawing, *mui.Signal[scene.Pipeline]) {
					pipeline := mui.NewSignalFunc(from, nil)
					spec := familySpec(scene.FamilyPlugins, from)
					spec.Mode = picture.ModeLoom
					d := loomWindow(t, size.width, size.height, settings.DefaultSeedColor, dark, false, 1, func(k kit.Ctx) {
						picture.Activity(k, func() picture.ActivitySpec {
							shown := spec
							shown.Pipeline = pipeline.Get()
							return shown
						})
					})
					d.tester.MoveTo(mui.Point{X: -10, Y: -10})
					loomFrames(d, 1500*time.Millisecond)
					return d, pipeline
				}
				// grid is the images in rows of two, which a person reads at their own size.
				grid := func(images ...image.Image) image.Image {
					var rows []image.Image
					for i := 0; i < len(images); i += 2 {
						rows = append(rows, side(images[i:min(i+2, len(images))]...))
					}
					return stack(rows...)
				}
				if group == "add" {
					// A press: the pointer over it, the press 80 ms, 300 ms, and a moment after it was let go.
					d, _ := show(running)
					d.tester.MoveTo(size.over)
					loomFrames(d, 900*time.Millisecond)
					hover := shot(d)
					d.tester.Press(size.over, 0)
					loomFrames(d, 80*time.Millisecond)
					early := shot(d)
					loomFrames(d, 300*time.Millisecond)
					held := shot(d)
					d.tester.Release(size.over)
					loomFrames(d, 250*time.Millisecond)
					writeSheet(t, dir, "moment-"+size.name+"-"+theme+"-press", grid(hover, early, held, shot(d)))
				}
				for _, moment := range []struct {
					name string
					to   scene.Pipeline
				}{{"success", succeeded}, {"failure", failed}, {"arrival", arrived}} {
					if moment.name == "arrival" && group != "add" {
						continue
					}
					d, pipeline := show(running)
					d.tester.MoveTo(size.over)
					loomFrames(d, 400*time.Millisecond)
					before := shot(d)
					pipeline.Set(moment.to)
					var seen []image.Image
					at := time.Duration(0)
					for _, then := range []time.Duration{50, 150, 400, 1500} {
						loomFrames(d, then*time.Millisecond-at)
						at = then * time.Millisecond
						seen = append(seen, shot(d))
					}
					writeSheet(t, dir, "moment-"+size.name+"-"+theme+"-"+group+"-"+moment.name, grid(append([]image.Image{before}, seen...)...))
				}
			}
		}
	}
}

// zoomed is the part of img in r, k times as large, with its pixels as they are.
func zoomed(img image.Image, r image.Rectangle, k int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, r.Dx()*k, r.Dy()*k))
	for y := 0; y < r.Dy()*k; y++ {
		for x := 0; x < r.Dx()*k; x++ {
			out.Set(x, y, img.At(r.Min.X+x/k, r.Min.Y+y/k))
		}
	}
	return out
}

// halveIf is img at half the size where wide says that the picture is a wide one.
func halveIf(img image.Image, wide bool) image.Image {
	if wide {
		return halve(img)
	}
	return img
}
