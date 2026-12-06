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
	"fmt"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// ancestorLimit is how many commits CheckCI looks at, from the released one back, for a run.
const ancestorLimit = 100

// WorkflowRun is a run of a workflow, as CheckCI reads it.
type WorkflowRun struct {
	HeadSHA        string
	HeadBranch     string
	HeadRepository string // OWNER/NAME
	Event          string
	Status         string
	Conclusion     string
	Number         int
	URL            string
}

// Runs lists the runs of the workflows of the repository.
type Runs interface {
	// PushRuns lists the runs of a workflow, a file of .github/workflows, for pushes of a commit to a branch.
	PushRuns(ctx context.Context, workflow, branch, commit string) ([]WorkflowRun, error)
}

// History is the part of a checkout that CheckCI reads.
type History interface {
	// Commit resolves a revision to the object name of its commit.
	Commit(revision string) (string, error)
	// FirstParents lists a commit and its ancestors along the first parents, newest first, at most limit of them.
	FirstParents(commit string, limit int) ([]string, error)
	// Subject is the first line of the message of a commit.
	Subject(commit string) (string, error)
	// Changed lists the files that a commit changes against its first parent and that match one of the
	// pathspecs of git, or all of them without a pathspec.
	Changed(commit string, pathspecs []string) ([]string, error)
	// ReadFileAt reads a file as a commit has it, by its path from the root.
	ReadFileAt(commit, path string) (string, error)
}

// CIRequest is what CheckCI looks for.
type CIRequest struct {
	Repository string   // OWNER/NAME, the repository of the release
	Branch     string   // the branch that the release is made from, main
	Commit     string   // the released commit
	Workflows  []string // the files of .github/workflows that test the code, such as mygo.yml
}

// Pass is the run of a workflow that vouches for the released commit.
type Pass struct {
	Workflow string
	Released string // the released commit
	Commit   string // the commit of the run: the released one or an ancestor of it
	URL      string
}

// versionFiles are the files that set-version writes, which the release commits.
var versionFiles = []string{VersionFile, AppFile, PhoneConfigFile, MetainfoFile}

// CheckCI returns, for each workflow, the run that vouches for the released commit, or why none does.
//
// A run counts when it is the run of a push to the branch of the release, in this repository: the list of the runs
// of a branch of that name holds the pull requests of forks whose branch has that name too. It must be the run of
// the released commit or, when the commit has none, of its latest ancestor along the first parents that has one,
// and none of the commits in between may change what the workflow runs on (the paths of its push), for then no run
// has tested the code that is released. The commit that the release itself makes to set the version is the exception:
// the workflow's own token pushes it, which starts no run. A run that is not over, or did not pass, refuses the
// release.
func CheckCI(ctx context.Context, req CIRequest, runs Runs, history History) ([]Pass, error) {
	released, err := history.Commit(req.Commit)
	if err != nil {
		return nil, fmt.Errorf("the commit %q: %w", req.Commit, err)
	}
	commits, err := history.FirstParents(released, ancestorLimit)
	if err != nil {
		return nil, err
	}
	var passes []Pass
	for _, workflow := range req.Workflows {
		pass, err := checkWorkflow(ctx, req, workflow, released, commits, runs, history)
		if err != nil {
			return nil, err
		}
		passes = append(passes, pass)
	}
	return passes, nil
}

