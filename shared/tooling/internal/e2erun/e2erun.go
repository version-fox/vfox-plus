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

// Package e2erun runs the end-to-end scenarios of an application built with the
// tag e2e (vfxtool build --e2e) against a fresh HOME: it starts the application,
// drives it through the automation plugin of mygo as a person using assistive
// technology would (see package appsession), and checks what the window shows,
// what the fake or the real vfox says and what is on the disk.
package e2erun

import (
	"errors"
	"fmt"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/appsession"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/interrupt"
)

const usage = "Usage: e2e-run <fake|real|python|plugins|tray|tray-gnome> <application command...>"

// IsValidScenario reports whether s names a known end-to-end scenario.
func IsValidScenario(s string) bool {
	switch s {
	case "fake", "real", "python", "plugins", "tray", "tray-gnome":
		return true
	default:
		return false
	}
}

// ValidateScenario returns an error unless s is a known scenario.
func ValidateScenario(s string) error {
	if !IsValidScenario(s) {
		return fmt.Errorf("Unknown scenario: %s", s)
	}
	return nil
}

// runner runs a scenario against a session of the application of the configuration, which the
// command that gives it a scenario removes when it is interrupted.
type runner = func(config appsession.Config, name string, scenario func(*appsession.Session)) error

// runScenario starts the application of a scenario and runs it: a variable, so that a test can
// see what each session is given.
var runScenario = appsession.RunScenario

// Run implements `e2e-run <fake|real|python|plugins|tray|tray-gnome> <app command...>`.
//
// A SIGINT or a SIGTERM that interrupts it ends the application and removes its sandbox, also
// while it starts, as the end of the run does (see package interrupt).
func Run(args []string) error {
	if len(args) < 2 {
		return errors.New(usage)
	}
	scenario, command := args[0], args[1:]
	if err := ValidateScenario(scenario); err != nil {
		return err
	}
	return interrupt.Guard("e2e-run", func(steps *interrupt.Cleanups) error {
		run := func(config appsession.Config, name string, scenario func(*appsession.Session)) error {
			config.Make = steps.Make
			return runScenario(config, name, scenario)
		}
		switch scenario {
		case "fake":
			return runFake(command, run)
		case "python":
			return runPython(command, run)
		case "plugins":
			return runPlugins(command, run)
		case "tray":
			return runTray(command, run)
		case "tray-gnome":
			return runTrayGnome(command, run)
		default:
			return runReal(command, run)
		}
	})
}

// runFake runs the application against the fake vfox, which replays the captured
// output of the fixtures: first on a computer where it has never run, with nothing in its
// home directory, then on one that has its settings, and then on one that has projects, whose
// features that reach beyond the window are the scenario of features.go. The last is the motion of the
// pictures, which rest as they should (motion.go).
func runFake(command []string, run runner) error {
	root, err := appsession.FindRepoRoot()
	if err != nil {
		return err
	}
	fixtures := appsession.FixturesDir(root)
	if err := run(appsession.Config{Command: command, Fixtures: fixtures, NoSettings: true}, "fresh", freshScenario); err != nil {
		return err
	}
	if err := run(appsession.Config{Command: command, Fixtures: fixtures}, "fake", fakeScenario); err != nil {
		return err
	}
	if err := runFeatures(command, fixtures, run); err != nil {
		return err
	}
	return runMotion(command, fixtures, run)
}
