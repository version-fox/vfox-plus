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
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"syscall"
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
// says that folder, noting in asked that it was asked, and otherwise says that it
// runs, notes that it ran in ran, and waits for the file release, which the end of
// the test makes, or for its folder to be gone, so that a test that fails leaves
// nothing that runs.
type dataMachine struct {
	home, own, shared, storage string
	folder                     string
	vfox, asked, ran, release  string
}

func newDataMachine(t *testing.T) *dataMachine {
	t.Helper()
	m := &dataMachine{home: t.TempDir(), shared: t.TempDir(), storage: t.TempDir(), folder: t.TempDir()}
	m.own = filepath.Join(m.home, ".vfox")
	if err := os.Mkdir(m.own, 0o750); err != nil {
		t.Fatal(err)
	}
	m.vfox, m.asked = filepath.Join(m.folder, "vfox"), filepath.Join(m.folder, "asked")
	m.ran, m.release = filepath.Join(m.folder, "ran"), filepath.Join(m.folder, "release")
	m.script(t, "echo running; : >'"+m.ran+"'\n"+
		"while [ ! -e '"+m.release+"' ] && [ -d '"+m.folder+"' ]; do sleep 0.05; done\n")
	t.Cleanup(m.end)
	return m
}

// script makes the stand-in of vfox run body, once it was not asked for its
// storage.sdkPath.
func (m *dataMachine) script(t *testing.T, body string) {
	t.Helper()
	script := "#!/bin/sh\n" +
		"if [ \"$1 $2\" = 'config storage.sdkPath' ]; then : >'" + m.asked + "'; " +
		"echo 'A new version of vfox is out.'; printf '%s\\n' \"$VFOX_PLUS_TEST_STORAGE\"; exit 0; fi\n" + body
	if err := os.WriteFile(m.vfox, []byte(script), 0o700); err != nil { //nolint:gosec // G306: the stand-in of vfox runs.
		t.Fatal(err)
	}
}

// end lets a stand-in that runs end.
func (m *dataMachine) end() {
	_ = os.WriteFile(m.release, nil, 0o600)
}

// environment is the environment of vfox in it, from that of through.
func (m *dataMachine) environment(through transport) map[string]string {
	environment := maps.Clone(through.environment)
	environment["HOME"], environment["VFOX_HOME"] = m.home, m.shared
	environment["VFOX_PLUS_TEST_STORAGE"] = m.storage
	return environment
}

// folders are its data directories, and files the files of their locks: those
// inside the folders of vfox, and that beside the folder of the installations.
func (m *dataMachine) folders() []string { return []string{m.own, m.shared, m.storage} }

func (m *dataMachine) files() []string {
	return []string{filepath.Join(m.own, core.DataLockName), filepath.Join(m.shared, core.DataLockName), m.storage + core.DataLockName}
}

// locks are the locks that a vfox+ of the machine takes on its data directories.
func (m *dataMachine) locks() map[string]*core.ProcessLock {
	locks := map[string]*core.ProcessLock{}
	for _, folder := range m.folders() {
		locks[folder] = core.NewDataDirectoryLock(folder, false)
	}
	for _, file := range m.files() {
		locks[file] = core.NewSharedLock(file)
	}
	return locks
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

func newLockLines() *lockLines { return &lockLines{lines: lines{arrived: make(chan struct{}, 1)}} }

// start starts the vfox of m as a task of an environment does.
func (m *dataMachine) start(t *testing.T, through transport, environment map[string]string, output core.ProcessListener) core.RunningProcess {
	t.Helper()
	runner := &remoteRunner{transport: through, native: through.environment, grace: time.Minute}
	process, err := runner.Start(m.vfox, []string{"install", "--yes", "x@1"},
		core.ProcessOptions{Environment: environment, DataLock: true}, output)
	if err != nil {
		t.Fatal(err)
	}
	return process
}

// heldElsewhere reports whether probe cannot take its lock within a short while,
// as a vfox+ of the machine that asks for it finds. It is for a lock that is
// expected to be held; stillHeld is for one that is expected to be free.
func heldElsewhere(t *testing.T, probe *core.ProcessLock) bool {
	t.Helper()
	return !takenWithin(t, probe, 300*time.Millisecond)
}

// stillHeld reports whether a lock that should be free cannot be taken. It waits
// longer than a busy machine takes to try: flock tries nothing once its context
// has ended, so that a short wait would report a free lock as held.
func stillHeld(t *testing.T, probe *core.ProcessLock) bool {
	t.Helper()
	return !takenWithin(t, probe, 5*time.Second)
}

// takenWithin reports whether probe takes its lock within wait, and gives it back.
func takenWithin(t *testing.T, probe *core.ProcessLock, wait time.Duration) bool {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	err := probe.LockContext(ctx)
	if err == nil {
		probe.Unlock()
		return true
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	return false
}

// wantNothingIn fails where the lock left anything in directory.
func wantNothingIn(t *testing.T, directory string) {
	t.Helper()
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		t.Errorf("%s was made in the folder of the installations", entry.Name())
	}
}

// waitFor waits for the file at path to be there.
func waitForFile(t *testing.T, path string) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(path); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s did not come", path)
		}
	}
}

