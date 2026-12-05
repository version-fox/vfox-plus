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

package release

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const testRepository = "version-fox/vfox-plus"

// testWorkflow is a workflow that runs on the paths that mygo.yml runs on.
const testWorkflow = `name: mygo
on:
  push:
    branches: [main]
    paths:
      - mygo/**
      - shared/**
      - .github/workflows/mygo.yml
  pull_request:
    paths:
      - mygo/**
`

// testRepo is a repository of git that a test commits to.
type testRepo struct {
	t   *testing.T
	dir string
}

// newTestRepo makes a repository with the workflows mygo.yml and phone.yml, which run on mygo/ and shared/.
func newTestRepo(t *testing.T) testRepo {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	repo := testRepo{t: t, dir: t.TempDir()}
	repo.git("init", "-q", "-b", "main")
	return repo
}

func (r testRepo) git(args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", append([]string{"-C", r.dir, "-c", "user.name=test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "-c", "init.defaultBranch=main"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// commit writes the files and commits them with the message, and returns the object name of the commit.
func (r testRepo) commit(message string, files ...string) string {
	r.t.Helper()
	for _, file := range files {
		content := message + "\n"
		switch file {
		case ".github/workflows/mygo.yml", ".github/workflows/phone.yml":
			content = strings.ReplaceAll(testWorkflow, "mygo.yml", filepath.Base(file))
		}
		writeFile(r.t, r.dir, file, content)
		r.git("add", "--", file)
	}
	r.git("commit", "-q", "--allow-empty", "-m", message)
	return r.git("rev-parse", "HEAD")
}

// start is the first commit: the workflows, and code that they run on.
func (r testRepo) start() string {
	r.t.Helper()
	return r.commit("start", ".github/workflows/mygo.yml", ".github/workflows/phone.yml", "mygo/main.go")
}

// fakeRuns holds the runs of each workflow by commit, and records what was asked.
type fakeRuns struct {
	runs  map[string][]WorkflowRun
	asked []string
	err   error
}

func (f *fakeRuns) PushRuns(_ context.Context, workflow, branch, commit string) ([]WorkflowRun, error) {
	f.asked = append(f.asked, workflow+" "+branch+" "+commit)
	return f.runs[workflow+" "+commit], f.err
}

// ran adds a run of a push of the commit to main of the repository, with the status and the conclusion.
func (f *fakeRuns) ran(workflow, commit, status, conclusion string) *fakeRuns {
	return f.add(workflow, WorkflowRun{
		HeadSHA: commit, HeadBranch: "main", HeadRepository: testRepository, Event: "push", Status: status,
		Conclusion: conclusion, Number: len(f.asked) + len(f.runs[workflow+" "+commit]) + 1,
		URL: "https://github.com/" + testRepository + "/actions/runs/" + commit[:7],
	})
}

func (f *fakeRuns) add(workflow string, run WorkflowRun) *fakeRuns {
	if f.runs == nil {
		f.runs = map[string][]WorkflowRun{}
	}
	f.runs[workflow+" "+run.HeadSHA] = append(f.runs[workflow+" "+run.HeadSHA], run)
	return f
}

func (r testRepo) check(runs Runs, commit string, workflows ...string) ([]Pass, error) {
	return CheckCI(context.Background(), CIRequest{Repository: testRepository, Branch: "main", Commit: commit, Workflows: workflows},
		runs, Git{Dir: r.dir})
}

func TestCheckCITakesTheRunOfTheReleasedCommit(t *testing.T) {
	repo := newTestRepo(t)
	repo.start()
	head := repo.commit("change the code", "mygo/main.go")
	runs := (&fakeRuns{}).ran("mygo.yml", head, "completed", "success").ran("phone.yml", head, "completed", "success")
	passes, err := repo.check(runs, "HEAD", "mygo.yml", "phone.yml")
	if err != nil {
		t.Fatal(err)
	}
	if len(passes) != 2 || passes[0].Commit != head || passes[0].Released != head || passes[1].Workflow != "phone.yml" {
		t.Errorf("passes = %+v", passes)
	}
	if !slices.Equal(runs.asked, []string{"mygo.yml main " + head, "phone.yml main " + head}) {
		t.Errorf("asked %v", runs.asked)
	}
}

func TestCheckCITakesTheLatestAncestorWithARun(t *testing.T) {
	repo := newTestRepo(t)
	first := repo.start()
	tested := repo.commit("change the code", "mygo/main.go")
	repo.commit("write the docs", "docs/en/user/install.md", ".github/workflows/release.yml")
	// The commit of the release before this one, which the workflow's token pushed: it starts no run.
	repo.commit("Release v1.0.0", VersionFile, AppFile, PhoneConfigFile, MetainfoFile)
	head := repo.commit("write more docs", "README.md")
	// The run of the first commit says nothing: a later one has its own.
	runs := (&fakeRuns{}).ran("mygo.yml", first, "completed", "success").ran("mygo.yml", tested, "completed", "success")
	passes, err := repo.check(runs, head, "mygo.yml")
	if err != nil {
		t.Fatal(err)
	}
	if len(passes) != 1 || passes[0].Commit != tested || passes[0].Released != head {
		t.Errorf("passes = %+v, want the run of %s", passes, tested)
	}
}

func TestCheckCIRefusesWhatNoRunHasTested(t *testing.T) {
	cases := map[string]struct {
		message string
		files   []string
		want    string
	}{
		"a change of the code":         {"change the code", []string{"mygo/ui/app.go", "docs/en/dev/memory.md"}, "mygo/ui/app.go"},
		"a change of the workflow":     {"change the workflow", []string{".github/workflows/mygo.yml", "x"}, ".github/workflows/mygo.yml"},
		"a version commit with more":   {"Release v1.2.3", []string{VersionFile, "mygo/main.go"}, "mygo/main.go"},
		"a commit that only says so":   {"Release v1.2.3 and more", []string{VersionFile}, VersionFile},
		"a version that is no version": {"Release vNext", []string{VersionFile}, VersionFile},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			repo := newTestRepo(t)
			tested := repo.start()
			// The workflow keeps its content, or the change of it would not be one.
			for _, file := range c.files {
				if file == ".github/workflows/mygo.yml" {
					writeFile(t, repo.dir, file, testWorkflow+"# changed\n")
					repo.git("add", file)
				}
			}
			head := repo.commit(c.message, slices.DeleteFunc(slices.Clone(c.files), func(f string) bool { return f == ".github/workflows/mygo.yml" })...)
			runs := (&fakeRuns{}).ran("mygo.yml", tested, "completed", "success")
			_, err := repo.check(runs, head, "mygo.yml")
			if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "has no run of a push of it to main") {
				t.Fatalf("err = %v, want a refusal that names %s", err, c.want)
			}
		})
	}
}

