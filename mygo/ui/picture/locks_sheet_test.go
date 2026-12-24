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

// The contact sheets of the locks: the frames of each state of them, in the light theme, the dark one and two tinted ones, at the
// width of a desktop and of a phone, as they appear, while they are touched, in the tail after the touch, and at rest. They are
// what a person looks at to judge the picture, and they are written only where VFOX_PLUS_LOCKS_SHEET names a directory:
//
//	VFOX_PLUS_LOCKS_SHEET=/tmp/opencode/motion/migrate/round2/after go test ./ui/picture -run TestTheLocksContactSheets -v

import (
	"bytes"
	"image"
	compose "image/draw"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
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

// lockLooks are the colours that the sheets are drawn in: the default of the application, light and dark, and two that a person
// chooses.
var lockLooks = []struct {
	name string
	seed uint32
	dark bool
}{
	{"orange-light", settings.DefaultSeedColor, false},
	{"orange-dark", settings.DefaultSeedColor, true},
	{"blue-light", 0xFF1E6FD9, false},
	{"green-dark", 0xFF2E8B57, true},
}

// lockWindow is a window of width by height dp with what build builds, in the theme of seed, light or dark.
func lockWindow(t *testing.T, width, height float32, seed uint32, dark bool, build func(k kit.Ctx)) *drawing {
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

// lockMigration is a task of the migration that stands as status says, which moves the versions to the folder that the tests name.
func lockMigration(task int, status string) scene.Parcel {
	parcel := scene.Parcel{Task: task, Environment: "local", Operation: "migrate", Target: "/data/sdks", Status: status}
	switch status {
	case scene.StatusSucceeded:
		parcel.Line = "Migrated 7 versions"
	case scene.StatusFailed:
		parcel.Error = "vfox: cannot move /home/me/.vfox/cache/golang: permission denied"
	}
	return parcel
}

// lockStates are the states of the migration that the locks show, each of which reads differently.
func lockStates() []struct {
	name     string
	pipeline scene.Pipeline
} {
	running, queued := lockMigration(9, scene.StatusRunning), lockMigration(10, scene.StatusQueued)
	past := []scene.Parcel{lockMigration(5, scene.StatusSucceeded), lockMigration(4, scene.StatusFailed)}
	state := func(status string) scene.Pipeline {
		return scene.Pipeline{Ended: append([]scene.Parcel{lockMigration(9, status)}, past...)}
	}
	return []struct {
		name     string
		pipeline scene.Pipeline
	}{
		{"idle", scene.Pipeline{}},
		{"queued", scene.Pipeline{Queue: []scene.Parcel{queued, queued, queued}}},
		{"running", scene.Pipeline{Current: &running, Queue: []scene.Parcel{queued}, Ended: past}},
		{"succeeded", state(scene.StatusSucceeded)},
		{"failed", state(scene.StatusFailed)},
		{"cancelled", state(scene.StatusCancelled)},
	}
}

// lockSpec is the spec that a host gives the locks for pipeline.
func lockSpec(pipeline scene.Pipeline) picture.ActivitySpec {
	spec := familySpec(scene.FamilyMigrate, pipeline)
	spec.Mode = picture.ModeLocks
	spec.Title = func(p scene.Parcel) string { return "Move installed versions to " + p.Target }
	spec.Queued = func(n int) string { return strconv.Itoa(n) + " queued" }
	return spec
}

// lockSave writes img as name.png in dir.
func lockSave(t *testing.T, dir, name string, img image.Image) {
	t.Helper()
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o750); err != nil { //nolint:gosec // The folder that VFOX_PLUS_LOCKS_SHEET names for the sheets.
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".png"), encoded.Bytes(), 0o600); err != nil { //nolint:gosec // A sheet in the folder that the developer named.
		t.Fatal(err)
	}
}

// lockStack puts the images one under the other, the first at the top.
func lockStack(images ...image.Image) *image.RGBA {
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

// lockFrames lets d pass for by, a frame of 60 Hz at a time, as a screen paints them: the springs of the locks are stepped by what
// they see.
func lockFrames(d *drawing, by time.Duration) {
	for ; by > 0; by -= 16 * time.Millisecond {
		d.tester.Advance(min(16*time.Millisecond, by))
	}
}

// The frames of every state: as the picture appears, while the pointer is over it, a moment after the pointer left, and at rest.
func TestTheLocksContactSheets(t *testing.T) {
	dir := os.Getenv("VFOX_PLUS_LOCKS_SHEET")
	if dir == "" {
		t.Skip("VFOX_PLUS_LOCKS_SHEET names the directory that the contact sheets of the locks are written to")
	}
	if raceDetector {
		t.Skip("the race detector draws many times slower")
	}
	only := os.Getenv("VFOX_PLUS_LOCKS_ONLY")
	sizes := []struct {
		name          string
		width, height float32
		over          mui.Point
	}{{"wide", 1100, 300, mui.Point{X: 560, Y: 190}}, {"narrow", 328, 260, mui.Point{X: 190, Y: 170}}}
	for _, size := range sizes {
		for _, look := range lockLooks {
			if only != "" && only != look.name && only != size.name {
				continue
			}
			var rows []image.Image
			for _, state := range lockStates() {
				spec := lockSpec(state.pipeline)
				d := lockWindow(t, size.width, size.height, look.seed, look.dark, func(k kit.Ctx) { picture.Activity(k, spec) })
				d.tester.MoveTo(mui.Point{X: -10, Y: -10})
				lockFrames(d, 300*time.Millisecond)
				entrance := d.tester.Image()
				if state.name == "running" {
					lockFrames(d, 1400*time.Millisecond)
				}
				mid := d.tester.Image()
				d.tester.MoveTo(size.over)
				lockFrames(d, 1200*time.Millisecond)
				touched := d.tester.Image()
				d.tester.MoveTo(mui.Point{X: -10, Y: -10})
				lockFrames(d, 6*time.Second)
				rest := d.tester.Image()
				name := size.name + "-" + look.name + "-" + state.name
				lockSave(t, dir, name+"-a-entrance", entrance)
				lockSave(t, dir, name+"-b-mid", mid)
				lockSave(t, dir, name+"-c-touched", touched)
				lockSave(t, dir, name+"-d-rest", rest)
				rows = append(rows, rest)
			}
			lockSave(t, dir, "all-"+size.name+"-"+look.name, lockStack(rows...))
		}
	}
}