// checkWorkflow finds the run of one workflow that vouches for the released commit.
func checkWorkflow(ctx context.Context, req CIRequest, workflow, released string, commits []string, runs Runs, history History) (Pass, error) {
	paths, err := pushPaths(history, released, workflow)
	if err != nil {
		return Pass{}, err
	}
	for _, commit := range commits {
		listed, err := runs.PushRuns(ctx, workflow, req.Branch, commit)
		if err != nil {
			return Pass{}, fmt.Errorf("the runs of %s for %s: %w", workflow, short(commit), err)
		}
		if run, found := newestRun(listed, req.Repository, req.Branch, commit); found {
			if run.Status != "completed" || run.Conclusion != "success" {
				state := strings.TrimSpace(run.Status + " " + run.Conclusion)
				return Pass{}, fmt.Errorf("the %s run of the push of %s to %s has not passed (%s): %s; wait for it, or fix %s first",
					workflow, short(commit), req.Branch, state, run.URL, req.Branch)
			}
			return Pass{Workflow: workflow, Released: released, Commit: commit, URL: run.URL}, nil
		}
		// This commit has no run: it is released as tested by an ancestor only when the workflow does not run on
		// what it changes.
		untested, err := untestedChanges(history, commit, paths)
		if err != nil {
			return Pass{}, err
		}
		if len(untested) > 0 {
			return Pass{}, fmt.Errorf("%s changes %s, which %s runs on, but %s has no run of a push of it to %s: release a commit that it has run on",
				short(commit), strings.Join(untested, ", "), workflow, workflow, req.Branch)
		}
	}
	return Pass{}, fmt.Errorf("no run of %s for a push of %s to %s, or of one of its %d latest ancestors", workflow, short(released), req.Branch, len(commits)-1)
}

// untestedChanges lists the files of a commit that the workflow runs on, so that a run of an ancestor says nothing of
// them. The commit that sets the version of a release changes nothing that counts.
func untestedChanges(history History, commit string, paths []string) ([]string, error) {
	changed, err := history.Changed(commit, paths)
	if err != nil || len(changed) == 0 {
		return nil, err
	}
	version, err := isVersionCommit(history, commit)
	if err != nil || version {
		return nil, err
	}
	return changed, nil
}

// isVersionCommit reports whether the commit is the one that a release makes to set its version (release.yml, Set the
// version): its message says so, and it changes the files that carry the version and nothing else.
func isVersionCommit(history History, commit string) (bool, error) {
	subject, err := history.Subject(commit)
	if err != nil {
		return false, err
	}
	version, ok := strings.CutPrefix(subject, "Release v")
	if !ok || !versionPattern.MatchString(version) {
		return false, nil
	}
	changed, err := history.Changed(commit, nil)
	if err != nil {
		return false, err
	}
	for _, file := range changed {
		if !slices.Contains(versionFiles, file) {
			return false, nil
		}
	}
	return true, nil
}

// newestRun is the latest run among those of a push of the commit to the branch of this repository.
func newestRun(runs []WorkflowRun, repository, branch, commit string) (WorkflowRun, bool) {
	var newest WorkflowRun
	found := false
	for _, run := range runs {
		if run.Event != "push" || run.HeadBranch != branch || run.HeadSHA != commit || !strings.EqualFold(run.HeadRepository, repository) {
			continue
		}
		if !found || run.Number > newest.Number {
			newest, found = run, true
		}
	}
	return newest, found
}

// pushPaths reads the paths that a workflow runs on for a push, as pathspecs of git, from the workflow as the commit
// has it. A workflow without them runs on every change. Only the patterns that a pathspec says the same way are
// read: one with "!", "?", "+" or "[", and paths-ignore, are refused rather than guessed.
func pushPaths(history History, commit, workflow string) ([]string, error) {
	path := ".github/workflows/" + workflow
	content, err := history.ReadFileAt(commit, path)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	var file struct {
		On struct {
			Push struct {
				Paths       []string `yaml:"paths"`
				PathsIgnore []string `yaml:"paths-ignore"`
			} `yaml:"push"`
		} `yaml:"on"`
	}
	if err := yaml.Unmarshal([]byte(content), &file); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(file.On.Push.PathsIgnore) > 0 {
		return nil, fmt.Errorf("%s: paths-ignore of the push is not read", path)
	}
	var specs []string
	for _, pattern := range file.On.Push.Paths {
		if strings.HasPrefix(pattern, "!") || strings.ContainsAny(pattern, "?+[") {
			return nil, fmt.Errorf("%s: the path %q of the push is not read", path, pattern)
		}
		specs = append(specs, ":(glob)"+pattern)
	}
	return specs, nil
}

// short is the beginning of an object name, as people read it.
func short(commit string) string {
	if len(commit) > 12 {
		return commit[:12]
	}
	return commit
}
