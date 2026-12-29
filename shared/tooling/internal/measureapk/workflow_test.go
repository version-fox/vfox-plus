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
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/runtask"
)

// The tests below read the emulator job of .github/workflows/phone.yml, which nothing but a run on GitHub shows the working of, and
// check what its steps rely on one another for: a session of the flows whose emulator breaks says so in the outputs of its step, the
// step that runs it again reads that output, and the job is given the time of all of them in the worst case. A wrong id or a wrong
// name of an output is a step that is skipped without a word, and is found after a run of forty minutes.

// phoneStep is the part of a step of the workflow that these tests read.
type phoneStep struct {
	ID             string         `yaml:"id"`
	Name           string         `yaml:"name"`
	If             string         `yaml:"if"`
	Uses           string         `yaml:"uses"`
	With           map[string]any `yaml:"with"`
	Run            string         `yaml:"run"`
	TimeoutMinutes int            `yaml:"timeout-minutes"`
}

// phoneJob is a job of the workflow.
type phoneJob struct {
	TimeoutMinutes int         `yaml:"timeout-minutes"`
	Steps          []phoneStep `yaml:"steps"`
}

// option is a string of the inputs of a step that uses an action, or "" where it has none of that name.
func (s phoneStep) option(name string) string {
	value, _ := s.With[name].(string)
	return value
}

// script is what the step runs: its run, or the script that the emulator runner is given.
func (s phoneStep) script() string {
	return s.Run + "\n" + s.option("script")
}

// index is the place of the step that has the id in the job, or -1.
func (j phoneJob) index(id string) int {
	return slices.IndexFunc(j.Steps, func(s phoneStep) bool { return s.ID == id })
}

// step is the step that has the id, which the test cannot go on without.
func (j phoneJob) step(t *testing.T, id string) phoneStep {
	t.Helper()
	i := j.index(id)
	if i < 0 {
		t.Fatalf("phone.yml has no step with the id %q in the job emulator", id)
	}
	return j.Steps[i]
}

// named is the step that has the name.
func (j phoneJob) named(t *testing.T, name string) phoneStep {
	t.Helper()
	i := slices.IndexFunc(j.Steps, func(s phoneStep) bool { return s.Name == name })
	if i < 0 {
		t.Fatalf("phone.yml has no step named %q in the job emulator", name)
	}
	return j.Steps[i]
}

// clone is a copy of the job whose steps can be changed without changing the one that it is a copy of.
func (j phoneJob) clone() phoneJob {
	steps := slices.Clone(j.Steps)
	return phoneJob{TimeoutMinutes: j.TimeoutMinutes, Steps: steps}
}

