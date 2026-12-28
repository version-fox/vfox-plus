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

package main

import (
	"errors"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/fakelaunch"
)

// runMainEnv makes the test program run main, with the arguments that it is given: the tests run vfxtool as a program,
// as the tests of os/exec do, to see what it does to the machine and how it ends.
const runMainEnv = "VFXTOOL_TEST_RUN_MAIN"

func TestMain(m *testing.M) {
	if os.Getenv(runMainEnv) == "1" {
		main()
		return
	}
	os.Exit(m.Run())
}

// sandboxed is how a test runs vfxtool: in an empty directory, with a home and a temporary directory of their own,
// the files of GitHub Actions in a directory of their own, and nothing on the PATH but programs that note that they
// were run and fail, so that a command that runs one is seen and changes nothing. It returns what vfxtool printed, how
// it ended, and what it left: the files that it made, and the programs that it ran.
func sandboxed(t *testing.T, args ...string) (output string, status int, made, ran []string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the programs that a command could run are played by shell scripts")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	fakes, calls := filepath.Join(root, "fakes"), filepath.Join(root, "calls.log")
	places := map[string]string{"work": filepath.Join(root, "work"), "home": filepath.Join(root, "home"), "tmp": filepath.Join(root, "tmp"), "github": filepath.Join(root, "github")}
	for _, directory := range append([]string{fakes}, slices.Collect(maps.Values(places))...) {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, program := range []string{"sudo", "apt-get", "dpkg", "docker", "podman", "adb", "aapt2", "go", "git", "gh", "npm", "runuser", "env", "timeout",
		"dbus-run-session", "dbus-daemon", "gnome-shell", "gsettings", "busctl", "Xvfb", "xvfb-run", "google-chrome", "chromium", "lintian",
		"dpkg-deb", "fakeroot", "pwsh", "powershell", "osslsigncode", "vfox", "curl", "wget", "sh", "bash"} {
		script := "#!/bin/sh\necho \"" + program + " $*\" >> \"" + calls + "\"\nexit 1\n"
		if err := os.WriteFile(filepath.Join(fakes, program), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	command := exec.Command(self, args...)
	command.Dir = places["work"]
	command.Env = []string{runMainEnv + "=1", "PATH=" + fakes, "HOME=" + places["home"], "TMPDIR=" + places["tmp"],
		"XDG_CONFIG_HOME=" + places["home"] + "/.config", "XDG_CACHE_HOME=" + places["home"] + "/.cache",
		"GITHUB_OUTPUT=" + places["github"] + "/output", "GITHUB_ENV=" + places["github"] + "/env",
		"GITHUB_STEP_SUMMARY=" + places["github"] + "/summary", "GITHUB_PATH=" + places["github"] + "/path"}
	out, err := command.CombinedOutput()
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		status = exit.ExitCode()
	case err != nil:
		t.Fatal(err)
	}
	for name, directory := range places {
		entries, _ := os.ReadDir(directory)
		for _, entry := range entries {
			made = append(made, name+"/"+entry.Name())
		}
	}
	if text, err := os.ReadFile(calls); err == nil {
		ran = strings.Split(strings.TrimSpace(string(text)), "\n")
	}
	return string(out), status, made, ran
}

// Every command answers a request for help with how it is called, and does nothing else: it makes no file, runs no
// program and ends with 0. Before, appicon took --help for its directory and wrote its icons into ./--help, installpkgs
// took it for a package and ran sudo apt-get update, coverage opened a profile called --help, and the commands that read
// their options with a flag set printed how they are called and ended with 1.
func TestEveryCommandAnswersARequestForHelpAndDoesNothingElse(t *testing.T) {
	if len(commands) != 41 {
		t.Errorf("vfxtool has %d commands, and this test was written for 41: is the new one asked for help here?", len(commands))
	}
	for _, c := range commands {
		for _, help := range []string{"--help", "-h", "-help"} {
			output, status, made, ran := sandboxed(t, c.name, help)
			if status != 0 {
				t.Errorf("vfxtool %s %s ended with %d:\n%s", c.name, help, status, output)
			}
			if !strings.Contains(strings.ToLower(output), "usage") {
				t.Errorf("vfxtool %s %s says nothing of how it is called:\n%s", c.name, help, output)
			}
			if len(made) > 0 || len(ran) > 0 {
				t.Errorf("vfxtool %s %s made %q and ran %q", c.name, help, made, ran)
			}
		}
	}
}

// The help of vfxtool, and of a command that is asked for it after its other options or of a part of it, is help too;
// what is not a command is not.
func TestTheHelpOfVfxtoolAndOfThePartsOfACommand(t *testing.T) {
	for _, c := range []struct {
		args   []string
		status int
		says   string
	}{
		{[]string{"--help"}, 0, "check-coauthors"},
		{[]string{"-h"}, 0, "installpkgs"},
		{[]string{"help"}, 0, "Run `vfxtool <command> --help`"},
		{nil, 2, "Usage: vfxtool <command>"},
		{[]string{"nonsense"}, 2, `unknown command "nonsense"`},
		{[]string{"build", "--e2e", "-h"}, 0, "Usage: build"},
		{[]string{"profile", "lint", "--help"}, 0, "Usage: profile lint"},
		{[]string{"profile", "index", "-h"}, 0, "profile index"},
		{[]string{"sandbox", "help"}, 0, "census"},
		{[]string{"appicon", "--help"}, 0, "Usage: vfxtool appicon <directory>"},
		// An option that a command without options is given is no operand of it.
		{[]string{"appicon", "-x"}, 1, `"-x" is an option`},
		{[]string{"installpkgs", "git", "--allow-unauthenticated"}, 1, `"--allow-unauthenticated" is an option`},
	} {
		output, status, made, ran := sandboxed(t, c.args...)
		if status != c.status || !strings.Contains(output, c.says) {
			t.Errorf("vfxtool %q ended with %d, want %d, and said, without %q:\n%s", c.args, status, c.status, c.says, output)
		}
		if len(made) > 0 || len(ran) > 0 {
			t.Errorf("vfxtool %q made %q and ran %q", c.args, made, ran)
		}
	}
}

// The help of coverage names the minimum of core and state that the gate has when the command line gives none, as the gate
// prints it: it said 85 after the floor had risen to 88.
func TestTheHelpOfCoverageNamesTheDefaultMinimum(t *testing.T) {
	profile := filepath.Join(t.TempDir(), "coverage.out")
	if err := os.WriteFile(profile, []byte("mode: set\n"+
		"github.com/version-fox/vfox-plus/mygo/core/a.go:1.1,2.2 1 1\n"+
		"github.com/version-fox/vfox-plus/mygo/state/b.go:1.1,2.2 1 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// The gates of the areas that the profile lacks fail it, once the one of core and state is printed.
	gate, _, _, _ := sandboxed(t, "coverage", profile)
	found := regexp.MustCompile(`(?m)^core and state: [0-9.]+ % \(minimum (\d+) %\)`).FindStringSubmatch(gate)
	if found == nil {
		t.Fatalf("the gate printed no minimum of core and state:\n%s", gate)
	}
	if help, _, _, _ := sandboxed(t, "coverage", "--help"); !strings.Contains(help, found[1]+" by default") {
		t.Errorf("the help of coverage does not say that the minimum is %s by default:\n%s", found[1], help)
	}
}

// The list of the commands is that of the commands that vfxtool has, once each.
func TestTheCommandsAreListedOnce(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range commands {
		if seen[c.name] || c.name == "" || c.run == nil || c.summary == "" {
			t.Errorf("the command %+v is listed twice, or without a name, a function or a summary", c.name)
		}
		seen[c.name] = true
		if found, ok := lookup(c.name); !ok || found.name != c.name {
			t.Errorf("lookup(%q) = %v, %v", c.name, found.name, ok)
		}
	}
	if _, ok := lookup("nonsense"); ok {
		t.Error("vfxtool has a command called nonsense")
	}
}

func TestTheFakeVfoxIsTheProgramNamedVfox(t *testing.T) {
	for program, want := range map[string]bool{
		"vfox":                               true,
		"/tmp/sandbox/vfox":                  true,
		"vfox.exe":                           true,
		filepath.Join("sandbox", "vfox.exe"): true,  // The separator of the system, as the sandbox of a test is made.
		"/tmp/sandbox/VFOX.EXE":              false, // Names are case sensitive; only the extension is not.
		"vfxtool":                            false,
		"vfxtool.exe":                        false,
		"/tmp/vfox/vfxtool":                  false,
		"vfox.sh":                            false,
		"vfox-plus":                          false,
		"":                                   false,
	} {
		if got := isFakeVfox(program); got != want {
			t.Errorf("isFakeVfox(%q) = %t, want %t", program, got, want)
		}
	}
}

// standIn makes a program named name in a new directory that is the running test program, which acts as vfxtool does under the
// name that it was started with.
func standIn(t *testing.T, name string) string {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), name)
	if runtime.GOOS == "windows" {
		dest += ".exe"
	}
	if os.Link(self, dest) != nil {
		in, err := os.Open(self) //nolint:gosec // The program of this test.
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = in.Close() }()
		out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY, 0o755) //nolint:gosec // It must run.
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.Copy(out, in); err != nil {
			t.Fatal(err)
		}
		if err := out.Close(); err != nil {
			t.Fatal(err)
		}
	}
	return dest
}

