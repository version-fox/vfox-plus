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

package measureapk

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/fakevfox"
)

// The tests below run shared/scripts/phone-desktop.sh, which starts the computer that the phone app is paired with, in a directory of
// the test, and say what the application of the computer is started with. The plan session applies a plan and undoes it, and the undo
// takes back only what it sees the plan add in what vfox lists before and after, which a fake vfox that forgets does not change: its
// computer is started with the file that the fake remembers in. The other sessions are not: the memory run measures the app as it
// was, and the pictures take the machine as it is.
//
// The script stops the computer that ran before by the name of its program, and the stand-ins of pkill and pgrep that the test puts
// first on the PATH stop nothing: a test must never stop a process of the machine that it runs on.

const (
	// desktopProcesses stands in for pkill and pgrep: it finds nothing, and writes what it was asked to $FAKES/processes.log.
	desktopProcesses = `#!/bin/sh
echo "$(basename "$0") $*" >>"$FAKES/processes.log"
exit 1
`
	// desktopSetsid stands in for setsid, which the script starts the application with, in the background: it writes the environment
	// that the application would have and what it would be run with, and runs nothing. The file that says that it is done is the last
	// that it writes, which the test waits for.
	desktopSetsid = `#!/bin/sh
env | sort >"$FAKES/app.env"
echo "$*" >"$FAKES/app.args"
: >"$FAKES/app.started"
`
	// desktopVfxtool is the vfxtool of the run, which the fake vfox is a copy of: it plays demo-projects, which makes the folder of the
	// projects and the settings of the application, and writes what it was asked to $FAKES/vfxtool.log.
	desktopVfxtool = `#!/bin/sh
echo "$*" >>"$FAKES/vfxtool.log"
if [ "$1" = demo-projects ]; then
  mkdir -p "$4" && echo '{}' >"$5"
fi
`
)

// desktopComputer is a directory of a test that has the script that starts the computer, with the stand-ins of what it starts.
type desktopComputer struct {
	t *testing.T
	// bash runs the script, root is where it runs, as it runs in the root of the repository, temp is RUNNER_TEMP, which it keeps the
	// files of the computer in, and fakes is where the stand-ins write.
	bash, root, temp, fakes string
}

// newDesktopComputer makes the directory, or skips the test where there is no bash to run the script with.
func newDesktopComputer(t *testing.T) *desktopComputer {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the scripts run on the ubuntu runner")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash to run the script with")
	}
	root := t.TempDir()
	c := &desktopComputer{t: t, bash: bash, root: root, temp: filepath.Join(root, "temp"), fakes: filepath.Join(root, "fakes")}
	// The folders of the projects have one path for every machine, /tmp/vfox-plus-demo, which the script makes anew: a test would
	// make anew the folder of the person who runs it. The path is replaced by one of the directory of the test, and the test fails
	// where the script does not say it in the one line that is replaced.
	script := readPhoneRepository(t, "shared", "scripts", "phone-desktop.sh")
	const projects = "\nprojects=/tmp/vfox-plus-demo\n"
	if strings.Count(script, projects) != 1 {
		t.Fatalf("phone-desktop.sh has no line %q, once: the test replaces the path of the folders of the projects with one of its own, which it must", strings.TrimSpace(projects))
	}
	script = strings.Replace(script, projects, "\nprojects="+shellWord(filepath.Join(root, "demo-projects"))+"\n", 1)
	c.write(filepath.Join(root, "shared", "scripts", "phone-desktop.sh"), script, 0o755)
	for name, text := range map[string]string{
		filepath.Join("bin", "pkill"):    desktopProcesses,
		filepath.Join("bin", "pgrep"):    desktopProcesses,
		filepath.Join("bin", "setsid"):   desktopSetsid,
		filepath.Join("temp", "vfxtool"): desktopVfxtool,
	} {
		c.write(filepath.Join(root, name), text, 0o755)
	}
	if err := os.MkdirAll(c.fakes, 0o755); err != nil {
		t.Fatal(err)
	}
	return c
}

// shellWord is a word of a script that is the text, whatever is in it.
func shellWord(text string) string {
	return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'"
}

// write makes a file, and its directory.
func (c *desktopComputer) write(path, text string, mode os.FileMode) {
	c.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		c.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		c.t.Fatal(err)
	}
}

