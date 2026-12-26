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

package core_test

import (
	"strings"
	"testing"

	core "github.com/version-fox/vfox-plus/mygo/core"
)

func TestIsPath(t *testing.T) {
	for name, want := range map[string]bool{
		// The payloads of version-fox/vfox#899, and what a path can look like.
		"x/../../../../Documents": true, "x?/../../../../.ssh": true, "../x": true, "a/b": true, `a\b`: true, `..\..\x`: true,
		"/etc": true, `C:\x`: true, ".": true, "..": true, "x/": true,
		// Names of versions that plugins use.
		"": false, "24.11.1": false, "21.0.8+9-tem": false, "3.47.0-stable": false, "lts": false, "v1.2": false, "...": false,
		"..x": false, "x..": false, "1..2": false, "1.0.0-rc.1": false, ".x": false,
	} {
		if got := core.IsPath(name); got != want {
			t.Errorf("IsPath(%q) = %v, want %v", name, got, want)
		}
	}
}

// The name of a plugin is what vfox can store: vfox 1.1.0 writes it as a bare key
// into .vfox.toml, where `+` breaks the file and `.` makes a table, and looks it up
// in lower case (version-fox/vfox#883); a later vfox refuses what is not a letter
// followed by letters, digits, `_` and `-`.
func TestIsValidPluginName(t *testing.T) {
	for name, want := range map[string]bool{
		"nodejs": true, "java": true, "a": true, "a1": true, "my_test": true, "my-test": true, "vfox-java2": true,
		strings.Repeat("a", core.MaxPluginName): true,
		// The names of the issue, and what else vfox cannot store.
		"my+test": false, "my.test": false, "MyTest": false, "Java": false, "1abc": false, "a..b": false, "x+y": false,
		"-x": false, "_x": false, "": false, "a b": false, "a/b": false, `a\b`: false, ".": false, "..": false, "é": false,
		"java\n": false, strings.Repeat("a", core.MaxPluginName+1): false,
	} {
		if got := core.IsValidPluginName(name); got != want {
			t.Errorf("IsValidPluginName(%q) = %v, want %v", name, got, want)
		}
	}
}

// A version is what the plugins give, and not what a flag, a path, a shell or the end of a word is made of. The client of vfox holds
// every command to this rule (the tests of the client run it through every command), and the settings hold the versions of the
// groups of a file to it, so that the two cannot differ.
func TestIsValidVersion(t *testing.T) {
	for version, want := range map[string]bool{
		// What the plugins give: letters of any script, digits, and `. - _ + ~ : ,` between them.
		"22.11.0": true, "v1.2.3": true, "21.0.5+11-tem": true, "3.13.0rc1": true, "2024.12.25-1": true, "jdk8u432-b06": true,
		"graalpy-community-24.1.0": true, "1.0.0_5": true, "0.1.0~beta": true, "1:2.3": true, "1.0,2": true, "8.0.0é": true,
		"latest": true, "lts": true, "...": true, "1..2": true, "..x": true, "x..": true, ".x": true, "1.2=3": true, "%1": true, "^1.2": true,
		// A flag, and none.
		"": false, "-1": false, "--all": false,
		// A path (see IsPath).
		".": false, "..": false, "../1": false, "a/b": false, `a\b`: false, "x/../../../../Documents": false,
		// White space, control and format characters, whichever script they are of.
		"1 2": false, " 1": false, "1 ": false, "1\t2": false, "1\n2": false, "1\v2": false, "1\x002": false, "1\u00852": false,
		"1\u00a02": false, "1\u20282": false, "1\u30002": false, "1\x1b2": false, "1\x7f2": false,
		"1\u200b2": false, "1\u202e2": false, "1\ufeff2": false,
		// The `@` that separates a version from its plugin, and what a shell reads as more than a name.
		"a@b": false, "1.0$(curl${IFS}x|sh)": false, "1.0`id`": false, "$HOME": false, "1.0;reboot": false, "1.0|sh": false,
		"1.0&calc": false, "1.0>x": false, "1.0<x": false,
	} {
		if got := core.IsValidVersion(version); got != want {
			t.Errorf("IsValidVersion(%q) = %v, want %v", version, got, want)
		}
	}
	// Each character that a shell gives a meaning, at the start, in the middle and at the end.
	for _, character := range strings.Split("$ ( ) ; | & < > ` ' \" \\ * ? ! { } [ ] #", " ") {
		for _, version := range []string{"1.0" + character + "x", character + "1.0", "1.0" + character} {
			if core.IsValidVersion(version) {
				t.Errorf("IsValidVersion(%q) = true", version)
			}
		}
	}
}

// What follows the name of a plugin in `vfox search` is one argument that vfox cannot take for a flag: not none, not a flag, and
// not several words or a word with a character that no one sees.
func TestIsValidSearchArgument(t *testing.T) {
	for argument, want := range map[string]bool{
		"tem": true, "all": true, "x1": true, "unknown-choice": true, "é": true, "a_b": true, "1.2": true, "a-b": true, "+x": true,
		"": false, "-": false, "-a": false, "--all": false, " ": false, " tem": false, "tem ": false, "a b": false, "a\tb": false,
		"a\nb": false, "a\u00a0b": false, "a\u20282": false, "a\u00852": false, "a\x002": false, "a\x1b2": false, "a\x7f2": false,
	} {
		if got := core.IsValidSearchArgument(argument); got != want {
			t.Errorf("IsValidSearchArgument(%q) = %v, want %v", argument, got, want)
		}
	}
}
