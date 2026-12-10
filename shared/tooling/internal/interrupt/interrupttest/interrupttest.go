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

// Package interrupttest interrupts a command of vfxtool while the application that it started has not opened its window
// yet, and checks that the command leaves nothing behind. It is for the tests of the commands that start an application
// (see package interrupt).
package interrupttest

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// applicationEnv gives the run of the test program that WhileStarting makes the application of its command.
const applicationEnv = "VFXTOOL_INTERRUPTED_APPLICATION"

// Application is the application that the command of a test is to start, and "" where the test program is not a run that
// WhileStarting made: the test that calls the command skips itself then.
func Application() string { return os.Getenv(applicationEnv) }

// WhileStarting runs the test program again, with only the test helper, which calls a command of vfxtool with
// Application(): an application that never opens its window. Once the application is up, it sends the signal to the
// command alone, as the cancel of a job can, so that the application goes on unless the command ends it. The command has
// to end with the status of the signal, and to leave neither the application nor anything in its temporary directory,
// which is one of its own. env is added to the environment of the command.
func WhileStarting(t *testing.T, helper string, signal syscall.Signal, env ...string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no signal to interrupt a process with")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// Made before the temporary directory of the command, in which nothing of the test may be.
	work := t.TempDir()
	// Its name is short: the application listens on a socket below it, whose path may not be longer than about 100 bytes.
	temporary, err := os.MkdirTemp("", "it")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(temporary) })
	application, started := filepath.Join(work, "application"), filepath.Join(work, "started")
	script := "#!/bin/sh\necho $$ > '" + started + ".new' && mv '" + started + ".new' '" + started + "' && exec sleep 60\n"
	if err := os.WriteFile(application, []byte(script), 0o755); err != nil { //nolint:gosec // The application of the test.
		t.Fatal(err)
	}

	run := exec.Command(self, "-test.run=^"+helper+"$") //nolint:gosec // The test program.
	run.Env = append(append(os.Environ(), env...), applicationEnv+"="+application, "TMPDIR="+temporary)
	var output strings.Builder
	run.Stdout, run.Stderr = &output, &output
	run.WaitDelay = time.Second
	if err := run.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = run.Process.Kill() }()
	ended := make(chan error, 1)
	go func() { ended <- run.Wait() }()
	pid := 0
	for deadline := time.Now().Add(time.Minute); pid == 0; time.Sleep(20 * time.Millisecond) {
		if content, err := os.ReadFile(started); err == nil { //nolint:gosec // A file of this test.
			pid, _ = strconv.Atoi(strings.TrimSpace(string(content)))
		}
		select {
		case err := <-ended:
			t.Fatalf("the command ended before it started the application: %v\n%s", err, output.String())
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("the command did not start the application")
		}
	}
	process, err := os.FindProcess(pid)
	if err != nil {
		t.Fatal(err)
	}
	// An application that the command leaves is ended with the test.
	defer func() { _ = process.Kill() }()

	if err := run.Process.Signal(signal); err != nil {
		t.Fatal(err)
	}
	select {
	case err = <-ended:
	case <-time.After(time.Minute):
		t.Fatal("the command goes on after the signal")
	}
	var exit *exec.ExitError
	if want := 128 + int(signal); !errors.As(err, &exit) || exit.ExitCode() != want {
		t.Errorf("the command ended with %v, want the status %d; it said %q", err, want, output.String())
	}
	if process.Signal(syscall.Signal(0)) == nil {
		t.Errorf("the application (%d) still runs", pid)
	}
	left, err := os.ReadDir(temporary)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range left {
		t.Errorf("left in the temporary directory: %s", entry.Name())
	}
}
