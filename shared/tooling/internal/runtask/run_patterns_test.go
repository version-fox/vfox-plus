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
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// `go test -run PATTERN` that selects no test passes: it says "[no tests to run]" and exits with 0. The steps of CI that run the tests
// that a pattern names (the allocations of the motion, the budgets of the frames of the pictures) hold them by their names, so that
// a rename that the pattern does not match, or a test that moves to a package that the step does not run, takes the test out of the
// step without a word: the step goes on being green, and the check that it was written for is gone. The tests below read the pattern
// from the step or the script, and the names of the tests from the files of the packages, as go test reads them on the runner (Linux
// on amd64, with no tags), and fail where the pattern selects fewer tests than it did when it was written down.

// isTestName reports whether go test takes the name of a function for a test: it begins with Test, which a lower-case letter does not
// follow (Testing is not one), and it is not TestMain, which runs the tests and is none of them.
func isTestName(name string) bool {
	rest, ok := strings.CutPrefix(name, "Test")
	if !ok || name == "TestMain" {
		return false
	}
	first, _ := utf8.DecodeRuneInString(rest)
	return rest == "" || !unicode.IsLower(first)
}

// runnerContext is the build context of a runner of CI that runs the unit tests: Linux on amd64, with cgo and no tags.
func runnerContext() build.Context {
	runner := build.Default
	runner.GOOS, runner.GOARCH, runner.CgoEnabled, runner.BuildTags, runner.ToolTags = "linux", "amd64", true, nil, nil
	return runner
}

// testNamesOf reads the names of the tests that go test runs in the package of the directory on the runners of CI: those of the files
// of its tests that the constraints of the build let in on Linux on amd64 with no tags (a file for another system, or for the tag e2e,
// has tests that no step runs), in the package itself and in its external test package.
func testNamesOf(t *testing.T, directory string) []string {
	t.Helper()
	runner := runnerContext()
	found, err := runner.ImportDir(directory, 0)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, file := range slices.Concat(found.TestGoFiles, found.XTestGoFiles) {
		parsed, err := parser.ParseFile(token.NewFileSet(), filepath.Join(directory, file), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, declaration := range parsed.Decls {
			if function, ok := declaration.(*ast.FuncDecl); ok && function.Recv == nil && isTestName(function.Name.Name) {
				names = append(names, function.Name.Name)
			}
		}
	}
	slices.Sort(names)
	return names
}

// selectedBy gives the names that the pattern of -run selects, as go test selects them: the pattern is a regular expression that
// matches anywhere in the name. A pattern with a slash selects subtests as well, which are no names that this test reads.
func selectedBy(pattern string, names []string) ([]string, error) {
	if strings.Contains(pattern, "/") {
		return nil, fmt.Errorf("the pattern %q has a slash, which splits it into the patterns of the tests and of their subtests: "+
			"this test reads the names of the tests only", pattern)
	}
	expression, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf("the pattern %q is no regular expression: %v", pattern, err)
	}
	var selected []string
	for _, name := range names {
		if expression.MatchString(name) {
			selected = append(selected, name)
		}
	}
	return selected, nil
}

// shortfall says what is wrong where the pattern selects fewer of the tests of a package than the floor, which is how many it selected
// when it was written down, and "" where it selects as many or more: a test that is added to the package, and that the pattern selects,
// needs nothing here.
func shortfall(pkg string, names []string, pattern string, floor int) (string, error) {
	selected, err := selectedBy(pattern, names)
	if err != nil {
		return "", err
	}
	if len(selected) >= floor {
		return "", nil
	}
	which := "none"
	if len(selected) > 0 {
		which = strings.Join(selected, ", ")
	}
	return fmt.Sprintf("the pattern %q selects %d tests of %s, and selected %d: %s. A test that was renamed so that the pattern does not match it, "+
		"moved to a package that the step does not run, or deleted, runs nowhere now, and the step passes all the same: give it a name that the "+
		"pattern matches, or, if it is gone on purpose, lower the number in this test", pattern, len(selected), pkg, floor, which), nil
}

