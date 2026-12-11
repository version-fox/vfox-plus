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
