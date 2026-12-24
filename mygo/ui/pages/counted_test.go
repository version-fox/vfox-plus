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

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// A line with a number in it that changes while it is watched rolls the number and says the line whole (counted.go).

func TestALineIsCutAtItsNumber(t *testing.T) {
	for _, c := range []struct {
		text          string
		n             int
		before, after string
		ok            bool
	}{
		{"3 versions", 3, "", " versions", true},
		{"Used in 12 projects", 12, "Used in ", " projects", true},
		{"12 files", 2, "12 files", "", false},
		{"2 of 12 files", 12, "2 of ", " files", true},
		{"No version installed", 0, "No version installed", "", false},
		{"another 2, then 22", 22, "another 2, then ", "", true},
		{"1.5 GB in 5 versions", 5, "1.5 GB in ", " versions", true},
		{"1,500 files, 500 new", 500, "1,500 files, ", " new", true},
		{"v1.2.3 · 2 uses", 2, "v1.2.3 · ", " uses", true},
		{"Installed 5.", 5, "Installed ", ".", true},
		{"5, 6 and 7", 6, "5, ", " and 7", true},
		{"另有 7 个运行中", 7, "另有 ", " 个运行中", true},
		{"3 versions", -1, "3 versions", "", false},
	} {
		before, after, ok := pages.SplitAtNumber(c.text, c.n)
		if before != c.before || after != c.after || ok != c.ok {
			t.Errorf("SplitAtNumber(%q, %d) = %q, %q, %v; want %q, %q, %v", c.text, c.n, before, after, ok, c.before, c.after, c.ok)
		}
	}
}

// versionsLine is the line of a count of versions as the languages say it.
func versionsLine(n int) string {
	switch n {
	case 0:
		return "No version installed"
	case 1:
		return "1 version"
	}
	return fmt.Sprintf("%d versions", n)
}

// countedWindow draws a counted line of the count that the signal holds, in a theme that asks for less motion where still says so.
func countedWindow(t *testing.T, count *ui.Signal[int], still bool) *ui.Tester {
	t.Helper()
	loadIcons(t)
	env := kit.NewEnv(kit.NewTheme(testSeed, false, still, 1))
	env.Reg.CollectText = true
	tt := ui.NewTesterWith(func() {
		env.Window(func() {
			k := kit.Ctx{Env: env}
			ui.Column().Children(func() {
				pages.Counted(k, func() string { return versionsLine(count.Get()) }, count.Get, kit.Type(kit.BodyMedium), k.Colors().OnSurfaceVariant)
			})
		})
	}, 360, 200, ui.TesterOptions{ReduceMotion: still, Preferences: ui.Preferences{ReduceMotion: still, TextScale: 1}})
	t.Cleanup(tt.Close)
	return tt
}

func has(tt *ui.Tester, text string) bool { return slices.Contains(tt.Texts(), text) }

// The line is said whole, whatever the count is, and the number rolls as it changes and is in its place after: the window asks for no frame
// once it has rolled, and none at rest.
func TestTheNumberOfALineRollsAndTheLineIsSaidWhole(t *testing.T) {
	count := ui.NewSignal(3)
	tt := countedWindow(t, count, false)
	tt.Advance(time.Second)
	if !has(tt, "3 versions") {
		t.Fatalf("the line is not said whole: %q", tt.Texts())
	}
	if tt.Animating() || tt.FrameRequested() {
		t.Fatalf("the line at rest asks for frames")
	}
	frames := tt.Stats().Frames
	tt.Advance(time.Second)
	if got := tt.Stats().Frames - frames; got != 0 {
		t.Fatalf("%d frames were drawn at rest", got)
	}
	count.Set(4)
	tt.Frame()
	rolling := false
	for range 30 {
		tt.Frame()
		rolling = rolling || tt.Animating()
	}
	if !rolling {
		t.Errorf("the number changed and did not roll")
	}
	tt.Advance(time.Second)
	if !has(tt, "4 versions") || !has(tt, "4") || !has(tt, " versions") {
		t.Errorf("the line does not say 4 versions after the number rolled, as a number and its words: %q", tt.Texts())
	}
	if tt.Animating() || tt.FrameRequested() {
		t.Errorf("the line asks for frames after the number rolled")
	}
	// One version and none say other words than the others: the line says them, and a line with no number is a text.
	count.Set(1)
	tt.Advance(time.Second)
	if !has(tt, "1 version") {
		t.Errorf("one version is not said as one: %q", tt.Texts())
	}
	count.Set(0)
	tt.Advance(time.Second)
	if !has(tt, "No version installed") || has(tt, "0 versions") {
		t.Errorf("no version is not said as none: %q", tt.Texts())
	}
	count.Set(5)
	tt.Advance(time.Second)
	if !has(tt, "5 versions") {
		t.Errorf("the line does not come back to a number: %q", tt.Texts())
	}
}

// Where the theme or the desktop asks for less motion the number is in its place at once: the change draws one frame and no more.
func TestTheNumberOfALineIsInItsPlaceAtOnceWhereTheThemeAsksForLessMotion(t *testing.T) {
	count := ui.NewSignal(3)
	tt := countedWindow(t, count, true)
	tt.Advance(time.Second)
	count.Set(4)
	tt.Frame()
	tt.Frame()
	if tt.Animating() || tt.FrameRequested() {
		t.Errorf("the number rolled where the theme asks for less motion")
	}
	if !has(tt, "4 versions") {
		t.Errorf("the line does not say 4 versions: %q", tt.Texts())
	}
}
