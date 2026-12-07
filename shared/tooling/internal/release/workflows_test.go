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
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The tests below read the workflows of the repository that the release depends on: what it asks of the other
// workflows (the gate of check-ci), and how those are started and cancelled. Nothing but a run on GitHub shows what
// a workflow does, so these tests check the properties that the gate relies on.

// repositoryFile is a path below the root of the repository, from this package.
func repositoryFile(parts ...string) string {
	return filepath.Join(append([]string{"..", "..", "..", ".."}, parts...)...)
}

// triggerFilter is what a workflow says of the events that start it.
type triggerFilter struct {
	Branches []string `yaml:"branches"`
	Paths    []string `yaml:"paths"`
}

// workflowFile is the part of a workflow that these tests read.
type workflowFile struct {
	On          map[string]yaml.Node `yaml:"on"`
	Concurrency struct {
		Group            string `yaml:"group"`
		CancelInProgress bool   `yaml:"cancel-in-progress"`
	} `yaml:"concurrency"`
	Jobs map[string]struct {
		Steps []struct {
			Name string         `yaml:"name"`
			Uses string         `yaml:"uses"`
			With map[string]any `yaml:"with"`
			Run  string         `yaml:"run"`
		} `yaml:"steps"`
	} `yaml:"jobs"`
}

// readWorkflow reads a file of .github/workflows.
func readWorkflow(t *testing.T, name string) workflowFile {
	t.Helper()
	data, err := os.ReadFile(repositoryFile(".github", "workflows", name))
	if err != nil {
		t.Fatal(err)
	}
	var file workflowFile
	if err := yaml.Unmarshal(data, &file); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return file
}

// trigger returns the filter of an event of the workflow, and whether the workflow runs on the event at all.
func (w workflowFile) trigger(t *testing.T, event string) (triggerFilter, bool) {
	t.Helper()
	node, ok := w.On[event]
	if !ok {
		return triggerFilter{}, false
	}
	var filter triggerFilter
	if node.Kind == yaml.MappingNode {
		if err := node.Decode(&filter); err != nil {
			t.Fatalf("the event %s: %v", event, err)
		}
	}
	return filter, true
}

// gateWorkflows are the workflows that the release asks to have passed for the commit that it releases
// (vfxtool check-ci in release.yml): the tests of mygo and the packages, the phone app on an emulator, and the tests of vfxtool
// (which include those of the code that makes the release) with the license headers and the documents.
var gateWorkflows = []string{"mygo.yml", "phone.yml", "repository.yml"}

// checkCIWorkflows returns the workflows that release.yml names in its call of check-ci.
func checkCIWorkflows(t *testing.T) []string {
	t.Helper()
	var found []string
	for _, job := range readWorkflow(t, "release.yml").Jobs {
		for _, step := range job.Steps {
			_, after, ok := strings.Cut(step.Run, "check-ci")
			if !ok {
				continue
			}
			for _, word := range strings.Fields(after) {
				if strings.HasSuffix(word, ".yml") {
					found = append(found, word)
				}
			}
		}
	}
	slices.Sort(found)
	return found
}

// The release gate asks for every workflow that tests the code, tests of vfxtool included: they are those of check-ci,
// check-version, set-version, check-assets and rebundle, the code that makes the release, and only repository.yml runs them.
func TestTheReleaseGateAsksForTheWorkflowsThatTestTheCode(t *testing.T) {
	if got := checkCIWorkflows(t); !slices.Equal(got, gateWorkflows) {
		t.Errorf("release.yml calls check-ci with %v, want %v", got, gateWorkflows)
	}
	// The gate counts the runs of a push to main: a workflow without such a run could never pass it.
	for _, name := range gateWorkflows {
		push, ok := readWorkflow(t, name).trigger(t, "push")
		if !ok || (len(push.Branches) > 0 && !slices.Contains(push.Branches, "main")) {
			t.Errorf("%s does not run on a push to main (branches %v), so the gate would never find a run of it", name, push.Branches)
		}
	}
}

