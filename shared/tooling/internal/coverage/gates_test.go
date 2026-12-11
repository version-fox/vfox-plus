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

package coverage

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// file is a source file of a profile: its path, its statements and how many of them the tests cover.
type file struct {
	path                string
	statements, covered int
}

// profileOf writes the lines of a profile for the files: a block that the tests run for the statements that they
// cover, and one that they do not run for the others.
func profileOf(files ...file) string {
	var out strings.Builder
	out.WriteString("mode: atomic\n")
	for _, f := range files {
		if f.covered > 0 {
			fmt.Fprintf(&out, "%s:1.1,2.2 %d 1\n", f.path, f.covered)
		}
		if f.statements > f.covered {
			fmt.Fprintf(&out, "%s:3.1,4.2 %d 0\n", f.path, f.statements-f.covered)
		}
	}
	return out.String()
}

// The files of a profile that every gate passes, by directory, and what is under it: 100 statements each, which
// the tests cover at 95%, 95%, 90%, 90%, 95% and 90%, and a package that no gate looks at.
func goodFiles() []file {
	const module = "github.com/version-fox/vfox-plus/mygo/"
	return []file{
		{module + "core/env/env.go", 100, 95},
		{module + "state/state.go", 100, 95},
		{module + "ui/ui.go", 100, 90},
		{module + "pair/pair.go", 100, 90},
		{module + "gateway/gateway.go", 100, 95},
		{module + "phone/screens/screens.go", 100, 90},
		{module + "internal/testsupport/support.go", 100, 0},
	}
}

// reportOf reports on a profile and returns what it printed, and whether every gate passed.
func reportOf(t *testing.T, profile string) (string, bool) {
	t.Helper()
	stats, err := summarize(strings.NewReader(profile))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	ok := report(stats, coreStateMinimum, strconv.Itoa(coreStateMinimum), &out)
	return out.String(), ok
}

// moved changes the directory that the files of a profile are in, as moving a package does.
func moved(files []file, from, to string) []file {
	out := make([]file, len(files))
	for i, f := range files {
		f.path = strings.Replace(f.path, from, to, 1)
		out[i] = f
	}
	return out
}

func TestTheFilesOfTheAreasAreTold(t *testing.T) {
	for path, want := range map[string]string{
		"github.com/version-fox/vfox-plus/mygo/core/env/env.go":        "core",
		"github.com/version-fox/vfox-plus/mygo/state/scene/scene.go":   "state",
		"github.com/version-fox/vfox-plus/mygo/ui/kit/kit.go":          "ui",
		"github.com/version-fox/vfox-plus/mygo/pair/pair.go":           "pair",
		"github.com/version-fox/vfox-plus/mygo/gateway/gateway.go":     "gateway",
		"github.com/version-fox/vfox-plus/mygo/phone/screens/root.go":  "phone",
		"github.com/version-fox/vfox-plus/mygo/main.go":                "other",
		"github.com/version-fox/vfox-plus/mygo/internal/core/core.go":  "other",
		"github.com/version-fox/vfox-plus/mygo/cmd/vfox-plus-gateway/": "other",
	} {
		if got := classify(path); got != want {
			t.Errorf("classify(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestAProfileThatEveryGatePasses(t *testing.T) {
	out, ok := reportOf(t, profileOf(goodFiles()...))
	if !ok {
		t.Fatalf("the gates fail on a good profile:\n%s", out)
	}
	for _, want := range []string{
		"core     95.0 % of 100 statements",
		"gateway  95.0 % of 100 statements",
		"pair     90.0 % of 100 statements",
		"phone    90.0 % of 100 statements",
		"core and state: 95.0 % (minimum 88 %)",
		"ui: 90.0 % (minimum 75 %)",
		"pair: 90.0 % (minimum 86 %)",
		"gateway: 95.0 % (minimum 93 %)",
		"phone: 90.0 % (minimum 89 %)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the report misses %q:\n%s", want, out)
		}
	}
}

// A profile that measured nothing of an area passes no gate on it: it read as fully covered, so that an empty profile, and
// one in which the files of the core had moved to another directory, were passed (the audit of b0a52d9).
func TestAnEmptyProfileMeasuredNothing(t *testing.T) {
	out, ok := reportOf(t, "mode: atomic\n")
	if ok {
		t.Fatalf("the gates pass an empty profile:\n%s", out)
	}
	for _, want := range []string{
		"core and state: no statements in /mygo/core/ or /mygo/state/, so nothing was measured (minimum 88 %)",
		"ui: no statements in /mygo/ui/, so nothing was measured (minimum 75 %)",
		"pair: no statements in /mygo/pair/, so nothing was measured (minimum 86 %)",
		"gateway: no statements in /mygo/gateway/, so nothing was measured (minimum 93 %)",
		"phone: no statements in /mygo/phone/, so nothing was measured (minimum 89 %)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the report misses %q:\n%s", want, out)
		}
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "empty.out")
	if err := os.WriteFile(path, []byte("mode: atomic\n"), 0o666); err != nil {
		t.Fatal(err)
	}
	if err := Run([]string{path}); err == nil {
		t.Error("Run passes an empty profile")
	}
}

