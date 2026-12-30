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
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The tests below run shared/scripts/phone-flows.sh and phone-broken.sh, which the emulator job of phone.yml runs on an emulator and
// nothing else runs: where an emulator breaks under a session, the scripts have to tell that from a failure of the app, say so in the
// outputs of the step for the step that runs the session again to read, and keep both attempts apart for the summary. The step that
// runs a session again was skipped in every run of CI in which no emulator broke, so a mistake in it would be found by the first run
// in which one did. They run in a copy of the repository that holds the two scripts and a stub of phone-desktop.sh, with an adb, a
// coredumpctl and a vfxtool of the test, which do what the variables of the run say: a device that is gone, the core dump of QEMU, a
// tool that ends in one way or another.

// fakeAdb is the adb of the test: a device that answers, or one that is gone (FAKE_ADB_GONE), one whose shell does not (FAKE_ADB_SHELL_FAILS),
// and one that has the app already (FAKE_APP_INSTALLED). It writes what it was asked to $FAKES/adb.log.
const fakeAdb = `#!/usr/bin/env bash
echo "$*" >>"$FAKES/adb.log"
if [ -n "${FAKE_ADB_GONE:-}" ]; then
  echo "error: device 'emulator-5554' not found" >&2
  exit 1
fi
case "$*" in
  get-state) echo device ;;
  "shell true") [ -z "${FAKE_ADB_SHELL_FAILS:-}" ]; exit ;;
  "shell pm list packages dev.vfox.vfoxplus") [ -z "${FAKE_APP_INSTALLED:-}" ] || echo "package:dev.vfox.vfoxplus" ;;
  "shell pm list features") echo "feature:android.hardware.camera.any" ;;
  "shell dumpsys media.camera") echo "== Camera service status =="; echo "Number of camera devices: 1" ;;
  uninstall*) echo Success ;;
esac
exit 0
`

// fakeCoredumpctl is the coredumpctl of the test. FAKE_CRASH says that it lists the core dump of a program (FAKE_CRASH_PROGRAM, QEMU
// without it, ended by FAKE_CRASH_SIGNAL, SIGSEGV without it): "during" is one that was made while the script runs, "before" one that an
// emulator of an earlier step left. It lists only those that are as new as the time that it is asked for (--since @SECONDS), as the real
// one does, so that a script that asks for the wrong time takes the dump of an earlier emulator for its own.
const fakeCoredumpctl = `#!/usr/bin/env bash
echo "$*" >>"$FAKES/coredumpctl.log"
since=
for argument in "$@"; do
  case "$argument" in @*) since=${argument#@} ;; esac
done
case "${FAKE_CRASH:-}" in
  during) made=$(date +%s) ;;
  before) made=$(($(date +%s) - 3600)) ;;
  *) exit 0 ;;
esac
if [ -n "$since" ] && [ "$made" -lt "$since" ]; then
  exit 0
fi
echo "Thu 2026-12-24 11:14:50 UTC 4321 1001 118 ${FAKE_CRASH_SIGNAL:-SIGSEGV} present ${FAKE_CRASH_PROGRAM:-/usr/local/lib/android/sdk/emulator/qemu/linux-x86_64/qemu-system-x86_64-headless} 56.4M"
`

// fakeTimeout is timeout without the time: the stand-ins answer at once, and a machine that has no timeout (a Mac without coreutils) runs
// the tests all the same.
const fakeTimeout = `#!/bin/sh
shift
exec "$@"
`

// fakeDesktop is the phone-desktop.sh of the test, which starts no computer and writes what it was asked to $FAKES/desktop.log;
// FAKE_DESKTOP_FAILS makes it fail, as a computer that does not start does, before the tool is run.
const fakeDesktop = `#!/usr/bin/env bash
echo "$*" >>"$FAKES/desktop.log"
echo "${VFOX_PLUS_FAKE_ADD_DELAY:-none}" >>"$FAKES/desktop.delay"
if [ -n "${FAKE_DESKTOP_FAILS:-}" ]; then
  echo "phone-desktop.sh: the computer did not start" >&2
  exit 1
fi
`

// fakeVfxtool is the vfxtool of the test, which says what "vfxtool measure-apk" says in each way that a session can end, as FAKE_TOOL
// asks: pass (every check that it is asked for starts and passes), crash (the first starts, and the emulator stops answering), realfail
// (the first starts and fails, the others pass), startonly (every check starts and the tool ends well with no word of how they ended),
// nostart (the tool fails before it starts a check) and silentok (it ends well and says nothing). It writes its arguments, one to a line,
// to $FAKES/tool.args, FAKE_WARNING as the warning of each check, and FAKE_LOGCAT to the logcat that phone-broken.sh reads in the
// directory of the screenshots.
const fakeVfxtool = `#!/usr/bin/env bash
if [ "${1:-}" != measure-apk ]; then
  echo "the vfxtool of the test runs measure-apk only, not '${1:-}'" >&2
  exit 64
fi
shift
printf '%s\n' "$@" >"$FAKES/tool.args"
checks=() shots=
while [ "$#" -gt 0 ]; do
  case "$1" in
    --shots) shots=$2 ;;
    --check-live-scan) checks+=("live scan") ;;
    --check-plan) checks+=(plan) ;;
    --check-palette) checks+=(palette) ;;
  esac
  shift
done
if [ -n "${FAKE_LOGCAT:-}" ] && [ -n "$shots" ]; then
  mkdir -p "$shots"
  printf '%s\n' "$FAKE_LOGCAT" >"$shots/logcat.txt"
fi
first=${checks[0]}
case "${FAKE_TOOL:-pass}" in
  pass)
    for check in "${checks[@]}"; do
      echo "$check: START: the check begins"
      [ -z "${FAKE_WARNING:-}" ] || echo "$check: warning: $FAKE_WARNING"
      echo "$check: PASS: the check passed"
    done
    ;;
  crash)
    echo "$first: START: the check begins"
    echo "vfxtool measure-apk: $first: the emulator no longer answers" >&2
    exit 1
    ;;
  realfail)
    echo "$first: START: the check begins"
    echo "$first: FAIL: the preview shows nothing"
    for check in "${checks[@]:1}"; do
      echo "$check: START: the check begins"
      echo "$check: PASS: the check passed"
    done
    echo "vfxtool measure-apk: $first: the preview shows nothing" >&2
    exit 1
    ;;
  startonly)
    for check in "${checks[@]}"; do
      echo "$check: START: the check begins"
    done
    ;;
  nostart)
    echo "vfxtool measure-apk: install: boom" >&2
    exit 1
    ;;
  silentok) ;;
esac
`

