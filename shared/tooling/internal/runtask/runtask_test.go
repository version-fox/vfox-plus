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

package runtask

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestValidTask(t *testing.T) {
	for _, task := range []string{
		"deps",
		"check",
		"build",
		"e2e",
		"measure",
		"screenshots-build",
		"package",
		"install-test",
		"shell",
	} {
		if !ValidTask(task) {
			t.Errorf("ValidTask(%q) = false, want true", task)
		}
	}
	// The pictures are no task of the sandbox image any more: they are taken in the image of a GNOME Shell (vfxtool sandbox).
	for _, task := range []string{"", "test", "Check", "install_test", "all", "screenshots"} {
		if ValidTask(task) {
			t.Errorf("ValidTask(%q) = true, want false", task)
		}
	}
}

func TestLoadEnv(t *testing.T) {
	e := loadEnv()
	if e.src == "" || e.out == "" || e.work == "" {
		t.Fatalf("loadEnv has empty fields: %+v", e)
	}
	t.Setenv("SRC", "/r")
	t.Setenv("OUT", "/o")
	t.Setenv("WORK", "/w")
	e = loadEnv()
	if e.src != "/r" || e.out != "/o" || e.work != "/w" {
		t.Fatalf("loadEnv ignores the environment: %+v", e)
	}
	_ = os.Unsetenv("SRC")
}

// testerHead must end with setting HOME, and must only use runuser when the
// process does not already run as tester: only root may use runuser, so a
// nested runuser (tester through tester) fails.
func TestTesterHead(t *testing.T) {
	head := testerHead()
	if len(head) < 2 || head[len(head)-2] != "env" || head[len(head)-1] != "HOME=/home/tester" {
		t.Fatalf("testerHead() = %q, want [... env HOME=/home/tester]", head)
	}
	if alreadyTester() && head[0] != "env" {
		t.Errorf("already tester, but testerHead() starts with %q, want direct env", head[0])
	}
	if !alreadyTester() && head[0] != "runuser" {
		t.Errorf("not tester, but testerHead() starts with %q, want runuser", head[0])
	}
}

func TestDependsComplete(t *testing.T) {
	// The installation test checks these against ldd on Ubuntu 26.04; the
	// constant must stay a comma-separated list with the fonts alternative.
	// mygo 1.0 loads GTK 4 and refuses one older than 4.14.
	for _, dep := range []string{"libc6", "libgtk-4-1 (>= 4.14)", "fonts-ubuntu | fonts-noto-core"} {
		found := false
		for _, part := range splitList(Depends) {
			if part == dep {
				found = true
			}
		}
		if !found {
			t.Errorf("Depends %q misses %q", Depends, dep)
		}
	}
	if Recommends == "" {
		t.Error("Recommends must not be empty")
	}
	// GTK 3, which mygo 0.11 loaded, and WebKitGTK, which the desktop never loads (it shows no web page), are not
	// what the application needs.
	for _, old := range []string{"libgtk-3", "webkit"} {
		if strings.Contains(Depends, old) || strings.Contains(Recommends, old) {
			t.Errorf("Depends %q or Recommends %q names %s, which the application does not load", Depends, Recommends, old)
		}
	}
	// GTK 4 speaks to the accessibility bus itself, which no other package that the application depends on brings in.
	if !slices.Contains(splitList(Recommends), "at-spi2-core") {
		t.Errorf("Recommends %q misses at-spi2-core, the accessibility bus that screen readers reach the window through", Recommends)
	}
	// The icon in the tray needs no library of its own: the application speaks the protocol of the
	// panels over the session bus, so neither list names a library for it.
	if strings.Contains(Depends, "appindicator") || strings.Contains(Recommends, "appindicator") {
		t.Errorf("Depends %q or Recommends %q names a library of the tray icon, which the application does not load", Depends, Recommends)
	}
}

func splitList(s string) []string {
	var parts []string
	start := 0
	for i := 0; i <= len(s); i++ {
		if i == len(s) || s[i] == ',' {
			part := s[start:i]
			for len(part) > 0 && (part[0] == ' ' || part[0] == '\t') {
				part = part[1:]
			}
			for len(part) > 0 && (part[len(part)-1] == ' ' || part[len(part)-1] == '\t') {
				part = part[:len(part)-1]
			}
			parts = append(parts, part)
			start = i + 1
		}
	}
	return parts
}

// The tests of the tooling read files of the repository by their path from its root (repositoryFile, readRepository),
// and the sandbox runs them in its copy of the repository: the copy holds each of them, as a checkout of CI does.
// Before, it left out opencode.jsonc, and the test of the rules of OpenCode failed in the sandbox only. This test sees
// the paths that a test writes out; readRepository checks the others, such as a path in a list, when it reads them
// (Copies): the tests of the dev container read .devcontainer/Dockerfile so, which the copy left out too.
func TestTheCopyOfTheRepositoryHoldsWhatTheTestsOfTheToolingRead(t *testing.T) {
	read := map[string][]string{}
	call := regexp.MustCompile(`(?:repositoryFile\(|readRepository\(t, )"([^"]+)"`)
	module := filepath.Join("..", "..")
	err := filepath.WalkDir(module, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, "_test.go") {
			return err
		}
		data, err := os.ReadFile(path) //nolint:gosec // the sources of this module, which nothing changes meanwhile
		if err != nil {
			return err
		}
		for _, found := range call.FindAllStringSubmatch(string(data), -1) {
			read[found[1]] = append(read[found[1]], path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(read) == 0 {
		t.Fatal("no test of the tooling reads a file of the repository by repositoryFile: is the helper called otherwise now?")
	}
	for name, tests := range read {
		if !Copies(name) {
			t.Errorf("%s reads %s of the repository, which the copy of the sandbox leaves out", strings.Join(tests, ", "), name)
		}
	}
}
