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

package env

// The locks of the data directories of vfox that the wrapper takes inside an
// environment, run for real by the shells of this machine and its flock(1).

import (
	"bufio"
	"context"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	core "github.com/version-fox/vfox-plus/mygo/core"
)

// requireFlock skips a test on a machine without flock(1), as macOS is.
func requireFlock(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("flock"); err != nil {
		t.Skip("no flock on this machine")
	}
}

// dataMachine is what vfox has in an environment: a home whose folder of vfox is
// there, VFOX_HOME, the folder of storage.sdkPath, and a stand-in of vfox that
// says that folder, and otherwise says that it runs, notes that it ran in ran, and
// waits for the file release, which the end of the test makes, or for its folder
// to be gone, so that a test that fails leaves nothing that runs.
type dataMachine struct {
	home, own, shared, storage string
	vfox, ran, release         string
}

func newDataMachine(t *testing.T) *dataMachine {
	t.Helper()
	m := &dataMachine{home: t.TempDir(), shared: t.TempDir(), storage: t.TempDir()}
	m.own = filepath.Join(m.home, ".vfox")
	if err := os.Mkdir(m.own, 0o750); err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	m.vfox, m.ran, m.release = filepath.Join(folder, "vfox"), filepath.Join(folder, "ran"), filepath.Join(folder, "release")
	script := "#!/bin/sh\n" +
		"if [ \"$1 $2\" = 'config storage.sdkPath' ]; then echo 'A new version of vfox is out.'; echo '" + m.storage + "'; exit 0; fi\n" +
		"echo running; : >'" + m.ran + "'\n" +
		"while [ ! -e '" + m.release + "' ] && [ -d '" + folder + "' ]; do sleep 0.05; done\n"
	if err := os.WriteFile(m.vfox, []byte(script), 0o700); err != nil { //nolint:gosec // G306: the stand-in of vfox runs.
		t.Fatal(err)
	}
	t.Cleanup(m.end)
	return m
}

// end lets a stand-in that runs end.
func (m *dataMachine) end() {
	_ = os.WriteFile(m.release, nil, 0o600)
}

// environment is the environment of vfox in it, from that of through.
func (m *dataMachine) environment(through transport) map[string]string {
	environment := maps.Clone(through.environment)
	environment["HOME"], environment["VFOX_HOME"] = m.home, m.shared
	return environment
}

// locks are the files of the locks of its data directories.
func (m *dataMachine) locks() []string {
	return []string{
		filepath.Join(m.own, core.DataLockName), filepath.Join(m.shared, core.DataLockName), filepath.Join(m.storage, core.DataLockName),
	}
}

// lockLines collects the output of a process, and the folders that the runner
// said that it did not lock.
type lockLines struct {
	lines
	mu       sync.Mutex
	unlocked []string
}

func (l *lockLines) Unlocked(directory string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.unlocked = append(l.unlocked, directory)
}

func (l *lockLines) folders() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.unlocked...)
}