// internal/core is not core: after the move the files are in the profile, in "other", and the gate sees none of the core. The
// state, which is left, does not make up for it, though the two are gated together.
func TestACoreThatMovedIsNotPassed(t *testing.T) {
	out, ok := reportOf(t, profileOf(moved(goodFiles(), "mygo/core/", "mygo/internal/core/")...))
	if ok {
		t.Fatalf("the gates pass a profile without the core:\n%s", out)
	}
	for _, want := range []string{
		"core and state: no statements in /mygo/core/, so nothing was measured (minimum 88 %)",
		"other   ",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the report misses %q:\n%s", want, out)
		}
	}

	// The profile of the audit: the files of the core where they were not found, and the user interface.
	out, ok = reportOf(t, "mode: set\nexample.com/mygo/internal/core/a.go:1.1,2.2 15 0\nexample.com/mygo/ui/b.go:1.1,2.2 10 1\n")
	if ok {
		t.Fatalf("the gates pass the profile of the audit:\n%s", out)
	}
	if want := "core and state: no statements in /mygo/core/ or /mygo/state/, so nothing was measured (minimum 88 %)"; !strings.Contains(out, want) {
		t.Errorf("the report misses %q:\n%s", want, out)
	}
}

func TestEveryGatedAreaHasToBeMeasured(t *testing.T) {
	for _, c := range []struct{ area, directory, line string }{
		{"core", "mygo/core/", "core and state: no statements in /mygo/core/, so nothing was measured (minimum 88 %)"},
		{"state", "mygo/state/", "core and state: no statements in /mygo/state/, so nothing was measured (minimum 88 %)"},
		{"ui", "mygo/ui/", "ui: no statements in /mygo/ui/, so nothing was measured (minimum 75 %)"},
		{"pair", "mygo/pair/", "pair: no statements in /mygo/pair/, so nothing was measured (minimum 86 %)"},
		{"gateway", "mygo/gateway/", "gateway: no statements in /mygo/gateway/, so nothing was measured (minimum 93 %)"},
		{"phone", "mygo/phone/", "phone: no statements in /mygo/phone/, so nothing was measured (minimum 89 %)"},
	} {
		t.Run(c.area, func(t *testing.T) {
			out, ok := reportOf(t, profileOf(moved(goodFiles(), c.directory, strings.Replace(c.directory, "mygo/", "mygo/internal/", 1))...))
			if ok {
				t.Fatalf("the gates pass a profile without %s:\n%s", c.area, out)
			}
			if !strings.Contains(out, c.line) {
				t.Errorf("the report misses %q:\n%s", c.line, out)
			}
		})
	}
}