// flowsRepository is a copy of the repository that has the scripts of the flows, in a directory of the test, with the files that the
// workflow gives them: where they write, what they read, and the stand-ins of the programs that they start.
type flowsRepository struct {
	t    *testing.T
	bash string
	// root is where the scripts run, as they run in the root of the repository, and temp is RUNNER_TEMP, which they keep their files in.
	root, temp string
	// fakes is where the stand-ins write what they were asked, output and summary are GITHUB_OUTPUT and GITHUB_STEP_SUMMARY, and camera is
	// the picture that the emulator of the session reads as its back camera.
	fakes, output, summary, camera string
}

// flowsRun is what a run of a script said and ended with.
type flowsRun struct {
	output string
	status int
}

// newFlowsRepository makes the copy, or skips the test where there is no bash to run the scripts with.
func newFlowsRepository(t *testing.T) *flowsRepository {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the scripts run on the ubuntu runner")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash to run the scripts with")
	}
	root := t.TempDir()
	r := &flowsRepository{t: t, bash: bash, root: root, temp: filepath.Join(root, "temp"), fakes: filepath.Join(root, "fakes"),
		output: filepath.Join(root, "github-output"), summary: filepath.Join(root, "github-step-summary"), camera: filepath.Join(root, "camera.png")}
	scripts := filepath.Join("shared", "scripts")
	for name, text := range map[string]string{
		filepath.Join(scripts, "phone-flows.sh"):   readPhoneRepository(t, "shared", "scripts", "phone-flows.sh"),
		filepath.Join(scripts, "phone-broken.sh"):  readPhoneRepository(t, "shared", "scripts", "phone-broken.sh"),
		filepath.Join(scripts, "phone-desktop.sh"): fakeDesktop,
		filepath.Join("bin", "adb"):                fakeAdb,
		filepath.Join("bin", "coredumpctl"):        fakeCoredumpctl,
		filepath.Join("bin", "timeout"):            fakeTimeout,
		filepath.Join("temp", "vfxtool"):           fakeVfxtool,
	} {
		r.write(filepath.Join(root, name), text, 0o755)
	}
	// What the runner has made before a step: the files of its outputs and of its summary, which the scripts append to, the picture that
	// the camera of the emulator reads, and where the stand-ins write.
	r.write(r.output, "", 0o644)
	r.write(r.summary, "", 0o644)
	r.write(r.camera, "a white picture", 0o644)
	if err := os.MkdirAll(r.fakes, 0o755); err != nil {
		t.Fatal(err)
	}
	return r
}

// write makes a file, and its directory.
func (r *flowsRepository) write(path, text string, mode os.FileMode) {
	r.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		r.t.Fatal(err)
	}
}

// run runs a script of shared/scripts in the root of the copy, with the environment of a step of the workflow and the variables of env,
// and says what it said and how it ended. The word $CAMERA in an argument is the picture of the camera.
func (r *flowsRepository) run(script string, env map[string]string, args ...string) flowsRun {
	r.t.Helper()
	argv := []string{filepath.Join("shared", "scripts", script)}
	for _, arg := range args {
		argv = append(argv, strings.ReplaceAll(arg, "$CAMERA", r.camera))
	}
	cmd := exec.Command(r.bash, argv...)
	cmd.Dir = r.root
	cmd.Env = []string{
		"PATH=" + filepath.Join(r.root, "bin") + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HOME=" + r.root, "LC_ALL=C", "RUNNER_TEMP=" + r.temp, "APK=" + filepath.Join(r.root, "app.apk"),
		"GITHUB_OUTPUT=" + r.output, "GITHUB_STEP_SUMMARY=" + r.summary, "FAKES=" + r.fakes,
	}
	for name, value := range env {
		cmd.Env = append(cmd.Env, name+"="+value)
	}
	out, err := cmd.CombinedOutput()
	ran := flowsRun{output: string(out)}
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		ran.status = exit.ExitCode()
	case err != nil:
		r.t.Fatal(err)
	}
	return ran
}

// file is what a file of the copy holds, by its path from the root of the copy, and whether it is there.
func (r *flowsRepository) file(parts ...string) (string, bool) {
	r.t.Helper()
	data, err := os.ReadFile(filepath.Join(append([]string{r.root}, parts...)...))
	if errors.Is(err, os.ErrNotExist) {
		return "", false
	}
	if err != nil {
		r.t.Fatal(err)
	}
	return string(data), true
}