// readPhoneRepository is the content of a file of the repository, by its path from the root. The sandbox runs the tests in a copy
// of the repository that holds some of its members (runtask.Copies): a test that reads one that the copy leaves out fails here, on
// every machine, as it would only in the sandbox.
func readPhoneRepository(t *testing.T, parts ...string) string {
	t.Helper()
	path := filepath.ToSlash(filepath.Join(parts...))
	if top, _, _ := strings.Cut(path, "/"); !runtask.Copies(top) {
		t.Fatalf("a test reads %s, and the copy of the repository that the sandbox runs the tests in leaves %s out: add it to copiedMembers of internal/runtask", path, top)
	}
	data, err := os.ReadFile(filepath.Join(append([]string{"..", "..", "..", ".."}, parts...)...))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// phoneEmulatorJob is the job of phone.yml that starts the emulators, and the text of the file.
func phoneEmulatorJob(t *testing.T) (phoneJob, string) {
	t.Helper()
	text := readPhoneRepository(t, ".github", "workflows", "phone.yml")
	var file struct {
		Jobs map[string]phoneJob `yaml:"jobs"`
	}
	if err := yaml.Unmarshal([]byte(text), &file); err != nil {
		t.Fatalf("phone.yml: %v", err)
	}
	job, ok := file.Jobs["emulator"]
	if !ok {
		t.Fatal("phone.yml has no job emulator")
	}
	return job, text
}

var (
	// stepOutput is a read of an output of a step in an expression: steps.ID.outputs.NAME.
	stepOutput = regexp.MustCompile(`steps\.([A-Za-z0-9_-]+)\.outputs\.([A-Za-z0-9_-]+)`)
	// stepResult is a read of how a step ended: steps.ID.outcome, or conclusion.
	stepResult = regexp.MustCompile(`steps\.([A-Za-z0-9_-]+)\.(?:outcome|conclusion)\b`)
	// writtenOutput is a line of a script that writes an output of its step: echo "NAME=value" >>"$GITHUB_OUTPUT".
	writtenOutput = regexp.MustCompile(`"([A-Za-z0-9_-]+)=[^"]*"\s*>>\s*"?\$\{?GITHUB_OUTPUT\}?"?`)
	// repositoryScript is a script of shared/scripts that a step runs.
	repositoryScript = regexp.MustCompile(`shared/scripts/[A-Za-z0-9_.-]+\.sh`)
)

// outputsWrittenBy are the names of the outputs that a step can say: those that the script that it runs, or the scripts of the
// repository that it runs, write to $GITHUB_OUTPUT.
func outputsWrittenBy(t *testing.T, step phoneStep) []string {
	t.Helper()
	text := step.script()
	for _, path := range repositoryScript.FindAllString(step.script(), -1) {
		text += "\n" + readPhoneRepository(t, strings.Split(path, "/")...)
	}
	var names []string
	for _, match := range writtenOutput.FindAllStringSubmatch(text, -1) {
		names = append(names, match[1])
	}
	return names
}

// conditionProblems are what is wrong with the conditions of the steps of the job: a read of a step that has no such id, that comes
// after the step that reads it (its output is not there yet, and the step is skipped without a word), or of an output that nothing
// that the step runs writes.
func conditionProblems(t *testing.T, job phoneJob) []string {
	t.Helper()
	var problems []string
	for i, step := range job.Steps {
		label := step.Name
		if label == "" {
			label = step.ID
		}
		reads := func(id string) (written []string, ok bool) {
			j := job.index(id)
			switch {
			case j < 0:
				problems = append(problems, fmt.Sprintf("the condition of %q reads steps.%s, and no step has that id", label, id))
				return nil, false
			case j >= i:
				problems = append(problems, fmt.Sprintf("the condition of %q reads steps.%s, which comes after it", label, id))
				return nil, false
			}
			return outputsWrittenBy(t, job.Steps[j]), true
		}
		for _, match := range stepOutput.FindAllStringSubmatch(step.If, -1) {
			if written, ok := reads(match[1]); ok && !slices.Contains(written, match[2]) {
				problems = append(problems, fmt.Sprintf("the condition of %q reads steps.%s.outputs.%s, and nothing that the step %s runs writes an output of that name (it writes %v)", label, match[1], match[2], match[1], written))
			}
		}
		for _, match := range stepResult.FindAllStringSubmatch(step.If, -1) {
			reads(match[1])
		}
	}
	return problems
}

// The sessions of the flows, each with the step that runs it again where its emulator broke.
var phoneSessions = []struct{ first, again, script string }{
	{"flows-scan", "flows-scan-again", "scan"},
	{"flows-plan", "flows-plan-again", "plan"},
}

func TestThePhoneJobHasASessionForTheCameraAndOneForThePlanEachWithItsStepThatRunsItAgain(t *testing.T) {
	job, _ := phoneEmulatorJob(t)
	scan, plan := job.step(t, "flows-scan"), job.step(t, "flows-plan")
	for _, want := range []struct{ what, got, contains string }{
		{"the camera session's GPU", scan.option("emulator-options"), "-gpu swiftshader_indirect"},
		{"the camera session's camera", scan.option("emulator-options"), "-camera-back imagefile:"},
		{"the plan session's GPU, which is the one of the pictures", plan.option("emulator-options"), "-gpu lavapipe"},
		{"the plan session's camera", plan.option("emulator-options"), "-camera-back none"},
		{"the plan session's other options, which are the pictures'", plan.option("emulator-options"), "-no-window"},
		{"the camera session's script", scan.option("script"), "phone-flows.sh scan "},
		{"the plan session's script", plan.option("script"), "phone-flows.sh plan "},
	} {
		if !strings.Contains(want.got, want.contains) {
			t.Errorf("%s is %q, want it to have %q", want.what, want.got, want.contains)
		}
	}
	if got, want := scan.option("target"), "${{ env.ANDROID_SYSTEM_IMAGE_TARGET }}"; got != want {
		t.Errorf("the camera session's target is %q, want %q", got, want)
	}
	if got, want := plan.option("target"), "${{ env.ANDROID_PICTURES_IMAGE_TARGET }}"; got != want {
		t.Errorf("the plan session's target is %q, want %q (the one of the pictures)", got, want)
	}
	// The step of the pictures has the options that the plan session copies, so that a change of one of them is a choice.
	pictures := job.named(t, "Take the pictures of the user guide on an emulator")
	if got, want := plan.option("emulator-options"), pictures.option("emulator-options"); got != want {
		t.Errorf("the plan session's emulator options are %q, want those of the step of the pictures, %q", got, want)
	}
	// The memory run draws with lavapipe, as the plan session and the pictures do: SwiftShader's OpenGL ES renderer ended its
	// emulator with SIGSEGV in six sessions of nine (docs/en/dev/memory.md#the-renderer-of-the-emulator). The run that measures
	// the memory once more on a new emulator has the same options, so that its numbers are those of the first.
	memory := job.step(t, "emulator")
	if got, want := memory.option("emulator-options"), "-no-window -gpu lavapipe -noaudio -no-boot-anim -camera-back none"; got != want {
		t.Errorf("the emulator options of the memory run are %q, want %q", got, want)
	}
	if got, want := job.named(t, "Run again on a new emulator what the first one broke").option("emulator-options"), memory.option("emulator-options"); got != want {
		t.Errorf("the emulator options of the memory run that runs again are %q, want those of the first, %q", got, want)
	}
	if got, want := memory.option("target"), "${{ env.ANDROID_SYSTEM_IMAGE_TARGET }}"; got != want {
		t.Errorf("the target of the memory run is %q, want %q", got, want)
	}
	if !strings.Contains(memory.option("script"), "phone-memory.sh --report-broken") {
		t.Errorf("the script of the memory run is %q, want it to run phone-memory.sh --report-broken", memory.option("script"))
	}

	for _, session := range phoneSessions {
		first, again := job.step(t, session.first), job.step(t, session.again)
		if !strings.Contains(first.Uses, "android-emulator-runner") || !strings.Contains(again.Uses, "android-emulator-runner") {
			t.Errorf("%s and %s are not steps of the emulator runner: %q and %q", session.first, session.again, first.Uses, again.Uses)
		}
		// The first attempt says that its emulator broke, and the second one never does: it runs once.
		if !strings.Contains(first.option("script"), "--report-broken") || strings.Contains(first.option("script"), "--again") {
			t.Errorf("the script of %s is %q, want --report-broken and not --again", session.first, first.option("script"))
		}
		if !strings.Contains(again.option("script"), "phone-flows.sh "+session.script+" ") || !strings.Contains(again.option("script"), "--again") ||
			strings.Contains(again.option("script"), "--report-broken") {
			t.Errorf("the script of %s is %q, want the same session with --again and without --report-broken", session.again, again.option("script"))
		}
		// It runs when the first says so, and the condition does not wait for the job to be well: the session before it may have failed.
		wanted := "steps." + session.first + ".outputs.measure-again == 'true'"
		if !strings.Contains(again.If, wanted) || !strings.Contains(again.If, "!cancelled()") {
			t.Errorf("the condition of %s is %q, want it to have %q and !cancelled()", session.again, again.If, wanted)
		}
		if !strings.Contains(first.If, "!cancelled()") {
			t.Errorf("the condition of %s is %q, want !cancelled(): a session that comes after one that failed has to run", session.first, first.If)
		}
		// On a new emulator of the same kind: the options of the two are the same, but for the script.
		for _, name := range []string{"api-level", "target", "arch", "profile", "emulator-options", "disable-animations"} {
			if !reflectEqual(first.With[name], again.With[name]) {
				t.Errorf("%s has %s %v, and %s %v, want the same", session.first, name, first.With[name], session.again, again.With[name])
			}
		}
		// Each is held to a time, which the time of the job is the sum of.
		if first.TimeoutMinutes <= 0 || again.TimeoutMinutes <= 0 {
			t.Errorf("%s and %s have timeouts of %d and %d minutes, want both to be held to one: the time of the job is the sum of them", session.first, session.again, first.TimeoutMinutes, again.TimeoutMinutes)
		}
		if first.TimeoutMinutes != again.TimeoutMinutes {
			t.Errorf("%s and %s have timeouts of %d and %d minutes, want the same: the arithmetic of the job counts them alike", session.first, session.again, first.TimeoutMinutes, again.TimeoutMinutes)
		}
	}
	// The three checks are listed together, whatever the sessions did, and the step is the last of them.
	summary := job.step(t, "flows-summary")
	if !strings.Contains(summary.If, "!cancelled()") || !strings.Contains(summary.Run, "phone-flows.sh summary") {
		t.Errorf("the step that lists the checks has the condition %q and runs %q, want !cancelled() and phone-flows.sh summary", summary.If, summary.Run)
	}
	for _, session := range phoneSessions {
		if job.index(summary.ID) < job.index(session.again) {
			t.Errorf("the step that lists the checks comes before %s", session.again)
		}
	}
}

// reflectEqual is whether two inputs of steps are the same value.
func reflectEqual(a, b any) bool { return fmt.Sprint(a) == fmt.Sprint(b) }

func TestEveryOutputThatAConditionOfThePhoneJobReadsIsOneThatAnEarlierStepWrites(t *testing.T) {
	job, _ := phoneEmulatorJob(t)
	if problems := conditionProblems(t, job); len(problems) > 0 {
		t.Errorf("phone.yml has conditions that read what is not there:\n%s", strings.Join(problems, "\n"))
	}
	// The conditions that matter are read: the step that runs a session again reads the output that the script of the first says,
	// which is measure-again, and the step that says how an emulator ended reads those of the memory run and of both sessions.
	var reads []string
	for _, step := range job.Steps {
		for _, match := range stepOutput.FindAllStringSubmatch(step.If, -1) {
			reads = append(reads, match[1]+"."+match[2])
		}
	}
	for _, want := range []string{"emulator.measure-again", "flows-scan.measure-again", "flows-plan.measure-again"} {
		if !slices.Contains(reads, want) {
			t.Errorf("no condition of the job reads steps.%s: the conditions read %v", strings.Replace(want, ".", ".outputs.", 1), reads)
		}
	}
}

// TestTheCheckOfTheConditionsOfThePhoneJobFindsWhatIsWrongWithThem is the check on a job that is wrong in each way that it knows: the
// check that passes only on a file that is right says nothing.
func TestTheCheckOfTheConditionsOfThePhoneJobFindsWhatIsWrongWithThem(t *testing.T) {
	job, _ := phoneEmulatorJob(t)
	change := func(id string, edit func(*phoneStep)) phoneJob {
		changed := job.clone()
		i := changed.index(id)
		if i < 0 {
			t.Fatalf("no step has the id %q", id)
		}
		edit(&changed.Steps[i])
		return changed
	}
	for _, test := range []struct {
		name string
		job  phoneJob
		want string
	}{
		{"an output with a wrong name", change("flows-plan-again", func(s *phoneStep) {
			s.If = strings.ReplaceAll(s.If, "measure-again", "measure-agian") //nolint:misspell // The wrong name is the point of the case.
		}), "nothing that the step flows-plan runs writes an output of that name"},
		{"a step that has no such id", change("flows-scan-again", func(s *phoneStep) {
			s.If = strings.ReplaceAll(s.If, "steps.flows-scan.", "steps.flows-scans.")
		}), "no step has that id"},
		{"a step that runs nothing that writes an output", change("flows-scan", func(s *phoneStep) {
			s.With = map[string]any{"script": "echo the session is not run"}
		}), "nothing that the step flows-scan runs writes an output of that name"},
		{"a step that comes after the one that reads it", change("flows-scan-again", func(s *phoneStep) {
			s.If = "steps.flows-summary.outputs.measure-again == 'true'"
		}), "which comes after it"},
		{"the outcome of a step that has no such id", change("flows-scan", func(s *phoneStep) {
			s.If = "${{ !cancelled() && steps.cameras.outcome == 'success' }}"
		}), "no step has that id"},
	} {
		t.Run(test.name, func(t *testing.T) {
			problems := strings.Join(conditionProblems(t, test.job), "\n")
			if !strings.Contains(problems, test.want) {
				t.Errorf("the problems are %q, want one that has %q", problems, test.want)
			}
		})
	}
}

// What the time of the job is made of, in minutes, besides the steps that are held to a timeout of their own, the memory run and the
// sessions of the flows (the timeouts are in phone.yml, which the sum is read from). The numbers are from the runs: the steps before
// the first emulator took 2 minutes, the memory run 7m43s and, run again, 6m48s, and the steps after the last emulator, which keep
// the evidence, a few seconds each. The setup and the steps after are not held to a timeout, only the job is, so what they are
// allowed is counted here.
const (
	phoneSetupMinutes = 4
	phoneTailMinutes  = 4
)

// phoneWorstCase is how long the job is meant to take at the longest, which every emulator that can break breaks once for: the setup,
// the memory run and the one that runs it again, the sessions of the flows and those that run them again, each at its timeout, and the
// steps after them. The pictures of a run started by hand are not in it: they are taken after a run that did not break, and their step
// has no timeout.
func phoneWorstCase(job phoneJob) (total int, parts string) {
	scan, plan := job.Steps[job.index("flows-scan")].TimeoutMinutes, job.Steps[job.index("flows-plan")].TimeoutMinutes
	for _, session := range phoneSessions {
		total += job.Steps[job.index(session.first)].TimeoutMinutes + job.Steps[job.index(session.again)].TimeoutMinutes
	}
	// The memory run and the one that runs it again are two steps of their own; they are written as 2 * N where they are given the same.
	first, again := job.Steps[job.index("emulator")].TimeoutMinutes, job.Steps[job.index("emulator-again")].TimeoutMinutes
	memory := fmt.Sprintf("%d + %d", first, again)
	if first == again {
		memory = fmt.Sprintf("2 * %d", first)
	}
	total += phoneSetupMinutes + first + again + phoneTailMinutes
	return total, fmt.Sprintf("%d + %s + 2 * %d + 2 * %d + %d = %d", phoneSetupMinutes, memory, scan, plan, phoneTailMinutes, total)
}

// TestTheStepThatInstallsTheEmulatorInstallsTheImageOfEverySessionToo is the check that no session boots an image that the job did not
// install: the plan session and the pictures boot ANDROID_PICTURES_IMAGE_TARGET, the others ANDROID_SYSTEM_IMAGE_TARGET, which are one
// image while versions.env gives them the same value, and the runner of the emulator, which tries once, would download a second one
// inside the session and take its minutes.
func TestTheStepThatInstallsTheEmulatorInstallsTheImageOfEverySessionToo(t *testing.T) {
	job, _ := phoneEmulatorJob(t)
	install := job.named(t, "Install the emulator and its system images").script()
	targets := map[string]bool{}
	for _, step := range job.Steps {
		if target := step.option("target"); strings.HasPrefix(target, "${{ env.") {
			targets[strings.TrimSuffix(strings.TrimPrefix(target, "${{ env."), " }}")] = true
		}
	}
	if len(targets) == 0 {
		t.Fatal("no step of the job emulator has an image to boot: the test reads the target of the steps of the emulator runner")
	}
	for name := range targets {
		if !strings.Contains(install, "$"+name) {
			t.Errorf("the steps boot the image %s, which the step that installs the system images does not: it installs %q", name, install)
		}
	}
}

// TestEveryEmulatorSessionAfterTheFirstStartsWithoutTheOneBeforeIt is the step that comes before each session but the first:
// it stops an emulator that the session before left running (phone-emulator-stop.sh), under the condition of the session
// that it comes before, so that it runs where the session does and reads no output that the session does not.
func TestEveryEmulatorSessionAfterTheFirstStartsWithoutTheOneBeforeIt(t *testing.T) {
	job, _ := phoneEmulatorJob(t)
	sessions := 0
	for i, step := range job.Steps {
		if !strings.Contains(step.Uses, "android-emulator-runner") {
			continue
		}
		sessions++
		if sessions == 1 {
			continue
		}
		before := job.Steps[i-1]
		if !strings.Contains(before.Run, "shared/scripts/phone-emulator-stop.sh") {
			t.Errorf("the step before %q is %q, want it to stop an emulator that the session before left (phone-emulator-stop.sh)", step.Name, before.Name)
		}
		if before.If != step.If {
			t.Errorf("the step that stops the emulator before %q has the condition %q, want that of the session, %q", step.Name, before.If, step.If)
		}
	}
	if sessions < 6 {
		t.Errorf("the job has %d sessions of the emulator, fewer than it had when this test was written: has the way to tell one changed?", sessions)
	}
}

// TestThePhoneJobHoldsItsWorstCase is the time of the job: where the emulator of the memory run breaks and the run is run again, and so
// do the emulators of both sessions of the flows, each of them takes what its step is held to, and the job takes all of it. A job with
// less time than that is stopped in the middle of the last run that it was waiting for.
func TestThePhoneJobHoldsItsWorstCase(t *testing.T) {
	job, text := phoneEmulatorJob(t)
	total, parts := phoneWorstCase(job)
	if job.TimeoutMinutes < total {
		t.Errorf("the job emulator is given %d minutes, and %s in the worst case: raise its timeout-minutes, and write the sum in the comment above it", job.TimeoutMinutes, parts)
	}
	// The arithmetic is in the comment of the job, with the numbers of the file: a step that is given more time without the comment
	// saying so is a sum that nobody reads.
	if want := fmt.Sprintf("%s, and the job has %d", parts, job.TimeoutMinutes); !strings.Contains(text, want) {
		t.Errorf("the comment above the timeout of the job does not say %q: write the sum of the timeouts of phone.yml there", want)
	}
	// Only the memory run and the sessions are held to a timeout of their own; the setup and the steps after are counted by what they
	// are allowed, which the steps of the job do not say, so a step that is held to one more is not in the sum. A memory run that
	// has no timeout is a step that keeps the job until the job ends when its emulator stops answering, so it is found here too.
	counted := []string{"emulator", "emulator-again", "flows-scan", "flows-scan-again", "flows-plan", "flows-plan-again"}
	for _, id := range counted[:2] {
		if job.step(t, id).TimeoutMinutes <= 0 {
			t.Errorf("the step %q has no timeout-minutes: an emulator that stops answering after its boot would keep it until the job ends, and the sessions after it would never start", id)
		}
	}
	for _, step := range job.Steps {
		if step.TimeoutMinutes > 0 && !slices.Contains(counted, step.ID) {
			t.Errorf("the step %q is held to %d minutes, and the sum of the job does not count it: add it to the sum of TestThePhoneJobHoldsItsWorstCase", step.Name, step.TimeoutMinutes)
		}
	}
}

// TestTheCheckOfTheTimeOfThePhoneJobFindsAJobThatIsGivenTooLittle is the check on a job whose sessions are given more than it is.
func TestTheCheckOfTheTimeOfThePhoneJobFindsAJobThatIsGivenTooLittle(t *testing.T) {
	job, _ := phoneEmulatorJob(t)
	total, _ := phoneWorstCase(job)
	if job.TimeoutMinutes < total {
		t.Fatalf("the job emulator is given %d minutes, and %d in the worst case", job.TimeoutMinutes, total)
	}
	more := job.clone()
	i := more.index("flows-plan-again")
	more.Steps[i].TimeoutMinutes += job.TimeoutMinutes
	if got, _ := phoneWorstCase(more); got <= more.TimeoutMinutes {
		t.Errorf("a plan session that is given %d minutes more is still held by a job of %d minutes (%d in the worst case)", job.TimeoutMinutes, more.TimeoutMinutes, got)
	}
}

func TestTheStepThatSaysHowAnEmulatorEndedRunsWhenASessionSaidItsEmulatorBroke(t *testing.T) {
	job, _ := phoneEmulatorJob(t)
	step := job.named(t, "Say how an emulator ended")
	// A session whose emulator broke runs again, and its step ends well: failure() does not see it, its output does.
	for _, want := range []string{"failure()", "steps.emulator.outputs.measure-again == 'true'", "steps.flows-scan.outputs.measure-again == 'true'", "steps.flows-plan.outputs.measure-again == 'true'"} {
		if !strings.Contains(step.If, want) {
			t.Errorf("the condition of the step that says how an emulator ended is %q, want it to have %q", step.If, want)
		}
	}
	// The last core dump with its details, and the crash database of the emulator, which goes to the evidence only where it is small.
	for _, want := range []string{"coredumpctl list --no-pager", "coredumpctl info --no-pager -1", "emu-crash-", "20480", "tar -czf", "$RUNNER_TEMP/evidence", "find \"$crashes\" -ls"} {
		if !strings.Contains(step.Run, want) {
			t.Errorf("the step that says how an emulator ended does not run %q:\n%s", want, step.Run)
		}
	}
}

func TestTheEvidenceStepKeepsTheFilesOfBothAttemptsOfBothSessions(t *testing.T) {
	job, _ := phoneEmulatorJob(t)
	step := job.named(t, "Keep the evidence of the paired session")
	if !strings.Contains(step.Run, "for session in flows-scan flows-scan-again flows-plan flows-plan-again; do") {
		t.Errorf("the evidence step does not go through the four attempts of the sessions:\n%s", step.Run)
	}
	// Each attempt has names of its own, so that the second takes nothing of the first's place.
	for _, want := range []string{"shots-of-the-$session", "$session-measure-apk.log", "desktop-$session.log", "$session-results.tsv", "$session-broke.txt"} {
		if !strings.Contains(step.Run, want) {
			t.Errorf("the evidence step does not keep %q of each attempt:\n%s", want, step.Run)
		}
	}
	// And the computers of the attempts are the ones whose server the step before it looks at, newest first.
	look := job.named(t, "Look at the server of the desktop application")
	if !strings.Contains(look.Run, "for candidate in official flows-plan-again flows-plan flows-scan-again flows-scan pictures profiles; do") {
		t.Errorf("the step that looks at the server does not go through the computers of the sessions, the last started first:\n%s", look.Run)
	}
}