// A run started by hand on main is not the run of the push, and must not cancel it: the gate counts only the runs of a push,
// finds the cancelled one and refuses the release until someone runs it again. Nor must the next push end a run that was
// started by hand, with all its jobs. So a manual run has a group of its own.
func TestAManualRunDoesNotCancelTheRunOfAPush(t *testing.T) {
	for _, name := range gateWorkflows {
		workflow := readWorkflow(t, name)
		if _, manual := workflow.trigger(t, "workflow_dispatch"); !manual || !workflow.Concurrency.CancelInProgress {
			continue
		}
		group := workflow.Concurrency.Group
		if !strings.Contains(group, "workflow_dispatch") || !strings.Contains(group, "github.run_id") {
			t.Errorf("%s ends a run in progress for the next one of its group, %q, and a manual run shares the group of the push "+
				"to main: put github.run_id into the group of a workflow_dispatch", name, group)
		}
	}
}

// A checkout leaves the token in .git/config for the rest of the job, where every step reads it, the steps that run code that is
// not ours as well (go install of a version, Gradle, npm, snapcraft as root). Only a job that pushes with git needs it there, so
// every other checkout drops it (persist-credentials: false).
func TestACheckoutKeepsTheTokenOnlyWhereTheJobPushes(t *testing.T) {
	files, err := filepath.Glob(repositoryFile(".github", "workflows", "*.yml"))
	if err != nil {
		t.Fatal(err)
	}
	checkouts := 0
	for _, file := range files {
		for name, job := range readWorkflow(t, filepath.Base(file)).Jobs {
			pushes := false
			for _, step := range job.Steps {
				pushes = pushes || strings.Contains(step.Run, "git push")
			}
			for i, step := range job.Steps {
				if !strings.HasPrefix(step.Uses, "actions/checkout@") {
					continue
				}
				checkouts++
				if persist := fmt.Sprint(step.With["persist-credentials"]); !pushes && persist != "false" {
					t.Errorf("%s, job %s, step %d: the checkout has persist-credentials %q, but the job pushes nothing: set it to false",
						filepath.Base(file), name, i+1, persist)
				}
			}
		}
	}
	if checkouts < 30 {
		t.Errorf("found %d checkouts: the test does not read the workflows as it should", checkouts)
	}
}

// scriptPattern finds a script of shared/scripts by its path, from the root or from mygo or shared/tooling.
var scriptPattern = regexp.MustCompile(`(?:\.\./|shared/)?scripts/([A-Za-z0-9_.-]+\.(?:sh|ps1))`)

// The sandbox runs the same tests as the workflow mygo, and builds an image that copies a script: sandboxes.yml has to run when
// one of these scripts changes, which it does by the paths of its push and of its pull request.
func TestTheSandboxWorkflowWatchesTheScriptsOfTheSandbox(t *testing.T) {
	sources := []string{
		repositoryFile("shared", "tooling", "internal", "runtask", "runtask.go"),
		repositoryFile("shared", "tooling", "internal", "sandbox", "sandbox.go"),
		repositoryFile("mygo", "sandbox", "Dockerfile"),
	}
	more, err := filepath.Glob(repositoryFile("shared", "sandbox", "*"))
	if err != nil {
		t.Fatal(err)
	}
	scripts := map[string]string{} // The path from the root of the repository, to the file that names it.
	for _, source := range append(sources, more...) {
		data, err := os.ReadFile(source)
		if err != nil {
			t.Fatal(err)
		}
		for _, match := range scriptPattern.FindAllStringSubmatch(string(data), -1) {
			scripts["shared/scripts/"+match[1]] = filepath.Base(source)
		}
	}
	for _, script := range []string{"shared/scripts/download-release-asset.sh", "shared/scripts/test-mygo.sh"} {
		if _, ok := scripts[script]; !ok {
			t.Fatalf("the sandbox does not name %s any more: update this test (found %v)", script, scripts)
		}
	}

	workflow := readWorkflow(t, "sandboxes.yml")
	for _, event := range []string{"push", "pull_request"} {
		filter, ok := workflow.trigger(t, event)
		if !ok || len(filter.Paths) == 0 {
			t.Fatalf("sandboxes.yml has no paths for %s", event)
		}
		for script, source := range scripts {
			if !pathsInclude(filter.Paths, script) {
				t.Errorf("sandboxes.yml does not run on a change of %s (named by %s) in its %s filter %v", script, source, event, filter.Paths)
			}
		}
	}
}

// pathsInclude reports whether one of the patterns of the paths of a trigger matches the file: the file itself, or a directory
// that ends in /** above it.
func pathsInclude(patterns []string, file string) bool {
	for _, pattern := range patterns {
		if pattern == file {
			return true
		}
		if directory, ok := strings.CutSuffix(pattern, "/**"); ok && strings.HasPrefix(file, directory+"/") {
			return true
		}
	}
	return false
}