// Started under the name of a terminal or of an editor, with the file to record in named, vfxtool does what the scenarios of the
// end-to-end tests need of those programs: it notes how it was started, in which folder and with which arguments, makes no noise
// and ends with 0. Started under its own name, or with no file to note in, it is the tool.
func TestAProgramOfThePersonThatIsVfxtoolRecordsHowItWasStarted(t *testing.T) {
	log := filepath.Join(t.TempDir(), "launches.jsonl")
	folder := t.TempDir()
	for _, name := range []string{"fake-editor", "x-terminal-emulator"} {
		command := exec.Command(standIn(t, name), "--reuse-window", folder)
		command.Dir = folder
		command.Env = append(os.Environ(), runMainEnv+"=1", fakelaunch.EnvLog+"="+log)
		if out, err := command.CombinedOutput(); err != nil || len(out) != 0 {
			t.Fatalf("%s ended with %v and printed %q, want the code 0 and no output", name, err, out)
		}
	}
	launches, err := fakelaunch.Read(log)
	if err != nil {
		t.Fatal(err)
	}
	if len(launches) != 2 || launches[0].Program != "fake-editor" || launches[1].Program != "x-terminal-emulator" {
		t.Fatalf("the launches are %+v, want the editor and then the terminal", launches)
	}
	for _, launch := range launches {
		if !slices.Equal(launch.Args, []string{"--reuse-window", folder}) {
			t.Errorf("%s was recorded with the arguments %q", launch.Program, launch.Args)
		}
		if want, _ := filepath.EvalSymlinks(folder); true {
			if got, _ := filepath.EvalSymlinks(launch.Dir); got != want {
				t.Errorf("%s was recorded in %q, want %q", launch.Program, launch.Dir, want)
			}
		}
	}

	// With no file to record in it is the tool, which does not take the arguments of an editor for what it was asked.
	command := exec.Command(standIn(t, "fake-editor"), "--reuse-window", folder)
	command.Dir = folder
	command.Env = append(os.Environ(), runMainEnv+"=1", fakelaunch.EnvLog+"=")
	if err := command.Run(); err == nil {
		t.Error("a program of the person with no file to record in did not fail as vfxtool does for what it is not asked")
	}
	if again, _ := fakelaunch.Read(log); len(again) != 2 {
		t.Errorf("the record holds %d launches after a program that has no file to record in ran, want 2", len(again))
	}
}