// attempt is what an attempt of a session kept in $RUNNER_TEMP/phone-e2e/NAME: the way that each check ended, and why the emulator broke
// if it did (hasBroke says whether the file of that is there).
func (r *flowsRepository) attempt(name string) (results, broke string, hasBroke bool) {
	r.t.Helper()
	results, _ = r.file("temp", "phone-e2e", name, "results.tsv")
	broke, hasBroke = r.file("temp", "phone-e2e", name, "broke.txt")
	return results, strings.TrimSuffix(broke, "\n"), hasBroke
}

// said is the content of $GITHUB_OUTPUT, which says that the session has to run again where its emulator broke.
func (r *flowsRepository) said() string {
	r.t.Helper()
	text, _ := r.file("github-output")
	return text
}

// What the emulator broke under, as phone-broken.sh and phone-flows.sh say it.
const (
	// crashed is the core dump of QEMU that the fake coredumpctl lists.
	crashed = "the process of the emulator crashed (SIGSEGV at 2026-12-24 11:14:50)"
	// gone is a device that adb no longer finds.
	gone = "the emulator no longer answers (adb get-state says: error: device 'emulator-5554' not found)"
	// stoppedAnswering is the line of the log of the tool, for a device that stops answering while adb still lists it.
	stoppedAnswering = "vfxtool measure-apk: plan: the emulator no longer answers"
)

// oneBreak is the environment of a tool that ends because the emulator crashed under it: the core dump of QEMU is there.
var oneBreak = map[string]string{"FAKE_TOOL": "crash", "FAKE_CRASH": "during"}

