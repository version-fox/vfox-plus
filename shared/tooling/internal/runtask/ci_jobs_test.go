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

package runtask

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/display"
)

// The tasks of the sandbox run the checks, the tests, the builds and the packaging of the jobs of CI, so that a contributor runs
// them without the machine of a runner. They were copied by hand, and went apart from the jobs unnoticed. The test below runs each
// task with a stand-in for every program that it starts, which writes down what it was asked to run, reads the scripts of the
// jobs that the tasks mirror, and compares the two: a command that one side runs and the other does not fails it, but where the
// lists below say why the sandbox cannot run it, or why CI does not.

// recordFlag is the first argument with which the test program stands in for a program that a task starts: it writes the
// directory that it runs in and its arguments, as a line of JSON, to the file that follows, and says what the task reads of the
// program, which is nothing but for two of them.
const recordFlag = "-runtask-record"

// recordedCommand is a command that a task started.
type recordedCommand struct {
	Dir  string   `json:"dir"`
	Argv []string `json:"argv"`
}

// appendRecord writes a command that a task started to the record.
func appendRecord(file string, command recordedCommand) error {
	line, err := json.Marshal(command)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// standIn is the program that stands in for one that a task starts, when the test program is started as one. It reports whether
// it was.
func standIn() bool {
	if len(os.Args) < 3 || os.Args[1] != recordFlag {
		return false
	}
	dir, err := os.Getwd()
	if err == nil {
		err = appendRecord(os.Args[2], recordedCommand{Dir: dir, Argv: os.Args[3:]})
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	argv := os.Args[3:]
	switch {
	case slices.Contains(argv, "go") && slices.Contains(argv, "test") && slices.Contains(argv, "./ui") && slices.Contains(argv, "-v"):
		// The census looks for the line of a screen in what go test -v says.
		fmt.Println("=== RUN   TestTheScreensAreWithinTheBudgets/home.wide-115")
	case slices.Contains(argv, "dpkg-deb") && argv[len(argv)-1] == "Architecture":
		// The package asks dpkg-deb for the architecture of the package for arm64.
		fmt.Println("arm64")
	}
	return true
}

// runRecorded runs a task with stand-ins for its programs, its display and its smoke test, in a copy of the repository and a
// home of tester of its own, and returns what it ran, the directory of the copy and the program of the test, which stands for
// vfxtool.
func runRecorded(t *testing.T, task string) (commands []recordedCommand, work, exe string) {
	t.Helper()
	root := t.TempDir()
	work = filepath.Join(root, "work")
	home := filepath.Join(root, "home")
	record := filepath.Join(root, "record.jsonl")
	version, err := os.ReadFile(filepath.Join(repositoryRoot, "mygo", "VERSION"))
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{filepath.Join(work, "mygo"), filepath.Join(work, "shared", "tooling"), filepath.Join(root, "src"),
		filepath.Join(root, "out"), filepath.Join(root, "tmp"), filepath.Join(home, "dist"), filepath.Join(home, "dist-arm64")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	v := strings.TrimSpace(string(version))
	for path, data := range map[string]string{
		filepath.Join(work, "mygo", "VERSION"):                         string(version),
		filepath.Join(home, "dist", "vfox-plus_"+v+"_amd64.deb"):       "",
		filepath.Join(home, "dist-arm64", "vfox-plus_"+v+"_arm64.deb"): "",
	} {
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, value := range map[string]string{"SRC": filepath.Join(root, "src"), "OUT": filepath.Join(root, "out"), "WORK": work,
		"TMPDIR": filepath.Join(root, "tmp"), "OUT_OWNER": "", "SOURCE_DATE_EPOCH": "1", "DISPLAY": "", "DBUS_SESSION_BUS_ADDRESS": ""} {
		t.Setenv(name, value)
	}
	exe, err = os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	previousCommand, previousDisplay, previousSmokeTest, previousHome := newCommand, startDisplayOn, displaySmokeTest, testerHome
	t.Cleanup(func() {
		newCommand, startDisplayOn, displaySmokeTest, testerHome = previousCommand, previousDisplay, previousSmokeTest, previousHome
	})
	testerHome = home
	newCommand = func(name string, args ...string) *exec.Cmd {
		return exec.Command(os.Args[0], append([]string{recordFlag, record, name}, args...)...) //nolint:gosec // the test starts itself
	}
	startDisplayOn = func(screen string, _ func() ([]byte, error)) (*display.Display, error) {
		return &display.Display{Name: ":99", BusAddress: "unix:path=/nonexistent"}, appendRecord(record, recordedCommand{Argv: []string{"display", screen}})
	}
	// The sandbox smokes the application in its own process, where a job of CI runs vfxtool smoke-test, which does the same.
	displaySmokeTest = func(executable string, options display.Options) error {
		return appendRecord(record, recordedCommand{Argv: []string{exe, "smoke-test", "--log", options.LogPath, executable}})
	}
	said, err := os.Create(filepath.Join(root, "said.txt"))
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = said
	err = Run([]string{task})
	os.Stdout = stdout
	_ = said.Close()
	if err != nil {
		output, _ := os.ReadFile(said.Name())
		t.Fatalf("the task %s with stand-ins for its programs: %v\n%s", task, err, output)
	}
	data, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		var command recordedCommand
		if err := json.Unmarshal([]byte(line), &command); err != nil {
			t.Fatalf("%q: %v", line, err)
		}
		commands = append(commands, command)
	}
	return commands, work, exe
}

// comparedCommand is a command as the two sides are compared: the directory that it runs in, for the programs that work on it,
// the variables that say what it builds for, the program, and its words, in which a location of a runner or of the sandbox,
// which differ by design, is PATH, and what a script computes is VALUE. The options are sorted, with their values.
type comparedCommand string

// dirPrograms are the programs whose directory says what they work on: the module of go, the files of gofmt and golangci-lint,
// the package of npm, and a script that is named by its path.
var dirPrograms = map[string]bool{"go": true, "gofmt": true, "golangci-lint": true, "npm": true, "git": true}

// keptVariables are the variables of the environment of a command that the comparison keeps: they say what it builds for.
var keptVariables = map[string]bool{"GOOS": true, "GOARCH": true, "CGO_ENABLED": true}

// outputs are the names, without a slash, under which a job of CI keeps what it makes in its workspace: the directories of the
// packages, and the files whose suffix says that they are built or written.
var outputs = regexp.MustCompile(`^dist(-[a-z0-9]+)?(/|$)|^mygo/build/|\.(log|out|exe|deb|snap|msix|msixbundle|apk|tar\.gz)$`)

// compared makes the compared form of a command, which runs in dir (from the root of the repository) with the variables of
// assign. root is the root of the repository, as the words of the command name it, and isVfxtool says whether a program is
// vfxtool. A command that runs on a virtual display gives its screen as a command of its own, "display SCREEN".
func compared(dir string, assign, argv []string, root string, isVfxtool func(string) bool) []comparedCommand {
	env := map[string]string{}
	for _, a := range assign {
		name, value, _ := strings.Cut(a, "=")
		env[name] = value
	}
	var facts []comparedCommand
	for len(argv) > 0 {
		switch argv[0] {
		case "env":
			argv = argv[1:]
			for len(argv) > 0 && assignment.MatchString(argv[0]) {
				name, value, _ := strings.Cut(argv[0], "=")
				env[name] = value
				argv = argv[1:]
			}
			continue
		case "runuser":
			if i := slices.Index(argv, "--"); i > 0 {
				argv = argv[i+1:]
				continue
			}
		case "sudo", "exec":
			argv = argv[1:]
			continue
		case "dbus-run-session":
			argv = argv[1:]
			if len(argv) > 0 && argv[0] == "--" {
				argv = argv[1:]
			}
			continue
		case "xvfb-run":
			argv = argv[1:]
			screen := "default"
			for len(argv) > 0 && strings.HasPrefix(argv[0], "-") {
				if (argv[0] == "-s" || argv[0] == "-n") && len(argv) > 1 {
					if fields := strings.Fields(argv[1]); argv[0] == "-s" && len(fields) == 3 && fields[0] == "-screen" {
						screen = fields[2]
					}
					argv = argv[2:]
					continue
				}
				argv = argv[1:]
			}
			facts = append(facts, comparedCommand("display "+screen))
			continue
		}
		break
	}
	if len(argv) == 0 {
		return facts
	}
	program, words := argv[0], argv[1:]
	if program == "go" && len(words) >= 2 && words[0] == "-C" {
		dir = filepath.Join(dir, words[1])
		words = words[2:]
	}
	if program == "go" && dir == filepath.Join("shared", "tooling") && len(words) >= 2 && words[0] == "run" && words[1] == "./cmd/vfxtool" {
		program, words = "vfxtool", words[2:]
	}
	if isVfxtool(program) {
		program = "vfxtool"
	}
	word := func(w string) string {
		if w == root {
			w = "."
		} else if rel, ok := strings.CutPrefix(w, root+"/"); ok {
			w = rel
		}
		switch {
		case strings.Contains(w, unknownValue):
			return "VALUE"
		case strings.HasPrefix(w, "/"), strings.Contains(w, "*"), outputs.MatchString(w):
			return "PATH"
		}
		return w
	}
	var positional, options []string
	for i := 0; i < len(words); i++ {
		w := words[i]
		if !strings.HasPrefix(w, "-") || w == "-" || w == "--" {
			positional = append(positional, word(w))
			continue
		}
		if name, value, ok := strings.Cut(w, "="); ok {
			options = append(options, name+"="+word(value))
			continue
		}
		if i+1 < len(words) && !strings.HasPrefix(words[i+1], "-") {
			value := word(words[i+1])
			if w == "-timeout" {
				// Each machine has the time that its job gives the tests.
				value = "VALUE"
			}
			options = append(options, w+" "+value)
			i++
			continue
		}
		options = append(options, w)
	}
	sort.Strings(options)
	var line []string
	if dirPrograms[program] || strings.HasPrefix(program, "./") || strings.HasPrefix(program, "../") {
		line = append(line, "["+filepath.ToSlash(dir)+"]")
	}
	var kept []string
	for name, value := range env {
		if keptVariables[name] {
			kept = append(kept, name+"="+value)
		}
	}
	sort.Strings(kept)
	line = append(line, kept...)
	line = append(line, program)
	line = append(line, positional...)
	line = append(line, options...)
	return append(facts, comparedCommand(strings.Join(line, " ")))
}

// mirroredJob is a job of a workflow that the tasks of the sandbox mirror, and steps names those of its steps that they mirror,
// all of them when it is nil.
type mirroredJob struct {
	workflow, job string
	steps         []string
}

// mirroredJobs are the jobs of CI that the tasks check, e2e, measure, package and the census of the sandbox run, which
// mygo.yml and repository.yml say.
var mirroredJobs = []mirroredJob{
	{workflow: "mygo.yml", job: "lint"},
	{workflow: "mygo.yml", job: "unit"},
	{workflow: "mygo.yml", job: "build"},
	{workflow: "mygo.yml", job: "windows-builds"},
	{workflow: "mygo.yml", job: "census"},
	{workflow: "repository.yml", job: "lint", steps: []string{"Vet and test vfxtool"}},
}

// mirroringTasks are the tasks that run what the jobs run. The others do what no job does: deps downloads, shell opens a shell,
// screenshots-build builds what the pictures are taken with (see vfxtool sandbox screenshots), and install-test is run by the
// job build of mygo.yml itself, in a clean container, as the sandbox runs it.
func mirroringTasks() []string {
	tasks := []string{"check", "build", "e2e", "measure", "package"}
	for _, group := range CensusGroups {
		tasks = append(tasks, CensusTask(group))
	}
	return tasks
}

// difference is a command that one side runs and the other does not, which the side may run alone, because of why.
type difference struct {
	command *regexp.Regexp
	why     string
}

// onlyCI are the commands of the jobs that the sandbox does not run, and why. A command takes the first reason that matches it,
// so the general ones come last. The options of a command come after its other words, sorted (see compared).
var onlyCI = []difference{
	{regexp.MustCompile(`^\[mygo/web\] npm |^\[\.\] git diff -- mygo/gateway/webapp\.html --exit-code$`),
		"the web interface, which the image of the sandbox has no Node.js for: its page is committed built"},
	{regexp.MustCompile(`^\[mygo\] go test .*-run TestDevelopmentContainersOfDocker `),
		"the real vfox in containers of Docker, which there is none of in a container of the sandbox"},
	{regexp.MustCompile(`^(snap |/snap/bin/snapcraft )`), "the snap, which a container cannot build or install: it has no snapd"},
	{regexp.MustCompile(`^docker run `), "the installation test, which the job runs as the sandbox does: the task install-test in a clean container"},
	{regexp.MustCompile(`^vfxtool build PATH --e2e --goarch (amd64|arm64) --goos windows --root mygo$|` +
		`^\[shared/tooling\] CGO_ENABLED=0 GOARCH=arm64 GOOS=windows go build \./cmd/vfxtool -o PATH$`),
		"the end-to-end builds for Windows, and the vfxtool that runs them, for the jobs on Windows runners"},
	{regexp.MustCompile(`^vfxtool runtask print-(depends|recommends)$`), "the dependencies of the package, which runtask has as constants"},
	{regexp.MustCompile(`osslsigncode|-run \^TestSignWithOsslsigncode\$|TestSignWithOsslsigncode $`),
		"the test of sign-msix with a real osslsigncode, which the image does not have: the tests of vfxtool in check skip it"},
	{regexp.MustCompile(`^\[mygo\] go test \./ui/kit -count=1$`), "the tests of the kit, which are among the unit tests of check"},
	{regexp.MustCompile(`^grep -- PATH PATH -q$`), "the line of a screen in the output of the census, which the task looks for in Go (screenWatch)"},
	{regexp.MustCompile(`^\[shared/tooling\] go build \./cmd/vfxtool -o PATH$`), "the vfxtool that the job runs: the sandbox runs it with go run"},
	{regexp.MustCompile(`^\[\.\] git log --format=%ct -1$`), "the time of the commit, for reproducible packages: the copy of the " +
		"sandbox has no history, and the sandbox gives the tasks SOURCE_DATE_EPOCH"},
	{regexp.MustCompile(`^gh release download |^sha256sum - --check --strict$`), "golangci-lint and vfox, which the image of the sandbox " +
		"has: the job downloads the archives of their releases and checks them against their checksums"},
	{regexp.MustCompile(`^grep mygo/versions\.env |^(echo|tar|mkdir|install|cp|ls|set|tee|uname|test|\[|exit|\.|sw_vers|cmd|tr)( |$)`),
		"the work of the runner: it reads the pinned versions, unpacks the tools that it downloads, makes directories and " +
			"copies files, keeps the output of a step, says what system it is, and reads the version, which the sandbox does in Go"},
}

// onlySandbox are the commands of the tasks that the jobs do not run, and why.
var onlySandbox = []difference{
	{regexp.MustCompile(`^\[shared/tooling\] CGO_ENABLED=0 go build \./cmd/vfxtool -o PATH$`),
		"a static vfxtool for the installation test, in a clean container without Go, where a job of CI mounts the vfxtool that it runs"},
	{regexp.MustCompile(`^(tar|install|cp|chown) `), "the work of the sandbox: it copies the repository, makes the directories of " +
		"tester and gives the results to the host"},
}

// whyOnly says why a command of one side may be missing from the other, or "" when nothing does.
func whyOnly(differences []difference, command comparedCommand, used map[int]bool) string {
	for i, d := range differences {
		if d.command.MatchString(string(command)) {
			used[i] = true
			return d.why
		}
	}
	return ""
}

// ciCommands reads the commands that the mirrored jobs run, by the job that runs them.
func ciCommands(t *testing.T) map[comparedCommand][]string {
	t.Helper()
	readFile := func(path string) (string, error) {
		data, err := os.ReadFile(filepath.Join(repositoryRoot, filepath.FromSlash(path)))
		return string(data), err
	}
	// What the steps substitute that the comparison knows: the version that mygo/VERSION says, and the dependencies that
	// runtask prints.
	evaluate := func(c scriptCommand) (string, bool) {
		switch {
		case slices.Equal(c.argv, []string{"tr", "-d", "[:space:]"}) && c.stdin != "":
			text, err := readFile(filepath.Join(c.dir, c.stdin))
			return strings.Join(strings.Fields(text), ""), err == nil
		case len(c.argv) == 3 && filepath.Base(c.argv[0]) == "vfxtool" && c.argv[1] == "runtask" && c.argv[2] == "print-depends":
			return Depends, true
		case len(c.argv) == 3 && filepath.Base(c.argv[0]) == "vfxtool" && c.argv[1] == "runtask" && c.argv[2] == "print-recommends":
			return Recommends, true
		}
		return "", false
	}
	const root = "/repository"
	commands := map[comparedCommand][]string{}
	for _, mirrored := range mirroredJobs {
		data, err := os.ReadFile(filepath.Join(repositoryRoot, ".github", "workflows", mirrored.workflow))
		if err != nil {
			t.Fatal(err)
		}
		var workflow struct {
			Jobs map[string]struct {
				Strategy struct {
					Matrix yaml.Node `yaml:"matrix"`
				} `yaml:"strategy"`
				Steps []ciStep `yaml:"steps"`
			} `yaml:"jobs"`
		}
		if err := yaml.Unmarshal(data, &workflow); err != nil {
			t.Fatalf("%s: %v", mirrored.workflow, err)
		}
		job, ok := workflow.Jobs[mirrored.job]
		if !ok {
			t.Fatalf("%s has no job %s, which the sandbox mirrors", mirrored.workflow, mirrored.job)
		}
		// The census runs the tests of its group, which the matrix gives each job: the sandbox takes the census of Linux.
		matrices := []map[string]string{{}}
		if mirrored.job == "census" {
			matrices = nil
			for _, entry := range linuxCensus(t) {
				matrices = append(matrices, map[string]string{"TESTS": entry.Run})
			}
		}
		found := map[string]bool{}
		for _, step := range runSteps(t, job.Steps) {
			if step.Run == "" || (mirrored.steps != nil && !slices.Contains(mirrored.steps, step.Name)) {
				continue
			}
			found[step.Name] = true
			dir := filepath.Clean(filepath.FromSlash(step.WorkingDirectory))
			for _, vars := range matrices {
				reader := &scriptReader{dir: dir, evaluate: evaluate, vars: map[string]string{
					"RUNNER_TEMP": "/runner/temp", "GITHUB_WORKSPACE": root, "PWD": filepath.Join(root, dir)}}
				for name, value := range vars {
					reader.vars[name] = value
				}
				if err := reader.read(step.Run); err != nil {
					t.Fatalf("%s, job %s, step %q: %v", mirrored.workflow, mirrored.job, step.Name, err)
				}
				for _, c := range reader.commands {
					for _, command := range compared(c.dir, c.assign, c.argv, root, func(program string) bool {
						return filepath.Base(program) == "vfxtool"
					}) {
						where := mirrored.workflow + " " + mirrored.job + ": " + step.Name
						if !slices.Contains(commands[command], where) {
							commands[command] = append(commands[command], where)
						}
					}
				}
			}
		}
		for _, name := range mirrored.steps {
			if !found[name] {
				t.Errorf("%s, job %s, has no step %q, which the sandbox mirrors", mirrored.workflow, mirrored.job, name)
			}
		}
	}
	return commands
}

// ciStep is a step of a job, or of a composite action of the repository, as the comparison reads it.
type ciStep struct {
	Name             string `yaml:"name"`
	Run              string `yaml:"run"`
	Uses             string `yaml:"uses"`
	WorkingDirectory string `yaml:"working-directory"`
}

// notExpanded are the actions of the repository whose steps the comparison leaves out, and why: the sandbox does what they do
// when it builds its image.
var notExpanded = map[string]string{
	"./.github/actions/install-linux-packages": "the packages of Ubuntu, which the image of the sandbox has",
}

// runSteps returns the steps that steps run: a step that uses an action of the repository (uses: ./.github/actions/NAME) runs
// the steps of the composite action, and of the actions of the repository that those use, as steps of its own name, which the
// lists of mirroredJobs choose by. The steps of a composite action run in the workspace, which their working directory says.
func runSteps(t *testing.T, steps []ciStep) []ciStep {
	t.Helper()
	var run []ciStep
	for _, step := range steps {
		if !strings.HasPrefix(step.Uses, "./") {
			run = append(run, step)
			continue
		}
		if _, ok := notExpanded[step.Uses]; ok {
			continue
		}
		data, err := os.ReadFile(filepath.Join(repositoryRoot, filepath.FromSlash(step.Uses), "action.yml"))
		if err != nil {
			t.Fatalf("the action of the repository %s: %v", step.Uses, err)
		}
		var action struct {
			Runs struct {
				Using string   `yaml:"using"`
				Steps []ciStep `yaml:"steps"`
			} `yaml:"runs"`
		}
		if err := yaml.Unmarshal(data, &action); err != nil {
			t.Fatalf("%s: %v", step.Uses, err)
		}
		if action.Runs.Using != "composite" {
			t.Fatalf("%s is an action of the kind %q, whose steps the comparison cannot read", step.Uses, action.Runs.Using)
		}
		for _, inner := range action.Runs.Steps {
			expanded := []ciStep{inner}
			switch {
			case strings.HasPrefix(inner.Uses, "./"):
				expanded = runSteps(t, expanded)
			case inner.Run != "" && inner.WorkingDirectory != "${{ github.workspace }}":
				t.Fatalf("%s runs %q in %q: say that it runs in ${{ github.workspace }}, where a step of a job runs", step.Uses, inner.Name,
					inner.WorkingDirectory)
			default:
				expanded[0].WorkingDirectory = ""
			}
			for _, e := range expanded {
				e.Name = step.Name
				run = append(run, e)
			}
		}
	}
	return run
}

// linuxCensus are the jobs of the full census on Linux, which the census tasks of the sandbox are.
func linuxCensus(t *testing.T) []censusEntry {
	t.Helper()
	full, _ := readCensusMatrix(t)
	var linux []censusEntry
	for _, entry := range full {
		if strings.HasPrefix(entry.OS, "ubuntu") {
			linux = append(linux, entry)
		}
	}
	if len(linux) != len(CensusGroups) {
		t.Fatalf("the full census has %d jobs on Linux, want one for each group of the sandbox (%v)", len(linux), CensusGroups)
	}
	return linux
}

// sandboxCommands runs the tasks that mirror the jobs, and returns what they run, by the task that runs it.
func sandboxCommands(t *testing.T) map[comparedCommand][]string {
	t.Helper()
	commands := map[comparedCommand][]string{}
	for _, task := range mirroringTasks() {
		recorded, work, exe := runRecorded(t, task)
		for _, c := range recorded {
			dir := "."
			if rel, err := filepath.Rel(work, c.Dir); err == nil && !strings.HasPrefix(rel, "..") && c.Dir != "" {
				dir = rel
			}
			for _, command := range compared(dir, nil, c.Argv, work, func(program string) bool { return program == exe }) {
				if !slices.Contains(commands[command], task) {
					commands[command] = append(commands[command], task)
				}
			}
		}
	}
	return commands
}

// The tasks of the sandbox run what the jobs of CI that they mirror run, and nothing else, but for what the lists above let one
// side run alone, with a reason. A step that a job gains, a scenario, a flag of a build or of a check that changes on one side
// fails here until the other side has it too, or a reason; and a reason that no command needs any more fails as well.
func TestTheTasksRunWhatTheJobsOfCIRun(t *testing.T) {
	ci := ciCommands(t)
	sandbox := sandboxCommands(t)
	usedCI, usedSandbox := map[int]bool{}, map[int]bool{}
	for _, command := range slices.Sorted(maps.Keys(ci)) {
		if _, ok := sandbox[command]; ok {
			continue
		}
		if whyOnly(onlyCI, command, usedCI) == "" {
			t.Errorf("CI runs %q (%s), and the sandbox does not", command, strings.Join(ci[command], "; "))
		}
	}
	for _, command := range slices.Sorted(maps.Keys(sandbox)) {
		if _, ok := ci[command]; ok {
			continue
		}
		if whyOnly(onlySandbox, command, usedSandbox) == "" {
			t.Errorf("the sandbox runs %q (task %s), and CI does not", command, strings.Join(sandbox[command], ", "))
		}
	}
	for i, d := range onlyCI {
		if !usedCI[i] {
			t.Errorf("no command of CI that the sandbox does not run is %s: take the reason %q off onlyCI", d.command, d.why)
		}
	}
	for i, d := range onlySandbox {
		if !usedSandbox[i] {
			t.Errorf("no command of the sandbox that CI does not run is %s: take the reason %q off onlySandbox", d.command, d.why)
		}
	}
	// The comparison compares something: the commands that both sides run.
	shared := 0
	for command := range ci {
		if _, ok := sandbox[command]; ok {
			shared++
		}
	}
	if shared < 20 {
		t.Errorf("the two sides run %d commands alike: the comparison does not read them as it should", shared)
	}
}
