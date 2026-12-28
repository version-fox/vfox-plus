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

package gatewaycheck

import (
	"bufio"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/chrome"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/chrometest"
)

// A command that is interrupted while it waits for its application to start ends the application and removes the sandbox
// and the directory that it made. The command had the application only once it had started: an interrupt before that left
// the sandbox behind, and, sent to the command alone, as the cancel of a job can, the application too.
func TestACommandInterruptedWhileItsApplicationStartsLeavesNeitherTheApplicationNorAFile(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for name, command := range map[string]struct {
		args   []string
		signal syscall.Signal
		status int
	}{
		"gateway-check": {[]string{"--binary", self}, syscall.SIGINT, 130},
		"web-check":     {[]string{"--binary", self, "--chrome", "no-chrome"}, syscall.SIGTERM, 143},
		"gateway-shots": {[]string{"--binary", self, "--chrome", "no-chrome"}, syscall.SIGINT, 130},
	} {
		t.Run(name, func(t *testing.T) {
			if name == "gateway-shots" && requireAddress(documentationAddress) != nil {
				t.Skip("this computer does not have the address that the pictures show")
			}
			// Made before the temporary directory of the command, in which nothing of the test may be.
			work := t.TempDir()
			started := filepath.Join(work, "application")
			temporary := ownTemporaryDirectory(t)
			args := command.args
			if name == "gateway-shots" {
				args = append(args, "--output", filepath.Join(work, "pictures"))
			}
			// An application that takes a while to open its window.
			args = append(args, "sh", "-c", `echo $$ > "$0.new" && mv "$0.new" "$0" && exec sleep 60`, started)
			run := exec.Command(self, args...) //nolint:gosec // The test program, as the command.
			run.Env = append(os.Environ(), interruptedCommandEnv+"="+name)
			var output strings.Builder
			run.Stdout, run.Stderr = &output, &output
			if err := run.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() { _ = run.Process.Kill() }()
			application := 0
			for deadline := time.Now().Add(time.Minute); application == 0; time.Sleep(20 * time.Millisecond) {
				if content, err := os.ReadFile(started); err == nil { //nolint:gosec // A file of this test.
					application, _ = strconv.Atoi(strings.TrimSpace(string(content)))
				}
				if time.Now().After(deadline) {
					_ = run.Process.Kill()
					_ = run.Wait()
					t.Fatalf("the application was not started: %s", output.String())
				}
			}
			defer func() { _ = syscall.Kill(application, syscall.SIGKILL) }()
			if err := run.Process.Signal(command.signal); err != nil {
				t.Fatal(err)
			}
			err := run.Wait()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != command.status {
				t.Errorf("the command ended with %v, want the status %d; it said %q", err, command.status, output.String())
			}
			if syscall.Kill(application, 0) == nil {
				t.Errorf("the application (%d) still runs", application)
			}
			left, err := os.ReadDir(temporary)
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range left {
				t.Errorf("left in the temporary directory: %s", entry.Name())
			}
		})
	}
}

