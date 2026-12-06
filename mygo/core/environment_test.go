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
	"slices"
	"testing"

	core "github.com/version-fox/vfox-plus/mygo/core"
)

// The home folder of vfox is that of os.UserHomeDir: %USERPROFILE% on Windows,
// whatever HOME says there, and $HOME elsewhere.
func TestHomeDirectory(t *testing.T) {
	for _, c := range []struct {
		goos        string
		environment map[string]string
		want        string
	}{
		{"windows", map[string]string{"HOME": `D:\home\me`, "USERPROFILE": `C:\Users\me`}, `C:\Users\me`},
		{"windows", map[string]string{"HOME": `D:\home\me`, "UserProfile": `C:\Users\me`}, `C:\Users\me`},
		{"windows", map[string]string{"home": `D:\home\me`}, `D:\home\me`},
		{"windows", map[string]string{"USERPROFILE": ` C:\Users\me `}, `C:\Users\me`},
		{"windows", map[string]string{}, ""},
		{"linux", map[string]string{"HOME": "/home/me", "USERPROFILE": "/mnt/c/Users/me"}, "/home/me"},
		{"linux", map[string]string{"USERPROFILE": "/mnt/c/Users/me"}, ""},
		{"darwin", map[string]string{"home": "/Users/me"}, ""},
	} {
		if got := core.HomeDirectory(c.goos, c.environment); got != c.want {
			t.Errorf("%s %v: %q, want %q", c.goos, c.environment, got, c.want)
		}
	}
}

// Windows takes the names of variables whatever their case, and other systems do
// not.
func TestVariable(t *testing.T) {
	environment := map[string]string{"Path": `C:\tools`, "SYSTEMROOT": `C:\Windows`, "HOME": "/home/me"}
	for _, c := range []struct{ goos, name, want string }{
		{"windows", "PATH", `C:\tools`},
		{"windows", "SystemRoot", `C:\Windows`},
		{"windows", "HOME", "/home/me"},
		{"windows", "ProgramFiles", ""},
		{"linux", "Path", `C:\tools`},
		{"linux", "PATH", ""},
		{"darwin", "home", ""},
	} {
		if got := core.Variable(c.goos, environment, c.name); got != c.want {
			t.Errorf("%s %s: %q, want %q", c.goos, c.name, got, c.want)
		}
	}
	// The variable of the very name counts first.
	if got := core.Variable("windows", map[string]string{"PATH": "a", "Path": "b"}, "Path"); got != "b" {
		t.Errorf("got %q", got)
	}
	// Of those that only differ in case, it is the same one every time.
	for range 50 {
		if got := core.Variable("windows", map[string]string{"PATH": "a", "Path": "b", "path": "c"}, "pAtH"); got != "a" {
			t.Fatalf("got %q", got)
		}
	}
}

// The environment that a process gets does not depend on the order of a map: it is
// in the order of the names, and on Windows, which takes names whatever their case,
// holds one of the variables that differ in it alone.
func TestEnvironmentList(t *testing.T) {
	environment := map[string]string{"Path": `C:\Windows`, "PATH": `D:\tools`, "SystemRoot": `C:\Windows`, "systemroot": `E:\Windows`, "ZED": "z", "A": "a=b", "EMPTY": ""}
	for range 50 {
		got := core.EnvironmentList("windows", environment)
		want := []string{"A=a=b", "EMPTY=", `PATH=D:\tools`, `SystemRoot=C:\Windows`, "ZED=z"}
		if !slices.Equal(got, want) {
			t.Fatalf("windows: %q, want %q", got, want)
		}
		// Elsewhere the names are the names that they are.
		got = core.EnvironmentList("linux", environment)
		want = []string{"A=a=b", "EMPTY=", `PATH=D:\tools`, `Path=C:\Windows`, `SystemRoot=C:\Windows`, "ZED=z", `systemroot=E:\Windows`}
		if !slices.Equal(got, want) {
			t.Fatalf("linux: %q, want %q", got, want)
		}
	}
	// Nothing is no environment, not that of the application, which nil would be.
	for _, goos := range []string{"windows", "linux"} {
		if got := core.EnvironmentList(goos, nil); got == nil || len(got) != 0 {
			t.Errorf("%s: %#v", goos, got)
		}
	}
}
