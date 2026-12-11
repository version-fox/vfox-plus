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

package interrupt

import (
	"bufio"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestTheStepsRunOnceTheLastFirst(t *testing.T) {
	var ran []string
	steps := &Cleanups{}
	add := func(what string) {
		t.Helper()
		if err := steps.Add(func() { ran = append(ran, what) }); err != nil {
			t.Fatal(err)
		}
	}
	add("directory")
	if err := steps.Make(func() (func(), error) { return func() { ran = append(ran, "gateway") }, nil }); err != nil {
		t.Fatal(err)
	}
	add("application")
	// What fails to be made may still have something to remove, and says what it does.
	failed := errors.New("half made")
	if err := steps.Make(func() (func(), error) { return func() { ran = append(ran, "half") }, failed }); !errors.Is(err, failed) {
		t.Errorf("Make = %v", err)
	}
	if err := steps.Make(func() (func(), error) { return nil, nil }); err != nil {
		t.Fatal(err)
	}
	steps.Run()
	steps.Run()
	if strings.Join(ran, ",") != "half,application,gateway,directory" {
		t.Errorf("the steps ran as %q", ran)
	}
	// Once the cleanup has run, nothing is noted, no step runs and nothing is made: what a run did then would be cut off by
	// the end of the process.
	if err := steps.Add(func() { ran = append(ran, "late") }); !errors.Is(err, ErrEnding) {
		t.Errorf("Add = %v, want ErrEnding", err)
	}
	if err := steps.Make(func() (func(), error) {
		t.Error("something was made once the cleanup had run")
		return nil, nil
	}); !errors.Is(err, ErrEnding) {
		t.Errorf("Make = %v, want ErrEnding", err)
	}
	if dir, err := steps.TempDir("late-"); !errors.Is(err, ErrEnding) || dir != "" {
		t.Errorf("TempDir = %q, %v, want ErrEnding and no directory", dir, err)
	}
	steps.Run()
	if strings.Join(ran, ",") != "half,application,gateway,directory" {
		t.Errorf("a step that came late ran: %q", ran)
	}
}

// A temporary directory is made with the step that removes it.
func TestATemporaryDirectoryGoesWithTheCleanup(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("TMP", os.Getenv("TMPDIR"))
	steps := &Cleanups{}
	dir, err := steps.TempDir("made-")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	steps.Run()
	if _, err := os.Stat(dir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the directory is left: %v", err)
	}
	if _, err := (&Cleanups{}).TempDir("no/such-"); err == nil {
		t.Error("a pattern with a separator is an error")
	}
}

// A cleanup that comes while something is made waits for it, and removes it.
func TestACleanupWaitsForWhatIsBeingMade(t *testing.T) {
	steps := &Cleanups{}
	making, made := make(chan struct{}), make(chan struct{})
	var removed bool
	done := make(chan error)
	go func() {
		done <- steps.Make(func() (func(), error) {
			close(making)
			<-made
			return func() { removed = true }, nil
		})
	}()
	<-making
	ran := make(chan struct{})
	go func() {
		steps.Run()
		close(ran)
	}()
	select {
	case <-ran:
		t.Fatal("the cleanup ran while something was being made")
	case <-time.After(100 * time.Millisecond):
	}
	close(made)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	<-ran
	if !removed {
		t.Error("what was being made is left")
	}
}

// A signal can come as the run returns, before the goroutine that waits for it has taken it: the Ctrl-C reaches the
// children of the run as well, and a run that they end can return first. The process ends with the status of the signal
// all the same, and not with what the run returns.
func TestASignalThatComesAsTheRunEndsStillEndsTheProcessAsTheSignalDoes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no SIGINT to send to a process")
	}
	// The channel of the test keeps the signal from ending the test program once Guard lets it be, and says that the
	// signal has come.
	received := make(chan os.Signal, 1)
	signal.Notify(received, os.Interrupt)
	defer signal.Stop(received)
	defer func(realExit func(int), realOutput io.Writer, realWaiting func()) {
		exit, output, waiting = realExit, realOutput, realWaiting
	}(exit, output, waiting)
	output = io.Discard
	// The goroutine of Guard waits only once the run has returned: it finds the signal and the release both.
	waiting = func() { time.Sleep(20 * time.Millisecond) }
	process, err := os.FindProcess(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	for attempt := range 20 {
		var statuses []int
		exit = func(status int) { statuses = append(statuses, status) }
		ran := 0
		err := Guard("test", func(steps *Cleanups) error {
			if err := steps.Add(func() { ran++ }); err != nil {
				return err
			}
			if err := process.Signal(syscall.SIGINT); err != nil {
				return err
			}
			<-received
			return errors.New("the children ended")
		})
		if len(statuses) != 1 || statuses[0] != 130 || ran != 1 {
			t.Fatalf("attempt %d: the process ended with the statuses %v after %d runs of the step, want 130 once after one (Guard = %v)",
				attempt, statuses, ran, err)
		}
	}
}