// The sessions of the flows end in every way that a session can, and the script says how: whether it fails, whether it asks to be run
// again, what it keeps for each check, and what it says to the run.
func TestThePhoneFlowsScriptEndsEachSessionAsItIsDocumentedTo(t *testing.T) {
	const (
		planPassed    = "plan\tpassed\t\npalette\tpassed\t\n"
		didNotPass    = "::error title=The plan check did not pass::" //nolint:gosec // the names and lines of a script, not credentials
		report        = "--report-broken"
		askedAgain    = "measure-again=true\n"
		runsAgain     = ": that says nothing of the app, the session runs again on a new emulator."
		runTheJob     = ": that says nothing of the app, run the job again."
		notRunPlan    = "plan\tnot run\tthe log has no line \"plan: START\": the tool ended before it, with status 1\n"
		notRunPalette = "palette\tnot run\tthe log has no line \"palette: START\": the tool ended before it, with status 1\n"
		startedOnly   = "the log has no FAIL line: the run ended in the middle of the check"
	)
	brokeUnder := func(reason string) string {
		return "plan\tbroke\t" + reason + "\npalette\tbroke\t" + reason + "\n"
	}
	for _, test := range []struct {
		name string
		args []string
		env  map[string]string
		// status is how the script ended, again whether it said that the session has to run again, results and broke what it kept
		// (broke "" is no file), noTool that the tool was not run, and said and notSaid what its output has and has not.
		status         int
		again, noTool  bool
		results, broke string
		said, notSaid  []string
	}{
		{name: "every check passes", args: []string{"plan", report},
			results: planPassed, said: []string{"the plan session (first attempt) ran for ", "the tool ended with status 0"},
			notSaid: []string{"::error", "::warning", "measure-again"}},
		{name: "the camera pairs", args: []string{"scan", "$CAMERA", report},
			results: "live scan\tpassed\t\n", said: []string{"the scan session (first attempt) ran for "}, notSaid: []string{"::error", "::warning"}},
		{name: "a check that went on after a warning says it, and a percent sign in it is not the start of an escape",
			args: []string{"plan", report}, env: map[string]string{"FAKE_WARNING": "Ctrl+K did not open it in 100% of the tries"},
			results: planPassed, notSaid: []string{"::error"},
			said: []string{"::warning title=A check of the flows went on after a warning::plan: warning: Ctrl+K did not open it in 100%25 of the tries"}},

		// The emulator breaks under the first check: the crash of its process, with the core dump that QEMU left.
		{name: "the emulator crashes, and the step is told to run the session again", args: []string{"plan", report}, env: oneBreak,
			again: true, results: brokeUnder(crashed), broke: crashed,
			said: []string{"::warning title=The emulator of the plan session broke::" + crashed + runsAgain}, notSaid: []string{"::error"}},
		{name: "the emulator crashes, and the step is not told to run the session again", args: []string{"plan"}, env: oneBreak,
			status: 1, results: brokeUnder(crashed), broke: crashed,
			said: []string{"::warning title=The emulator of the plan session broke::" + crashed + runTheJob}, notSaid: []string{"::error", "on a new emulator"}},
		{name: "the second attempt does not report a break: its emulator breaking is a failure", args: []string{"plan", "--again"}, env: oneBreak,
			status: 1, results: brokeUnder(crashed), broke: crashed,
			said: []string{"::warning title=The emulator of the plan session broke again::" + crashed + runTheJob}},
		{name: "the camera session reports a break as the plan session does", args: []string{"scan", "$CAMERA", report}, env: oneBreak,
			again: true, results: "live scan\tbroke\t" + crashed + "\n", broke: crashed,
			said: []string{"::warning title=The emulator of the scan session broke::" + crashed + runsAgain}},

		// The other ways that the emulator is found broken, whichever the tool says.
		{name: "the device is gone", args: []string{"plan", report}, env: map[string]string{"FAKE_TOOL": "crash", "FAKE_ADB_GONE": "1"},
			again: true, results: brokeUnder(gone), broke: gone},
		{name: "the tool says that the emulator no longer answers, and adb still lists it", args: []string{"plan", report},
			env: map[string]string{"FAKE_TOOL": "crash"}, again: true, results: brokeUnder(stoppedAnswering), broke: stoppedAnswering},
		{name: "Android restarted under the app: the log of the device in the screenshots directory says so", args: []string{"plan", report},
			env:   map[string]string{"FAKE_TOOL": "realfail", "FAKE_LOGCAT": "I Zygote: Exit zygote because system server (pid 1000) has terminated"},
			again: true, results: "plan\tbroke\tAndroid restarted under the app, as its system_server ended\npalette\tpassed\t\n",
			broke: "Android restarted under the app, as its system_server ended"},

		// A failure of the app is not a break of the emulator, and the session is not run again for it.
		{name: "a check fails and the emulator is well", args: []string{"plan", report}, env: map[string]string{"FAKE_TOOL": "realfail"},
			status: 1, results: "plan\tfailed\tplan: FAIL: the preview shows nothing\npalette\tpassed\t\n",
			said: []string{didNotPass + "plan: FAIL: the preview shows nothing. See flows-plan-measure-apk.log and shots-of-the-flows-plan in the phone-e2e-android artifact."},
			// The tool said why one check failed: its error is not said again as the one of a tool that ended before the checks.
			notSaid: []string{"measure-again", "broke", "The tool of the plan session ended with status"}},
		{name: "a check fails, and the core dump that the emulator of an earlier step left is not this emulator's", args: []string{"plan", report},
			env:    map[string]string{"FAKE_TOOL": "realfail", "FAKE_CRASH": "before"},
			status: 1, results: "plan\tfailed\tplan: FAIL: the preview shows nothing\npalette\tpassed\t\n", notSaid: []string{"measure-again", "broke"}},
		{name: "a check starts and the tool ends well without saying how it ended", args: []string{"plan", report}, env: map[string]string{"FAKE_TOOL": "startonly"},
			status:  1,
			results: "plan\tfailed\t" + startedOnly + "\npalette\tfailed\t" + startedOnly + "\n",
			said:    []string{didNotPass + startedOnly + "."}, notSaid: []string{"measure-again"}},

		// The tool does not get as far as its checks.
		{name: "the tool fails before it starts a check", args: []string{"plan", report}, env: map[string]string{"FAKE_TOOL": "nostart"},
			status: 1, results: notRunPlan + notRunPalette,
			said:    []string{"::error title=The tool of the plan session ended with status 1::vfxtool measure-apk: install: boom. See flows-plan-measure-apk.log in the phone-e2e-android artifact."},
			notSaid: []string{"measure-again", "check did not run"}},
		{name: "the tool ends well and has not run a check", args: []string{"plan", report}, env: map[string]string{"FAKE_TOOL": "silentok"},
			status: 1,
			results: "plan\tnot run\tthe log has no line \"plan: START\": the tool ended before it, with status 0\n" +
				"palette\tnot run\tthe log has no line \"palette: START\": the tool ended before it, with status 0\n",
			said: []string{"::error title=The plan check did not run::The tool ended well and its log has no line \"plan: START\"; see flows-plan-measure-apk.log.",
				"::error title=The palette check did not run::The tool ended well and its log has no line \"palette: START\"; see flows-plan-measure-apk.log."},
			notSaid: []string{"measure-again"}},
		{name: "the computer of the session does not start, and the tool is never run", args: []string{"plan", report},
			env: map[string]string{"FAKE_DESKTOP_FAILS": "1"}, status: 1, noTool: true, results: notRunPlan + notRunPalette,
			said: []string{"phone-desktop.sh: the computer did not start", "::error title=The tool of the plan session ended with status 1::"}, notSaid: []string{"measure-again"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := newFlowsRepository(t)
			ran := r.run("phone-flows.sh", test.env, test.args...)
			name := "flows-" + test.args[0]
			if slices.Contains(test.args, "--again") {
				name += "-again"
			}
			results, broke, hasBroke := r.attempt(name)
			fail := func(format string, args ...any) {
				t.Helper()
				t.Errorf(format+"\nthe script said:\n%s", append(args, ran.output)...)
			}
			if ran.status != test.status {
				fail("the script ended with %d, want %d", ran.status, test.status)
			}
			wantOutput := ""
			if test.again {
				wantOutput = askedAgain
			}
			if got := r.said(); got != wantOutput {
				fail("the outputs of the step are %q, want %q", got, wantOutput)
			}
			if results != test.results {
				fail("results.tsv is %q, want %q", results, test.results)
			}
			if hasBroke != (test.broke != "") || broke != test.broke {
				fail("broke.txt is %q (there: %v), want %q", broke, hasBroke, test.broke)
			}
			if seconds, ok := r.file("temp", "phone-e2e", name, "seconds.txt"); !ok || strings.TrimSpace(seconds) == "" {
				fail("the attempt kept no seconds.txt: the summary has no time to say")
			}
			// The computer of an attempt has the name of the attempt, which the steps of the workflow that look at its server and keep its
			// log go by (TestTheEvidenceStepKeepsTheFilesOfBothAttemptsOfBothSessions). The plan session undoes a plan, which the undo
			// takes back by what the fake vfox remembers that it added, so its computer is asked to remember; the scan session's is not.
			wantAsked := "profiles " + name + "\n"
			if test.args[0] == "plan" {
				wantAsked = "--remember " + wantAsked
			}
			if got, _ := r.file("fakes", "desktop.log"); got != wantAsked {
				fail("the computer was asked for %q, want %q", got, wantAsked)
			}
			// The plan session watches a task for the message of its end, so the fake vfox of its computer takes its time over adding
			// the plugin; the scan session adds none.
			wantDelay := "none\n"
			if test.args[0] == "plan" {
				wantDelay = "20\n"
			}
			if got, _ := r.file("fakes", "desktop.delay"); got != wantDelay {
				fail("the fake vfox of the computer was asked to add in %q seconds, want %q", got, wantDelay)
			}
			if _, ran := r.file("fakes", "tool.args"); ran == test.noTool {
				fail("the tool was run: %v, want %v", ran, !test.noTool)
			}
			for _, want := range test.said {
				if !strings.Contains(ran.output, want) {
					fail("the script did not say %q", want)
				}
			}
			for _, unwanted := range test.notSaid {
				if strings.Contains(ran.output, unwanted) {
					fail("the script said %q", unwanted)
				}
			}
		})
	}
}