// start runs the script in the root of the directory, with the environment of a step of the workflow and the variables of env, and says
// what it said and how it ended.
func (c *desktopComputer) start(env map[string]string, args ...string) (output string, status int) {
	c.t.Helper()
	cmd := exec.Command(c.bash, append([]string{filepath.Join("shared", "scripts", "phone-desktop.sh")}, args...)...)
	cmd.Dir = c.root
	cmd.Env = []string{
		"PATH=" + filepath.Join(c.root, "bin") + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HOME=" + c.root, "LC_ALL=C", "RUNNER_TEMP=" + c.temp, "FAKES=" + c.fakes,
	}
	for name, value := range env {
		cmd.Env = append(cmd.Env, name+"="+value)
	}
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		status = exit.ExitCode()
	case err != nil:
		c.t.Fatal(err)
	}
	return string(out), status
}

// application is the environment that the application of the computer was started with, by the name of each variable. The script
// starts it in the background and does not wait for it, so the test waits for the stand-in that the script starts it with.
func (c *desktopComputer) application() map[string]string {
	c.t.Helper()
	started := filepath.Join(c.fakes, "app.started")
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(started); err == nil {
			break
		}
		if time.Now().After(deadline) {
			c.t.Fatal("the script did not start the application within 30 seconds")
		}
	}
	data, err := os.ReadFile(filepath.Join(c.fakes, "app.env"))
	if err != nil {
		c.t.Fatal(err)
	}
	env := map[string]string{}
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		if name, value, found := strings.Cut(line, "="); found {
			env[name] = value
		}
	}
	return env
}

// file is what a file of the directory holds, by its path from the root, and whether it is there.
func (c *desktopComputer) file(parts ...string) (string, bool) {
	c.t.Helper()
	data, err := os.ReadFile(filepath.Join(append([]string{c.root}, parts...)...))
	if errors.Is(err, os.ErrNotExist) {
		return "", false
	}
	if err != nil {
		c.t.Fatal(err)
	}
	return string(data), true
}

// The fake vfox of a computer remembers what it is asked to install and add where the session is asked to remember, in a file of the
// home of the computer that the home takes with it at each start, and does not where it is not, whatever the runner has set.
func TestThePhoneDesktopScriptMakesTheFakeVfoxRememberWhereTheSessionAsksFor(t *testing.T) {
	for _, test := range []struct {
		name string
		args []string
		// machine is what the fake vfox plays, and computer the directory of the computer under phone-e2e: the name that it is
		// given, or its machine.
		machine, computer string
		remembers         bool
	}{
		{"the plan session", []string{"--remember", "profiles", "flows-plan"}, "profiles", "flows-plan", true},
		{"the plan session, run again", []string{"--remember", "profiles", "flows-plan-again"}, "profiles", "flows-plan-again", true},
		{"the scan session", []string{"profiles", "flows-scan"}, "profiles", "flows-scan", false},
		{"the memory run", []string{"profiles"}, "profiles", "profiles", false},
		{"the pictures", []string{"official"}, "official", "official", false},
		// The flag asks for the file of whichever machine, as the script does not tell the machines apart in it.
		{"the machine of every official plugin, asked to remember", []string{"--remember", "official", "pictures-again"}, "official", "pictures-again", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			c := newDesktopComputer(t)
			home := filepath.Join("temp", "phone-e2e", test.computer, "home")
			// What an earlier run of the session was asked to install is not on this machine: the home is made anew.
			c.write(filepath.Join(c.root, home, "vfox-state.jsonl"), `{"op":"install","sdk":"nodejs","version":"26.15.0"}`+"\n", 0o644)
			// A runner that has the variable set, as a person may in their shell, does not make a session that does not ask remember.
			runnerState := filepath.Join(c.root, "runner-state.jsonl")
			output, status := c.start(map[string]string{fakevfox.StateVariable: runnerState}, test.args...)
			if status != 0 {
				t.Fatalf("the script ended with %d:\n%s", status, output)
			}
			env := c.application()
			got, set := env[fakevfox.StateVariable]
			want := filepath.Join(c.root, home, "vfox-state.jsonl")
			switch {
			case test.remembers && got != want:
				t.Errorf("the application has %s=%q, want the file of the home, %q", fakevfox.StateVariable, got, want)
			case !test.remembers && set:
				t.Errorf("the application has %s=%q, which the session does not ask for: its fake vfox would remember", fakevfox.StateVariable, got)
			}
			if _, there := c.file(home, "vfox-state.jsonl"); there {
				t.Errorf("the home still has what the earlier run of the session was asked to install")
			}
			// The rest of what the application is started with is what it was: the machine that its fake vfox plays, its home, and
			// the SDKs of other tools that only the machine of every official plugin has.
			if env["VFOX_PLUS_FAKE_INVENTORY"] != test.machine {
				t.Errorf("VFOX_PLUS_FAKE_INVENTORY=%q, want the machine %q", env["VFOX_PLUS_FAKE_INVENTORY"], test.machine)
			}
			if got, want := env["HOME"], filepath.Join(c.root, home); got != want {
				t.Errorf("HOME=%q, want %q", got, want)
			}
			if got, official := env["VFOX_PLUS_E2E_MACHINE"], test.machine == "official"; (got == "1") != official {
				t.Errorf("VFOX_PLUS_E2E_MACHINE=%q for the machine %q", got, test.machine)
			}
			// The one that ran before was looked for by the name of its program, with the stand-ins that stop nothing.
			if processes, _ := c.file("fakes", "processes.log"); !strings.Contains(processes, "pkill -f [v]fox-plus-e2e\n") ||
				!strings.Contains(processes, "pkill -KILL -f [v]fox-plus-e2e\n") {
				t.Errorf("the script did not stop the computer that ran before, as it does: the stand-ins were asked\n%s", processes)
			}
		})
	}
}

