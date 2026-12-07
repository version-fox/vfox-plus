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
)

// interruptedRunEnv makes the test program a run of gateway-check that has started its container, against the fake
// Docker of the test, and waits to be interrupted. The tests send it the signal, as a person does with Ctrl-C.
const interruptedRunEnv = "GATEWAYCHECK_INTERRUPTED_RUN"

func interruptedRun() {
	err := guarded("gateway-check", func(steps *cleanups) error {
		gateways := newImage("vfox-plus-gateway:ci")
		steps.add(gateways.cleanup)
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

func TestTheCleanupsRunOnceTheLastFirst(t *testing.T) {
	var ran []string
	steps := &cleanups{}
	steps.add(func() { ran = append(ran, "directory") })
	steps.add(func() { ran = append(ran, "gateway") })
	steps.add(func() { ran = append(ran, "application") })
	steps.run()
	steps.run()
	if strings.Join(ran, ",") != "application,gateway,directory" {
		t.Errorf("the steps ran as %q", ran)
	}
	// A step that comes after the cleanup, as what a scenario starts while the run is interrupted, runs at once.
	steps.add(func() { ran = append(ran, "late") })
	if ran[len(ran)-1] != "late" {
		t.Errorf("a step that came late did not run: %q", ran)
	}
}

func TestARunThatFailsRemovesWhatItMade(t *testing.T) {
	calls := fakeDocker(t)
	var volume string
	err := guarded("gateway-check", func(steps *cleanups) error {
		gateways := newImage("img")
		volume = gateways.volume
		steps.add(gateways.cleanup)
		if _, err := gateways.start(); err != nil {
			return err
		}
		return errors.New("the scenario failed")
	})
	if err == nil || err.Error() != "the scenario failed" {
		t.Errorf("guarded = %v, want the error of the run", err)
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
