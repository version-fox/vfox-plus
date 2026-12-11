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

package atomicfile

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// hold opens the file at path as the os package opens a file to read it, without sharing its deletion, and keeps it open
// until the test ends or release is called.
func hold(t *testing.T, path string) (release func()) {
	t.Helper()
	file, err := os.Open(path) //nolint:gosec // A file of the test.
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = file.Close() })
	return func() { _ = file.Close() }
}

// heldBack checks what the tests below rely on: a plain rename over the file at path fails while another program holds
// it.
func heldBack(t *testing.T, path string) {
	t.Helper()
	other := filepath.Join(filepath.Dir(path), "other")
	if err := os.WriteFile(other, []byte("other"), 0o600); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Remove(other) }()
	if err := os.Rename(other, path); err == nil || !held(err) {
		t.Fatalf("a rename over a file that is held open: %v", err)
	}
}

// A scanner of viruses, the indexer of the search or a reader of the same file holds it open for a moment: the file is
// replaced once it lets go.
func TestWindowsReplacesAFileThatAnotherProgramHoldsForAMoment(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "settings.json")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	release := hold(t, path)
	heldBack(t, path)
	time.AfterFunc(300*time.Millisecond, release)
	if err := WriteFile(path, []byte("new"), Options{}); err != nil {
		t.Fatalf("the file was not replaced once it was let go: %v", err)
	}
	if got := read(path); got != "new" {
		t.Errorf("the file holds %q", got)
	}
	if found := names(t, directory); !slices.Equal(found, []string{"settings.json"}) {
		t.Errorf("the folder holds %v", found)
	}
}

// A file that stays held is not replaced, and is as it was.
func TestWindowsGivesUpOnAFileThatStaysHeld(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "settings.json")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	hold(t, path)
	started := time.Now()
	err := WriteFile(path, []byte("new"), Options{})
	if err == nil || !held(err) {
		t.Fatalf("a file that stays held: %v", err)
	}
	if waited := time.Since(started); waited < renameWait {
		t.Errorf("the rename was given up after %v, want %v", waited, renameWait)
	}
	if got := read(path); got != "old" {
		t.Errorf("the file holds %q", got)
	}
	if found := names(t, directory); !slices.Equal(found, []string{"settings.json"}) {
		t.Errorf("the folder holds %v", found)
	}
}

// A file that is read-only is replaced, as Unix replaces it, and a mode that is kept keeps it read-only.
func TestWindowsReplacesAFileThatIsReadOnly(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "cloudflared.exe")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o400); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(directory, "other")
	if err := os.WriteFile(other, []byte("other"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(other, path); err == nil {
		t.Fatal("a plain rename replaced a file that is read-only")
	}
	if err := os.Remove(other); err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(path, []byte("new"), Options{Perm: 0o700}); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || read(path) != "new" || info.Mode().Perm()&0o200 == 0 {
		t.Errorf("the file holds %q and is %s", read(path), modeOf(path))
	}
	if err := os.Chmod(path, 0o400); err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(path, []byte("newer"), Options{KeepPerm: true}); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || read(path) != "newer" || info.Mode().Perm()&0o200 != 0 {
		t.Errorf("the file holds %q and is %s, want read-only", read(path), modeOf(path))
	}
	// A file that is read-only can be removed by the test.
	_ = os.Chmod(path, 0o600)
}
