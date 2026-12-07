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

//go:build !windows

package core_test

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	core "github.com/version-fox/vfox-plus/mygo/core"
)

// The variables that make the test binary the process that appends under a limit.
const (
	appendLimitVariable = "VFOX_PLUS_TEST_APPEND_LIMIT"
	appendFileVariable  = "VFOX_PLUS_TEST_APPEND_FILE"
)

// appendedBytes is how much the process appends: more than the limit that it is given, to cut the write short.
const appendedBytes = 4096

// TestAppendInAProcessWithALimit is the process that appendWithALimit starts, and no test of its own: it
// limits the size that a file of the process may have, which cuts a write short and then fails it, as a
// full disk or a quota does, and appends that many bytes to a file.
func TestAppendInAProcessWithALimit(t *testing.T) {
	limit, ok := os.LookupEnv(appendLimitVariable)
	if !ok {
		t.Skip("the process of another test")
	}
	bytesAllowed, err := strconv.ParseUint(limit, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	// Only the soft limit is lowered, so that it can be raised again: a test binary that measures its coverage
	// writes it as the process ends, and would fail on the limit.
	var previous syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &previous); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &syscall.Rlimit{Cur: bytesAllowed, Max: previous.Max}); err != nil {
		t.Fatal(err)
	}
	var files core.LocalFiles
	appended := files.Append(os.Getenv(appendFileVariable), bytes.Repeat([]byte("x"), appendedBytes))
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &previous); err != nil {
		t.Fatal(err)
	}
	fmt.Printf("appended: %v\n", appended)
}

// appendWithALimit appends appendedBytes bytes to name in a process that may write files of limit bytes at most,
// and returns what Append said, "<nil>" for no error.
func appendWithALimit(t *testing.T, name string, limit uint64) string {
	t.Helper()
	command := exec.Command(os.Args[0], "-test.run=^TestAppendInAProcessWithALimit$", "-test.v") //nolint:gosec // The test binary itself.
	command.Env = append(os.Environ(), appendLimitVariable+"="+strconv.FormatUint(limit, 10), appendFileVariable+"="+name)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("the process ended with %v: %s", err, output)
	}
	for line := range strings.Lines(string(output)) {
		if said, found := strings.CutPrefix(line, "appended: "); found {
			return strings.TrimSpace(said)
		}
	}
	t.Fatalf("the process said nothing: %s", output)
	return ""
}

// A write that is cut short, and then fails, leaves a file as it was, not with half of what was written: half of
// a line of an activation in a startup file makes every new shell fail.
func TestAppendLeavesTheFileAsItWasWhenTheWriteIsCutShort(t *testing.T) {
	root := t.TempDir()
	const before = "# my startup file\n"
	// The limit is 131 bytes, as the issue's: 18 are there, and the 4096 that are added do not fit.
	const limit = 131

	t.Run("a file", func(t *testing.T) {
		t.Parallel()
		file := filepath.Join(root, "profile")
		if err := os.WriteFile(file, []byte(before), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(file, 0o640); err != nil { //nolint:gosec // A mode that appending has to keep.
			t.Fatal(err)
		}
		said := appendWithALimit(t, file, limit)
		if !strings.Contains(said, "file too large") {
			t.Errorf("the write was not cut short: %q", said)
		}
		if content, err := os.ReadFile(file); err != nil || string(content) != before { //nolint:gosec // The file of the test.
			t.Errorf("the file holds %d bytes %q %v, want what it held", len(content), content[:min(len(content), 40)], err)
		}
		if info, err := os.Stat(file); err != nil || info.Mode().Perm() != 0o640 {
			t.Errorf("mode %v %v", info, err)
		}
	})

	t.Run("a file that the write makes", func(t *testing.T) {
		t.Parallel()
		file := filepath.Join(root, "new", "folders", "profile")
		if said := appendWithALimit(t, file, limit); !strings.Contains(said, "file too large") {
			t.Errorf("the write was not cut short: %q", said)
		}
		if _, err := os.Lstat(file); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("the file is there: %v", err)
		}
	})

	t.Run("a link", func(t *testing.T) {
		t.Parallel()
		target := filepath.Join(root, "dotfiles", "profile")
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(before), 0o600); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(root, "link")
		if err := os.Symlink(target, link); err != nil {
			t.Skipf("no links: %v", err)
		}
		if said := appendWithALimit(t, link, limit); !strings.Contains(said, "file too large") {
			t.Errorf("the write was not cut short: %q", said)
		}
		if info, err := os.Lstat(link); err != nil || info.Mode()&fs.ModeSymlink == 0 {
			t.Errorf("the link was replaced: %v %v", info, err)
		}
		if content, err := os.ReadFile(target); err != nil || string(content) != before { //nolint:gosec // The file of the test.
			t.Errorf("the file that the link leads to holds %d bytes %v", len(content), err)
		}
	})

	// The same process, with room enough, is the control: what it writes is all there.
	t.Run("room enough", func(t *testing.T) {
		t.Parallel()
		file := filepath.Join(root, "roomy")
		if err := os.WriteFile(file, []byte(before), 0o600); err != nil {
			t.Fatal(err)
		}
		if said := appendWithALimit(t, file, 1<<20); said != "<nil>" {
			t.Errorf("said %q", said)
		}
		if content, err := os.ReadFile(file); err != nil || string(content) != before+strings.Repeat("x", appendedBytes) { //nolint:gosec // The file of the test.
			t.Errorf("the file holds %d bytes %v", len(content), err)
		}
	})
}
