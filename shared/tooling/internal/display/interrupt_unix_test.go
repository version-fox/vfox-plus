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

package display

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// interruptedAppEnv makes the test program a smoke test of the application that it names, for the tests that interrupt
// one.
const interruptedAppEnv = "DISPLAY_INTERRUPTED_APPLICATION"

func TestHelperInterruptedSmokeTest(t *testing.T) {
	app := os.Getenv(interruptedAppEnv)
	if app == "" {
		t.Skip("the run of the other test")
	}
	t.Fatalf("the smoke test was not interrupted: %v", SmokeTest(app, Options{Timeout: time.Minute}))
}

// A smoke test that is interrupted, by a Ctrl-C, which reaches every process of its group, or by a SIGTERM to it alone,
// ends the application and stops the display with its bus daemon: the daemon, which dbus-launch leaves behind, was left
// running, and so was the application after a SIGTERM.
func TestAnInterruptedSmokeTestLeavesNeitherTheApplicationNorTheDisplayNorTheBus(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for name, test := range map[string]struct {
		// at is the line of the log of the fake tools, or the file of the application, at which the run is interrupted.
		at     string
		delay  string
		group  bool
		signal syscall.Signal
		status int
	}{
		"Ctrl-C while the bus is launched":   {at: "bus up", delay: "1", group: true, signal: syscall.SIGINT, status: 130},
		"SIGTERM while the application runs": {at: "application", signal: syscall.SIGTERM, status: 143},
	} {
		t.Run(name, func(t *testing.T) {
			log := fakeTools(t)
			t.Setenv("FAKE_BUS_DELAY", test.delay)
			started := filepath.Join(t.TempDir(), "application")
			app := filepath.Join(log.dir, "application")
			script := "#!/bin/sh\necho $$ > '" + started + ".new' && mv '" + started + ".new' '" + started + "'\nexec sleep 60\n"
			if err := os.WriteFile(app, []byte(script), 0o755); err != nil { //nolint:gosec // A script of the test.
				t.Fatal(err)
			}
			t.Setenv(interruptedAppEnv, app)
			// What a run that leaves something behind leaves is ended, so that it does not stay on the computer.
			t.Cleanup(func() {
				for _, file := range []string{started, filepath.Join(log.dir, "bus.pid"), filepath.Join(log.dir, "xvfb.pid")} {
					if content, err := os.ReadFile(file); err == nil { //nolint:gosec // A file of this test.
						if pid, err := strconv.Atoi(strings.TrimSpace(string(content))); err == nil && !gone(pid) {
							_ = syscall.Kill(pid, syscall.SIGKILL)
						}
					}
				}
			})
			run := exec.Command(self, "-test.run=^TestHelperInterruptedSmokeTest$") //nolint:gosec // The test program.
			run.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
			var output strings.Builder
			run.Stdout, run.Stderr = &output, &output
			// An application that outlives the run keeps its output open: Wait must not wait for it.
			run.WaitDelay = time.Second
			if err := run.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() { _ = syscall.Kill(-run.Process.Pid, syscall.SIGKILL) }()
			there := func() bool {
				if test.at != "application" {
					return log.has(test.at)
				}
				_, err := os.Stat(started)
				return err == nil
			}
			for deadline := time.Now().Add(30 * time.Second); !there(); time.Sleep(20 * time.Millisecond) {
				if time.Now().After(deadline) {
					_ = run.Process.Kill()
					_ = run.Wait()
					t.Fatalf("the run never came to %q: %q, %s", test.at, log.lines(), output.String())
				}
			}
			target := run.Process.Pid
			if test.group {
				target = -target
			}
			if err := syscall.Kill(target, test.signal); err != nil {
				t.Fatal(err)
			}
			err := run.Wait()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != test.status {
				t.Errorf("the run ended with %v, want the status %d; it said %q", err, test.status, output.String())
			}
			// The run has waited for its children: they are gone with it. The bus daemon is nobody's child, and ends a
			// moment after it is asked to.
			if content, err := os.ReadFile(started); err == nil { //nolint:gosec // A file of this test.
				if pid, err := strconv.Atoi(strings.TrimSpace(string(content))); err == nil && !gone(pid) {
					t.Errorf("the application (%d) still runs", pid)
				}
			}
			if pid := log.xvfbPID(t); !gone(pid) {
				t.Errorf("Xvfb (%d) still runs", pid)
			}
			log.say(t, "bus ended")
		})
	}
}
