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

// The wrapper and the scripts, run for real by the shells of this machine.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	core "github.com/version-fox/vfox-plus/mygo/core"
)

// shells are the shells that a distribution or a container has as sh, and the
// SSH hosts whose login shells those of the machine stand for (see
// sshTransports).
func shells(t *testing.T) map[string]transport {
	t.Helper()
	system := map[string]string{}
	for _, entry := range os.Environ() {
		if name, value, ok := strings.Cut(entry, "="); ok {
			system[name] = value
		}
	}
	found := map[string]transport{
		"sh": {runner: core.OsProcessRunner{}, environment: system, directory: "/", program: "env", prefix: []string{}},
	}
	for _, shell := range []string{"dash", "busybox", "bash"} {
		path, err := exec.LookPath(shell)
		if err != nil {
			continue
		}
		// A directory that holds the shell as sh, first in PATH.
		directory := t.TempDir()
		if err := os.Symlink(path, filepath.Join(directory, "sh")); err != nil {
			t.Fatal(err)
		}
		environment := map[string]string{}
		for name, value := range system {
			environment[name] = value
		}
		environment["PATH"] = directory + ":" + system["PATH"]
		found[shell] = transport{runner: core.OsProcessRunner{}, environment: environment, directory: "/", program: "env", prefix: []string{}}
	}
	for name, transport := range sshTransports(t, system) {
		found[name] = transport
	}
	return found
}

func TestWrappedCommandsRunAsAsked(t *testing.T) {
	for shell, through := range shells(t) {
		t.Run(shell, func(t *testing.T) {
			runner := &remoteRunner{transport: through, native: through.environment}
			directory := t.TempDir()
			wanted := map[string]string{}
			for name, value := range through.environment {
				wanted[name] = value
			}
			delete(wanted, "HOME")
			wanted["VFOX_PLUS_SECRET"] = `p@ss "word" $(false) 'x' \n * `
			wanted["bad-name"] = "skipped"
			output, err := runner.Run("sh", []string{"-c", `pwd; printf '%s\n' "${HOME-unset}" "$VFOX_PLUS_SECRET" "$1" "${vfox_plus_line-}"; cat`, "x", "an argument; echo no"},
				core.ProcessOptions{WorkingDirectory: directory, Environment: wanted, Input: []byte("from the input\n")})
			if err != nil {
				t.Fatal(err)
			}
			want := directory + "\nunset\n" + wanted["VFOX_PLUS_SECRET"] + "\nan argument; echo no\n\nfrom the input\n"
			if output.ExitCode != 0 || output.Stdout != want || output.Stderr != "" {
				t.Errorf("exit %d, stdout %q, want %q, stderr %q", output.ExitCode, output.Stdout, want, output.Stderr)
			}
			// Without input, the command reads nothing, and its failures are its own.
			output, err = runner.Run("sh", []string{"-c", "cat; echo no >&2; exit 3"}, core.ProcessOptions{})
			if err != nil || output.ExitCode != 3 || output.Stdout != "" || output.Stderr != "no\n" {
				t.Errorf("exit %d, stdout %q, stderr %q, %v", output.ExitCode, output.Stdout, output.Stderr, err)
			}
			var start *core.ProcessStartError
			if _, err := runner.Run("/nowhere/vfox", nil, core.ProcessOptions{}); !errors.As(err, &start) || start.Executable != "/nowhere/vfox" {
				t.Errorf("a missing command: %v", err)
			}
			if _, err := runner.Run("true", nil, core.ProcessOptions{WorkingDirectory: "/nowhere"}); !errors.As(err, &start) {
				t.Errorf("a missing directory: %v", err)
			}
		})
	}
}

// A command that the context in its options is given ends when that is done, as
// a query of vfox that does not answer does at its deadline.
func TestAWrappedCommandEndsWhenItsContextIsDone(t *testing.T) {
	through := shells(t)["sh"]
	runner := &remoteRunner{transport: through, native: through.environment}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	started := time.Now()
	output, err := runner.Run("sleep", []string{"10"}, core.ProcessOptions{Context: ctx})
	if took := time.Since(started); !errors.Is(err, context.DeadlineExceeded) || took > 5*time.Second {
		t.Errorf("%+v %v after %v", output, err, took)
	}
	// One that ends before it does answers as without it.
	ctx, cancel = context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	output, err = runner.Run("sh", []string{"-c", "echo yes; exit 3"}, core.ProcessOptions{Context: ctx})
	if err != nil || output.ExitCode != 3 || output.Stdout != "yes\n" {
		t.Errorf("%+v %v", output, err)
	}
}