// The wrapper of a task holds the locks of the data directories of vfox inside,
// the folder in the home, VFOX_HOME and storage.sdkPath as vfox says it, while the
// command runs, whatever the shell: a vfox+ of that machine waits for them. The
// folders of vfox hold a lock inside as well, and nothing is made in that of
// storage.sdkPath, which `vfox migrate` would refuse to move then. What the wrapper
// says of the locks is not the output of the command.
func TestTheWrapperHoldsTheLocksOfTheDataDirectoriesWhileVfoxRuns(t *testing.T) {
	requireFlock(t)
	for shell, through := range shells(t) {
		t.Run(shell, func(t *testing.T) {
			m := newDataMachine(t)
			output := newLockLines()
			process := m.start(t, through, m.environment(through), output)
			output.waitFor(t, "running")
			for name, lock := range m.locks() {
				if !heldElsewhere(t, lock) {
					t.Errorf("%s is not held while vfox runs", name)
				}
			}
			wantNothingIn(t, m.storage)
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
			for name, lock := range m.locks() {
				if stillHeld(t, lock) {
					t.Errorf("%s is still held after vfox", name)
				}
			}
			wantNothingIn(t, m.storage)
		})
	}
}

// What vfox leaves running, such as a daemon that a hook of a plugin starts, holds
// none of the locks: once vfox has ended, the next task of the environment, and one
// of the computer, take them.
func TestWhatVfoxLeavesRunningHoldsNoLock(t *testing.T) {
	requireFlock(t)
	for shell, through := range shells(t) {
		t.Run(shell, func(t *testing.T) {
			m := newDataMachine(t)
			daemon := filepath.Join(m.folder, "daemon")
			m.script(t, "echo running\nsleep 60 >/dev/null 2>&1 </dev/null & echo $! >>'"+daemon+"'\n")
			t.Cleanup(func() { killNamed(daemon) })
			for _, task := range []string{"first", "second"} {
				output := newLockLines()
				process := m.start(t, through, m.environment(through), output)
				ended := make(chan int, 1)
				go func() { ended <- process.Wait() }()
				select {
				case code := <-ended:
					if code != 0 || output.String() != "running\n" {
						t.Errorf("the %s task: exit %d, output %q", task, code, output.String())
					}
				case <-time.After(10 * time.Second):
					process.Kill()
					<-ended
					t.Fatalf("the %s task waits for a lock that the daemon of the first holds", task)
				}
				for name, lock := range m.locks() {
					if stillHeld(t, lock) {
						t.Fatalf("%s is held by what the %s task left running", name, task)
					}
				}
			}
		})
	}
}