// booleanFlags are the flags of go test that the steps give without a value, which the reader of their words tells from the flags that
// take the next word as theirs, which it would read as a package.
var booleanFlags = map[string]bool{"-v": true, "-race": true, "-short": true, "-failfast": true}

// goTestArguments reads the words of a go test command: the packages that it runs, by their paths below its directory, and the
// pattern of -run.
func goTestArguments(argv []string) (packages []string, pattern string, err error) {
	if len(argv) < 2 || argv[0] != "go" || argv[1] != "test" {
		return nil, "", fmt.Errorf("%q is no go test command", strings.Join(argv, " "))
	}
	for _, word := range argv {
		if strings.Contains(word, unknownValue) {
			return nil, "", fmt.Errorf("a word of %q is a value that the reader of the scripts does not know", strings.Join(argv, " "))
		}
	}
	haveRun := false
	words := argv[2:]
	for i := 0; i < len(words); i++ {
		word := words[i]
		switch {
		case word == "-run":
			if i++; i == len(words) {
				return nil, "", fmt.Errorf("-run has no pattern in %q", strings.Join(argv, " "))
			}
			pattern, haveRun = words[i], true
		case strings.HasPrefix(word, "-run="):
			pattern, haveRun = strings.TrimPrefix(word, "-run="), true
		case strings.HasPrefix(word, "-") && (strings.Contains(word, "=") || booleanFlags[word]):
			// A flag that has its value in its word, or none.
		case strings.HasPrefix(word, "-"):
			return nil, "", fmt.Errorf("%s may take the next word as its value, which this test would read as a package: give the value after =, or add the "+
				"flag to booleanFlags", word)
		case strings.HasPrefix(word, "./") && !strings.Contains(word, "..."):
			packages = append(packages, path.Clean(word))
		default:
			return nil, "", fmt.Errorf("%q is no package that this test reads (a path below the directory of the step, as ./ui)", word)
		}
	}
	if !haveRun {
		return nil, "", fmt.Errorf("%q has no -run, which is what this test reads", strings.Join(argv, " "))
	}
	if len(packages) == 0 {
		return nil, "", fmt.Errorf("%q names no package", strings.Join(argv, " "))
	}
	return packages, pattern, nil
}