// A program that fails before the wrapper runs is the reason.
func TestTheFailureOfTheProgramIsUnreachable(t *testing.T) {
	through := shells(t)["sh"]
	through.program, through.prefix = "sh", []string{"-c", "echo 'Error: No such container: abc' >&2; exit 1", "docker"}
	runner := &remoteRunner{transport: through}
	var unreachable *UnreachableError
	_, err := runner.Run("true", nil, core.ProcessOptions{})
	if !errors.As(err, &unreachable) || unreachable.Message != "Error: No such container: abc" {
		t.Fatalf("got %v", err)
	}
	var output buffers
	process, err := runner.Start("true", nil, core.ProcessOptions{}, &output)
	if err != nil {
		t.Fatal(err)
	}
	if code := process.Wait(); code != 1 || output.stderr.String() != "Error: No such container: abc\n" {
		t.Errorf("exit %d, stderr %q", code, output.stderr.String())
	}
	through.program = "/nowhere/docker"
	var start *core.ProcessStartError
	if _, err := (&remoteRunner{transport: through}).Run("true", nil, core.ProcessOptions{}); !errors.As(err, &start) {
		t.Errorf("a missing program: %v", err)
	}
}

// lines collects the lines of a process as they come, and signals each.
type lines struct {
	mu      sync.Mutex
	text    strings.Builder
	arrived chan struct{}
}

func (l *lines) Stdout(chunk []byte) { l.add(chunk) }
func (l *lines) Stderr(chunk []byte) { l.add(chunk) }

func (l *lines) add(chunk []byte) {
	l.mu.Lock()
	l.text.Write(chunk)
	l.mu.Unlock()
	select {
	case l.arrived <- struct{}{}:
	default:
	}
}

func (l *lines) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.String()
}

func (l *lines) waitFor(t *testing.T, text string) {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for !strings.Contains(l.String(), text) {
		select {
		case <-l.arrived:
		case <-deadline:
			t.Fatalf("no %q in %q", text, l.String())
		}
	}
}

// quiet is what a command said without the notice of a shell that a process which
// it started ended on SIGTERM: "Terminated", and "Terminated: 15" on macOS.
func quiet(output string) string {
	return strings.ReplaceAll(strings.ReplaceAll(output, "Terminated: 15\n", ""), "Terminated\n", "")
}

func TestACommandIsAskedToEnd(t *testing.T) {
	for shell, through := range shells(t) {
		t.Run(shell, func(t *testing.T) {
			// The command inside notes the signal, which only the wrapper sends.
			runner := &remoteRunner{transport: through, grace: time.Minute}
			output := &lines{arrived: make(chan struct{}, 1)}
			process, err := runner.Start("sh", []string{"-c", `trap 'echo asked; exit 7' TERM; echo ready; while :; do sleep 0.05; done`}, core.ProcessOptions{}, output)
			if err != nil {
				t.Fatal(err)
			}
			output.waitFor(t, "ready")
			process.Kill()
			process.Kill()
			if code := process.Wait(); code != 7 || quiet(output.String()) != "ready\nasked\n" {
				t.Errorf("exit %d, output %q", code, output.String())
			}
		})
	}
}

// A command that ignores the signal is killed inside the environment halfway
// through the grace, and Wait returns once it is.
func TestACommandThatIgnoresTheSignalIsKilledInside(t *testing.T) {
	for shell, through := range shells(t) {
		t.Run(shell, func(t *testing.T) {
			runner := &remoteRunner{transport: through, grace: 4 * time.Second}
			output := &lines{arrived: make(chan struct{}, 1)}
			process, err := runner.Start("sh", []string{"-c", `trap '' TERM; echo ignoring; while :; do sleep 0.05; done`}, core.ProcessOptions{}, output)
			if err != nil {
				t.Fatal(err)
			}
			output.waitFor(t, "ignoring")
			started := time.Now()
			process.Kill()
			code := process.Wait()
			if took := time.Since(started); code == 0 || took < time.Second || took > 3900*time.Millisecond {
				t.Errorf("exit %d after %v", code, took)
			}
		})
	}
}