// killNamed kills the processes whose numbers are in the file at path.
func killNamed(path string) {
	numbers, err := os.ReadFile(path) //nolint:gosec // A file of the test.
	if err != nil {
		return
	}
	for _, number := range strings.Fields(string(numbers)) {
		if pid, err := strconv.Atoi(number); err == nil && pid > 1 {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	}
}

// runs reports whether the process whose number is in the file at path runs: one
// that has ended and was not waited for yet does not.
func runs(t *testing.T, path string) bool {
	t.Helper()
	number, err := os.ReadFile(path) //nolint:gosec // A file of the test.
	if err != nil {
		t.Fatal(err)
	}
	pid := strings.TrimSpace(string(number))
	status, err := os.ReadFile(filepath.Join("/proc", pid, "stat")) //nolint:gosec // A file of /proc.
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if err != nil {
		t.Fatal(err)
	}
	_, after, _ := strings.Cut(string(status), ") ")
	return !strings.HasPrefix(after, "Z")
}

// Cancelling a task whose command runs ends vfox and what it started, also what it
// started and let go of, and holds the locks until vfox has ended: it may clean up
// first.
func TestCancellingATaskThatRunsEndsVfoxAndHoldsTheLocksUntilItEnded(t *testing.T) {
	requireFlock(t)
	for shell, through := range shells(t) {
		t.Run(shell, func(t *testing.T) {
			m := newDataMachine(t)
			orphan := filepath.Join(m.folder, "orphan")
			m.script(t, "sh -c 'sleep 60 >/dev/null 2>&1 </dev/null & echo $! >\"$0\"' '"+orphan+"'\n"+
				"trap 'sleep 3; echo asked; exit 7' TERM\necho running\n"+
				"while [ -d '"+m.folder+"' ]; do sleep 0.05; done\n")
			t.Cleanup(func() { killNamed(orphan) })
			output := newLockLines()
			process := m.start(t, through, m.environment(through), output)
			output.waitFor(t, "running")
			process.Kill()
			for name, lock := range m.locks() {
				if !heldElsewhere(t, lock) {
					t.Errorf("%s was released while vfox cleans up", name)
				}
			}
			if code := process.Wait(); code != 7 || quiet(output.String()) != "running\nasked\n" {
				t.Errorf("exit %d, output %q", code, output.String())
			}
			for name, lock := range m.locks() {
				if stillHeld(t, lock) {
					t.Errorf("%s is still held after vfox", name)
				}
			}
			for deadline := time.Now().Add(5 * time.Second); runs(t, orphan); time.Sleep(10 * time.Millisecond) {
				if time.Now().After(deadline) {
					t.Fatal("what vfox started and let go of still runs")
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
			holder := core.NewDataDirectoryLock(m.own, false)
			if err := holder.Lock(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(holder.Unlock)
			runner := &remoteRunner{transport: through, native: through.environment, grace: 10 * time.Second}
			output := newLockLines()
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
			// Nothing waits there any more: once the lock is free, vfox does not run,
			// and no other folder is held.
			holder.Unlock()
			time.Sleep(500 * time.Millisecond)
			if _, err := os.Stat(m.ran); err == nil {
				t.Error("vfox ran after the task was cancelled")
			}
			for name, lock := range m.locks() {
				if stillHeld(t, lock) {
					t.Errorf("%s is still held after the cancelled task", name)
				}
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

// A task that is cancelled while vfox runs says what vfox said alone, on standard
// output and on standard error: the shell that holds the locks adds nothing of the
// signal that ended vfox, such as "Terminated" of dash and of the sh of BusyBox.
func TestACancelledTaskSaysOnlyWhatVfoxSaid(t *testing.T) {
	requireFlock(t)
	for shell, through := range shells(t) {
		t.Run(shell, func(t *testing.T) {
			m := newDataMachine(t)
			// vfox is a program, not a shell, which would end on the signal in a way of
			// its own.
			m.script(t, "echo running\necho failing >&2\nexec sleep 60\n")
			output := newLockLines()
			process := m.start(t, through, m.environment(through), output)
			output.waitFor(t, "running\n")
			output.waitFor(t, "failing\n")
			process.Kill()
			code := process.Wait()
			if got := output.String(); code != 143 || len(got) != len("running\nfailing\n") {
				t.Errorf("exit %d, output %q", code, got)
			}
		})
	}
}

// Where vfox cannot be run, the shell that holds the locks says why on the
// standard error of the command, and ends as one that did not find it.
func TestTheWrapperSaysWhyVfoxCannotBeRun(t *testing.T) {
	requireFlock(t)
	for shell, through := range shells(t) {
		t.Run(shell, func(t *testing.T) {
			m := newDataMachine(t)
			m.vfox = filepath.Join(m.folder, "missing", "vfox")
			output := newLockLines()
			process := m.start(t, through, m.environment(through), output)
			if code := process.Wait(); code != 127 || !strings.Contains(output.String(), m.vfox) {
				t.Errorf("exit %d, output %q", code, output.String())
			}
		})
	}
}

// inodeOf is the number by which the data directories are locked in order.
func inodeOf(t *testing.T, path string) uint64 {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return uint64(info.Sys().(*syscall.Stat_t).Ino) //nolint:unconvert,forcetypeassert // The type differs by system.
}

// The wrapper locks the folders in the order of what they are, as the computer
// does, whatever vfox keeps in them: one whose VFOX_HOME is the second folder and
// whose storage.sdkPath the first holds neither while it waits for the first, so
// that two tasks whose folders cross never wait for each other.
func TestTheWrapperLocksTheFoldersInTheOrderOfWhatTheyAre(t *testing.T) {
	requireFlock(t)
	for shell, through := range shells(t) {
		t.Run(shell, func(t *testing.T) {
			m := newDataMachine(t)
			first, second := m.shared, m.storage
			if inodeOf(t, second) < inodeOf(t, first) {
				first, second = second, first
			}
			m.shared, m.storage = second, first
			holder := core.NewDataDirectoryLock(first, false)
			if err := holder.Lock(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(holder.Unlock)
			output := newLockLines()
			process := m.start(t, through, m.environment(through), output)
			waitForFile(t, m.asked)
			time.Sleep(300 * time.Millisecond)
			for _, lock := range []*core.ProcessLock{
				core.NewDataDirectoryLock(second, false), core.NewSharedLock(filepath.Join(second, core.DataLockName)),
			} {
				if stillHeld(t, lock) {
					t.Error("the task holds the second folder while it waits for the first")
				}
			}
			holder.Unlock()
			output.waitFor(t, "running")
			m.end()
			if code := process.Wait(); code != 0 {
				t.Errorf("exit %d, output %q", code, output.String())
			}
		})
	}
}

// The folder of the installations is locked by the file beside it too, which
// another machine that shares it sees, and the lock on the folder it does not. The
// wrapper waits for that file once it holds every folder, so that two machines do
// not wait for each other.
func TestTheWrapperLocksBesideTheFolderOfTheInstallationsLast(t *testing.T) {
	requireFlock(t)
	for shell, through := range shells(t) {
		t.Run(shell, func(t *testing.T) {
			m := newDataMachine(t)
			// The installations are in the folder that comes before VFOX_HOME.
			if inodeOf(t, m.shared) < inodeOf(t, m.storage) {
				m.shared, m.storage = m.storage, m.shared
			}
			elsewhere := core.NewSharedLock(m.storage + core.DataLockName)
			if err := elsewhere.Lock(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(elsewhere.Unlock)
			output := newLockLines()
			process := m.start(t, through, m.environment(through), output)
			waitForFile(t, m.asked)
			time.Sleep(500 * time.Millisecond)
			if _, err := os.Stat(m.ran); err == nil || process.(core.LockingProcess).Started() {
				t.Fatal("vfox ran while another machine holds the file beside the folder of the installations")
			}
			for _, lock := range []*core.ProcessLock{
				core.NewDataDirectoryLock(m.shared, true), core.NewSharedLock(filepath.Join(m.shared, core.DataLockName)),
			} {
				if !heldElsewhere(t, lock) {
					t.Error("VFOX_HOME is not locked while the file beside the installations is waited for")
				}
			}
			elsewhere.Unlock()
			output.waitFor(t, "running")
			m.end()
			if code := process.Wait(); code != 0 || output.String() != "running\n" || len(output.folders()) != 0 {
				t.Errorf("exit %d, output %q, unlocked %q", code, output.String(), output.folders())
			}
		})
	}
}

// Where the folder that holds that of the installations may not be written, no
// file is made beside it, and vfox runs with the lock on the folder; a file that is
// there is locked, and one that cannot be opened is done without.
func TestTheWrapperRunsVfoxWhereNothingCanBeMadeBesideTheInstallations(t *testing.T) {
	requireFlock(t)
	if os.Geteuid() == 0 {
		t.Skip("root may write any folder")
	}
	for shell, through := range shells(t) {
		t.Run(shell, func(t *testing.T) {
			parent := t.TempDir()
			storage := filepath.Join(parent, "sdks")
			if err := os.Mkdir(storage, 0o750); err != nil {
				t.Fatal(err)
			}
			writable := func(mode os.FileMode) {
				if err := os.Chmod(parent, mode); err != nil { //nolint:gosec // G302: a folder that its user may not write is what the test is about.
					t.Fatal(err)
				}
			}
			t.Cleanup(func() { writable(0o750) })
			beside := storage + core.DataLockName
			// run runs the vfox of a task to its end, and reports what it held meanwhile.
			run := func(when string) {
				t.Helper()
				m := newDataMachine(t)
				m.storage = storage
				output := newLockLines()
				process := m.start(t, through, m.environment(through), output)
				output.waitFor(t, "running")
				if !heldElsewhere(t, core.NewDataDirectoryLock(storage, false)) {
					t.Errorf("%s: the folder of the installations is not locked", when)
				}
				m.end()
				if code := process.Wait(); code != 0 || output.String() != "running\n" || len(output.folders()) != 0 {
					t.Errorf("%s: exit %d, output %q, unlocked %q", when, code, output.String(), output.folders())
				}
			}

			writable(0o555)
			run("a file cannot be made")
			if _, err := os.Stat(beside); err == nil {
				t.Error("the file beside the folder is there")
			}

			writable(0o750)
			elsewhere := core.NewSharedLock(beside)
			if err := elsewhere.Lock(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(elsewhere.Unlock)
			writable(0o555)
			m := newDataMachine(t)
			m.storage = storage
			m.end()
			output := newLockLines()
			process := m.start(t, through, m.environment(through), output)
			waitForFile(t, m.asked)
			time.Sleep(500 * time.Millisecond)
			if _, err := os.Stat(m.ran); err == nil {
				t.Error("vfox ran while another holds a file that is there")
			}
			elsewhere.Unlock()
			if code := process.Wait(); code != 0 || output.String() != "running\n" {
				t.Errorf("exit %d, output %q", code, output.String())
			}

			if err := os.Chmod(beside, 0); err != nil {
				t.Fatal(err)
			}
			run("the file cannot be opened")
		})
	}
}

// Where a folder cannot be locked, as on a file system that does not lock folders,
// the file beside it is, which a vfox+ of that machine locks then too, and nothing
// is made in the folder of the installations.
func TestTheWrapperLocksBesideAFolderThatCannotBeLocked(t *testing.T) {
	requireFlock(t)
	flock, err := exec.LookPath("flock")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat("/proc/self/fd"); err != nil {
		t.Skip("no /proc on this machine")
	}
	// A flock that cannot lock a folder.
	directory := t.TempDir()
	script := "#!/bin/sh\nfor descriptor; do :; done\n" +
		"if [ -d \"/proc/self/fd/$descriptor\" ]; then echo \"flock: $descriptor: Bad file descriptor\" >&2; exit 65; fi\n" +
		"exec '" + flock + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(directory, "flock"), []byte(script), 0o700); err != nil { //nolint:gosec // G306: the stand-in of flock runs.
		t.Fatal(err)
	}
	for shell, through := range shells(t) {
		t.Run(shell, func(t *testing.T) {
			m := newDataMachine(t)
			environment := m.environment(through)
			environment["PATH"] = directory + ":" + environment["PATH"]
			output := newLockLines()
			process := m.start(t, through, environment, output)
			output.waitFor(t, "running")
			for _, folder := range m.folders() {
				real, err := filepath.EvalSymlinks(folder)
				if err != nil {
					t.Fatal(err)
				}
				if !heldElsewhere(t, core.NewSharedLock(real+core.DataLockName)) {
					t.Errorf("the file beside %s is not held", folder)
				}
			}
			wantNothingIn(t, m.storage)
			m.end()
			if code := process.Wait(); code != 0 || output.String() != "running\n" || len(output.folders()) != 0 {
				t.Errorf("exit %d, output %q, unlocked %q", code, output.String(), output.folders())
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
	output := newLockLines()
	process := m.start(t, through, m.environment(through), output)
	if code := process.Wait(); code != 0 || output.String() != "running\n" || !process.(core.LockingProcess).Started() {
		t.Errorf("exit %d, output %q", code, output.String())
	}
	for _, folder := range m.folders() {
		for _, lock := range []string{folder + core.DataLockName, filepath.Join(folder, core.DataLockName)} {
			if _, err := os.Stat(lock); err == nil {
				t.Errorf("%s was made without flock", lock)
			}
		}
	}
}

// An environment whose variables leave no sh on the PATH of vfox runs vfox all the
// same: the shell that holds the locks is the one of the environment as it was.
func TestTheWrapperRunsVfoxWithAPathThatHasNoShell(t *testing.T) {
	through := shells(t)["sh"]
	m := newDataMachine(t)
	m.end()
	environment := m.environment(through)
	environment["PATH"] = filepath.Join(m.folder, "nothing")
	output := newLockLines()
	process := m.start(t, through, environment, output)
	if code := process.Wait(); code != 0 || !strings.Contains(output.String(), "running\n") {
		t.Errorf("exit %d, output %q", code, output.String())
	}
}

// A folder whose lock cannot be taken, as one that the user may neither read nor
// make a file beside, is told apart from the output, and the command runs. One that
// is there twice, through a link, is locked once, and none that is not there.
func TestTheWrapperSaysWhichFolderItDidNotLock(t *testing.T) {
	requireFlock(t)
	if os.Geteuid() == 0 {
		t.Skip("root may read and write any folder")
	}
	through := shells(t)["sh"]
	m := newDataMachine(t)
	m.end()
	parent := t.TempDir()
	// A name that the echo of sh would read otherwise, in what the wrapper says.
	m.storage = filepath.Join(parent, `sd\cks`)
	if err := os.Mkdir(m.storage, 0o750); err != nil {
		t.Fatal(err)
	}
	for _, folder := range []struct {
		path string
		mode os.FileMode
	}{{m.storage, 0o111}, {parent, 0o555}} {
		if err := os.Chmod(folder.path, folder.mode); err != nil { //nolint:gosec // G302: a folder that its user may not use is what the test is about.
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(folder.path, 0o750) }) //nolint:gosec // G302: the mode of a temporary folder, so that it can be removed.
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(m.own, link); err != nil {
		t.Fatal(err)
	}
	environment := m.environment(through)
	environment["VFOX_HOME"] = link
	output := newLockLines()
	process := m.start(t, through, environment, output)
	if code := process.Wait(); code != 0 || output.String() != "running\n" {
		t.Errorf("exit %d, output %q", code, output.String())
	}
	if got := output.folders(); !reflect.DeepEqual(got, []string{m.storage}) {
		t.Errorf("the folders that were not locked are %q, want the one that cannot be", got)
	}
}

// The folders are locked whatever characters their names have, and vfox makes its
// folder in the home before it is locked where there is none yet.
func TestTheWrapperLocksFoldersOfAnyName(t *testing.T) {
	requireFlock(t)
	for shell, through := range shells(t) {
		t.Run(shell, func(t *testing.T) {
			m := newDataMachine(t)
			name := "a b \\c 'q' \"d\" $HOME `x` *?[y] 中文"
			m.home = filepath.Join(m.home, name)
			m.own = filepath.Join(m.home, ".vfox")
			m.shared, m.storage = filepath.Join(m.shared, name), filepath.Join(m.storage, name)
			for _, folder := range []string{m.home, m.shared, m.storage} {
				if err := os.Mkdir(folder, 0o750); err != nil {
					t.Fatal(err)
				}
			}
			// vfox makes its folder in the home as it is asked for its settings.
			m.script(t, "echo running; : >'"+m.ran+"'\n"+
				"while [ ! -e '"+m.release+"' ] && [ -d '"+m.folder+"' ]; do sleep 0.05; done\n")
			script, err := os.ReadFile(m.vfox)
			if err != nil {
				t.Fatal(err)
			}
			made := strings.Replace(string(script), "exit 0; fi\n", "mkdir -p \"$HOME/.vfox\"; exit 0; fi\n", 1)
			if made == string(script) {
				t.Fatal("the stand-in of vfox does not answer as expected")
			}
			if err := os.WriteFile(m.vfox, []byte(made), 0o700); err != nil { //nolint:gosec // G306: the stand-in of vfox runs.
				t.Fatal(err)
			}
			output := newLockLines()
			process := m.start(t, through, m.environment(through), output)
			output.waitFor(t, "running")
			for name, lock := range m.locks() {
				if !heldElsewhere(t, lock) {
					t.Errorf("%s is not held while vfox runs", name)
				}
			}
			m.end()
			if code := process.Wait(); code != 0 || output.String() != "running\n" || len(output.folders()) != 0 {
				t.Errorf("exit %d, output %q, unlocked %q", code, output.String(), output.folders())
			}
		})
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

// A wrapper whose output was closed while it waited for a lock, as a lost SSH
// connection closes it, runs nothing once the lock is free: it ends as it says
// that it holds the locks.
func TestAWrapperWhoseOutputWasClosedWhileItWaitedRunsNothing(t *testing.T) {
	requireFlock(t)
	m := newDataMachine(t)
	// vfox, if it runs, ends at once: what tells is that it ran.
	m.end()
	holder := core.NewDataDirectoryLock(m.own, false)
	if err := holder.Lock(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(holder.Unlock)
	arguments, input := (&remoteRunner{}).command(m.vfox, []string{"install"}, core.ProcessOptions{DataLock: true})
	command := exec.Command(arguments[0], arguments[1:]...) //nolint:gosec // The wrapper and the stand-in of vfox of the test.
	command.Env = []string{"HOME=" + m.home, "PATH=" + os.Getenv("PATH")}
	command.Stdin = strings.NewReader(string(input))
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
