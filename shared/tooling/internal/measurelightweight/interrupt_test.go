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

package measurelightweight

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/interrupt/interrupttest"
)

// trayEnv makes the command of TestHelperInterruptedMeasurement measure what the icon in the tray costs.
const trayEnv = "MEASURELIGHTWEIGHT_INTERRUPTED_TRAY"

func TestHelperInterruptedMeasurement(t *testing.T) {
	application := interrupttest.Application()
	if application == "" {
		t.Skip("the command of the other test")
	}
	args := []string{"--settle", "0"}
	if os.Getenv(trayEnv) != "" {
		args = append(args, "--tray")
	}
	t.Fatalf("the measurement was not interrupted: %v", Run(append(args, application)))
}

// sessionBus gives the test, and what it starts, a session bus of its own, which the measurement of the icon needs.
func sessionBus(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("the icon in the tray is measured on Linux")
	}
	daemon, err := exec.LookPath("dbus-daemon")
	if err != nil {
		t.Skip("no dbus-daemon to start a session bus with")
	}
	cmd := exec.Command(daemon, "--session", "--nofork", "--print-address=1") //nolint:gosec // The daemon of the test.
	out, err := cmd.StdoutPipe()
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
	address, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatalf("the session bus gave no address: %v", err)
	}
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", strings.TrimSpace(address))
}

// A measurement that is interrupted while it waits for its application ends it and removes its home directory: they were
// left, the application with the other devices let in.
func TestAnInterruptedMeasurementLeavesNeitherTheApplicationNorItsHome(t *testing.T) {
	t.Run("the memory", func(t *testing.T) {
		interrupttest.WhileStarting(t, "TestHelperInterruptedMeasurement", syscall.SIGTERM)
	})
	t.Run("the icon in the tray", func(t *testing.T) {
		sessionBus(t)
		interrupttest.WhileStarting(t, "TestHelperInterruptedMeasurement", syscall.SIGINT, trayEnv+"=1")
	})
}

// An application that ends before it writes its link ends the run, which removes its home: the run waited a second time
// for how the application had ended, which it had read already, and hung.
func TestAnApplicationThatEndsBeforeItsLinkEndsTheRun(t *testing.T) {
	application := filepath.Join(t.TempDir(), "application")
	if err := os.WriteFile(application, []byte("#!/bin/sh\nexit 3\n"), 0o755); err != nil { //nolint:gosec // The application of the test.
		t.Fatal(err)
	}
	temporary := t.TempDir()
	t.Setenv("TMPDIR", temporary)
	result := make(chan error, 1)
	go func() { result <- Run([]string{"--settle", "0", application}) }()
	select {
	case err := <-result:
		if err == nil || !strings.Contains(err.Error(), "exited before it wrote a pairing link") {
			t.Errorf("Run = %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the run hangs after its application has ended")
	}
	left, err := os.ReadDir(temporary)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range left {
		t.Errorf("left in the temporary directory: %s", entry.Name())
	}
}