// workflowStep reads the step of a workflow of the repository by its name, which one step bears.
func workflowStep(t *testing.T, workflow, name string) ciStep {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repositoryRoot, ".github", "workflows", workflow))
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		Jobs map[string]struct {
			Steps []ciStep `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("%s: %v", workflow, err)
	}
	var found []ciStep
	for _, job := range parsed.Jobs {
		for _, step := range job.Steps {
			if step.Name == name {
				found = append(found, step)
			}
		}
	}
	if len(found) != 1 {
		t.Fatalf("%s has %d steps called %q, and this test reads one: if it was renamed, rename it here, and the test of its pattern with it", workflow, len(found), name)
	}
	return found[0]
}

// allocationFloors is how many tests the pattern of the step that holds the motion to what a frame allocates selects in each package
// that the step runs, by its path below mygo, as the tests were when the step was written: the pulse of a row, the calm mark, the awake
// tiles and the pages of the plugins, the plan, the clip of a fill and the parts of a task, the controls and the clock of the kit.
var allocationFloors = map[string]int{"ui": 5, "ui/pages": 2, "ui/kit": 6}

// The step of the job screens that holds the motion to what a frame allocates runs the tests by a pattern of their names, since they skip
// under the race detector, which the job unit runs the packages with: it is the only job that runs them. A test that the pattern stops
// selecting is not run by CI at all.
func TestTheStepThatHoldsTheMotionToWhatAFrameAllocatesSelectsTheTestsItWasWrittenFor(t *testing.T) {
	const workflow, name = "mygo.yml", "Hold the motion to what a frame allocates"
	step := workflowStep(t, workflow, name)
	reader := &scriptReader{dir: ".", vars: map[string]string{}, evaluate: func(scriptCommand) (string, bool) { return "", false }}
	if err := reader.read(step.Run); err != nil {
		t.Fatalf("%s, step %q: %v", workflow, name, err)
	}
	if len(reader.commands) != 1 {
		t.Fatalf("%s, step %q runs %d commands, and this test reads one go test: update it", workflow, name, len(reader.commands))
	}
	packages, pattern, err := goTestArguments(reader.commands[0].argv)
	if err != nil {
		t.Fatalf("%s, step %q: %v", workflow, name, err)
	}
	for _, pkg := range packages {
		floor, ok := allocationFloors[pkg]
		if !ok {
			t.Errorf("the step %q runs %s, which allocationFloors does not know: say how many tests of it the pattern selects", name, pkg)
			continue
		}
		directory := filepath.Join(repositoryRoot, filepath.FromSlash(step.WorkingDirectory), filepath.FromSlash(pkg))
		problem, err := shortfall(pkg, testNamesOf(t, directory), pattern, floor)
		if err != nil {
			t.Fatalf("%s, step %q: %v", workflow, name, err)
		}
		if problem != "" {
			t.Errorf("%s, step %q: %s", workflow, name, problem)
		}
	}
	for pkg := range allocationFloors {
		if !slices.Contains(packages, pkg) {
			t.Errorf("the step %q does not run %s any more, and allocationFloors holds it to tests that the step does not run: take it off, or put it back", name, pkg)
		}
	}
}

// The patterns that the script of the unit tests builds from its list are read as the script writes them, which is the only form that
// these tests know.
var (
	timedPattern = regexp.MustCompile(`(?m)^pattern="\^\(\$\(IFS='\|'; echo "\$\{timed\[\*\]\}"\)\)\\\$"$`)
	// timedRun is the line of the third run: its flags before -run, and the packages that it runs after the pattern, each of them as
	// "$module/PATH" and followed by a space, which timedPackage then reads one by one.
	timedRun     = regexp.MustCompile(`(?m)^go test ([^\n]*) -run "\$pattern" ((?:"\$module/[A-Za-z0-9_/]+" )+)\|\| status=1$`)
	timedPackage = regexp.MustCompile(`"\$module/([A-Za-z0-9_/]+)"`)
)

// thirdRunOf reads the third run of test-mygo.sh, the one that runs the list timed without the counters of the coverage: the pattern that
// the script builds from the list, which the script joins with a bar between ^( and )$, and the packages that it runs it on, below mygo.
// It runs them one at a time (-p=1): a package that ran beside another would be timed with the tests of the other on the same cores, which
// is a load that no budget stretches for. It does not take them from the cache of the test results (-count=1): the time of an earlier run,
// which CI restores with the cache of the build, would be replayed as (cached) and measure nothing.
func thirdRunOf(script string, listed []string) (pattern string, packages []string, err error) {
	if len(timedPattern.FindAllString(script, -1)) != 1 {
		return "", nil, fmt.Errorf("it does not build the pattern of the third run as a line `pattern=\"^($(IFS='|'; echo \"${timed[*]}\"))\\$\"`, " +
			"which is how this test reads it: update the test with the script")
	}
	runs := timedRun.FindAllStringSubmatch(script, -1)
	if len(runs) != 1 {
		return "", nil, fmt.Errorf("it has %d lines `go test … -run \"$pattern\" \"$module/PACKAGE\" … || status=1`, and the third run is one: update this test with the script", len(runs))
	}
	if !slices.Contains(strings.Fields(runs[0][1]), "-p=1") {
		return "", nil, fmt.Errorf("the third run does not run the packages one at a time, by the flag -p=1 (before -run, as this test reads it): "+
			"the tests of one package would be timed with those of another on the same cores; its flags are %q", runs[0][1])
	}
	if !slices.Contains(strings.Fields(runs[0][1]), "-count=1") {
		return "", nil, fmt.Errorf("the third run may be answered from the cache of the test results, which would replay the times of an earlier run "+
			"as (cached) and measure nothing: it takes the flag -count=1 (before -run, as this test reads it); its flags are %q", runs[0][1])
	}
	for _, match := range timedPackage.FindAllStringSubmatch(runs[0][2], -1) {
		packages = append(packages, match[1])
	}
	return "^(" + strings.Join(listed, "|") + ")$", packages, nil
}

