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

import (
	"bytes"
	"image"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/assets"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// drawing is a picture in a window without a window.
type drawing struct {
	t      *testing.T
	env    *kit.Env
	tester *mui.Tester
	closed bool
}

// draw shows what build builds in a window of width by height dp, in the light
// theme or the dark.
func draw(t *testing.T, width, height float32, dark, reduced bool, build func(k kit.Ctx)) *drawing {
	t.Helper()
	return drawScaled(t, width, height, 1, dark, reduced, build)
}

// drawScaled is draw with the text of the system scaled by text. The test ends by checking that the window kept to the
// rules of mygo's signals (checkReactive).
func drawScaled(t *testing.T, width, height float32, text float32, dark, reduced bool, build func(k kit.Ctx)) *drawing {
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
	env := kit.NewEnv(kit.NewTheme(settings.DefaultSeedColor, dark, false, text))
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

// close checks that the window kept to the rules of mygo's signals (checkReactive), and closes it, once. It lets the
// window go: its text system goes back to the Testers of mygo once nothing reaches the window, and the next Tester takes
// it, emptied, rather than make one.
func (d *drawing) close() {
	if d.closed {
		return
	}
	d.closed = true
	checkReactive(d.t, d.tester)
	d.tester.Close()
	d.tester, d.env = nil, nil
}

// repaint paints the pictures of the window again in a frame, as each frame of mygo 0.11 did: a frame of mygo 1.0
// paints only what changed.
func (d *drawing) repaint() { d.env.Reg.Snapshot(d.tester.Frame) }

// newTester is a tester of view in a window of width by height dp, which the test checks as it ends (checkReactive),
// and closes.
func newTester(t testing.TB, view func(), width, height float32) *mui.Tester {
	t.Helper()
	tester := mui.NewTester(view, width, height)
	t.Cleanup(func() {
		checkReactive(t, tester)
		tester.Close()
	})
	return tester
}

// checkReactive holds what a window made to the rules of mygo's signals: nothing read once in a view's body that changes,
// no signal written in a body, an effect, a memo or a binding, no watch or effect that follows nothing, and no store
// written outside its Update.
func checkReactive(t testing.TB, tester *mui.Tester) {
	t.Helper()
	if found := tester.Untracked(); len(found) > 0 {
		t.Errorf("signals read once in a view's body: %q", found)
	}
	if found := tester.OwnedWrites(); len(found) > 0 {
		t.Errorf("signals written where they may not be: %q", found)
	}
	if found := tester.StaticEffects(); len(found) > 0 {
		t.Errorf("watches and effects that follow nothing: %q", found)
	}
	if found := tester.StoreWrites(); len(found) > 0 {
		t.Errorf("stores written outside their Update: %q", found)
	}
}

// advance lets time pass, frame by frame.
func (d *drawing) advance(by time.Duration) {
	for step := 100 * time.Millisecond; by > 0; by -= step {
		d.tester.Advance(min(step, by))
	}
}

// picture is what the window shows, which is kept as name.png in the directory
// that VFOX_PLUS_SNAPSHOTS names, if it is set.
func (d *drawing) picture(name string) image.Image {
	d.t.Helper()
	img := d.tester.Image()
	if dir := os.Getenv("VFOX_PLUS_SNAPSHOTS"); dir != "" {
		var encoded bytes.Buffer
		if err := png.Encode(&encoded, img); err != nil {
			d.t.Fatal(err)
		}
		if err := os.MkdirAll(dir, 0o750); err != nil { //nolint:gosec // The directory is the choice of whoever looks.
			d.t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name+".png"), encoded.Bytes(), 0o600); err != nil { //nolint:gosec // Likewise.
			d.t.Fatal(err)
		}
	}
	return img
}

// differs counts the pixels of a that b has otherwise.
func differs(a, b image.Image) int {
	count := 0
	bounds := a.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r1, g1, b1, _ := a.At(x, y).RGBA()
			r2, g2, b2, _ := b.At(x, y).RGBA()
			if r1 != r2 || g1 != g2 || b1 != b2 {
				count++
			}
		}
	}
	return count
}
