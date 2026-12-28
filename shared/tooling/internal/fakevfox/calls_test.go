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

package fakevfox

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The fake keeps no state, so the file of its log is how a scenario sees what the application asked it to change: each
// invocation leaves a line with the folder it ran in and its arguments, in the order that they were made.
func TestRunCommandRecordsItsInvocationsWhenAsked(t *testing.T) {
	dir := t.TempDir()
	fixtureEnv(t, dir)
	t.Setenv("__VFOX_SHELL", "bash")
	log := filepath.Join(t.TempDir(), "calls.log")
	t.Setenv(LogVariable, log)

	project := t.TempDir()
	t.Chdir(project)
	var out, errOut strings.Builder
	for _, args := range [][]string{{"use", "--project", "nodejs@22.21.0"}, {"unuse", "--project", "maven"}, {"use", "--project", "nodejs@24.11.1"}} {
		if code := runCommand(args, &out, &errOut); code != 0 {
			t.Fatalf("%v exit code = %d, want 0 (%s)", args, code, out.String())
		}
	}

	calls, err := ReadCalls(log)
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 3 {
		t.Fatalf("the log has %d calls, want 3: %+v", len(calls), calls)
	}
	if !calls[0].Is("use", "--project", "nodejs@22.21.0") || calls[1].Is("use") || !calls[1].Is("unuse", "--project") || !calls[2].Is("use", "--project", "nodejs@24.11.1") {
		t.Errorf("the calls are not in the order that they were made: %+v", calls)
	}
	for _, call := range calls {
		if got, err := filepath.EvalSymlinks(call.Dir); err != nil || got != evalOrSelf(t, project) {
			t.Errorf("%v ran in %q (%v), want the folder of the project %q", call.Args, call.Dir, err, project)
		}
	}
	if calls[0].Is("use", "--global") || calls[0].Is("use", "--project", "nodejs@24.11.1") || calls[0].Is("use", "--project", "nodejs@22.21.0", "more") {
		t.Errorf("Is takes a call that has other arguments: %+v", calls[0])
	}
	if !slices.Equal(calls[1].Args, []string{"unuse", "--project", "maven"}) {
		t.Errorf("the arguments are %v", calls[1].Args)
	}
}

func evalOrSelf(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

// Without the variable the fake writes nothing, and a log that is not there holds no call.
func TestRunCommandRecordsNothingUnlessAsked(t *testing.T) {
	dir := t.TempDir()
	fixtureEnv(t, dir)
	t.Setenv(LogVariable, "")
	var out, errOut strings.Builder
	if code := runCommand([]string{"--version"}, &out, &errOut); code != 0 {
		t.Fatalf("--version exit code = %d, want 0", code)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Errorf("the fake wrote files of its own: %v %v", entries, err)
	}
	calls, err := ReadCalls(filepath.Join(t.TempDir(), "none.log"))
	if err != nil || len(calls) != 0 {
		t.Errorf("a log that is not there holds %+v (%v), want no call", calls, err)
	}
}

func TestReadCallsRefusesALineThatIsNoCall(t *testing.T) {
	log := filepath.Join(t.TempDir(), "calls.log")
	if err := os.WriteFile(log, []byte(`{"dir":"/","args":["list"]}`+"\nnot json\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	calls, err := ReadCalls(log)
	if err == nil || len(calls) != 1 || !calls[0].Is("list") {
		t.Fatalf("ReadCalls = %+v, %v, want the first call and the failure of the second line", calls, err)
	}
}