// heldElsewhere reports whether the lock at path is held by someone else, as a
// vfox+ of the machine that asks for it within a while finds.
func heldElsewhere(t *testing.T, path string) bool {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	probe := core.NewSharedLock(path)
	err := probe.LockContext(ctx)
	if err == nil {
		probe.Unlock()
		return false
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	return true
}

// The wrapper of a task holds the locks of the data directories of vfox inside,
// the folder in the home, VFOX_HOME and storage.sdkPath as vfox says it, while the
// command runs, whatever the shell: a vfox+ of that machine waits for them. What
// the wrapper says of them is not the output of the command.
func TestTheWrapperHoldsTheLocksOfTheDataDirectoriesWhileVfoxRuns(t *testing.T) {
	requireFlock(t)
	for shell, through := range shells(t) {
		t.Run(shell, func(t *testing.T) {
			m := newDataMachine(t)
			runner := &remoteRunner{transport: through, native: through.environment, grace: time.Minute}
			output := &lockLines{lines: lines{arrived: make(chan struct{}, 1)}}
			process, err := runner.Start(m.vfox, []string{"install", "--yes", "x@1"},
				core.ProcessOptions{Environment: m.environment(through), DataLock: true}, output)
			if err != nil {
				t.Fatal(err)
			}
			output.waitFor(t, "running")
			for _, lock := range m.locks() {
				if !heldElsewhere(t, lock) {
					t.Errorf("%s is not held while vfox runs", lock)
				}
			}
			if !process.(core.LockingProcess).Started() {
				t.Error("the command runs, and has not started")
			}
			m.end()
			if code := process.Wait(); code != 0 || output.String() != "running\n" {
				t.Errorf("exit %d, output %q", code, output.String())
			}
			if got := output.folders(); len(got) != 0 {
				t.Errorf("folders that were not locked: %q", got)
			}
			for _, lock := range m.locks() {
				if heldElsewhere(t, lock) {
					t.Errorf("%s is still held after vfox", lock)
				}
			}
		})
	}
}

// A task waits inside for a lock that a vfox+ of that machine holds, and its
// command does not start before. Cancelling it ends the wait, and leaves no
// process there that would run vfox once the lock is free (#212).
func TestCancellingATaskThatWaitsInsideLeavesNothingBehind(t *testing.T) {
	requireFlock(t)
	for shell, through := range shells(t) {
		t.Run(shell, func(t *testing.T) {
			m := newDataMachine(t)
			holder := core.NewSharedLock(m.locks()[0])
			if err := holder.Lock(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(holder.Unlock)
			runner := &remoteRunner{transport: through, native: through.environment, grace: 10 * time.Second}
			output := &lockLines{lines: lines{arrived: make(chan struct{}, 1)}}
			process, err := runner.Start(m.vfox, []string{"install", "--yes", "x@1"},
				core.ProcessOptions{Environment: m.environment(through), DataLock: true}, output)
			if err != nil {
				t.Fatal(err)
			}
			time.Sleep(500 * time.Millisecond)
			if _, err := os.Stat(m.ran); err == nil || process.(core.LockingProcess).Started() {
				t.Fatal("vfox ran while a vfox+ of the machine holds the lock")
			}

			started := time.Now()
			process.Kill()
			if code := process.Wait(); code == 0 || time.Since(started) > 9*time.Second {
				t.Errorf("exit %d after %v", code, time.Since(started))
			}
			if process.(core.LockingProcess).Started() {
				t.Error("the command of the cancelled task started")
			}
			// Nothing waits there any more: once the lock is free, vfox does not run.
			holder.Unlock()
			time.Sleep(500 * time.Millisecond)
			if _, err := os.Stat(m.ran); err == nil {
				t.Error("vfox ran after the task was cancelled")
			}
			if quiet(output.String()) != "" {
				t.Errorf("output %q", output.String())
			}
			ps, err := exec.Command("ps", "-A", "-o", "args=").Output()
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(ps), m.vfox) {
				t.Errorf("a process of the task is left:\n%s", ps)
			}
		})
	}
}

// Without flock, as on macOS, the command runs without the locks of the data
// directories, and none is made.
func TestTheWrapperRunsVfoxWithoutFlock(t *testing.T) {
	through := shells(t)["sh"]
	directory := t.TempDir()
	for _, program := range []string{"sh", "env", "ls", "cat", "sleep", "printf"} {
		path, err := exec.LookPath(program)
		if err != nil {
			t.Skipf("no %s on this machine", program)
		}
		if err := os.Symlink(path, filepath.Join(directory, program)); err != nil {
			t.Fatal(err)
		}
	}
	through.environment = maps.Clone(through.environment)
	through.environment["PATH"] = directory
	m := newDataMachine(t)
	m.end()
	runner := &remoteRunner{transport: through, native: through.environment, grace: time.Minute}
	output := &lockLines{lines: lines{arrived: make(chan struct{}, 1)}}
	process, err := runner.Start(m.vfox, nil, core.ProcessOptions{Environment: m.environment(through), DataLock: true}, output)
	if err != nil {
		t.Fatal(err)
	}
	if code := process.Wait(); code != 0 || output.String() != "running\n" || !process.(core.LockingProcess).Started() {
		t.Errorf("exit %d, output %q", code, output.String())
	}
	for _, lock := range m.locks() {
		if _, err := os.Stat(lock); err == nil {
			t.Errorf("%s was made without flock", lock)
		}
	}
}

// A folder whose lock cannot be made, as one that the user may not write, is told
// apart from the output, and the command runs. One that is there twice, through a
// link, is locked once, and none that is not there.
func TestTheWrapperSaysWhichFolderItDidNotLock(t *testing.T) {
	requireFlock(t)
	if os.Geteuid() == 0 {
		t.Skip("root may write any folder")
	}
	through := shells(t)["sh"]
	m := newDataMachine(t)
	m.end()
	if err := os.Chmod(m.storage, 0o555); err != nil { //nolint:gosec // G302: a folder that its user may not write is what the test is about.
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(m.storage, 0o755) }) //nolint:gosec // G302: the mode of a temporary folder, so that it can be removed.
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(m.own, link); err != nil {
		t.Fatal(err)
	}
	environment := m.environment(through)
	environment["VFOX_HOME"] = link
	runner := &remoteRunner{transport: through, native: through.environment, grace: time.Minute}
	output := &lockLines{lines: lines{arrived: make(chan struct{}, 1)}}
	process, err := runner.Start(m.vfox, nil, core.ProcessOptions{Environment: environment, DataLock: true}, output)
	if err != nil {
		t.Fatal(err)
	}
	if code := process.Wait(); code != 0 || output.String() != "running\n" {
		t.Errorf("exit %d, output %q", code, output.String())
	}
	if got := output.folders(); !reflect.DeepEqual(got, []string{m.storage}) {
		t.Errorf("the folders that were not locked are %q, want the one that cannot be written", got)
	}
}