// The third run of test-mygo.sh runs the tests of the list timed by a pattern that it builds from the list. A pattern that the
// bash does not build as the list says (another separator, a name that is no test any more) runs fewer tests than the list names, or
// none: go test says "[no tests to run]", passes, and the budgets of the frames are held to nothing, which is what the run is for. Each
// package that it runs has some of them, and the packages have them all between them.
func TestTheThirdRunOfTheUnitTestsSelectsEveryTestOfItsList(t *testing.T) {
	script, err := os.ReadFile(filepath.Join(repositoryRoot, "shared", "scripts", "test-mygo.sh"))
	if err != nil {
		t.Fatal(err)
	}
	listed := timedInTheScript(t)
	pattern, packages, err := thirdRunOf(string(script), listed)
	if err != nil {
		t.Fatalf("test-mygo.sh: %v", err)
	}
	var selected []string
	for _, pkg := range packages {
		names, err := selectedBy(pattern, testNamesOf(t, filepath.Join(repositoryRoot, "mygo", filepath.FromSlash(pkg))))
		if err != nil {
			t.Fatal(err)
		}
		if len(names) == 0 {
			t.Errorf("the third run of test-mygo.sh runs %s with the pattern %q, which selects no test of it: it runs nothing there, and the package has no business in the run", pkg, pattern)
		}
		selected = append(selected, names...)
	}
	for _, name := range listed {
		if !slices.Contains(selected, name) {
			t.Errorf("the third run of test-mygo.sh runs %s with the pattern %q, which does not select %s, a name on the list timed: it is no test of the packages", packages, pattern, name)
		}
	}
}