// A run that is interrupted while its browser starts, or runs, closes it as a person does: ended with the run, as it
// was, Chrome was killed, and left its profile and the directory of its singleton socket in the temporary directory.
func TestAnInterruptedRunClosesItsBrowser(t *testing.T) {
	binary := chrometest.Require(t, chrome.Find)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for name, test := range map[string]struct {
		starting bool
		signal   syscall.Signal
		status   int
	}{
		"while the browser starts": {starting: true, signal: syscall.SIGINT, status: 130},
		"while the browser runs":   {signal: syscall.SIGTERM, status: 143},
	} {
		t.Run(name, func(t *testing.T) {
			// Made before the temporary directory of the run, in which nothing of the test may be.
			work := t.TempDir()
			temporary := ownTemporaryDirectory(t)
			browser, marker := binary, filepath.Join(work, "starting")
			if test.starting {
				// A Chrome that takes a while to start.
				browser = filepath.Join(work, "chrome")
				script := "#!/bin/sh\n: > '" + marker + "'\nsleep 1\nexec '" + binary + "' \"$@\"\n"
				if err := os.WriteFile(browser, []byte(script), 0o755); err != nil { //nolint:gosec // A script of the test.
					t.Fatal(err)
				}
			}
			run := exec.Command(self) //nolint:gosec // The test program, as a run with a browser.
			run.Env = append(os.Environ(), interruptedBrowserEnv+"="+browser)
			var output strings.Builder
			run.Stderr = &output
			out, err := run.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := run.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() { _ = run.Process.Kill() }()
			started := make(chan string, 1)
			go func() {
				line, _ := bufio.NewReader(out).ReadString('\n')
				started <- line
			}()
			deadline := time.Now().Add(time.Minute)
			if test.starting {
				for {
					if _, err := os.Stat(marker); err == nil {
						break
					}
					if time.Now().After(deadline) {
						t.Fatalf("the browser was not started: %s", output.String())
					}
					time.Sleep(20 * time.Millisecond)
				}
			} else {
				select {
				case line := <-started:
					if strings.TrimSpace(line) != "started" {
						t.Fatalf("the run said %q; %s", line, output.String())
					}
				case <-time.After(time.Minute):
					t.Fatal("the browser did not start")
				}
			}
			if err := run.Process.Signal(test.signal); err != nil {
				t.Fatal(err)
			}
			err = run.Wait()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != test.status {
				t.Errorf("the run ended with %v, want the status %d; it said %q", err, test.status, output.String())
			}
			// As TestTheBrowserOfThePicturesLeavesNothingInTheTemporaryDirectory looks for them.
			for _, pattern := range []string{"chromedp-runner*", filepath.Join("com.google.Chrome.*", "SingletonSocket")} {
				left, err := filepath.Glob(filepath.Join(temporary, pattern))
				if err != nil || len(left) != 0 {
					t.Errorf("the browser left %v in the temporary directory (%v)", left, err)
				}
			}
		})
	}
}

// A terminal sends a Ctrl-C to every process of the group of the run, the client of Docker that makes the volume or the
// container among them: the run still removes what Docker made.
func TestACtrlCWhileDockerMakesSomethingLeavesNeitherTheContainerNorTheVolume(t *testing.T) {
	for _, command := range []string{"volume create", "run"} {
		t.Run(command, func(t *testing.T) {
			calls := fakeDocker(t)
			t.Setenv("FAKE_DOCKER_DELAY", command+" 1")
			self, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			run := exec.Command(self) //nolint:gosec // The test program, as a run of gateway-check.
			run.Env = append(os.Environ(), interruptedRunEnv+"=1")
			run.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
			var output strings.Builder
			run.Stdout, run.Stderr = &output, &output
			if err := run.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() { _ = syscall.Kill(-run.Process.Pid, syscall.SIGKILL) }()
			made := calls + ".container"
			if command == "volume create" {
				made = calls + ".volume"
			}
			waitFor := func(file string) {
				t.Helper()
				for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(20 * time.Millisecond) {
					if _, err := os.Stat(file); err == nil {
						return
					}
					if time.Now().After(deadline) {
						t.Fatalf("%s did not come: %s", filepath.Base(file), output.String())
					}
				}
			}
			waitFor(made + ".asked")
			if err := syscall.Kill(-run.Process.Pid, syscall.SIGINT); err != nil {
				t.Fatal(err)
			}
			err = run.Wait()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 130 {
				t.Errorf("the run ended with %v, want the status 130; it said %q", err, output.String())
			}
			volume := "vfox-plus-gateway-check-" + strconv.Itoa(run.Process.Pid)
			// What the daemon makes after the run has ended would be left.
			waitFor(made + ".made")
			for _, left := range []string{calls + ".container", calls + ".volume"} {
				if _, err := os.Stat(left); err == nil {
					t.Errorf("%s is left; Docker was asked %q", left, callsOf(t, calls))
				}
			}
			all := callsOf(t, calls)
			if len(all) == 0 || all[len(all)-1] != "volume rm --force "+volume {
				t.Errorf("the calls are %q, want the volume %s removed last", all, volume)
			}
		})
	}
}