func TestCheckCICountsOnlyTheRunsOfPushesToTheBranchOfTheRepository(t *testing.T) {
	repo := newTestRepo(t)
	repo.start()
	head := repo.commit("change the code", "mygo/main.go")
	others := []WorkflowRun{
		// A pull request from the branch main of a fork, which GitHub lists under main too.
		{HeadSHA: head, HeadBranch: "main", HeadRepository: "someone/vfox-plus", Event: "pull_request", Status: "completed", Conclusion: "success"},
		{HeadSHA: head, HeadBranch: "main", HeadRepository: "someone/vfox-plus", Event: "push", Status: "completed", Conclusion: "success"},
		{HeadSHA: head, HeadBranch: "main", HeadRepository: testRepository, Event: "workflow_dispatch", Status: "completed", Conclusion: "success"},
		{HeadSHA: head, HeadBranch: "other", HeadRepository: testRepository, Event: "push", Status: "completed", Conclusion: "success"},
		{HeadSHA: "0123456789abcdef", HeadBranch: "main", HeadRepository: testRepository, Event: "push", Status: "completed", Conclusion: "success"},
	}
	t.Run("they do not satisfy the gate", func(t *testing.T) {
		runs := &fakeRuns{runs: map[string][]WorkflowRun{"mygo.yml " + head: others}}
		if _, err := repo.check(runs, head, "mygo.yml"); err == nil || !strings.Contains(err.Error(), "has no run of a push of it to main") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("and a failing one does not block it", func(t *testing.T) {
		runs := &fakeRuns{runs: map[string][]WorkflowRun{"mygo.yml " + head: {
			{HeadSHA: head, HeadBranch: "main", HeadRepository: "someone/vfox-plus", Event: "pull_request", Status: "completed", Conclusion: "failure", Number: 9},
		}}}
		runs.ran("mygo.yml", head, "completed", "success")
		if _, err := repo.check(runs, head, "mygo.yml"); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("the case of the name of the repository does not matter", func(t *testing.T) {
		runs := (&fakeRuns{}).add("mygo.yml", WorkflowRun{HeadSHA: head, HeadBranch: "main", HeadRepository: "Version-Fox/vfox-plus", Event: "push", Status: "completed", Conclusion: "success"})
		if _, err := repo.check(runs, head, "mygo.yml"); err != nil {
			t.Fatal(err)
		}
	})
}

func TestCheckCIRefusesARunThatHasNotPassed(t *testing.T) {
	repo := newTestRepo(t)
	tested := repo.start()
	head := repo.commit("write the docs", "README.md")
	for state, conclusion := range map[string]string{"in_progress": "", "queued": "", "completed": "failure"} {
		t.Run(state, func(t *testing.T) {
			// The ancestor passed, but the released commit has a run of its own.
			runs := (&fakeRuns{}).ran("mygo.yml", tested, "completed", "success").ran("mygo.yml", head, state, conclusion)
			_, err := repo.check(runs, head, "mygo.yml")
			if err == nil || !strings.Contains(err.Error(), "has not passed ("+strings.TrimSpace(state+" "+conclusion)+")") {
				t.Fatalf("err = %v", err)
			}
		})
	}
	t.Run("the newest run of the commit counts", func(t *testing.T) {
		runs := &fakeRuns{}
		runs.add("mygo.yml", WorkflowRun{HeadSHA: head, HeadBranch: "main", HeadRepository: testRepository, Event: "push", Status: "completed", Conclusion: "cancelled", Number: 8})
		runs.add("mygo.yml", WorkflowRun{HeadSHA: head, HeadBranch: "main", HeadRepository: testRepository, Event: "push", Status: "completed", Conclusion: "success", Number: 7})
		if _, err := repo.check(runs, head, "mygo.yml"); err == nil || !strings.Contains(err.Error(), "cancelled") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("every workflow must pass", func(t *testing.T) {
		runs := (&fakeRuns{}).ran("mygo.yml", head, "completed", "success").ran("phone.yml", head, "completed", "failure")
		if _, err := repo.check(runs, head, "mygo.yml", "phone.yml"); err == nil || !strings.Contains(err.Error(), "phone.yml") {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestCheckCISaysWhatItCannotRead(t *testing.T) {
	repo := newTestRepo(t)
	repo.start()
	docs := repo.commit("write the docs", "README.md")
	t.Run("no run at all", func(t *testing.T) {
		_, err := repo.check(&fakeRuns{}, docs, "mygo.yml")
		// The first commit adds what the workflow runs on.
		if err == nil || !strings.Contains(err.Error(), "mygo/main.go") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("no run within the history", func(t *testing.T) {
		empty := newTestRepo(t)
		writeFile(t, empty.dir, ".github/workflows/none.yml", "on:\n  push:\n    paths: [mygo/**]\n")
		empty.git("add", ".github/workflows/none.yml")
		head := empty.commit("start")
		_, err := empty.check(&fakeRuns{}, head, "none.yml")
		if err == nil || !strings.Contains(err.Error(), "no run of none.yml") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("a workflow that is not there", func(t *testing.T) {
		if _, err := repo.check(&fakeRuns{}, docs, "gone.yml"); err == nil || !strings.Contains(err.Error(), "gone.yml") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("a commit that is not there", func(t *testing.T) {
		if _, err := repo.check(&fakeRuns{}, "nope", "mygo.yml"); err == nil || !strings.Contains(err.Error(), `"nope"`) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("the runs cannot be listed", func(t *testing.T) {
		runs := &fakeRuns{err: errors.New("the API is down")}
		if _, err := repo.check(runs, docs, "mygo.yml"); err == nil || !strings.Contains(err.Error(), "the API is down") {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestPushPaths(t *testing.T) {
	cases := map[string]struct {
		workflow string
		want     []string
		err      string
	}{
		"the paths of a push":     {testWorkflow, []string{":(glob)mygo/**", ":(glob)shared/**", ":(glob).github/workflows/mygo.yml"}, ""},
		"a push without paths":    {"on:\n  push:\n    branches: [main]\n", nil, ""},
		"a negated pattern":       {"on:\n  push:\n    paths: ['!docs/**']\n", nil, "is not read"},
		"a pattern of characters": {"on:\n  push:\n    paths: ['mygo/v[0-9]/**']\n", nil, "is not read"},
		"paths-ignore":            {"on:\n  push:\n    paths-ignore: [docs/**]\n", nil, "paths-ignore"},
		"no YAML":                 {"on: [\n", nil, "w.yml"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := pushPaths(workingTree{t: t, files: map[string]string{".github/workflows/w.yml": c.workflow}}, "HEAD", "w.yml")
			if c.err != "" {
				if err == nil || !strings.Contains(err.Error(), c.err) {
					t.Fatalf("err = %v, want one with %q", err, c.err)
				}
				return
			}
			if err != nil || !slices.Equal(got, c.want) {
				t.Fatalf("pushPaths = %q, %v; want %q", got, err, c.want)
			}
		})
	}
}

// TestPushPathsOfTheWorkflowsOfTheGate reads the workflows that the release asks for, as the repository has them.
func TestPushPathsOfTheWorkflowsOfTheGate(t *testing.T) {
	for _, workflow := range []string{"mygo.yml", "phone.yml"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "..", "..", ".github", "workflows", workflow))
		if err != nil {
			t.Fatal(err)
		}
		paths, err := pushPaths(workingTree{t: t, files: map[string]string{".github/workflows/" + workflow: string(data)}}, "HEAD", workflow)
		if err != nil {
			t.Fatalf("%s: %v", workflow, err)
		}
		for _, want := range []string{":(glob)mygo/**", ":(glob)shared/**", ":(glob).github/workflows/" + workflow} {
			if !slices.Contains(paths, want) {
				t.Errorf("%s does not run on %s: %q", workflow, want, paths)
			}
		}
	}
}

// workingTree is a History of files that a test gives, for what only reads them.
type workingTree struct {
	History
	t     *testing.T
	files map[string]string
}

func (w workingTree) ReadFileAt(_, path string) (string, error) {
	content, ok := w.files[path]
	if !ok {
		return "", os.ErrNotExist
	}
	return content, nil
}

func TestCheckCIRunReadsTheRunsOfTheAPI(t *testing.T) {
	repo := newTestRepo(t)
	head := repo.start()
	var asked []string
	conclusion := "success"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path+"?"+r.URL.RawQuery)
		if r.Header.Get("Authorization") != "Bearer the-token" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		run := map[string]any{
			"head_sha": head, "head_branch": "main", "event": "push", "status": "completed", "conclusion": conclusion, "run_number": 3,
			"html_url": "https://github.com/" + testRepository + "/actions/runs/3", "head_repository": map[string]any{"full_name": testRepository},
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"total_count": 1, "workflow_runs": []any{run}})
	}))
	defer server.Close()
	t.Setenv("GH_TOKEN", "the-token")
	t.Setenv("GITHUB_API_URL", server.URL)
	t.Setenv("GITHUB_REPOSITORY", testRepository)
	args := []string{"--root", repo.dir, "mygo.yml", "phone.yml"}
	if err := CheckCIRun(args); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"/repos/" + testRepository + "/actions/workflows/mygo.yml/runs?branch=main&event=push&head_sha=" + head + "&per_page=100",
		"/repos/" + testRepository + "/actions/workflows/phone.yml/runs?branch=main&event=push&head_sha=" + head + "&per_page=100",
	}
	if !slices.Equal(asked, want) {
		t.Errorf("asked %q, want %q", asked, want)
	}
	// The released commit may be an ancestor of what has a run.
	repo.commit("write the docs", "README.md")
	if err := CheckCIRun([]string{"--root", repo.dir, "--commit", head, "mygo.yml"}); err != nil {
		t.Fatal(err)
	}
	conclusion = "failure"
	if err := CheckCIRun(args); !errors.Is(err, ErrReported) {
		t.Fatalf("a failed run passed: %v", err)
	}
}

func TestCheckCIRunRefusesWhatItCannotCheck(t *testing.T) {
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_REPOSITORY", "")
	for name, c := range map[string]struct {
		token string
		args  []string
	}{
		"no workflow":      {"x", []string{"--repository", testRepository}},
		"no token":         {"", []string{"--repository", testRepository, "mygo.yml"}},
		"no repository":    {"x", []string{"mygo.yml"}},
		"a bad repository": {"x", []string{"--repository", "vfox-plus", "mygo.yml"}},
		"an unknown flag":  {"x", []string{"--nope"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("GH_TOKEN", c.token)
			if err := CheckCIRun(c.args); err == nil {
				t.Fatal("want an error")
			}
		})
	}
}
