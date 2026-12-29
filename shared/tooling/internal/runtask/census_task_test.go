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
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// fakeGoTestEnv makes the test program stand in for `go test -v`: it says what the variable holds, and ends with
// the status that fakeGoTestStatusEnv holds, as the tests of os/exec do.
const (
	fakeGoTestEnv       = "RUNTASK_FAKE_GO_TEST"
	fakeGoTestStatusEnv = "RUNTASK_FAKE_GO_TEST_STATUS"
)

func TestMain(m *testing.M) {
	// The test program stands in for a program that a task starts (TestTheTasksRunWhatTheJobsOfCIRun).
	if standIn() {
		os.Exit(0)
	}
	if text, ok := os.LookupEnv(fakeGoTestEnv); ok {
		fmt.Print(text)
		if os.Getenv(fakeGoTestStatusEnv) == "1" {
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

// useFakeGoTest makes the census start the test program as `go test`, which says output and fails if failing is
// set. It returns the command line that the census gave to go test.
func useFakeGoTest(t *testing.T, output string, failing bool) *[]string {
	t.Helper()
	var arguments []string
	previous := goTest
	t.Cleanup(func() { goTest = previous })
	goTest = func(args ...string) *exec.Cmd {
		arguments = args
		cmd := exec.Command(os.Args[0]) //nolint:gosec // the test starts itself
		cmd.Env = append(os.Environ(), fakeGoTestEnv+"="+output)
		if failing {
			cmd.Env = append(cmd.Env, fakeGoTestStatusEnv+"=1")
		}
		return cmd
	}
	return &arguments
}

// A pattern that matches no test passes in `go test`, and a group that draws no screen has not taken the census: the task
// fails then, as the jobs of mygo.yml do (they look for a line `=== RUN .*/` in the output of -v). Before, the sandbox ran go test without
// -v and looked at nothing, so that renaming TestTheScreensAreWithinTheBudgets left `vfxtool sandbox census census` and `sandbox all` green
// with not one screen drawn.
func TestTheCensusOfAGroupFailsWhenItDrawsNoScreen(t *testing.T) {
	const drew = "=== RUN   TestTheScreensAreWithinTheBudgets\n=== RUN   TestTheScreensAreWithinTheBudgets/home.wide-115\n" +
		"--- PASS: TestTheScreensAreWithinTheBudgets/home.wide-115 (0.01s)\n--- PASS: TestTheScreensAreWithinTheBudgets (0.01s)\nPASS\nok  \tgithub.com/version-fox/vfox-plus/mygo/ui\t12.3s\n"
	for _, c := range []struct {
		name    string
		output  string
		failing bool
		want    string // What the error says, "" for a census that passes.
	}{
		{"a screen is drawn", drew, false, ""},
		{"no test matches", "testing: warning: no tests to run\nPASS\nok  \tgithub.com/version-fox/vfox-plus/mygo/ui\t0.013s [no tests to run]\n", false, "runs no screen"},
		{"no output", "", false, "runs no screen"},
		{"a test and no subtest of it", "=== RUN   TestTheScreensAreWithinTheBudgets\n--- PASS: TestTheScreensAreWithinTheBudgets (0.00s)\nPASS\nok  \tgithub.com/version-fox/vfox-plus/mygo/ui\t0.1s\n", false, "runs no screen"},
		{"a slash that is not a subtest", "ok  \tgithub.com/version-fox/vfox-plus/mygo/ui\t0.013s [no tests to run]\n    --- PASS: x/y\n", false, "runs no screen"},
		{"a census that fails is that, and nothing else", drew + "FAIL\n", true, "exit status 1"},
	} {
		for _, group := range CensusGroups {
			arguments := useFakeGoTest(t, c.output, c.failing)
			var said bytes.Buffer
			err := census(&said, t.TempDir(), group)
			if said.String() != c.output {
				t.Errorf("%s, %s: go test said %q, and the person was told %q", c.name, group, c.output, said.String())
			}
			switch {
			case c.want == "" && err != nil:
				t.Errorf("%s, %s: %v", c.name, group, err)
			case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
				t.Errorf("%s, %s: err = %v, want %q", c.name, group, err, c.want)
			}
			if c.want == "runs no screen" && err != nil && !strings.Contains(err.Error(), censusTests[group]) {
				t.Errorf("%s, %s: %v does not say the pattern of the group", c.name, group, err)
			}
			// The census is the one of the group, as the job of mygo.yml takes it: with -v, which is what shows a screen.
			line := strings.Join(*arguments, " ")
			for _, want := range []string{"VFOX_PLUS_CENSUS_SWEEP=1", "go test ./ui", "-count=1", "-v"} {
				if !strings.Contains(line, want) {
					t.Errorf("%s, %s: go test is started as %q, want %q in it", c.name, group, line, want)
				}
			}
			if i := slices.Index(*arguments, "-run"); i < 0 || i+1 >= len(*arguments) || (*arguments)[i+1] != censusTests[group] {
				t.Errorf("%s, %s: go test is started as %q, want -run %q", c.name, group, line, censusTests[group])
			}
		}
	}
}

// The output of go test goes on to the person, whole, and the line of a screen is found where the writes cut it.
func TestTheCensusPassesOnWhatGoTestSaysAndFindsTheLineOfAScreen(t *testing.T) {
	for _, c := range []struct {
		name   string
		writes []string
		want   bool
	}{
		{"a subtest in a write", []string{"=== RUN   TestA\n=== RUN   TestA/b\n"}, true},
		{"a line cut in two", []string{"=== RUN   TestA", "/b\n"}, true},
		{"a line cut in the word", []string{"=== R", "UN   Te", "stA/b\n"}, true},
		{"the line without its end", []string{"=== RUN   TestA/b"}, false},
		{"a test", []string{"=== RUN   TestA\n"}, false},
		{"a line of another kind", []string{"    --- PASS: TestA/b (0.00s)\n--- FAIL: TestA/b\n=== PAUSE TestA/b\n"}, false},
		{"a path in the text of a test", []string{"=== RUN   TestA\nthe file is /tmp/x\n"}, false},
		{"nothing", nil, false},
	} {
		var out bytes.Buffer
		watch := &screenWatch{out: &out}
		var all strings.Builder
		for _, write := range c.writes {
			n, err := watch.Write([]byte(write))
			if err != nil || n != len(write) {
				t.Errorf("%s: wrote %d of %d bytes: %v", c.name, n, len(write), err)
			}
			all.WriteString(write)
		}
		if watch.seen != c.want {
			t.Errorf("%s: a screen seen = %t, want %t", c.name, watch.seen, c.want)
		}
		if out.String() != all.String() {
			t.Errorf("%s: passed on %q, want %q", c.name, out.String(), all.String())
		}
	}
}

// A failure of go test is the failure of the census.
func TestTheCensusReportsAGoTestThatDoesNotStart(t *testing.T) {
	goTest = func(args ...string) *exec.Cmd { return exec.Command("this-program-does-not-exist-vfxtool") }
	t.Cleanup(func() { goTest = testerCommand })
	var pathError *exec.Error
	if err := census(io.Discard, t.TempDir(), "census"); !errors.As(err, &pathError) {
		t.Errorf("err = %v", err)
	}
}
