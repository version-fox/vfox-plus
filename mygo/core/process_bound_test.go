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

package core_test

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	core "github.com/version-fox/vfox-plus/mygo/core"
)

// boundRole is what a process that the tests start, which is the binary of the tests again, is to be: "application",
// which starts the program that is bound to it, "unbound", which starts it as any other process, "program", which runs
// for a minute, as the tunnel runs until it is ended, or "exit", which ends with a code at once. boundLifetime is how long
// a program runs instead of a minute, as a Go duration.
const (
	boundRole     = "VFOX_PLUS_TEST_BOUND_ROLE"
	boundLifetime = "VFOX_PLUS_TEST_BOUND_LIFETIME"
)

// helperCommand is the binary of the tests again, to run as the process that role says.
func helperCommand(role string) *exec.Cmd {
	cmd := exec.Command(os.Args[0], "-test.run=^TestBoundHelperProcess$") //nolint:gosec // G204: the binary of the test itself.
	cmd.Env = append(os.Environ(), boundRole+"="+role)
	return cmd
}

// TestBoundHelperProcess is no test: the processes that the tests below start run it, in the role that boundRole says.
func TestBoundHelperProcess(t *testing.T) {
	switch os.Getenv(boundRole) {
	case "application":
		runBoundApplication(true)
	case "unbound":
		runBoundApplication(false)
	case "program":
		lifetime, err := time.ParseDuration(os.Getenv(boundLifetime))
		if err != nil {
			lifetime = time.Minute
		}
		time.Sleep(lifetime)
	case "exit":
		os.Exit(3)
	}
}

// runBoundApplication starts the program, bound to this process or not, says its process number, and waits for it, which
// it does until the test kills this process: it has no chance to end the program itself.
func runBoundApplication(bound bool) {
	program := helperCommand("program")
	if !bound {
		// Nothing ends it with the application, and the test cannot end it either, on Windows, where a process that is not
		// its own child is not killed by its number: it ends by itself, soon.
		program.Env = append(program.Env, boundLifetime+"=4s")
	}
	// The standard output of the test is a pipe that every process that has it keeps open: it is the one way to tell, with
	// no process number to look at, which is as good as the zombie that a process leaves until it is reaped, that no
	// process of the test runs any more.
	program.Stdout = os.Stdout
	var wait func() error
	if bound {
		process, err := core.StartBound(program)
		if err != nil {
			fmt.Println("error", err)
			os.Exit(2)
		}
		wait = process.Wait
	} else {
		if err := program.Start(); err != nil {
			fmt.Println("error", err)
			os.Exit(2)
		}
		wait = program.Wait
	}
	fmt.Println("started", program.Process.Pid)
	_ = wait()
	os.Exit(0)
}

// application starts the process that starts the program in the role, and returns what ends when the application and the
// program have both ended, which is the end of what the application writes, and how to kill the application.
func application(t *testing.T, role string) (ended <-chan struct{}, kill func()) {
	t.Helper()
	cmd := helperCommand(role)
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	reader := bufio.NewReader(output)
	line, err := reader.ReadString('\n')
	number, found := strings.CutPrefix(strings.TrimSpace(line), "started ")
	pid, convErr := strconv.Atoi(number)
	if err != nil || !found || convErr != nil {
		t.Fatalf("the application did not start the program: %q, %v", line, err)
	}
	// A program that a test leaves running ends by itself, within a minute; where the system lets a process end another that
	// is not its own child, it ends at once.
	t.Cleanup(func() {
		if program, err := os.FindProcess(pid); err == nil {
			_ = program.Kill()
		}
	})
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, reader)
		close(done)
	}()
	return done, func() { _ = cmd.Process.Kill() }
}

// A process that the application bound to itself ends when the application is killed, which gives it no chance to end the
// process: the system does, on Linux with the signal that the kernel sends when the thread that started the process ends,
// and on Windows with the job that ends its processes when the application, which holds its only handle, is gone. The
// tunnel program that publishes the server for other devices kept running when the application did not end cleanly, and
// with it the address that reaches whichever program listens on the port next.
func TestAProcessBoundToTheApplicationEndsWhenTheApplicationIsKilled(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		t.Skipf("%s has no way to end a process with the one that started it", runtime.GOOS)
	}
	ended, kill := application(t, "application")
	kill()
	select {
	case <-ended:
	case <-time.After(20 * time.Second):
		t.Fatal("the program runs still, with the application that started it gone")
	}
}

// What the test above looks at is a program that survives: a process that is not bound runs on when the application is
// killed, which is the harm that the binding is for, and the pipe stays open as long as it does.
func TestAProcessThatIsNotBoundRunsOnWhenTheApplicationIsKilled(t *testing.T) {
	ended, kill := application(t, "unbound")
	kill()
	select {
	case <-ended:
		t.Fatal("the pipe is closed, so nothing of the test runs: the program does not tell that it survives")
	case <-time.After(2 * time.Second):
	}
	select {
	case <-ended:
	case <-time.After(20 * time.Second):
		t.Fatal("the program had four seconds to live, and the pipe is open still")
	}
}

// A process that is bound is waited for as any other: Wait gives the error of Cmd.Wait, and a program that cannot be started
// fails to start, with nothing left running.
func TestABoundProcessIsWaitedForAndAProgramThatIsNotThereFailsToStart(t *testing.T) {
	run := func(role string) error {
		process, err := core.StartBound(helperCommand(role))
		if err != nil {
			t.Fatal(err)
		}
		return process.Wait()
	}
	if err := run("none"); err != nil {
		t.Errorf("a program that ends well has no error, got %v", err)
	}
	var exit *exec.ExitError
	if err := run("exit"); !errors.As(err, &exit) || exit.ExitCode() != 3 {
		t.Errorf("a program that fails says how, got %v", err)
	}
	missing := exec.Command("vfox-plus-a-program-that-is-not-there")
	if _, err := core.StartBound(missing); err == nil {
		t.Error("a program that is not there is not started")
	}
}