// A host that is slow to start a program, as the runners of macOS are, makes every pause of a tenth of a second
// last longer. The half of the grace that a command has to end on its own is kept all the same, or the
// command would be killed only when the program that asks has been ended already, which is all of it.
func TestTheHalfOfTheGraceIsKeptOnAHostThatIsSlowToStartAProgram(t *testing.T) {
	through := shells(t)["sh"]
	slow := t.TempDir()
	// Every program that the pause starts is started late.
	script := "#!/bin/sh\n/bin/sleep 0.1\nexec /bin/sleep \"$@\"\n"
	if err := os.WriteFile(filepath.Join(slow, "sleep"), []byte(script), 0o700); err != nil { //nolint:gosec // The program of the test.
		t.Fatal(err)
	}
	environment := map[string]string{}
	for name, value := range through.environment {
		environment[name] = value
	}
	environment["PATH"] = slow + ":" + environment["PATH"]
	through.environment = environment
	runner := &remoteRunner{transport: through, grace: 4 * time.Second}
	output := &lines{arrived: make(chan struct{}, 1)}
	process, err := runner.Start("sh", []string{"-c", `trap '' TERM; echo ignoring; while :; do sleep 0.05; done`}, core.ProcessOptions{}, output)
	if err != nil {
		t.Fatal(err)
	}
	output.waitFor(t, "ignoring")
	started := time.Now()
	process.Kill()
	code := process.Wait()
	if took := time.Since(started); code == 0 || took < time.Second || took > 3900*time.Millisecond {
		t.Errorf("exit %d after %v", code, took)
	}
}

// A command that cannot be ended inside the environment, since nothing there takes
// the program that asks, is ended with the program, after the grace.
func TestTheProgramIsEndedAfterTheGrace(t *testing.T) {
	// The program is a process of its own, which takes the command with it when
	// it ends, as docker and wsl.exe close the streams. It runs what asks the
	// command to end for nothing.
	through := shells(t)["sh"]
	through.program, through.prefix = "sh", []string{"-c", `case $2 in *vfox_plus_runs*) exit 1 ;; esac; exec 3<&0; "$0" "$@" <&3 & trap 'kill -9 $!; exit 143' TERM; wait $!`}
	runner := &remoteRunner{transport: through, grace: 200 * time.Millisecond}
	output := &lines{arrived: make(chan struct{}, 1)}
	process, err := runner.Start("sh", []string{"-c", `trap '' TERM; echo ready; exec sleep 30`}, core.ProcessOptions{}, output)
	if err != nil {
		t.Fatal(err)
	}
	output.waitFor(t, "ready")
	started := time.Now()
	process.Kill()
	if code := process.Wait(); code != 143 || time.Since(started) > 20*time.Second {
		t.Errorf("exit %d after %v", code, time.Since(started))
	}
}

// A command that was cancelled takes what it started with it, which would else
// run on beside the next command: whatever the shell, with a group of processes of
// its own where setsid is there, and else through the processes that it started.
func TestACancelledCommandTakesWhatItStartedWithIt(t *testing.T) {
	for shell, through := range shells(t) {
		for _, setsid := range []bool{true, false} {
			if !setsid && shell != "sh" && shell != "bash" {
				continue
			}
			t.Run(fmt.Sprintf("%s setsid %t", shell, setsid), func(t *testing.T) {
				if !setsid {
					// A PATH without setsid, which a machine of another system lacks.
					through = withoutSetsid(t, through)
				}
				runner := &remoteRunner{transport: through, grace: 10 * time.Second}
				output := &lines{arrived: make(chan struct{}, 1)}
				script := `sleep 61 & echo "$!" ; sh -c 'sleep 62 & echo "$!"; wait' & wait`
				process, err := runner.Start("sh", []string{"-c", script}, core.ProcessOptions{}, output)
				if err != nil {
					t.Fatal(err)
				}
				var pids []int
				deadline := time.Now().Add(10 * time.Second)
				for len(pids) < 2 {
					pids = pids[:0]
					for _, field := range strings.Fields(output.String()) {
						if pid, err := strconv.Atoi(field); err == nil {
							pids = append(pids, pid)
						}
					}
					if time.Now().After(deadline) {
						t.Fatalf("the command printed %q", output.String())
					}
					time.Sleep(10 * time.Millisecond)
				}
				started := time.Now()
				process.Kill()
				if code := process.Wait(); code == 0 || time.Since(started) > 9*time.Second {
					t.Errorf("exit %d after %v", code, time.Since(started))
				}
				// Wait returned: nothing that the command started runs any more.
				for _, pid := range pids {
					if alive(pid) {
						t.Errorf("the process %d still runs", pid)
						_ = syscall.Kill(pid, syscall.SIGKILL)
					}
				}
			})
		}
	}
}

