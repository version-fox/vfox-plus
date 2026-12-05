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