// An app that is installed on the emulator already would not start unpaired, so a script that finds one takes it off first; and one that
// finds none does not ask adb to take off what is not there.
func TestThePhoneFlowsScriptTakesTheAppOffAnEmulatorThatHasItAlready(t *testing.T) {
	for _, test := range []struct {
		name      string
		env       map[string]string
		uninstall bool
	}{
		{"an emulator that has the app", map[string]string{"FAKE_APP_INSTALLED": "1"}, true},
		{"an emulator that does not", nil, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := newFlowsRepository(t)
			ran := r.run("phone-flows.sh", test.env, "plan")
			if ran.status != 0 {
				t.Fatalf("the script ended with %d:\n%s", ran.status, ran.output)
			}
			calls, _ := r.file("fakes", "adb.log")
			if got := strings.Contains(calls, "uninstall dev.vfox.vfoxplus\n"); got != test.uninstall {
				t.Errorf("adb was asked to take the app off: %v, want %v; its calls were:\n%s", got, test.uninstall, calls)
			}
		})
	}
}

// The script gives the tool the flags of the checks that the session is for, the picture of the camera and the paths of its files, and
// the real tool takes them: it gets as far as looking for a device. A flag that the tool does not have, or one that its checks need
// another for, is the failure of a run that boots an emulator for it.
func TestThePhoneFlowsScriptGivesTheToolTheArgumentsThatItTakes(t *testing.T) {
	for _, test := range []struct {
		name string
		args []string
		// flags are what the arguments of the tool have besides those that every session has.
		flags []string
	}{
		{"the camera", []string{"scan", "$CAMERA"}, []string{"--check-live-scan"}},
		{"the plan", []string{"plan"}, []string{"--check-plan", "--check-palette"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := newFlowsRepository(t)
			if ran := r.run("phone-flows.sh", nil, test.args...); ran.status != 0 {
				t.Fatalf("the script ended with %d:\n%s", ran.status, ran.output)
			}
			text, ok := r.file("fakes", "tool.args")
			if !ok {
				t.Fatal("the tool was not run")
			}
			argv := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
			for _, flag := range append(test.flags, "--pair-link-file", "--loopback-link-file", "--link-host", "--mobile-network", "--shots") {
				if !slices.Contains(argv, flag) {
					t.Errorf("the tool was run with %q, want it to have %s", argv, flag)
				}
			}
			if i := slices.Index(argv, "--check-live-scan"); test.args[0] == "scan" && (i < 0 || i+1 >= len(argv) || argv[i+1] != r.camera) {
				t.Errorf("the tool was run with %q, want --check-live-scan to be followed by the picture of the camera %s", argv, r.camera)
			}
			// The tool that the script runs is the one of this repository: it takes these arguments, and goes on to look for a device,
			// which is where it stops without adb.
			t.Setenv("PATH", t.TempDir())
			if err := Run(argv); err == nil || !strings.HasPrefix(err.Error(), "adb devices: ") {
				t.Errorf("the tool does not take the arguments %q of the script: it said %v, want it to go on to look for a device with adb", argv, err)
			}
		})
	}
}

// A second attempt keeps its files beside the first one's, under the name of the session with -again, and neither takes the other's place:
// the first one's are the evidence of the break.
func TestTheSecondAttemptOfASessionKeepsItsFilesBesideTheFirstOnes(t *testing.T) {
	r := newFlowsRepository(t)
	if ran := r.run("phone-flows.sh", oneBreak, "plan", "--report-broken"); ran.status != 0 {
		t.Fatalf("the first attempt ended with %d:\n%s", ran.status, ran.output)
	}
	first, firstBroke, _ := r.attempt("flows-plan")
	if ran := r.run("phone-flows.sh", nil, "plan", "--again"); ran.status != 0 {
		t.Fatalf("the second attempt ended with %d:\n%s", ran.status, ran.output)
	}
	if again, _, hasBroke := r.attempt("flows-plan-again"); again != "plan\tpassed\t\npalette\tpassed\t\n" || hasBroke {
		t.Errorf("the second attempt kept %q (a file of the break: %v), want its checks passed and no break", again, hasBroke)
	}
	if got, gotBroke, _ := r.attempt("flows-plan"); got != first || gotBroke != firstBroke || firstBroke != crashed {
		t.Errorf("the second attempt changed what the first kept: results %q and break %q, were %q and %q", got, gotBroke, first, firstBroke)
	}
	// The outputs say it once: the second attempt does not ask to be run again.
	if got := r.said(); got != "measure-again=true\n" {
		t.Errorf("the outputs of the steps are %q, want measure-again=true once, from the first attempt", got)
	}
}