// The reading of the names of the tests finds the tests that go test runs on a runner of Linux, and no other function.
func TestTheNamesOfTheTestsOfAPackageAreThoseThatGoTestRunsOnLinux(t *testing.T) {
	directory := t.TempDir()
	for file, source := range map[string]string{
		"lib.go": "package x\n\nfunc TestNotATestOfThePackage() {}\n",
		"a_test.go": `package x

import "testing"

type suite struct{}

func TestOne(t *testing.T)                       {}
func TestTwoAllocatesNothing(t *testing.T)       {}
func Testing(t *testing.T)                       {}
func TestMain(m *testing.M)                      {}
func (suite) TestAMethodAllocatesNothing(t *testing.T) {}
func helperAllocatesNothing(t *testing.T)        {}
`,
		"b_test.go":         "package x_test\n\nimport \"testing\"\n\nfunc TestAnExternalOneAllocatesNothing(t *testing.T) {}\n",
		"c_linux_test.go":   "package x\n\nimport \"testing\"\n\nfunc TestOfLinuxAllocatesNothing(t *testing.T) {}\n",
		"d_windows_test.go": "package x\n\nimport \"testing\"\n\nfunc TestOfWindowsAllocatesNothing(t *testing.T) {}\n",
		"e_test.go":         "//go:build e2e\n\npackage x\n\nimport \"testing\"\n\nfunc TestOfTheTagE2EAllocatesNothing(t *testing.T) {}\n",
		"f_test.go":         "//go:build !race\n\npackage x\n\nimport \"testing\"\n\nfunc TestOfNoRaceAllocatesNothing(t *testing.T) {}\n",
		"g_test.go":         "//go:build race\n\npackage x\n\nimport \"testing\"\n\nfunc TestOfRaceAllocatesNothing(t *testing.T) {}\n",
	} {
		if err := os.WriteFile(filepath.Join(directory, file), []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got := testNamesOf(t, directory)
	want := []string{"TestAnExternalOneAllocatesNothing", "TestOfLinuxAllocatesNothing", "TestOfNoRaceAllocatesNothing", "TestOne", "TestTwoAllocatesNothing"}
	if !slices.Equal(got, want) {
		t.Errorf("the tests that the reading found are %v, want %v: the tests of files for another system or for a tag that no step sets, "+
			"of the methods and of the functions that go test does not take for tests are no tests of the step", got, want)
	}
}

// A pattern that selects fewer tests than it did is reported, whichever way a test leaves it, and a test that is added is not.
func TestAPatternThatSelectsFewerTestsThanItDidIsReported(t *testing.T) {
	const pattern = `Allocate(s)?Nothing|KeepsNoBreath`
	today := []string{
		"TestAnAwakeTileOfAProjectAllocatesNothingPerFrameOfItsOwn",
		"TestTheCalmMarkAllocatesNothingPerFrameOfItsOwn",
		"TestTheMotionOfThePlanAllocatesNothingOfItsOwnInAFrame",
		"TestThePartsOfATaskAllocateNothingOfTheirOwnInAFrame",
		"TestAControlThatNothingTouchedKeepsNoBreath",
		"TestTheFramesOfTheOverviewAreWithinTheBudgets",
	}
	renamed := func(from, to string) []string {
		return slices.Replace(slices.Clone(today), slices.Index(today, from), slices.Index(today, from)+1, to)
	}
	for _, c := range []struct {
		name  string
		names []string
		floor int
		want  string // What the report says, or "" for none.
	}{
		{"as many as before", today, 5, ""},
		{"a test added", append(slices.Clone(today), "TestTheClockAllocatesNothing"), 5, ""},
		{"a test that the pattern does not select leaves", today[:5], 5, ""},
		{"renamed so that the pattern does not match", renamed("TestTheCalmMarkAllocatesNothingPerFrameOfItsOwn", "TestTheCalmMarkCostsNothingPerFrameOfItsOwn"), 5,
			"selects 4 tests of ui, and selected 5"},
		{"renamed to another word of the pattern", renamed("TestAControlThatNothingTouchedKeepsNoBreath", "TestAControlThatNothingTouchedAllocatesNothing"), 5, ""},
		{"deleted", slices.Delete(slices.Clone(today), 0, 1), 5, "selects 4 tests of ui, and selected 5"},
		{"no longer a test of the package", []string{"TestTheFramesOfTheOverviewAreWithinTheBudgets"}, 5, "selects 0 tests of ui, and selected 5: none"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := shortfall("ui", c.names, pattern, c.floor)
			if err != nil {
				t.Fatal(err)
			}
			if c.want == "" && got != "" || c.want != "" && !strings.Contains(got, c.want) {
				t.Errorf("the report is %q, want it to say %q (empty: nothing)", got, c.want)
			}
		})
	}
	for _, bad := range []string{`Allocate(s`, `Allocates/Nothing`} {
		if _, err := shortfall("ui", today, bad, 1); err == nil {
			t.Errorf("the pattern %q is no pattern that the reading knows, and it says so", bad)
		}
	}
}

// The words of a go test command are read as the steps write them.
func TestTheWordsOfAGoTestCommandAreReadAsTheStepsWriteThem(t *testing.T) {
	for _, c := range []struct {
		argv     string
		packages []string
		pattern  string
		err      string // What the reading says of a command that it does not read, or "" for none.
	}{
		{"go test ./ui ./ui/pages ./ui/kit -run Allocate(s)?Nothing|KeepsNoBreath -count=1", []string{"ui", "ui/pages", "ui/kit"}, "Allocate(s)?Nothing|KeepsNoBreath", ""},
		{"go test -count=1 -v -run=TestOne ./ui/", []string{"ui"}, "TestOne", ""},
		{"go test -run ^TestOne$ ./ui -race -short", []string{"ui"}, "^TestOne$", ""},
		{"go test ./ui -count=1", nil, "", "has no -run"},
		{"go test -run TestOne -count=1", nil, "", "names no package"},
		{"go test -run", nil, "", "has no pattern"},
		{"go test ./ui -run TestOne -timeout 65m", nil, "", "-timeout may take the next word"},
		{"go test ./... -run TestOne", nil, "", "is no package that this test reads"},
		{"go test ui -run TestOne", nil, "", "is no package that this test reads"},
		{"go vet ./ui -run TestOne", nil, "", "is no go test command"},
		{"go test ./ui -run " + unknownValue, nil, "", "does not know"},
	} {
		t.Run(c.argv, func(t *testing.T) {
			packages, pattern, err := goTestArguments(strings.Fields(c.argv))
			switch {
			case c.err != "" && (err == nil || !strings.Contains(err.Error(), c.err)):
				t.Errorf("the reading says %v, want an error that says %q", err, c.err)
			case c.err == "" && err != nil:
				t.Errorf("the reading says %v, want the packages %v and the pattern %q", err, c.packages, c.pattern)
			case c.err == "" && (!slices.Equal(packages, c.packages) || pattern != c.pattern):
				t.Errorf("the reading finds the packages %v and the pattern %q, want %v and %q", packages, pattern, c.packages, c.pattern)
			}
		})
	}
}

// The third run is read from the script as it is written, and a script that is written otherwise is not read as if it were.
func TestTheThirdRunIsReadFromTheScriptAsItIsWritten(t *testing.T) {
	const pattern = `pattern="^($(IFS='|'; echo "${timed[*]}"))\$"`
	const run = `go test -count=1 -timeout 30m -p=1 "$@" -run "$pattern" "$module/ui" "$module/ui/picture" || status=1`
	listed := []string{"TestOne", "TestTwo"}
	script := func(lines ...string) string {
		return "timed=(\n  TestOne\n  TestTwo\n)\n" + strings.Join(lines, "\n") + "\n"
	}
	got, packages, err := thirdRunOf(script(pattern, run), listed)
	if err != nil || got != "^(TestOne|TestTwo)$" || !slices.Equal(packages, []string{"ui", "ui/picture"}) {
		t.Errorf("the third run is read as the pattern %q on %q, and the error %v, want ^(TestOne|TestTwo)$ on ui and ui/picture", got, packages, err)
	}
	for name, text := range map[string]string{
		"another separator":          script(strings.Replace(pattern, "IFS='|'", "IFS=','", 1), run),
		"a pattern of its own":       script(`pattern="^(TestOne)$"`, run),
		"no pattern":                 script(run),
		"no run of the list":         script(pattern, `go test -count=1 -timeout 30m -p=1 "$@" -run '^$' "$module/ui/picture" || status=1`),
		"an answer from the cache":   script(pattern, strings.Replace(run, " -count=1", "", 1)),
		"no run":                     script(pattern),
		"two runs":                   script(pattern, run, strings.Replace(run, "ui/picture", "ui/pages", 1)),
		"the packages side by side":  script(pattern, strings.Replace(run, " -p=1", "", 1)),
		"another number of programs": script(pattern, strings.Replace(run, "-p=1", "-p=2", 1)),
		"a package of its own":       script(pattern, strings.Replace(run, `"$module/ui/picture"`, "ui/picture", 1)),
	} {
		if got, packages, err := thirdRunOf(text, listed); err == nil {
			t.Errorf("%s: the third run is read as the pattern %q on %q, and no error, where the script is not written as this test reads it", name, got, packages)
		}
	}
}
