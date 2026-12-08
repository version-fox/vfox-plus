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

package kit

import (
	"bytes"
	"image"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/assets"
)

const testSeed = 0xFFF28C1B

var loadIconsOnce sync.Once

// loadTestIcons registers the icons that `vfxtool prepare` collected.
func loadTestIcons(t testing.TB) {
	t.Helper()
	var err error
	loadIconsOnce.Do(func() {
		var table []byte
		var files fs.FS
		if table, err = assets.Files.ReadFile("icons.json"); err != nil {
			return
		}
		if files, err = fs.Sub(assets.Files, "icons"); err != nil {
			return
		}
		err = LoadIcons(table, files)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// testEnv is the environment of a window with the theme of the vfox orange, whose registry collects the widgets for the
// census.
func testEnv(t testing.TB, dark bool) *Env {
	t.Helper()
	loadTestIcons(t)
	env := NewEnv(NewTheme(testSeed, dark, false, 1))
	env.Reg.CollectText = true
	return env
}

// view is the view of a window of the environment, whose pages build makes, as the application's is.
func view(env *Env, build func(k Ctx)) func() {
	return func() { env.Window(func() { build(Ctx{Env: env}) }) }
}

// newTester is a tester of the view that build makes in the window of env, which the test checks as it ends
// (checkReactive), and closes.
func newTester(t testing.TB, env *Env, build func(k Ctx), width, height float32, o ui.TesterOptions) *ui.Tester {
	t.Helper()
	tester := ui.NewTesterWith(view(env, build), width, height, o)
	t.Cleanup(func() {
		checkReactive(t, tester)
		tester.Close()
	})
	return tester
}

// motionOptions are the settings of a window whose desktop asks for less motion, or does not, at the usual size of text.
func motionOptions(reduced bool) ui.TesterOptions {
	return ui.TesterOptions{ReduceMotion: reduced, Preferences: ui.Preferences{ReduceMotion: reduced, TextScale: 1}}
}

// checkReactive holds what a window made to the rules of mygo's signals: nothing read once in a view's body that changes,
// no signal written in a body, an effect, a memo or a binding, no watch or effect that follows nothing, and no store
// written outside its Update.
func checkReactive(t testing.TB, tester *ui.Tester) {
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

// snapshot renders what build draws to a file in the directory that VFOX_PLUS_SNAPSHOTS
// names, if it is set: the way to look at the components.
func snapshot(t testing.TB, env *Env, name string, w, h float32, build func(k Ctx)) {
	t.Helper()
	tester := newTester(t, env, build, w, h, motionOptions(true))
	tester.Frame()
	saveImage(t, name, tester.Image())
}

// saveImage writes an image to the directory that VFOX_PLUS_SNAPSHOTS names, if
// it is set.
func saveImage(t testing.TB, name string, img image.Image) {
	t.Helper()
	dir := os.Getenv("VFOX_PLUS_SNAPSHOTS")
	if dir == "" {
		return
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o750); err != nil { //nolint:gosec // The directory is the choice of whoever looks at the pages.
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".png"), encoded.Bytes(), 0o600); err != nil { //nolint:gosec // Likewise.
		t.Fatal(err)
	}
}