// A time as a script says it in minutes and seconds, which depends on how long the stand-ins took, and which the tests do not compare.
var scriptTime = regexp.MustCompile(`\b\d+m\d\ds\b`)

// summaryOf runs `phone-flows.sh summary`, and says how it ended and what it said, with the times taken out. What it says is the
// summary of the step, which it also adds to $GITHUB_STEP_SUMMARY, before the error of the workflow where it fails.
func summaryOf(t *testing.T, r *flowsRepository) (status int, text string) {
	t.Helper()
	ran := r.run("phone-flows.sh", nil, "summary")
	text = scriptTime.ReplaceAllString(ran.output, "TIME")
	kept, _ := r.file("github-step-summary")
	if kept = scriptTime.ReplaceAllString(kept, "TIME"); kept == "" || !strings.HasPrefix(text, kept) {
		t.Errorf("the summary of the step is %q, want what the script said:\n%s", kept, text)
	}
	return ran.status, text
}

// The summary lists the three checks of the sessions, each with the attempt that it was seen in, and takes the second attempt of a
// session whose emulator broke, which is what the table shows.
func TestTheSummaryOfThePhoneFlowsTakesTheSecondAttemptOfASessionThatBroke(t *testing.T) {
	r := newFlowsRepository(t)
	for _, step := range []struct {
		env  map[string]string
		args []string
	}{
		{oneBreak, []string{"scan", "$CAMERA", "--report-broken"}},
		{nil, []string{"scan", "$CAMERA", "--again"}},
		{nil, []string{"plan", "--report-broken"}},
	} {
		if ran := r.run("phone-flows.sh", step.env, step.args...); ran.status != 0 {
			t.Fatalf("%v ended with %d:\n%s", step.args, ran.status, ran.output)
		}
	}
	status, text := summaryOf(t, r)
	if status != 0 {
		t.Errorf("the summary ended with %d, want 0 where every check passed in the end:\n%s", status, text)
	}
	for _, want := range []string{
		"| pairing by the camera | `--check-live-scan` | scan | 2nd, on a new emulator | TIME | passed |\n",
		"| plan: pick, preview, apply, undo | `--check-plan` | plan | 1st | TIME | passed |\n",
		"| command palette: Ctrl+K, search in English and in Chinese | `--check-palette` | plan | 1st | TIME | passed |\n",
		"- The emulator of the first attempt of the **scan** session broke (`" + crashed + "`): the session ran again on a new emulator, and the table has what the second attempt did.\n",
		"live scan: PASS: the check passed\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the summary does not say %q:\n%s", want, text)
		}
	}
	for _, unwanted := range []string{"did not pass", "did not run", "::error", "What did not pass"} {
		if strings.Contains(text, unwanted) {
			t.Errorf("the summary says %q, where every check passed in the end:\n%s", unwanted, text)
		}
	}
}

// A session whose emulator broke and has no second attempt that left results fails the summary, and the summary says what is true of
// that attempt, which the files cannot tell apart: it was not run, or it ran and its step ended before the script wrote its results (a
// timeout of the step, a script that was killed). That it was not run is not what the summary may say when it was.
func TestTheSummaryOfThePhoneFlowsSaysWhatIsTrueOfASecondAttemptThatLeftNoResults(t *testing.T) {
	const note = "- The emulator of the first attempt of the **scan** session broke (`" + crashed + "`), and the second attempt left no results: it was not run, or its step ended before the script did.\n"
	for _, test := range []struct {
		name string
		// stopped makes the files of a second attempt that began and was stopped before its script wrote its results.
		stopped bool
	}{
		{"a second attempt that was not run", false},
		{"a second attempt that was stopped by the timeout of its step", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := newFlowsRepository(t)
			for _, step := range []struct {
				env  map[string]string
				args []string
			}{
				{oneBreak, []string{"scan", "$CAMERA", "--report-broken"}},
				{nil, []string{"plan", "--report-broken"}},
			} {
				if ran := r.run("phone-flows.sh", step.env, step.args...); ran.status != 0 {
					t.Fatalf("%v ended with %d:\n%s", step.args, ran.status, ran.output)
				}
			}
			if test.stopped {
				r.write(filepath.Join(r.temp, "phone-e2e", "flows-scan-again", "measure-apk.log"), "live scan: START: the check begins\n", 0o644)
			}
			status, text := summaryOf(t, r)
			if status != 1 {
				t.Errorf("the summary ended with %d, want 1 where the camera did not pass:\n%s", status, text)
			}
			for _, want := range []string{
				note,
				"| pairing by the camera | `--check-live-scan` | scan | 1st | TIME | **did not pass**: the emulator broke |\n",
				"| plan: pick, preview, apply, undo | `--check-plan` | plan | 1st | TIME | passed |\n",
				"What did not pass:\n\n- **pairing by the camera**: `" + crashed + "`\n",
				"::error title=The flows of the phone app did not all pass::",
			} {
				if !strings.Contains(text, want) {
					t.Errorf("the summary does not say %q:\n%s", want, text)
				}
			}
			if strings.Contains(text, "was not run again") {
				t.Errorf("the summary says that the session was not run again, which it cannot tell:\n%s", text)
			}
		})
	}
}