// stuckRunEnv makes the test program a run whose cleanup does not end, for the test that sends it a second signal.
const stuckRunEnv = "INTERRUPT_STUCK_RUN"

func TestHelperStuckRun(t *testing.T) {
	if os.Getenv(stuckRunEnv) == "" {
		t.Skip("the run of the other test")
	}
	t.Fatal(Guard("test", func(steps *Cleanups) error {
		if err := steps.Add(func() {
			_, _ = os.Stdout.WriteString("removing\n")
			time.Sleep(time.Minute)
		}); err != nil {
			return err
		}
		_, _ = os.Stdout.WriteString("running\n")
		time.Sleep(time.Minute)
		return errors.New("the run was not interrupted")
	}))
}

// A second signal ends a run that is removing what it made at once: a cleanup that hangs does not keep its person waiting.
func TestASecondSignalEndsTheProcessAtOnce(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no SIGINT to send to a process")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	run := exec.Command(self, "-test.run=^TestHelperStuckRun$") //nolint:gosec // The test program.
	run.Env = append(os.Environ(), stuckRunEnv+"=1")
	out, err := run.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := run.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = run.Process.Kill() }()
	lines := bufio.NewReader(out)
	interruptAt := func(line string) {
		t.Helper()
		got := make(chan string, 1)
		go func() {
			text, _ := lines.ReadString('\n')
			got <- text
		}()
		select {
		case text := <-got:
			if strings.TrimSpace(text) != line {
				t.Fatalf("the run said %q, want %q", text, line)
			}
		case <-time.After(30 * time.Second):
			t.Fatalf("the run never said %q", line)
		}
		if err := run.Process.Signal(os.Interrupt); err != nil {
			t.Fatal(err)
		}
	}
	interruptAt("running")
	interruptAt("removing")
	ended := make(chan error, 1)
	go func() { ended <- run.Wait() }()
	select {
	case err := <-ended:
		// Not a status of its own: the signal ends it, as it ends a process that does not catch it.
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.Sys().(syscall.WaitStatus).Signal() != syscall.SIGINT {
			t.Errorf("the run ended with %v, want the signal to end it", err)
		}
	case <-time.After(30 * time.Second):
		t.Error("the second signal did not end the run")
	}
}

// A run that no signal comes to returns what it returns.
func TestARunWithoutASignalReturnsItsError(t *testing.T) {
	defer func(real func(int)) { exit = real }(exit)
	exit = func(code int) { t.Errorf("the process ended with the status %d", code) }
	failed := errors.New("the run failed")
	var ran bool
	err := Guard("test", func(steps *Cleanups) error {
		if err := steps.Add(func() { ran = true }); err != nil {
			return err
		}
		return failed
	})
	if !errors.Is(err, failed) || !ran {
		t.Errorf("Guard = %v, ran %t", err, ran)
	}
}

// The test program as a run whose output goes into a pipe, for the test that ends the reader of the pipe: the step of its
// cleanup writes the file of pipedRunEnv, and with pipedRunWritesEnv the run goes on writing, as one that says how far it
// is does.
const (
	pipedRunEnv       = "INTERRUPT_PIPED_RUN"
	pipedRunWritesEnv = "INTERRUPT_PIPED_RUN_WRITES"
)

func TestHelperPipedRun(t *testing.T) {
	removed := os.Getenv(pipedRunEnv)
	if removed == "" {
		t.Skip("the run of the other test")
	}
	t.Fatal(Guard("test", func(steps *Cleanups) error {
		if err := steps.Add(func() { _ = os.WriteFile(removed, nil, 0o600) }); err != nil {
			return err
		}
		_, _ = os.Stdout.WriteString("running\n")
		for deadline := time.Now().Add(time.Minute); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
			if os.Getenv(pipedRunWritesEnv) != "" {
				_, _ = os.Stdout.WriteString("still running\n")
				_, _ = os.Stderr.WriteString("still running\n")
			}
		}
		return errors.New("the run was not interrupted")
	}))
}

