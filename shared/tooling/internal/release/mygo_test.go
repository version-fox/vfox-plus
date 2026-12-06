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

package release

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// TestTheMygoCLIIsTheFrameworkOfTheModule keeps the two versions of mygo in step: the CLI that builds the phone app,
// MYGO_VERSION of mygo/phone/versions.env, which the release installs, and the module that the application is built
// with, which mygo/go.mod requires and Dependabot updates alone.
func TestTheMygoCLIIsTheFrameworkOfTheModule(t *testing.T) {
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "mygo", filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	version := func(name, text, pattern string) string {
		t.Helper()
		found := regexp.MustCompile(pattern).FindAllStringSubmatch(text, -1)
		if len(found) != 1 {
			t.Fatalf("mygo/%s names the version of mygo %d times, want once", name, len(found))
		}
		return found[0][1]
	}
	cli := version("phone/versions.env", read("phone/versions.env"), `(?m)^MYGO_VERSION=(\S+)\s*$`)
	module := version("go.mod", read("go.mod"), `(?m)^(?:require)?\s*github\.com/egoist/mygo v(\S+)`)
	if cli != module {
		t.Errorf("mygo/phone/versions.env installs the mygo CLI %s, but mygo/go.mod requires mygo %s: keep them in step", cli, module)
	}
}
