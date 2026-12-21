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

package state

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// The pruning of the logs of failed tasks keeps the bound, and never removes the log of a task that still runs, nor
// the one that is kept: a task that started first and fails last has the oldest log.
func TestPruneKeepsRunningAndKeptLogs(t *testing.T) {
	dir := t.TempDir()
	write := func(name string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	running := write("00000-running.log")
	kept := write("00001-kept.log")
	markRunningLog(running, true)
	t.Cleanup(func() { markRunningLog(running, false) })
	var others []string
	for i := 2; i < 2+maxKeptLogFiles+5; i++ {
		others = append(others, write(fmt.Sprintf("%05d-task.log", i)))
	}
	pruneFailedLogs(dir, kept)
	for _, path := range []string{running, kept} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("%s was removed: %v", filepath.Base(path), err)
		}
	}
	remaining := 0
	for _, path := range others {
		if _, err := os.Stat(path); err == nil {
			remaining++
		}
	}
	// The kept log counts against the bound, as one of the finished ones.
	if want := maxKeptLogFiles - 1; remaining != want {
		t.Errorf("%d of the other finished logs remain, want %d", remaining, want)
	}
	if _, err := os.Stat(others[0]); err == nil {
		t.Error("the oldest finished log was not removed")
	}
}
