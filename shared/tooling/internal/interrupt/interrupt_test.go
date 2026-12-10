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
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestTheStepsRunOnceTheLastFirst(t *testing.T) {
	var ran []string
	steps := &Cleanups{}
	steps.Add(func() { ran = append(ran, "directory") })
	if err := steps.Make(func() (func(), error) { return func() { ran = append(ran, "gateway") }, nil }); err != nil {
		t.Fatal(err)
	}
	steps.Add(func() { ran = append(ran, "application") })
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
	// A step that comes after the cleanup, as what a run starts while it is interrupted, runs at once, and nothing is made
	// any more.
	steps.Add(func() { ran = append(ran, "late") })
	if ran[len(ran)-1] != "late" {
		t.Errorf("a step that came late did not run: %q", ran)
	}
	if err := steps.Make(func() (func(), error) {
		t.Error("something was made once the cleanup had run")
		return nil, nil
	}); !errors.Is(err, ErrEnding) {
		t.Errorf("Make = %v, want ErrEnding", err)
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
			steps.Add(func() { ran++ })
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
		steps.Add(func() {
			_, _ = os.Stdout.WriteString("removing\n")
			time.Sleep(time.Minute)
		})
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
		steps.Add(func() { ran = true })
		return failed
	})
	if !errors.Is(err, failed) || !ran {
		t.Errorf("Guard = %v, ran %t", err, ran)
	}
}
