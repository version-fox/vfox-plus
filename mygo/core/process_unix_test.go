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
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	core "github.com/version-fox/vfox-plus/mygo/core"
)

// A child in a session of its own leads a group of processes of its own, apart
// from that of the application and without its terminal; so does one whose
// processes are ended with it.
func TestAChildInASessionOfItsOwn(t *testing.T) {
	for _, options := range []struct{ session, tree bool }{{false, false}, {true, false}, {false, true}, {true, true}} {
		own := options.session || options.tree
		process := testOptions
		process.NewSession, process.Tree = options.session, options.tree
		said := &collector{}
		running, err := core.OsProcessRunner{}.Start("/bin/sh", []string{"-c", `echo "$$ $(ps -o pgid= -p $$)"`}, process, said)
		if err != nil {
			t.Fatal(err)
		}
		code := running.Wait()
		out, errs := said.output()
		if fields := strings.Fields(out); code != 0 || len(fields) != 2 || (fields[0] == fields[1]) != own {
			t.Errorf("%+v: exit %d, %q %q", options, code, out, errs)
		}
	}
}

// printed waits for the process to print count numbers, and returns them.
func printed(t *testing.T, output *collector, count int) []int {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		out, errs := output.output()
		if lines := strings.Split(out, "\n"); len(lines) > count {
			var numbers []int
			for _, line := range lines[:count] {
				number, err := strconv.Atoi(strings.TrimSpace(line))
				if err != nil {
					t.Fatalf("%q %q", out, errs)
				}
				numbers = append(numbers, number)
			}
			return numbers
		}
		if time.Now().After(deadline) {
			t.Fatalf("no %d numbers: %q %q", count, out, errs)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// gone waits for the process pid, which nothing may keep, to be gone.
func gone(t *testing.T, pid int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for syscall.Kill(pid, 0) == nil {
		if time.Now().After(deadline) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			t.Errorf("the process %d still runs", pid)
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// ended kills the process, waits for it to end within limit, and returns its
// exit code and how long it took.
func ended(t *testing.T, process core.RunningProcess, limit time.Duration) (int, time.Duration) {
	t.Helper()
	started := time.Now()
	process.Kill()
	process.Kill()
	done := make(chan int, 1)
	go func() { done <- process.Wait() }()
	select {
	case code := <-done:
		return code, time.Since(started)
	case <-time.After(limit):
		t.Fatalf("the process did not end within %v", limit)
		return 0, 0
	}
}

// Killing a tree ends everything that it started, which would else run on and hold
// its output: such as a build that a hook of a plugin runs.
func TestKillEndsTheTree(t *testing.T) {
	options := testOptions
	options.Tree = true
	for name, script := range map[string]string{
		"processes that wait":           `sleep 30 & echo $!; sh -c 'sleep 31 & echo $!; wait' & wait`,
		"a process that stopped itself": `sleep 30 & echo $!; sh -c 'echo $$; kill -STOP $$; sleep 31' & wait`,
	} {
		t.Run(name, func(t *testing.T) {
			output := &collector{}
			process, err := core.OsProcessRunner{}.Start("/bin/sh", []string{"-c", script}, options, output)
			if err != nil {
				t.Fatal(err)
			}
			pids := printed(t, output, 2)
			// The processes end on SIGTERM, long before the grace.
			if code, took := ended(t, process, 20*time.Second); code >= 0 || took > 4*time.Second {
				t.Errorf("exit %d after %v", code, took)
			}
			for _, pid := range pids {
				gone(t, pid)
			}
		})
	}
}

// What ignores SIGTERM is killed once the grace has passed, and Wait waits for it:
// also for a process that holds no output of the child and ends nothing.
func TestAKilledTreeThatIgnoresTheSignalIsKilled(t *testing.T) {
	defer core.ShortenGraces(300*time.Millisecond, 5*time.Second)()
	options := testOptions
	options.Tree = true
	for name, script := range map[string]string{
		"all of it":            `trap '' TERM; sleep 30 & echo $!; wait`,
		"a process of its own": `sh -c 'trap "" TERM; exec sleep 30' >/dev/null 2>&1 & echo $!; sleep 31`,
	} {
		t.Run(name, func(t *testing.T) {
			output := &collector{}
			process, err := core.OsProcessRunner{}.Start("/bin/sh", []string{"-c", script}, options, output)
			if err != nil {
				t.Fatal(err)
			}
			pid := printed(t, output, 1)[0]
			// Let the trap be set before it is asked to end.
			time.Sleep(100 * time.Millisecond)
			if _, took := ended(t, process, 10*time.Second); took < 250*time.Millisecond || took > 5*time.Second {
				t.Errorf("ended after %v", took)
			}
			// It is gone as soon as Wait returns, or as soon as it was reaped.
			gone(t, pid)
		})
	}
}

// A process that the child leaves behind may hold its output open for good: it is
// listened to for a while only, and the child succeeds as it did.
func TestAProcessThatStaysBehindDoesNotHoldWait(t *testing.T) {
	defer core.ShortenGraces(5*time.Second, 300*time.Millisecond)()
	for _, tree := range []bool{false, true} {
		options := testOptions
		options.Tree = tree
		output := &collector{}
		started := time.Now()
		process, err := core.OsProcessRunner{}.Start("/bin/sh", []string{"-c", `sleep 30 & echo $!`}, options, output)
		if err != nil {
			t.Fatal(err)
		}
		pid := printed(t, output, 1)[0]
		if code := process.Wait(); code != 0 || time.Since(started) > 10*time.Second {
			t.Errorf("tree %t: exit %d after %v", tree, code, time.Since(started))
		}
		// Nothing kills what a child that ended by itself left behind.
		if syscall.Kill(pid, 0) != nil {
			t.Errorf("tree %t: the process that stayed behind is gone", tree)
		}
		_ = syscall.Kill(pid, syscall.SIGKILL)
		started = time.Now()
		result, err := core.OsProcessRunner{}.Run("/bin/sh", []string{"-c", `sleep 30 & echo $!`}, options)
		if err != nil || result.ExitCode != 0 || time.Since(started) > 10*time.Second {
			t.Errorf("run, tree %t: %+v %v after %v", tree, result, err, time.Since(started))
		}
		if pid, err := strconv.Atoi(strings.TrimSpace(result.Stdout)); err == nil {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	}
}

// A command that Run waits for ends with what it started once its context is done:
// a query that does not answer ends at its deadline, one that is not wanted any
// more at once, and neither leaves a process behind.
func TestRunEndsTheTreeWhenItsContextIsDone(t *testing.T) {
	script := `sleep 30 & echo $!; sh -c 'sleep 31 & echo $!; wait' & wait`
	for name, c := range map[string]struct {
		context func() (context.Context, context.CancelFunc)
		err     error
	}{
		"its deadline": {func() (context.Context, context.CancelFunc) {
			return context.WithTimeout(context.Background(), 500*time.Millisecond)
		}, context.DeadlineExceeded},
		"a cancel": {func() (context.Context, context.CancelFunc) {
			ctx, cancel := context.WithCancel(context.Background())
			time.AfterFunc(500*time.Millisecond, cancel)
			return ctx, cancel
		}, context.Canceled},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := c.context()
			defer cancel()
			options := testOptions
			options.Context = ctx
			started := time.Now()
			output, err := core.OsProcessRunner{}.Run("/bin/sh", []string{"-c", script}, options)
			// The processes end on SIGTERM, long before the grace.
			if took := time.Since(started); !errors.Is(err, c.err) || took > 4*time.Second {
				t.Errorf("%+v %v after %v", output, err, took)
			}
			// What it wrote before is kept.
			pids := strings.Fields(output.Stdout)
			if len(pids) != 2 {
				t.Fatalf("%q", output.Stdout)
			}
			for _, field := range pids {
				pid, err := strconv.Atoi(field)
				if err != nil {
					t.Fatal(err)
				}
				gone(t, pid)
			}
		})
	}
}

// A context does not change a command that ends before it is done, and one that
// is done already starts nothing.
func TestRunWithAContextThatIsNotDone(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	options := testOptions
	options.Context = ctx
	runner := core.OsProcessRunner{}
	output, err := runner.Run("/bin/sh", []string{"-c", `echo "$GREETING"; echo oops >&2; exit 3`}, options)
	if err != nil || output.ExitCode != 3 || output.Stdout != "hello\n" || output.Stderr != "oops\n" {
		t.Errorf("%+v %v", output, err)
	}
	cancel()
	marker := t.TempDir() + "/ran"
	if _, err := runner.Run("/bin/sh", []string{"-c", `touch "$1"`, "sh", marker}, options); !errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("the command ran")
	}
}