// withoutSetsid is through with a PATH that has what the commands of the test need
// and no setsid, as a machine of another system has none.
func withoutSetsid(t *testing.T, through transport) transport {
	t.Helper()
	directory := t.TempDir()
	for _, program := range []string{"sh", "env", "sleep", "ps", "awk"} {
		var found string
		for _, folder := range filepath.SplitList(through.environment["PATH"]) {
			if path := filepath.Join(folder, program); isExecutable(path) {
				found = path
				break
			}
		}
		if found == "" {
			t.Skipf("no %s on this machine", program)
		}
		if err := os.Symlink(found, filepath.Join(directory, program)); err != nil {
			t.Fatal(err)
		}
	}
	environment := map[string]string{}
	for name, value := range through.environment {
		environment[name] = value
	}
	environment["PATH"] = directory
	through.environment = environment
	return through
}

func isExecutable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir() && info.Mode()&0o111 != 0
}

// A command that is cancelled before the wrapper said its process is asked once
// it has.
func TestACommandCancelledAtOnceEnds(t *testing.T) {
	runner := &remoteRunner{transport: shells(t)["sh"], grace: time.Minute}
	process, err := runner.Start("sleep", []string{"30"}, core.ProcessOptions{}, discard{})
	if err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	process.Kill()
	if code := process.Wait(); code == 0 || time.Since(started) > 20*time.Second {
		t.Errorf("exit %d after %v", code, time.Since(started))
	}
}

