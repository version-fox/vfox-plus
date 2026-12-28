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

package e2erun

import (
	"bufio"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/appsession"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/interrupt/interrupttest"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/trayhost"
)

// scenarioEnv names the scenario of the command of TestHelperInterruptedScenario.
const scenarioEnv = "E2ERUN_INTERRUPTED_SCENARIO"

func TestHelperInterruptedScenario(t *testing.T) {
	application := interrupttest.Application()
	if application == "" {
		t.Skip("the command of the other test")
	}
	t.Fatalf("the scenario was not interrupted: %v", Run([]string{os.Getenv(scenarioEnv), application}))
}

// scenarioSessions are the sessions that each scenario starts, in order.
var scenarioSessions = map[string][]string{
	"fake": {"fresh", "fake", "features", "motion", "motion-reduced"}, "real": {"real"}, "python": {"python"}, "plugins": {"plugins"},
	"tray": {"tray", "tray-late", "lightweight"}, "tray-gnome": {"tray-gnome"},
}

// sessionBus gives the test, and what it starts, what the scenario needs of a desktop: for those of the tray a session
// bus of its own, and for that of GNOME a host of the tray icons on it, as the shell is.
func sessionBus(t *testing.T, scenario string) {
	t.Helper()
	if !strings.HasPrefix(scenario, "tray") {
		return
	}
	if runtime.GOOS != "linux" {
		t.Skip("the tray scenarios here are those of Linux")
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
	if scenario == "tray-gnome" {
		host, err := trayhost.Start()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = host.Close() })
	}
}

// A scenario that is interrupted while its application starts ends it and removes its sandbox: before, the sandbox
// stayed, and so did an application that the signal had not reached.
func TestAnInterruptedScenarioLeavesNeitherTheApplicationNorItsSandbox(t *testing.T) {
	for scenario := range scenarioSessions {
		t.Run(scenario, func(t *testing.T) {
			sessionBus(t, scenario)
			interrupttest.WhileStarting(t, "TestHelperInterruptedScenario", syscall.SIGTERM,
				scenarioEnv+"="+scenario, "VFOX_PLUS_E2E_VFOX=/bin/true")
		})
	}
}

// Every session of every scenario is given a cleanup of the command, which runs it: the second ones of fake and tray
// too, which the test above does not come to, as its application never opens its window.
func TestEverySessionOfAScenarioIsPartOfTheCleanupOfTheCommand(t *testing.T) {
	var started, closed []string
	runScenario = func(config appsession.Config, name string, _ func(*appsession.Session)) error {
		started = append(started, name)
		if config.Make == nil {
			return nil
		}
		return config.Make(func() (func(), error) {
			return func() { closed = append(closed, name) }, nil
		})
	}
	t.Cleanup(func() { runScenario = appsession.RunScenario })
	t.Setenv("VFOX_PLUS_E2E_VFOX", "/bin/true")
	for scenario, want := range scenarioSessions {
		t.Run(scenario, func(t *testing.T) {
			sessionBus(t, scenario)
			started, closed = nil, nil
			if err := Run([]string{scenario, "application"}); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(started, want) {
				t.Errorf("the sessions are %q, want %q", started, want)
			}
			// The cleanup of the command runs the last first.
			slices.Reverse(closed)
			if !slices.Equal(closed, want) {
				t.Errorf("the sessions that the command removes are %q, want %q", closed, want)
			}
		})
	}
}