// A run whose output goes into a pipe, as that of `... 2>&1 | tee log` does, cleans up although the Ctrl-C that
// interrupts it ends the reader of the pipe: Go ended the process at the first line that it wrote into the pipe then
// (SIGPIPE), with nothing removed.
func TestARunWhoseOutputPipeHasNoReaderStillCleansUp(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no SIGINT to send to a process")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for name, writes := range map[string]string{"the run says nothing more": "", "the run goes on writing": "1"} {
		t.Run(name, func(t *testing.T) {
			removed := filepath.Join(t.TempDir(), "removed")
			reader, writer, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = reader.Close() }()
			run := exec.Command(self, "-test.run=^TestHelperPipedRun$") //nolint:gosec // The test program.
			run.Env = append(os.Environ(), pipedRunEnv+"="+removed, pipedRunWritesEnv+"="+writes)
			run.Stdout, run.Stderr = writer, writer
			if err := run.Start(); err != nil {
				t.Fatal(err)
			}
			_ = writer.Close()
			defer func() { _ = run.Process.Kill() }()
			if line, err := bufio.NewReader(reader).ReadString('\n'); err != nil || line != "running\n" {
				t.Fatalf("the run said %q, %v", line, err)
			}
			// The reader ends, and the run goes on into the pipe for a while before the signal comes to it.
			if err := reader.Close(); err != nil {
				t.Fatal(err)
			}
			time.Sleep(100 * time.Millisecond)
			signalled := run.Process.Signal(os.Interrupt)
			ended := make(chan error, 1)
			go func() { ended <- run.Wait() }()
			select {
			case err = <-ended:
			case <-time.After(30 * time.Second):
				t.Fatal("the run goes on after the signal")
			}
			var exit *exec.ExitError
			if signalled != nil || !errors.As(err, &exit) || exit.ExitCode() != 130 {
				t.Errorf("the run ended with %v (the signal: %v), want the status 130", err, signalled)
			}
			if _, err := os.Stat(removed); err != nil {
				t.Errorf("the step of the cleanup did not run: %v", err)
			}
		})
	}
}

// The test program as a run that goes on to make things while it is interrupted, in the directory of lateRunEnv: while
// the cleanup runs, it makes a directory, and one with a step that takes a while to remove, and notes a step.
const lateRunEnv = "INTERRUPT_LATE_RUN"

func TestHelperLateRun(t *testing.T) {
	dir := os.Getenv(lateRunEnv)
	if dir == "" {
		t.Skip("the run of the other test")
	}
	// A busy machine, on which the process ends a while after the cleanup is done: what the run comes to make then has the
	// time to be made.
	end := exit
	exit = func(status int) {
		time.Sleep(500 * time.Millisecond)
		end(status)
	}
	t.Fatal(Guard("test", func(steps *Cleanups) error {
		removing := make(chan struct{})
		if err := steps.Add(func() {
			close(removing)
			time.Sleep(200 * time.Millisecond)
		}); err != nil {
			return err
		}
		process, err := os.FindProcess(os.Getpid())
		if err != nil {
			return err
		}
		if err := process.Signal(syscall.SIGTERM); err != nil {
			return err
		}
		<-removing
		made := filepath.Join(dir, "made")
		_ = steps.Make(func() (func(), error) {
			if err := os.Mkdir(made, 0o700); err != nil {
				return nil, err
			}
			return func() {
				time.Sleep(200 * time.Millisecond)
				_ = os.Remove(made)
			}, nil
		})
		_, _ = steps.TempDir("temporary-")
		_ = steps.Add(func() {
			// A step that ran now would leave this whether the end of the process cut it off or not.
			_ = os.WriteFile(filepath.Join(dir, "late step"), nil, 0o600)
			time.Sleep(200 * time.Millisecond)
		})
		time.Sleep(time.Minute)
		return errors.New("the run was not interrupted")
	}))
}

// What an interrupted run comes to make while it is cleaned up is not made, and no step of it runs: the process ends as
// soon as the cleanup is done, which cut off what ran then, and left what it was to remove.
func TestNothingIsMadeWhileAnInterruptedRunIsCleanedUp(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no SIGTERM to send to a process")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	run := exec.Command(self, "-test.run=^TestHelperLateRun$") //nolint:gosec // The test program.
	run.Env = append(os.Environ(), lateRunEnv+"="+dir, "TMPDIR="+dir)
	var said strings.Builder
	run.Stdout, run.Stderr = &said, &said
	err = run.Run()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 143 {
		t.Errorf("the run ended with %v, want the status 143; it said %q", err, said.String())
	}
	left, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range left {
		t.Errorf("left behind: %s", entry.Name())
	}
}