// The core and the state, which the command line gates at 88% unless it says otherwise, and the code of the network have
// a floor, as the user interface has: below it the gate fails, and at it the gate passes. The floors are what the unit
// tests of CI covered on 2026-12-07 less about three points: 91.6% of core and state, 89.9% of pair, 96.5% of gateway and
// 92.1% of phone.
func TestTheCoreTheStateThePairingTheGatewayAndThePhoneHaveAFloor(t *testing.T) {
	const module = "github.com/version-fox/vfox-plus/mygo/"
	same := func(percent int) int { return percent }
	for _, c := range []struct {
		area    string
		path    string
		minimum int
		// covered is how many of the 100 statements of the file at path the tests cover for its gate to be at percent.
		covered func(percent int) int
	}{
		// The state, which covers 95 of its 100 statements, is gated together with the core.
		{"core and state", module + "core/env/env.go", 88, func(percent int) int { return 2*percent - 95 }},
		{"pair", module + "pair/pair.go", 86, same},
		{"gateway", module + "gateway/gateway.go", 93, same},
		{"phone", module + "phone/screens/screens.go", 89, same},
	} {
		t.Run(c.area, func(t *testing.T) {
			withCovered := func(percent int) []file {
				files := goodFiles()
				for i := range files {
					if files[i].path == c.path {
						files[i].covered = c.covered(percent)
					}
				}
				return files
			}
			if out, ok := reportOf(t, profileOf(withCovered(c.minimum)...)); !ok {
				t.Errorf("a profile that covers %d%% of %s fails:\n%s", c.minimum, c.area, out)
			}
			out, ok := reportOf(t, profileOf(withCovered(c.minimum-1)...))
			if ok {
				t.Fatalf("a profile that covers %d%% of %s passes:\n%s", c.minimum-1, c.area, out)
			}
			want := fmt.Sprintf("%s: %d.0 %% (minimum %d %%)", c.area, c.minimum-1, c.minimum)
			if !strings.Contains(out, want) {
				t.Errorf("the report misses %q:\n%s", want, out)
			}
		})
	}
}

// The floor of the core and the state is that of the package, as the others are: a workflow that still asks for 85% has
// them at 88%, and one that asks for more gets more.
func TestTheCommandLineDoesNotLowerTheFloorOfTheCoreAndTheState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cover.out")
	// at writes a profile that covers the core and the state together at percent; the state covers 95 of its 100.
	at := func(percent int) {
		files := goodFiles()
		files[0].covered = 2*percent - 95
		if err := os.WriteFile(path, []byte(profileOf(files...)), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	at(87)
	for _, args := range [][]string{{path}, {path, "85"}, {path, "87"}} {
		if err := Run(args); err == nil {
			t.Errorf("vfxtool coverage %q passes the core and the state at 87%%", args[1:])
		}
	}
	at(88)
	if err := Run([]string{path, "85"}); err != nil {
		t.Errorf("the core and the state at 88%%: %v", err)
	}
	if err := Run([]string{path, "89"}); err == nil {
		t.Error("a minimum of 89% passes the core and the state at 88%")
	}
}

// The other gates are as they were: the arithmetic of a hand-made profile of the audit, core 10/15, state 20/20 and ui
// 24/40, which printed 85.7 % and 60.0 %.
func TestTheArithmeticOfTheGatesIsThatOfTheAudit(t *testing.T) {
	files := goodFiles()
	files[0] = file{"github.com/version-fox/vfox-plus/mygo/core/env/env.go", 15, 10}
	files[1] = file{"github.com/version-fox/vfox-plus/mygo/state/state.go", 20, 20}
	files[2] = file{"github.com/version-fox/vfox-plus/mygo/ui/ui.go", 40, 24}
	out, ok := reportOf(t, profileOf(files...))
	if ok {
		t.Fatalf("a ui at 60%% passes:\n%s", out)
	}
	for _, want := range []string{"core and state: 85.7 % (minimum 88 %)", "ui: 60.0 % (minimum 75 %)"} {
		if !strings.Contains(out, want) {
			t.Errorf("the report misses %q:\n%s", want, out)
		}
	}
}
