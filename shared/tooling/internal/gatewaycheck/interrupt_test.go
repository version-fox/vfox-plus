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

package gatewaycheck

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/interrupt"
)

// interruptedRunEnv makes the test program a run of gateway-check that has started its container, against the fake
// Docker of the test, and waits to be interrupted. The tests send it the signal, as a person does with Ctrl-C.
const interruptedRunEnv = "GATEWAYCHECK_INTERRUPTED_RUN"

func interruptedRun() {
	err := interrupt.Guard("gateway-check", func(steps *interrupt.Cleanups) error {
		gateways := newImage("vfox-plus-gateway:ci")
		if err := steps.Add(gateways.cleanup); err != nil {
			return err
		}
		if _, err := gateways.start(); err != nil {
			return err
		}
		fmt.Println("started")
		time.Sleep(time.Minute)
		return errors.New("the run was not interrupted")
	})
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

// interruptedCommandEnv makes the test program the command of vfxtool that it names, with its arguments, for the tests
// that interrupt one while its application starts.
const interruptedCommandEnv = "GATEWAYCHECK_INTERRUPTED_COMMAND"

func interruptedCommand(name string) {
	commands := map[string]func([]string) error{"gateway-check": Run, "web-check": Web, "gateway-shots": Shots}
	fmt.Fprintln(os.Stderr, commands[name](os.Args[1:]))
	os.Exit(1)
}

// interruptedBrowserEnv makes the test program a run that opens the Chrome that it names, as web-check and gateway-shots
// do, and waits to be interrupted.
const interruptedBrowserEnv = "GATEWAYCHECK_INTERRUPTED_BROWSER"

func interruptedBrowser(binary string) {
	err := interrupt.Guard("web-check", func(steps *interrupt.Cleanups) error {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		tab, closeBrowser := openBrowser(ctx, steps, binary, true)
		defer closeBrowser()
		if err := chromedp.Do(tab, chromedp.Navigate("about:blank")); err != nil {
			return err
		}
		fmt.Println("started")
		time.Sleep(time.Minute)
		return errors.New("the run was not interrupted")
	})
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

func TestARunThatFailsRemovesWhatItMade(t *testing.T) {
	calls := fakeDocker(t)
	var volume string
	err := interrupt.Guard("gateway-check", func(steps *interrupt.Cleanups) error {
		gateways := newImage("img")
		volume = gateways.volume
		if err := steps.Add(gateways.cleanup); err != nil {
			return err
		}
		if _, err := gateways.start(); err != nil {
			return err
		}
		return errors.New("the scenario failed")
	})
	if err == nil || err.Error() != "the scenario failed" {
		t.Errorf("Guard = %v, want the error of the run", err)
	}
	all := callsOf(t, calls)
	if tail := all[len(all)-2:]; tail[0] != "rm --force c0ffee0123456789" || tail[1] != "volume rm --force "+volume {
		t.Errorf("the calls end with %q, want the container removed and then the volume", tail)
	}
}

// A run that is interrupted removes its container and its volume, and ends as the signal ends a process, which is
// what a shell and CI report.
func TestAnInterruptedRunRemovesTheContainerAndTheVolumeAndEndsAsTheSignalEndsAProcess(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no SIGINT to send to a process")
	}
	for name, c := range map[string]struct {
		signal syscall.Signal
		status int
	}{
		"Ctrl-C":  {syscall.SIGINT, 130},
		"SIGTERM": {syscall.SIGTERM, 143},
	} {
		t.Run(name, func(t *testing.T) {
			calls := fakeDocker(t)
			self, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			run := exec.Command(self) //nolint:gosec // The test program, as a run of gateway-check.
			run.Env = append(os.Environ(), interruptedRunEnv+"=1")
			var errOut bytes.Buffer
			run.Stderr = &errOut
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
			select {
			case line := <-started:
				if strings.TrimSpace(line) != "started" {
					t.Fatalf("the run said %q; %s", line, errOut.String())
				}
			case <-time.After(30 * time.Second):
				t.Fatal("the run did not start its container")
			}
			if err := run.Process.Signal(c.signal); err != nil {
				t.Fatal(err)
			}
			err = run.Wait()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != c.status {
				t.Errorf("the run ended with %v, want the status %d; it said %q", err, c.status, errOut.String())
			}
			volume := "vfox-plus-gateway-check-" + strconv.Itoa(run.Process.Pid)
			all := callsOf(t, calls)
			if len(all) < 2 || all[len(all)-2] != "rm --force c0ffee0123456789" || all[len(all)-1] != "volume rm --force "+volume {
				t.Errorf("the calls are %q, want the container removed and then the volume %s", all, volume)
			}
			if !strings.Contains(errOut.String(), "removing what the run made") {
				t.Errorf("the run said %q, want it to say what it does", errOut.String())
			}
		})
	}
}
