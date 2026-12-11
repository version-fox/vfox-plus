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
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/runtask"
)

// The tests below read the workflows of the repository that the release depends on: what it asks of the other
// workflows (the gate of check-ci), and how those are started and cancelled. Nothing but a run on GitHub shows what
// a workflow does, so these tests check the properties that the gate relies on.

// repositoryFile is a path below the root of the repository, from this package.
func repositoryFile(parts ...string) string {
	return filepath.Join(append([]string{"..", "..", "..", ".."}, parts...)...)
}

// readRepository is the content of a file of the repository, by its path from the root. The sandbox runs these tests in
// a copy of the repository that holds some of its members (runtask.Copies), so a test that reads a member that the copy
// leaves out fails here, on every machine, as it would only in the sandbox: the tests read .devcontainer/Dockerfile,
// which the copy did not hold, and passed everywhere but in the job of the sandbox.
func readRepository(t *testing.T, parts ...string) string {
	t.Helper()
	path := filepath.ToSlash(filepath.Join(parts...))
	if top, _, _ := strings.Cut(path, "/"); !runtask.Copies(top) {
		t.Fatalf("a test reads %s, and the copy of the repository that the sandbox runs the tests in leaves %s out: add it to "+
			"copiedMembers of internal/runtask", path, top)
	}
	data, err := os.ReadFile(repositoryFile(parts...))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// triggerFilter is what a workflow says of the events that start it.
type triggerFilter struct {
	Branches []string `yaml:"branches"`
	Paths    []string `yaml:"paths"`
}

// workflowFile is the part of a workflow that these tests read.
type workflowFile struct {
	On          map[string]yaml.Node `yaml:"on"`
	Env         map[string]string    `yaml:"env"`
	Permissions yaml.Node            `yaml:"permissions"`
	Concurrency struct {
		Group string `yaml:"group"`
		// CancelInProgress is true, false, or an expression that says when.
		CancelInProgress string `yaml:"cancel-in-progress"`
	} `yaml:"concurrency"`
	Jobs map[string]struct {
		If          string            `yaml:"if"`
		Environment yaml.Node         `yaml:"environment"`
		Permissions yaml.Node         `yaml:"permissions"`
		Env         map[string]string `yaml:"env"`
		// Uses is the reusable workflow that a job calls instead of running steps.
		Uses  string `yaml:"uses"`
		Steps []struct {
			Name string            `yaml:"name"`
			If   string            `yaml:"if"`
			Uses string            `yaml:"uses"`
			With map[string]any    `yaml:"with"`
			Env  map[string]string `yaml:"env"`
			Run  string            `yaml:"run"`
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
		cancels := workflow.Concurrency.CancelInProgress
		if _, manual := workflow.trigger(t, "workflow_dispatch"); !manual || cancels == "" || cancels == "false" {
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
	for _, script := range []string{"shared/scripts/test-mygo.sh"} {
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

// pullRequestExcluded reports whether a condition of a job or a step of a workflow keeps it from running on a pull request:
// github.event_name != 'pull_request' is one of the conditions that it joins with &&, and it has no ||.
func pullRequestExcluded(condition string) bool {
	condition = strings.TrimSpace(condition)
	if inner, ok := strings.CutPrefix(condition, "${{"); ok {
		condition = strings.TrimSuffix(inner, "}}")
	}
	if strings.Contains(condition, "||") {
		return false
	}
	for _, part := range strings.Split(condition, "&&") {
		if strings.TrimSpace(part) == "github.event_name != 'pull_request'" {
			return true
		}
	}
	return false
}

// scalars calls found with each scalar of a node of YAML, keys and values.
func scalars(node *yaml.Node, found func(string)) {
	if node.Kind == yaml.ScalarNode {
		found(node.Value)
	}
	for _, child := range node.Content {
		scalars(child, found)
	}
}

// secretPattern finds what a workflow reads of its secrets.
var secretPattern = regexp.MustCompile(`secrets\.([A-Za-z0-9_]+)`)

// A pull request that changes what the release builds with rehearses it: the build job runs for it (release.yml). The code of a
// pull request has not been merged, and may come from a fork, so what runs for it holds no secret and can publish nothing. A job
// that runs on a pull request names no environment, whose secrets and identities are the release's, asks for no permission to
// write, reads no secret but the token of the run, and has no step that pushes, tags, attests, signs or publishes. The jobs that
// sign and publish, sign-windows and publish, do not run on a pull request.
func TestARehearsalOfTheReleaseCannotPublish(t *testing.T) {
	workflow := readWorkflow(t, "release.yml")
	if filter, ok := workflow.trigger(t, "pull_request"); !ok || len(filter.Paths) == 0 {
		t.Fatal("release.yml has no rehearsal: it does not run on a pull request, with the paths that it builds with")
	}
	data, err := os.ReadFile(repositoryFile(".github", "workflows", "release.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var raw struct {
		Jobs map[string]yaml.Node `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	publishes := regexp.MustCompile(`\bgit push\b|\bgit tag\b|\bgh release\b|\bgh attestation\b`)
	rehearsed := 0
	for name, job := range workflow.Jobs {
		if pullRequestExcluded(job.If) {
			continue
		}
		rehearsed++
		if !job.Environment.IsZero() {
			t.Errorf("the job %s runs on a pull request and names an environment, whose secrets are the release's", name)
		}
		permissions := job.Permissions
		if permissions.IsZero() {
			t.Errorf("the job %s runs on a pull request with the permissions of the workflow: give it its own, to read", name)
		}
		scalars(&permissions, func(value string) {
			if strings.Contains(value, "write") {
				t.Errorf("the job %s runs on a pull request and asks for a permission to write: %q", name, value)
			}
		})
		node := raw.Jobs[name]
		scalars(&node, func(value string) {
			for _, secret := range secretPattern.FindAllStringSubmatch(value, -1) {
				if secret[1] != "GITHUB_TOKEN" {
					t.Errorf("the job %s runs on a pull request and reads the secret %s", name, secret[1])
				}
			}
		})
		for _, step := range job.Steps {
			if publishes.MatchString(step.Run) {
				t.Errorf("the job %s runs on a pull request, and its step %q pushes, tags or publishes", name, step.Name)
			}
			for _, signs := range []string{"azure/", "actions/attest-build-provenance@"} {
				if strings.HasPrefix(step.Uses, signs) {
					t.Errorf("the job %s runs on a pull request, and its step %q uses %s", name, step.Name, step.Uses)
				}
			}
		}
	}
	if rehearsed == 0 {
		t.Error("no job of release.yml runs on a pull request: there is nothing to rehearse")
	}
	for _, name := range []string{"sign-windows", "publish"} {
		job, ok := workflow.Jobs[name]
		if !ok {
			t.Errorf("release.yml has no job %s", name)
		} else if !pullRequestExcluded(job.If) {
			t.Errorf("the job %s runs on a pull request (if: %q): it signs or publishes", name, job.If)
		}
	}
}

// The rehearsal runs when what the build of the release runs changes: the workflow, the code of the release that it runs
// through vfxtool (check-version, set-version, check-version-commit, check-assets), the scripts and the actions of the
// repository that it runs, and the files of pinned versions that it reads.
func TestTheRehearsalOfTheReleaseWatchesWhatTheBuildRuns(t *testing.T) {
	workflow := readWorkflow(t, "release.yml")
	filter, ok := workflow.trigger(t, "pull_request")
	if !ok || len(filter.Paths) == 0 {
		t.Fatal("release.yml does not run on a pull request, with the paths that it builds with")
	}
	build, ok := workflow.Jobs["build"]
	if !ok {
		t.Fatal("release.yml has no job build")
	}
	files := map[string]bool{".github/workflows/release.yml": true, "shared/tooling/internal/release/run.go": true}
	pinned := regexp.MustCompile(`mygo/(?:phone/)?versions\.env`)
	for _, step := range build.Steps {
		for _, action := range localActions(t, step.Uses) {
			files[action] = true
		}
		for _, match := range scriptPattern.FindAllStringSubmatch(step.Run, -1) {
			files["shared/scripts/"+match[1]] = true
		}
		for _, match := range pinned.FindAllString(step.Run, -1) {
			files[match] = true
		}
	}
	if !files["shared/scripts/android-build.sh"] || !files["mygo/phone/versions.env"] || !files[".github/actions/build-vfxtool/action.yml"] {
		t.Fatalf("the build job does not name android-build.sh, the versions of the phone app and build-vfxtool any more: update this test (found %v)",
			slices.Sorted(maps.Keys(files)))
	}
	for file := range files {
		if !pathsInclude(filter.Paths, file) {
			t.Errorf("release.yml does not rehearse a change of %s, which its build runs or reads, in its paths %v", file, filter.Paths)
		}
	}
}

// mavenCentralMirror is the mirror of Maven Central that the builds of the phone app read it at: Google's, which serves the
// files of Maven Central as they are there.
const mavenCentralMirror = "https://maven-central.storage-download.googleapis.com/maven2/"

// Maven Central answers 429 (Too Many Requests) to the runners of GitHub, which failed the build of the phone app in the
// rehearsal of a release three times in a row. shared/scripts/android-build.sh has Gradle read Maven Central at a mirror only
// when VFOX_PLUS_MAVEN_MIRROR names one, so every step of a workflow that runs it names the mirror, and hands it into the dev
// container where the build runs there; and the workflow runs on a change of the init script that the script installs, as it
// does on one of the script.
func TestTheBuildsOfThePhoneAppReadMavenCentralAtAMirror(t *testing.T) {
	files, err := filepath.Glob(repositoryFile(".github", "workflows", "*.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var builds []string
	for _, file := range files {
		name := filepath.Base(file)
		workflow := readWorkflow(t, name)
		found := false
		for jobName, job := range workflow.Jobs {
			for _, step := range job.Steps {
				if !strings.Contains(step.Run, "android-build.sh") {
					continue
				}
				found = true
				mirror := workflow.Env["VFOX_PLUS_MAVEN_MIRROR"]
				for _, env := range []map[string]string{job.Env, step.Env} {
					if value, ok := env["VFOX_PLUS_MAVEN_MIRROR"]; ok {
						mirror = value
					}
				}
				if mirror != mavenCentralMirror {
					t.Errorf("%s, job %s, step %q builds the phone app with VFOX_PLUS_MAVEN_MIRROR %q, want %s", name, jobName, step.Name,
						mirror, mavenCentralMirror)
				}
				if strings.Contains(step.Run, "devcontainer exec") &&
					!strings.Contains(step.Run, `--remote-env "VFOX_PLUS_MAVEN_MIRROR=$VFOX_PLUS_MAVEN_MIRROR"`) {
					t.Errorf("%s, job %s, step %q builds the phone app in the dev container without handing it VFOX_PLUS_MAVEN_MIRROR "+
						"(--remote-env)", name, jobName, step.Name)
				}
			}
		}
		if !found {
			continue
		}
		builds = append(builds, name)
		for _, event := range []string{"push", "pull_request"} {
			filter, ok := workflow.trigger(t, event)
			if !ok || len(filter.Paths) == 0 {
				continue
			}
			for _, script := range []string{"shared/scripts/android-build.sh", "shared/scripts/maven-central-mirror.gradle"} {
				if !pathsInclude(filter.Paths, script) {
					t.Errorf("%s builds the phone app and does not run on a change of %s in its %s filter %v", name, script, event, filter.Paths)
				}
			}
		}
	}
	slices.Sort(builds)
	if want := []string{"devcontainer.yml", "phone.yml", "release.yml"}; !slices.Equal(builds, want) {
		t.Errorf("the workflows that build the phone app are %v, want %v: update this test", builds, want)
	}
}

// cacheOff is, for each action that a job with credentials may use, how it is kept from restoring from the Actions cache: the
// inputs that must have the value, "" for one that must not be set. An action that restores nothing has none. A job with
// credentials that uses an action that is not here fails the test: look in the source of the action whether it restores from
// the cache, and how it is told not to.
var cacheOff = map[string]map[string]string{
	"actions/checkout":                nil,
	"actions/upload-artifact":         nil,
	"actions/download-artifact":       nil,
	"actions/attest-build-provenance": nil,
	"azure/login":                     nil,
	"android-actions/setup-android":   nil,
	"actions/setup-go":                {"cache": "false"},
	// setup-java restores only where cache names a build tool, which cache-jdk follows.
	"actions/setup-java": {"cache": "", "cache-jdk": ""},
	// It caches the programs that sign, signtool and the module of Artifact Signing among them, under keys that do not change.
	"azure/artifact-signing-action": {"cache-dependencies": "false"},
}

// usedAction is a step that uses an action, with its inputs.
type usedAction struct {
	uses string
	with map[string]any
}

// actionSteps are the actions that a step runs: its own, or those of the steps of an action of the repository.
func actionSteps(t *testing.T, step usedAction) []usedAction {
	t.Helper()
	if !strings.HasPrefix(step.uses, "./") {
		return []usedAction{step}
	}
	var action struct {
		Runs struct {
			Steps []struct {
				Uses string         `yaml:"uses"`
				With map[string]any `yaml:"with"`
			} `yaml:"steps"`
		} `yaml:"runs"`
	}
	file := strings.TrimPrefix(step.uses, "./") + "/action.yml"
	if err := yaml.Unmarshal([]byte(readRepository(t, strings.Split(file, "/")...)), &action); err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	var steps []usedAction
	for _, inner := range action.Runs.Steps {
		if inner.Uses != "" {
			steps = append(steps, actionSteps(t, usedAction{inner.Uses, inner.With})...)
		}
	}
	return steps
}

// A job that holds credentials, an environment whose secrets and identities it has or a permission to write, restores nothing
// from the Actions cache. The jobs of the runs on main share one cache, and code that runs on a runner can write to it: the
// build job of the release runs code that is not ours before the jobs that sign and publish, and so do jobs of the other
// workflows. An entry that a job restores is unpacked by tar -P, which writes where its names say: over the programs that
// sign, the sources or the tools of the job.
func TestAJobWithCredentialsRestoresNothingFromTheCache(t *testing.T) {
	files, err := filepath.Glob(repositoryFile(".github", "workflows", "*.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var checked []string
	for _, file := range files {
		name := filepath.Base(file)
		workflow := readWorkflow(t, name)
		for jobName, job := range workflow.Jobs {
			permissions := job.Permissions
			if permissions.IsZero() {
				permissions = workflow.Permissions
			}
			// Without permissions, the token may write what the settings of the repository let it.
			credentials := !job.Environment.IsZero() || permissions.IsZero()
			scalars(&permissions, func(value string) {
				credentials = credentials || strings.Contains(value, "write")
			})
			if !credentials {
				continue
			}
			checked = append(checked, name+" "+jobName)
			if job.Uses != "" {
				t.Errorf("%s, job %s holds credentials and calls the workflow %s, whose steps this test does not read", name, jobName, job.Uses)
			}
			for _, step := range job.Steps {
				if step.Uses == "" {
					continue
				}
				for _, used := range actionSteps(t, usedAction{step.Uses, step.With}) {
					action, _, _ := strings.Cut(used.uses, "@")
					inputs, ok := cacheOff[action]
					if !ok {
						t.Errorf("%s, job %s holds credentials and uses %s: see in its source whether it restores from the Actions cache, "+
							"and add it to cacheOff with the input that stops it", name, jobName, action)
						continue
					}
					for input, want := range inputs {
						got := ""
						if value, set := used.with[input]; set {
							got = fmt.Sprint(value)
						}
						if got != want {
							t.Errorf("%s, job %s holds credentials, and %s has %s %q, want %q: it would restore from the Actions cache",
								name, jobName, action, input, got, want)
						}
					}
				}
			}
		}
	}
	for _, job := range []string{"release.yml sign-windows", "release.yml publish"} {
		if !slices.Contains(checked, job) {
			t.Errorf("the job %s was not checked (checked %v): the test does not read the workflows as it should", job, checked)
		}
	}
}

// onlyInARehearsal is the value of an input with which a step restores from the cache in the rehearsal of the release alone,
// which runs on a pull request.
const onlyInARehearsal = "${{ github.event_name == 'pull_request' }}"

// restoresInARehearsalAlone reports what a step that uses an action of the job build of release.yml would restore from the
// cache in a release: of an action of GitHub, what cacheOff does not turn off or leave to the rehearsal, and of an action of
// the repository, each of its steps that uses the cache and does not leave it to its input cache.
func restoresInARehearsalAlone(t *testing.T, step usedAction) {
	t.Helper()
	input := func(with map[string]any, name string) string {
		if value, set := with[name]; set {
			return fmt.Sprint(value)
		}
		return ""
	}
	if !strings.HasPrefix(step.uses, "./") {
		action, _, _ := strings.Cut(step.uses, "@")
		inputs, ok := cacheOff[action]
		if !ok {
			t.Errorf("the job build of release.yml uses %s: see in its source whether it restores from the Actions cache, and add "+
				"it to cacheOff with the input that stops it", step.uses)
		}
		for name, want := range inputs {
			if got := input(step.with, name); got != want && !(want == "false" && got == onlyInARehearsal) {
				t.Errorf("the job build of release.yml gives %s %s %q: a release would restore from the Actions cache", action, name, got)
			}
		}
		return
	}
	var action struct {
		Runs struct {
			Steps []struct {
				Name string         `yaml:"name"`
				If   string         `yaml:"if"`
				Uses string         `yaml:"uses"`
				With map[string]any `yaml:"with"`
			} `yaml:"steps"`
		} `yaml:"runs"`
	}
	file := strings.TrimPrefix(step.uses, "./") + "/action.yml"
	if err := yaml.Unmarshal([]byte(readRepository(t, strings.Split(file, "/")...)), &action); err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	for _, inner := range action.Runs.Steps {
		switch {
		case inner.Uses == "":
		case !strings.HasPrefix(inner.Uses, "actions/cache"):
			restoresInARehearsalAlone(t, usedAction{inner.Uses, inner.With})
		case !strings.Contains(inner.If, "inputs.cache == 'true' &&") && inner.If != "inputs.cache == 'true'" ||
			strings.Contains(inner.If, "||"):
			t.Errorf("%s uses the cache in the step %q, whose condition %q does not need the input cache to be 'true'", file,
				inner.Name, inner.If)
		default:
			if got := input(step.with, "cache"); got != onlyInARehearsal && got != "false" {
				t.Errorf("the job build of release.yml gives %s cache %q, want %q: a release would restore from the Actions cache",
					step.uses, got, onlyInARehearsal)
			}
		}
	}
}

// The job build of release.yml makes the packages that sign-windows signs and publish publishes. In a release, started by
// hand or by a tag, it restores nothing from the Actions cache, which every job that runs on main can write, and whose
// entries are unpacked over whatever their names say. Its rehearsal on a pull request restores from it: it signs and
// publishes nothing.
func TestTheBuildOfAReleaseRestoresNothingFromTheCache(t *testing.T) {
	build, ok := readWorkflow(t, "release.yml").Jobs["build"]
	if !ok {
		t.Fatal("release.yml has no job build")
	}
	cached := 0
	for _, step := range build.Steps {
		if step.Uses == "" {
			continue
		}
		restoresInARehearsalAlone(t, usedAction{step.Uses, step.With})
		if strings.HasPrefix(step.Uses, "actions/setup-go@") || step.Uses == "./.github/actions/install-linux-packages" {
			cached++
		}
	}
	if cached != 2 {
		t.Errorf("the job build sets up Go and installs the Linux packages %d times: update this test", cached)
	}
}

// The app shows the notices of the Java and Kotlin libraries that Gradle builds into it (mygo/phone/internal/androidnotices),
// and only the APK says what Gradle resolved: the job that builds it runs the tests of the notices on it afterwards, with
// VFOX_PLUS_APK, which they read, or they would skip the check without a word.
func TestThePhoneWorkflowHoldsTheNoticesToTheAPK(t *testing.T) {
	const variable = "VFOX_PLUS_APK"
	if !strings.Contains(readRepository(t, "mygo", "phone", "internal", "androidnotices", "notices_test.go"), `apkVariable = "`+variable+`"`) {
		t.Fatalf("the tests of the notices no longer read %s: update this test", variable)
	}
	job, ok := readWorkflow(t, "phone.yml").Jobs["build"]
	if !ok {
		t.Fatal("phone.yml has no job build")
	}
	built := false
	for _, step := range job.Steps {
		if strings.Contains(step.Run, "android-build.sh") {
			built = true
			continue
		}
		// The package alone, without -run: a test that was renamed would not run and the step would pass.
		if built && strings.Contains(step.Run, variable+"=") && strings.Contains(step.Run, "go test") &&
			strings.Contains(step.Run, "internal/androidnotices/") && !strings.Contains(step.Run, "-run") {
			return
		}
	}
	t.Errorf("the job build of phone.yml does not run the tests of internal/androidnotices with %s after it built the APK", variable)
}

// goModules are the go.mod files whose Go a job of CI sets up: the application's, and the tooling's for a job that builds only
// vfxtool; the workflow that the repositories of plugins call has this repository in vfox-plus/.
var goModules = []string{"mygo/go.mod", "shared/tooling/go.mod", "vfox-plus/shared/tooling/go.mod"}

// Every job sets up the Go that a go.mod of the repository asks for (go-version-file), which TestTheModulesAskForTheGoOfCI holds
// to one version, and no job names a version of its own. Before, 26 steps read GO_VERSION of mygo/versions.env for it, a second
// copy of the version, which only a person raised.
func TestTheJobsOfCISetUpTheGoOfAModule(t *testing.T) {
	files, err := filepath.Glob(repositoryFile(".github", "workflows", "*.yml"))
	if err != nil {
		t.Fatal(err)
	}
	setups := 0
	for _, file := range files {
		name := filepath.Base(file)
		for jobName, job := range readWorkflow(t, name).Jobs {
			for _, step := range job.Steps {
				if !strings.HasPrefix(step.Uses, "actions/setup-go@") {
					continue
				}
				setups++
				if version, ok := step.With["go-version"]; ok {
					t.Errorf("%s, job %s: setup-go has go-version %v, want go-version-file, the go.mod whose Go it sets up", name, jobName, version)
				}
				if module := fmt.Sprint(step.With["go-version-file"]); !slices.Contains(goModules, module) {
					t.Errorf("%s, job %s: setup-go has go-version-file %q, want one of %v", name, jobName, module, goModules)
				}
			}
		}
	}
	if setups < 20 {
		t.Errorf("found %d steps of setup-go: the test does not read the workflows as it should", setups)
	}
}

// A job that sets up the Go of the tooling builds vfxtool and no other module, so setup-go keys its cache, the modules and the
// builds, on the go.sum of the tooling, which changes with what vfxtool depends on. Without a key setup-go looks for a go.mod at
// the root of the repository, which has none, and only warns ("Restore cache failed: Dependencies file is not found"), as in the
// lint of repository.yml, which had no cache; and a key on mygo/go.sum, as in sandboxes.yml and the publish job of release.yml,
// restored the cache of the jobs of the application and did not change with the modules of vfxtool. A job may turn the cache
// off instead, as the signing of the release does.
func TestTheJobsThatBuildOnlyTheToolsCacheByTheirGoSum(t *testing.T) {
	files, err := filepath.Glob(repositoryFile(".github", "workflows", "*.yml"))
	if err != nil {
		t.Fatal(err)
	}
	tools := 0
	for _, file := range files {
		name := filepath.Base(file)
		for jobName, job := range readWorkflow(t, name).Jobs {
			for _, step := range job.Steps {
				module := fmt.Sprint(step.With["go-version-file"])
				if !strings.HasPrefix(step.Uses, "actions/setup-go@") || !strings.HasSuffix(module, "shared/tooling/go.mod") {
					continue
				}
				tools++
				if fmt.Sprint(step.With["cache"]) == "false" {
					continue
				}
				want := strings.TrimSuffix(module, "go.mod") + "go.sum"
				switch path, ok := step.With["cache-dependency-path"]; {
				case !ok:
					t.Errorf("%s, job %s: setup-go sets up the Go of %s and caches without a key file, want cache-dependency-path %s",
						name, jobName, module, want)
				case fmt.Sprint(path) != want:
					t.Errorf("%s, job %s: setup-go sets up the Go of %s and keys its cache on %q, want %s", name, jobName, module, path, want)
				}
			}
		}
	}
	if tools < 5 {
		t.Errorf("found %d steps of setup-go for the tooling: the test does not read the workflows as it should", tools)
	}
}

// localActions returns the files of the actions of the repository that a step runs when it uses one (uses:
// ./.github/actions/NAME): the action.yml of the action, and of those that its steps use.
func localActions(t *testing.T, uses string) []string {
	t.Helper()
	if !strings.HasPrefix(uses, "./") {
		return nil
	}
	file := strings.TrimPrefix(uses, "./") + "/action.yml"
	data := []byte(readRepository(t, strings.Split(file, "/")...))
	var action struct {
		Runs struct {
			Steps []struct {
				Uses string `yaml:"uses"`
			} `yaml:"steps"`
		} `yaml:"runs"`
	}
	if err := yaml.Unmarshal(data, &action); err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	files := []string{file}
	for _, step := range action.Runs.Steps {
		files = append(files, localActions(t, step.Uses)...)
	}
	return files
}