// The second attempt of a session whose emulator broke again is the attempt that the table has, and its break is said as the emulator's
// too.
func TestTheSummaryOfThePhoneFlowsSaysThatTheEmulatorOfTheSecondAttemptBrokeToo(t *testing.T) {
	r := newFlowsRepository(t)
	r.run("phone-flows.sh", oneBreak, "plan", "--report-broken")
	r.run("phone-flows.sh", oneBreak, "plan", "--again")
	status, text := summaryOf(t, r)
	if status != 1 {
		t.Errorf("the summary ended with %d, want 1:\n%s", status, text)
	}
	for _, want := range []string{
		"| plan: pick, preview, apply, undo | `--check-plan` | plan | 2nd, on a new emulator | TIME | **did not pass**: the emulator broke |\n",
		"- The emulator of the first attempt of the **plan** session broke (`" + crashed + "`): the session ran again on a new emulator, and the table has what the second attempt did.\n",
		"- The emulator of the second attempt of the **plan** session broke too (`" + crashed + "`).\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the summary does not say %q:\n%s", want, text)
		}
	}
}

// A run whose sessions did not run, as one whose job ended before the emulators, has no directory of the sessions at all: the summary
// says so, in the table that it is for, and is not lost to the errors of a shell that cannot write where there is no directory.
func TestTheSummaryOfThePhoneFlowsSaysThatNothingRanWhereNoSessionLeftAnything(t *testing.T) {
	r := newFlowsRepository(t)
	if _, there := r.file("temp", "phone-e2e"); there {
		t.Fatal("the repository of the test has the files of the sessions already")
	}
	status, text := summaryOf(t, r)
	if status != 1 {
		t.Errorf("the summary ended with %d, want 1:\n%s", status, text)
	}
	if strings.Contains(text, "No such file or directory") {
		t.Errorf("the summary was lost to the errors of a shell that cannot write:\n%s", text)
	}
	const reason = "the session left no results: its step did not run, or ended before the script did"
	for _, want := range []string{
		"### The flows of the phone app on emulators\n",
		"| pairing by the camera | `--check-live-scan` | scan | did not run | - | **did not run** |\n",
		"| plan: pick, preview, apply, undo | `--check-plan` | plan | did not run | - | **did not run** |\n",
		"| command palette: Ctrl+K, search in English and in Chinese | `--check-palette` | plan | did not run | - | **did not run** |\n",
		"What did not pass:\n\n- **pairing by the camera**: `" + reason + "`\n",
		"::error title=The flows of the phone app did not all pass::",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the summary does not say %q:\n%s", want, text)
		}
	}
}

// The script refuses what it does not know with its usage and the status 2, and a camera that is not there with an error of the
// workflow, before it makes a file of the run or runs the tool.
func TestThePhoneFlowsScriptRefusesWhatItDoesNotKnow(t *testing.T) {
	for _, test := range []struct {
		name   string
		args   []string
		status int
		said   string
	}{
		{"no arguments", nil, 2, "usage: "},
		{"a mode that it does not have", []string{"pictures"}, 2, "usage: "},
		{"a camera session without a camera", []string{"scan"}, 2, "usage: "},
		{"a flag that it does not have", []string{"plan", "--report-everything"}, 2, "usage: "},
		{"summary with an argument", []string{"summary", "plan"}, 2, "usage: "},
		{"a second attempt that reports a break, which it never does", []string{"plan", "--report-broken", "--again"}, 2, "usage: "},
		{"a camera whose picture is not there", []string{"scan", "$CAMERA.missing"}, 1, "::error title=The picture of the camera is not there::"},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := newFlowsRepository(t)
			ran := r.run("phone-flows.sh", nil, test.args...)
			if ran.status != test.status || !strings.Contains(ran.output, test.said) {
				t.Errorf("the script ended with %d and said %q, want %d and %q", ran.status, ran.output, test.status, test.said)
			}
			if _, there := r.file("temp", "phone-e2e"); there {
				t.Error("the script made the directory of the sessions for a run that it refused")
			}
			if _, ran := r.file("fakes", "tool.args"); ran {
				t.Error("the script ran the tool for a run that it refused")
			}
		})
	}
}

