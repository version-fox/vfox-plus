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

package vfox_test

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
)

// homeVariable is the variable of the home folder of vfox on this machine.
func homeVariable() string {
	if runtime.GOOS == "windows" {
		return "USERPROFILE"
	}
	return "HOME"
}

// The data directories are found as vfox 1.1 finds them: the legacy folder in the
// home where it is there and .vfox otherwise, VFOX_HOME, then storage.sdkPath, in
// that order and each once.
func TestDataDirectoriesAreThoseOfVfox(t *testing.T) {
	home := t.TempDir()
	shared := filepath.Join(t.TempDir(), "shared")
	storage := filepath.Join(t.TempDir(), "sdks")
	environment := map[string]string{homeVariable(): home}

	got := vfox.DataDirectories(runtime.GOOS, environment, "")
	if want := []string{filepath.Join(home, ".vfox")}; !reflect.DeepEqual(got, want) {
		t.Errorf("a new home: got %q, want %q", got, want)
	}
	if err := os.Mkdir(filepath.Join(home, ".version-fox"), 0o750); err != nil {
		t.Fatal(err)
	}
	environment["VFOX_HOME"] = shared
	got = vfox.DataDirectories(runtime.GOOS, environment, storage)
	if want := []string{filepath.Join(home, ".version-fox"), shared, storage}; !reflect.DeepEqual(got, want) {
		t.Errorf("with VFOX_HOME and storage.sdkPath: got %q, want %q", got, want)
	}
	// A folder that comes twice is locked once, and a path that is not whole, which
	// vfox takes from the folder that it runs in, not at all.
	environment["VFOX_HOME"] = filepath.Join(home, ".version-fox") + string(filepath.Separator)
	got = vfox.DataDirectories(runtime.GOOS, environment, "relative")
	if want := []string{filepath.Join(home, ".version-fox")}; !reflect.DeepEqual(got, want) {
		t.Errorf("twice the same folder: got %q, want %q", got, want)
	}
	// Without a home folder, vfox does not run.
	if got := vfox.DataDirectories(runtime.GOOS, map[string]string{"VFOX_HOME": shared}, storage); got != nil {
		t.Errorf("without a home: got %q", got)
	}
}

// The folder of the installations is the value that `vfox config storage.sdkPath`
// prints last, empty where none is set.
func TestStoragePathIsWhatVfoxPrints(t *testing.T) {
	for _, c := range []struct{ stdout, want string }{
		{"/data/sdks\n", "/data/sdks"},
		{"\n", ""},
		{"", ""},
		{"A new version of vfox is out.\n/data/sdks\r\n", "/data/sdks"},
		{"A new version of vfox is out.\n\n", ""},
		{"/data/sdks\n\n", "/data/sdks"},
	} {
		runner := testsupport.NewFakeProcessRunner().On("config storage.sdkPath", core.ProcessOutput{Stdout: c.stdout})
		got, err := vfox.NewClient(runner, testConfig()).StoragePath()
		if err != nil || got != c.want {
			t.Errorf("%q: got %q, %v, want %q", c.stdout, got, err, c.want)
		}
	}
	// A vfox that fails says so.
	runner := testsupport.NewFakeProcessRunner().On("config storage.sdkPath", core.ProcessOutput{ExitCode: 1, Stderr: "broken\n"})
	if got, err := vfox.NewClient(runner, testConfig()).StoragePath(); err == nil {
		t.Errorf("a vfox that failed gave %q", got)
	}
}