// A flag after the machine would be the name of the computer, which would keep nothing, and the arguments that the script does not take
// are a failure that starts and stops nothing.
func TestThePhoneDesktopScriptRefusesArgumentsThatItDoesNotTake(t *testing.T) {
	for _, args := range [][]string{
		{},
		{"--remember"},
		{"profiles", "--remember"},
		{"--remember", "profiles", "flows-plan", "again"},
		{"profiles", "flows-plan", "again"},
		{"--forget", "profiles"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			c := newDesktopComputer(t)
			output, status := c.start(nil, args...)
			if status != 2 || !strings.Contains(output, "usage: ") || !strings.Contains(output, "[--remember] profiles|official [NAME]") {
				t.Errorf("the script ended with %d and said %q, want 2 and the usage with the flag", status, output)
			}
			// Nothing was stopped, made or started.
			for _, parts := range [][]string{{"fakes", "processes.log"}, {"fakes", "vfxtool.log"}, {"fakes", "app.started"}} {
				if _, there := c.file(parts...); there {
					t.Errorf("the script went on after the usage: %s is there", filepath.Join(parts...))
				}
			}
			if _, err := os.Stat(filepath.Join(c.temp, "phone-e2e")); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("the script went on after the usage: phone-e2e is there (%v)", err)
			}
		})
	}
}

// Only the plan session of the flows asks for a computer that remembers (the test of the script of the flows holds its call to
// that); the memory run and the pictures start theirs as they did, and the workflow starts none itself with the flag.
func TestNoSessionButThePlanSessionStartsAComputerThatRemembers(t *testing.T) {
	const call = "phone-desktop.sh --remember"
	if got := strings.Count(readPhoneRepository(t, "shared", "scripts", "phone-flows.sh"), call+" profiles \"$name\""); got != 1 {
		t.Errorf("phone-flows.sh asks %d times for a computer that remembers, want once, for the plan session", got)
	}
	memory := readPhoneRepository(t, "shared", "scripts", "phone-memory.sh")
	if strings.Contains(memory, "--remember") || !strings.Contains(memory, "shared/scripts/phone-desktop.sh profiles || return") {
		t.Errorf("phone-memory.sh does not start the computer of the memory run with no flag, as it did")
	}
	workflow := readPhoneRepository(t, ".github", "workflows", "phone.yml")
	if strings.Contains(workflow, "--remember") || !strings.Contains(workflow, "shared/scripts/phone-desktop.sh official\n") {
		t.Errorf("phone.yml does not start the computer of the pictures with no flag, as it did")
	}
}