// The lines of the wrapper about the locks are taken from what it writes as they
// come whole; any other line is output.
func TestCutLocks(t *testing.T) {
	stderr := "vfox-plus-unlocked /a b\nsh: 1: something\nvfox-plus-unlocked /c\r\nvfox-plus-locked\nInstalling\npart"
	unlocked, other, rest, locked := cutLocks([]byte(stderr))
	if !reflect.DeepEqual(unlocked, []string{"/a b", "/c"}) || string(other) != "sh: 1: something\n" || string(rest) != "Installing\npart" || !locked {
		t.Errorf("got %q, %q, %q, %t", unlocked, other, rest, locked)
	}
	unlocked, other, rest, locked = cutLocks([]byte("vfox-plus-unlocked /a\nvfox-plus-loc"))
	if !reflect.DeepEqual(unlocked, []string{"/a"}) || other != nil || string(rest) != "vfox-plus-loc" || locked {
		t.Errorf("an unfinished line: %q, %q, %q, %t", unlocked, other, rest, locked)
	}
}

// A wrapper whose output was closed while it waited for a lock, as a connection
// that is lost closes it, runs nothing once the lock is free: it ends as it says
// that it holds the locks.
func TestAWrapperWhoseOutputWasClosedWhileItWaitedRunsNothing(t *testing.T) {
	requireFlock(t)
	m := newDataMachine(t)
	// vfox, if it runs, ends at once: what tells is that it ran.
	m.end()
	holder := core.NewSharedLock(m.locks()[0])
	if err := holder.Lock(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(holder.Unlock)
	command := exec.Command("sh", "-c", lockingWrapper, wrapperName, "/", "no", m.vfox, "install") //nolint:gosec // The wrapper and the stand-in of vfox of the test.
	command.Env = []string{"HOME=" + m.home, "PATH=" + os.Getenv("PATH")}
	command.Stdin = strings.NewReader("\n")
	stderr, err := command.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	if line, err := bufio.NewReader(stderr).ReadString('\n'); err != nil || !strings.HasPrefix(line, marker) {
		t.Fatalf("the wrapper said %q, %v", line, err)
	}
	time.Sleep(300 * time.Millisecond)
	_ = stderr.Close()
	holder.Unlock()
	ended := make(chan error, 1)
	go func() { ended <- command.Wait() }()
	select {
	case err := <-ended:
		if err == nil {
			t.Error("the wrapper whose output was closed ended well")
		}
	case <-time.After(10 * time.Second):
		_ = command.Process.Kill()
		t.Fatalf("the wrapper whose output was closed does not end: %v, once it was killed", <-ended)
	}
	if _, err := os.Stat(m.ran); err == nil {
		t.Error("vfox ran after the output of its wrapper was closed")
	}
}
