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

package build

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseArgs(t *testing.T) {
	cfg, err := parseArgs([]string{"dist/mygo"})
	if err != nil {
		t.Fatalf("parseArgs: %v", err)
	}
	if cfg.e2e {
		t.Error("e2e = true, want false")
	}
	if cfg.output != "dist/mygo" {
		t.Errorf("output = %q, want %q", cfg.output, "dist/mygo")
	}
	if got := cfg.tags(); got != "mygo_noinspector" {
		t.Errorf("tags = %q, want %q", got, "mygo_noinspector")
	}

	cfg, err = parseArgs([]string{"--e2e", "dist/mygo"})
	if err != nil {
		t.Fatalf("parseArgs --e2e: %v", err)
	}
	if !cfg.e2e {
		t.Error("e2e = false, want true")
	}
	if got := cfg.tags(); got != "e2e" {
		t.Errorf("tags = %q, want %q", got, "e2e")
	}

	cfg, err = parseArgs([]string{"--e2e", "--root", "/tmp/mygo", "dist/mygo"})
	if err != nil {
		t.Fatalf("parseArgs --root: %v", err)
	}
	if cfg.root != "/tmp/mygo" {
		t.Errorf("root = %q, want %q", cfg.root, "/tmp/mygo")
	}

	if _, err := parseArgs(nil); err == nil {
		t.Error("parseArgs(nil) = nil, want usage error")
	}
	if _, err := parseArgs([]string{"--e2e"}); err == nil {
		t.Error("parseArgs(--e2e) = nil, want usage error")
	}
	if _, err := parseArgs([]string{"a", "b"}); err == nil {
		t.Error("parseArgs two outputs = nil, want usage error")
	}
}

func TestTheApplicationOfWindowsHasNoConsole(t *testing.T) {
	for goos, windows := range map[string]bool{"windows": true, "linux": false} {
		flags := config{goos: goos}.ldflags()
		if got := strings.Contains(flags, "-H=windowsgui"); got != windows {
			t.Errorf("%s: ldflags %q", goos, flags)
		}
	}
}

// GOOS of the environment is the target of go build, so it is the one of the flags and resources too.
func TestTheTargetIsTheOneOfTheEnvironment(t *testing.T) {
	t.Setenv("GOOS", "windows")
	t.Setenv("GOARCH", "arm64")
	if got := (config{}); got.targetGoos() != "windows" || got.targetGoarch() != "arm64" {
		t.Errorf("target %s/%s, want windows/arm64", got.targetGoos(), got.targetGoarch())
	}
	if got := (config{goos: "linux", goarch: "amd64"}); got.targetGoos() != "linux" || got.targetGoarch() != "amd64" {
		t.Errorf("target %s/%s, want the one of the flags", got.targetGoos(), got.targetGoarch())
	}
}

func TestResolveOutput(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := os.Chdir(cwd); err != nil {
			t.Fatal(err)
		}
	}()
	tmp := t.TempDir()
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}

	got, err := resolveOutput("dist/mygo")
	if err != nil {
		t.Fatalf("resolveOutput: %v", err)
	}
	want := filepath.Join(tmp, "dist", "mygo")
	if got != want {
		t.Errorf("resolveOutput = %q, want %q", got, want)
	}
	if fi, err := os.Stat(filepath.Join(tmp, "dist")); err != nil || !fi.IsDir() {
		t.Errorf("output parent not created: %v", err)
	}
	if !filepath.IsAbs(got) {
		t.Errorf("resolveOutput = %q, want absolute path", got)
	}

	if _, err := resolveOutput(""); err == nil {
		t.Error("resolveOutput(\"\") = nil, want error")
	}
}