// phone-broken.sh says why an emulator broke, by the rules that it documents, and fails where the emulator did not break: the run is
// then a failure of the app, and a session that failed is not run again for it.
func TestThePhoneBrokenScriptSaysWhyTheEmulatorBroke(t *testing.T) {
	const (
		systemServer = "Android restarted under the app, as its system_server ended"
		answers      = "the emulator no longer answers"
	)
	now := strconv.FormatInt(time.Now().Unix(), 10)
	for _, test := range []struct {
		name string
		env  map[string]string
		// files are what the directory of the failed run holds, by name, and since is the time that the run began, which is none where "-".
		files map[string]string
		since string
		// broke is why, and "" where the emulator did not break, which the script says by failing.
		broke string
	}{
		{name: "an emulator that is well", since: now},
		{name: "the process of QEMU crashed while the run went on", env: map[string]string{"FAKE_CRASH": "during"}, since: now, broke: crashed},
		{name: "the process of QEMU of an emulator of an earlier step crashed", env: map[string]string{"FAKE_CRASH": "before"}, since: now},
		{name: "a core dump of QEMU and no time that the run began: that rule is left out", env: map[string]string{"FAKE_CRASH": "during"}, since: "-"},
		{name: "QEMU ended by a signal that is no crash", env: map[string]string{"FAKE_CRASH": "during", "FAKE_CRASH_SIGNAL": "SIGTERM"}, since: now},
		{name: "a core dump of another program", env: map[string]string{"FAKE_CRASH": "during", "FAKE_CRASH_PROGRAM": "/opt/google/chrome/chrome"}, since: now},
		{name: "a core dump of the QEMU that is not the headless one", since: now, broke: "the process of the emulator crashed (SIGABRT at 2026-12-24 11:14:50)",
			env: map[string]string{"FAKE_CRASH": "during", "FAKE_CRASH_SIGNAL": "SIGABRT", "FAKE_CRASH_PROGRAM": "/sdk/emulator/qemu/linux-x86_64/qemu-system-x86_64"}},
		{name: "a device that adb no longer lists", env: map[string]string{"FAKE_ADB_GONE": "1"}, since: now, broke: gone},
		{name: "a device that is listed and whose shell does not answer", env: map[string]string{"FAKE_ADB_SHELL_FAILS": "1"}, since: now, broke: answers},
		{name: "the system_server of Android ended", since: now, broke: systemServer,
			files: map[string]string{"logcat.txt": "I Zygote  : Exit zygote because system server (pid 1000) has terminated\n"}},
		{name: "the system_server of Android was killed by a signal", since: now, broke: systemServer,
			files: map[string]string{"logcat.txt": "F libc    : Fatal signal 11 (SIGSEGV), code 1 (SEGV_MAPERR), fault addr 0x0 in tid 1234 (Binder:1000_1), pid 1000 (system_server)\n"}},
		{name: "another process was killed by a signal", since: now,
			files: map[string]string{"logcat.txt": "F libc    : Fatal signal 11 (SIGSEGV), code 1 (SEGV_MAPERR), fault addr 0x0 in tid 1234 (Thread-3), pid 4321 (com.example.app)\n"}},
		{name: "System UI did not answer", since: now, broke: "System UI of the emulator did not answer",
			files: map[string]string{"logcat.txt": "12-24 11:14:50.123  1000  1001 E ActivityManager: ANR in com.android.systemui (com.android.systemui/.SystemUIService)\n"}},
		{name: "the launcher did not answer", since: now, broke: "the launcher of the emulator did not answer",
			files: map[string]string{"logcat.txt": "12-24 11:14:50.123  1000  1001 E ActivityManager: Application Not Responding: com.android.launcher3\n"}},
		{name: "another process did not answer, which many do after the boot in runs that pass", since: now,
			files: map[string]string{"logcat.txt": "12-24 11:14:50.123  1000  1001 E ActivityManager: ANR in com.google.android.gms (com.google.android.gms/.Foo)\n"}},
		{name: "the emulator has no network", since: now, broke: "the emulator was left without a network",
			files: map[string]string{"device-network.txt": "ping: connect: Network is unreachable\n"}},
		{name: "a crash is said before a device that is gone, which the dump explains",
			env: map[string]string{"FAKE_CRASH": "during", "FAKE_ADB_GONE": "1"}, since: now, broke: crashed},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := newFlowsRepository(t)
			dir := filepath.Join(r.root, "shots")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			for name, text := range test.files {
				r.write(filepath.Join(dir, name), text, 0o644)
			}
			args := []string{dir}
			if test.since != "-" {
				args = append(args, test.since)
			}
			ran := r.run("phone-broken.sh", test.env, args...)
			wantStatus := 0
			if test.broke == "" {
				wantStatus = 1
			}
			if ran.status != wantStatus || strings.TrimSuffix(ran.output, "\n") != test.broke {
				t.Errorf("phone-broken.sh ended with %d and said %q, want %d and %q", ran.status, ran.output, wantStatus, test.broke)
			}
			// The dumps are asked for since the run began, and not at all where the script was not told when that was.
			asked, _ := r.file("fakes", "coredumpctl.log")
			if test.since == "-" && asked != "" {
				t.Errorf("coredumpctl was asked for %q, want no call where the script was not given the time that the run began", asked)
			}
			if test.since != "-" && !strings.Contains(asked, "--since @"+test.since) {
				t.Errorf("coredumpctl was asked for %q, want the dumps since @%s, the time that the run began", asked, test.since)
			}
		})
	}
}

// phone-broken.sh is given a directory and the time that the run began, in seconds, and no more.
func TestThePhoneBrokenScriptRefusesWhatItDoesNotKnow(t *testing.T) {
	for _, test := range []struct {
		name string
		args []string
		said string
	}{
		{"no directory", nil, "usage: "},
		{"three arguments", []string{"dir", "1", "2"}, "usage: "},
		{"a time that is not in seconds", []string{"dir", "12a"}, "SINCE is a time in seconds since 1970, not '12a'"},
		{"a time that is a date", []string{"dir", "2026-12-24"}, "SINCE is a time in seconds since 1970, not '2026-12-24'"},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := newFlowsRepository(t)
			ran := r.run("phone-broken.sh", nil, test.args...)
			if ran.status != 2 || !strings.Contains(ran.output, test.said) {
				t.Errorf("phone-broken.sh ended with %d and said %q, want 2 and %q", ran.status, ran.output, test.said)
			}
		})
	}
}