// A file that its user may not read is no empty file: reading it fails, as it does
// on the computer, whatever the shell, and so does reading a directory with one in it.
func TestAFileThatCannotBeReadIsAnErrorInAnEnvironment(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every file")
	}
	for shell, through := range shells(t) {
		t.Run(shell, func(t *testing.T) {
			files := remoteFiles{&remoteRunner{transport: through}}
			root := t.TempDir()
			locked := filepath.Join(root, "plugin", ".vfox.toml")
			if err := os.MkdirAll(filepath.Dir(locked), 0o700); err != nil {
				t.Fatal(err)
			}
			for name, content := range map[string]string{".vfox.toml": "[tools]\n", "metadata.lua": "PLUGIN = {}\n"} {
				if err := os.WriteFile(filepath.Join(root, "plugin", name), []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if content, err := files.ReadFile(locked, 64); err != nil || string(content) != "[tools]\n" {
				t.Fatalf("a file that can be read: %q %v", content, err)
			}
			if err := os.Chmod(locked, 0); err != nil {
				t.Fatal(err)
			}
			if content, err := files.ReadFile(locked, 64); !errors.Is(err, fs.ErrPermission) {
				t.Errorf("a file of mode 000 read as %q, %v", content, err)
			}
			if _, err := (core.LocalFiles{}).ReadFile(locked, 64); !errors.Is(err, fs.ErrPermission) {
				t.Errorf("the computer says %v", err)
			}
			// The same for what tar reads.
			metadata := filepath.Join(root, "plugin", "metadata.lua")
			if err := os.Chmod(metadata, 0); err != nil {
				t.Fatal(err)
			}
			if tree, err := files.Tree(filepath.Join(root, "plugin"), "metadata.lua", ".vfox.toml"); err == nil {
				t.Errorf("a tree with files that cannot be read was read: %v", tree)
			}
			if err := os.Chmod(metadata, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(locked, 0o600); err != nil {
				t.Fatal(err)
			}
			if tree, err := files.Tree(filepath.Join(root, "plugin"), "metadata.lua", ".vfox.toml"); err != nil {
				t.Errorf("the files can be read again: %v %v", tree, err)
			}
		})
	}
}

// What the shell has to print in base64 passes as it is, whatever it holds.
func TestAFileOfEveryByteIsReadInAnEnvironment(t *testing.T) {
	var every []byte
	for i := range 4 * 256 {
		every = append(every, byte(i))
	}
	for shell, through := range shells(t) {
		t.Run(shell, func(t *testing.T) {
			files := remoteFiles{&remoteRunner{transport: through}}
			name := filepath.Join(t.TempDir(), "all")
			if err := os.WriteFile(name, every, 0o600); err != nil {
				t.Fatal(err)
			}
			if content, err := files.ReadFile(name, 1<<20); err != nil || !bytes.Equal(content, every) {
				t.Errorf("%d bytes, %v", len(content), err)
			}
			if _, err := files.ReadFile(name, int64(len(every))-1); !errors.Is(err, core.ErrTooLarge) {
				t.Errorf("a file that is too large: %v", err)
			}
			if content, err := files.ReadFile(name, int64(len(every))); err != nil || len(content) != len(every) {
				t.Errorf("a file as large as the limit: %d bytes, %v", len(content), err)
			}
		})
	}
}

func TestTheFilesOfAnEnvironment(t *testing.T) {
	for shell, through := range shells(t) {
		t.Run(shell, func(t *testing.T) {
			files := remoteFiles{&remoteRunner{transport: through}}
			root := t.TempDir()
			if err := os.MkdirAll(filepath.Join(root, "plugin", "hooks"), 0o700); err != nil {
				t.Fatal(err)
			}
			for name, content := range map[string]string{"metadata.lua": "PLUGIN = {}\n", "hooks/detect.lua": "-- \xff binary", "README.md": "no"} {
				if err := os.WriteFile(filepath.Join(root, "plugin", name), []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Symlink(filepath.Join(root, "plugin"), filepath.Join(root, "linked")); err != nil {
				t.Fatal(err)
			}
			if !files.IsDir(root) || files.IsDir(filepath.Join(root, "plugin", "README.md")) || files.IsDir(filepath.Join(root, "missing")) {
				t.Error("IsDir")
			}
			readme := filepath.Join(root, "plugin", "hooks", "detect.lua")
			if content, err := files.ReadFile(readme, 64); err != nil || string(content) != "-- \xff binary" {
				t.Errorf("ReadFile: %q %v", content, err)
			}
			if _, err := files.ReadFile(readme, 4); !errors.Is(err, core.ErrTooLarge) {
				t.Errorf("a large file: %v", err)
			}
			for _, missing := range []string{filepath.Join(root, "missing"), root} {
				if _, err := files.ReadFile(missing, 4); !errors.Is(err, fs.ErrNotExist) {
					t.Errorf("%s: %v", missing, err)
				}
			}
			tree, err := files.Tree(files.Join(root, "linked"), "metadata.lua", "main.lua", "hooks", "lib")
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			if err := fs.WalkDir(tree, ".", func(name string, entry fs.DirEntry, err error) error {
				if err == nil && !entry.IsDir() {
					names = append(names, name)
				}
				return err
			}); err != nil {
				t.Fatal(err)
			}
			if want := []string{"hooks/detect.lua", "metadata.lua"}; !reflect.DeepEqual(names, want) {
				t.Errorf("files %q, want %q", names, want)
			}
			if content, err := fs.ReadFile(tree, "hooks/detect.lua"); err != nil || string(content) != "-- \xff binary" {
				t.Errorf("content %q %v", content, err)
			}
			if _, err := fs.Stat(tree, "hooks"); err != nil {
				t.Errorf("hooks: %v", err)
			}
			if empty, err := files.Tree(root, "missing"); err != nil {
				t.Errorf("no entries: %v", err)
			} else if entries, err := fs.ReadDir(empty, "."); err != nil || len(entries) != 0 {
				t.Errorf("entries %v %v", entries, err)
			}
			if _, err := files.Tree(filepath.Join(root, "missing"), "metadata.lua"); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("a missing directory: %v", err)
			}
			temporary := filepath.Join(root, "a home", ".vfox", "tmp")
			path, dispose, err := files.TemporaryCopy(temporary, `C:\plugins\mine's.lua`, []byte("PLUGIN\n$x\n"))
			if err != nil {
				t.Fatal(err)
			}
			if filepath.Base(path) != "mine's.lua" || !strings.HasPrefix(path, temporary+"/"+core.TemporaryPrefix) {
				t.Errorf("path %q", path)
			}
			if content, err := os.ReadFile(path); err != nil || string(content) != "PLUGIN\n$x\n" { //nolint:gosec // The copy of the test.
				t.Errorf("content %q %v", content, err)
			}
			if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
				t.Errorf("mode %v %v", info.Mode(), err)
			}
			dispose()
			if entries, err := os.ReadDir(temporary); err != nil || len(entries) != 0 {
				t.Errorf("entries %v %v", entries, err)
			}
			if path, _, err := files.TemporaryCopy(temporary, "empty.lua", nil); err != nil {
				t.Error(err)
			} else if content, err := os.ReadFile(path); err != nil || len(content) != 0 { //nolint:gosec // The copy of the test.
				t.Errorf("content %q %v", content, err)
			}
			// What is appended goes into a new file with its folders, for the user
			// only, and after what a file holds.
			startup := filepath.Join(root, "new $HOME", "-config", "file's.fish")
			for _, content := range []string{"one\r\n", "two $(false) \xff\n"} {
				if err := files.Append(startup, []byte(content)); err != nil {
					t.Fatal(err)
				}
			}
			if err := files.Append(startup, nil); err != nil {
				t.Fatal(err)
			}
			if content, err := os.ReadFile(startup); err != nil || string(content) != "one\r\ntwo $(false) \xff\n" { //nolint:gosec // The file of the test.
				t.Errorf("content %q %v", content, err)
			}
			if info, err := os.Stat(startup); err != nil || info.Mode().Perm() != 0o600 {
				t.Errorf("mode %v %v", info, err)
			}
			if err := files.Append(filepath.Join(startup, "below"), []byte("x")); err == nil {
				t.Error("a file is no folder")
			}
		})
	}
}

// An append that fails, as on a full disk, leaves the file of the environment as it was, whichever shell it has:
// with half of a line in it, a startup file makes every new shell fail.
func TestAnAppendThatFailsLeavesTheFileOfAnEnvironmentAsItWas(t *testing.T) {
	for shell, through := range shells(t) {
		// The stand-ins for ssh start the command their own way, which has no place for a limit.
		if through.compose != nil {
			continue
		}
		t.Run(shell, func(t *testing.T) {
			// The command may write files of two blocks at most, which are 1 KiB or 2 KiB by the shell, as
			// they hold 512 bytes or 1024: a write that crosses it is cut short, and fails.
			limited := through
			limited.program, limited.prefix = "sh", []string{"-c", `ulimit -f 2 && exec "$@"`, "limited"}
			files := remoteFiles{&remoteRunner{transport: limited}}
			root := t.TempDir()
			const before = "# my startup file\n"
			tooMuch := bytes.Repeat([]byte("x"), 16<<10)

			startup := filepath.Join(root, "profile")
			if err := os.WriteFile(startup, []byte(before), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(startup, 0o640); err != nil { //nolint:gosec // A mode that appending has to keep.
				t.Fatal(err)
			}
			if err := files.Append(startup, tooMuch); err == nil {
				t.Error("an append that does not fit is an error")
			}
			if content, err := os.ReadFile(startup); err != nil || string(content) != before { //nolint:gosec // The file of the test.
				t.Errorf("the file holds %d bytes %v, want what it held", len(content), err)
			}
			if info, err := os.Stat(startup); err != nil || info.Mode().Perm() != 0o640 {
				t.Errorf("mode %v %v", info, err)
			}

			// A file that the append makes is not left behind with a part of what it was to hold.
			made := filepath.Join(root, "new", "folders", "profile")
			if err := files.Append(made, tooMuch); err == nil {
				t.Error("an append that does not fit is an error, in a new file too")
			}
			if _, err := os.Lstat(made); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("the new file is there: %v", err)
			}

			// A link is written through, and stays: what it leads to is put back.
			target := filepath.Join(root, "dotfiles", "profile")
			if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(target, []byte(before), 0o600); err != nil {
				t.Fatal(err)
			}
			link := filepath.Join(root, "link")
			if err := os.Symlink(target, link); err != nil {
				t.Fatal(err)
			}
			if err := files.Append(link, tooMuch); err == nil {
				t.Error("an append that does not fit is an error, through a link too")
			}
			if info, err := os.Lstat(link); err != nil || info.Mode()&fs.ModeSymlink == 0 {
				t.Errorf("the link was replaced: %v %v", info, err)
			}
			if content, err := os.ReadFile(target); err != nil || string(content) != before { //nolint:gosec // The file of the test.
				t.Errorf("the file that the link leads to holds %d bytes %v", len(content), err)
			}

			// What fits is added, as before: the limit is what made the others fail.
			if err := files.Append(startup, []byte("# and one more\n")); err != nil {
				t.Fatal(err)
			}
			if content, err := os.ReadFile(startup); err != nil || string(content) != before+"# and one more\n" { //nolint:gosec // The file of the test.
				t.Errorf("the file holds %q %v", content, err)
			}
		})
	}
}

func TestProbeAndLocate(t *testing.T) {
	for shell, through := range shells(t) {
		t.Run(shell, func(t *testing.T) {
			home := t.TempDir()
			bin := filepath.Join(home, ".local", "bin")
			if err := os.MkdirAll(bin, 0o700); err != nil {
				t.Fatal(err)
			}
			vfox := filepath.Join(bin, "vfox")
			if err := os.WriteFile(vfox, []byte("#!/bin/sh\n"), 0o700); err != nil { //nolint:gosec // A stand-in for vfox.
				t.Fatal(err)
			}
			through.environment["HOME"] = home
			through.environment["VFOX_PLUS_PROBE"] = "a=b\nsecond line"
			runner := &remoteRunner{transport: through}
			ctx := context.Background()
			found, err := probe(ctx, runner)
			if err != nil {
				t.Fatal(err)
			}
			// macOS keeps its users in its directory service, not in /etc/passwd;
			// SSH sets HOME and SHELL there.
			unnamed := runtime.GOOS != "darwin" && (found.home == "" || found.shell == "")
			if found.platform.OS != runtime.GOOS || found.platform.Arch == "" || found.native["VFOX_PLUS_PROBE"] != "a=b\nsecond line" ||
				found.native["HOME"] != home || unnamed {
				t.Errorf("found %+v", found)
			}
			for _, name := range shellVariables {
				if _, ok := found.native[name]; ok {
					t.Errorf("%s is of the probe", name)
				}
			}
			value := "added"
			path := "/nowhere"
			connection, err := connection(ctx, runner, found, map[string]*string{"ADDED": &value, "PATH": &path, "VFOX_PLUS_PROBE": nil}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if connection.Executable != vfox && !strings.HasSuffix(connection.Executable, "/vfox") {
				t.Errorf("vfox at %q", connection.Executable)
			}
			if connection.Environment["ADDED"] != "added" || connection.Directory != home || connection.Environment["VFOX_PLUS_PROBE"] != "" {
				t.Errorf("environment %v", connection.Environment)
			}
			// The variables that the connection adds reach the commands.
			output, err := connection.Runner.Run("/bin/sh", []string{"-c", `echo "$ADDED $PATH ${VFOX_PLUS_PROBE-unset}"`}, core.ProcessOptions{Environment: connection.Environment})
			if err != nil || output.Stdout != "added /nowhere unset\n" {
				t.Errorf("got %q %v", output.Stdout, err)
			}
			skipped, err := locate(ctx, runner, "linux", map[string]string{"HOME": home}, func(path string) bool { return strings.HasPrefix(path, home) || !strings.HasPrefix(path, "/nowhere") })
			if err != nil || skipped != "" {
				t.Errorf("found %q %v", skipped, err)
			}
		})
	}
}

func TestChanges(t *testing.T) {
	native := map[string]string{"A": "1", "B": "2", "bad-one": "3"}
	if got := changes(native, nil); got != nil {
		t.Errorf("nil: %q", got)
	}
	got := changes(native, map[string]string{"A": "1", "C": "x=y", "D": "two\nlines", "bad-two": "4"})
	if want := []string{"-B", "C=x=y"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
}

func TestCutMarker(t *testing.T) {
	process, rest, found := cutMarker([]byte("wsl: a warning\r\n" + marker + "42\r\nerror\n"))
	if !found || process != 42 || string(rest) != "error\n" {
		t.Errorf("%d %q %v", process, rest, found)
	}
	for _, none := range []string{"", marker + "42", marker + "x\n", "other\n"} {
		if _, _, found := cutMarker([]byte(none)); found {
			t.Errorf("found in %q", none)
		}
	}
}
