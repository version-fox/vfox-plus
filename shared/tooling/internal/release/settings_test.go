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
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
)

// settingsAPI is the API of GitHub for the settings of version-fox/vfox-plus: the answers by the path of the request, with its
// query, and what it was asked.
type settingsAPI struct {
	answers map[string]string // A path that is not here is answered with 404.
	status  int               // When set, the status of every answer.

	mu       sync.Mutex
	requests []string // METHOD path?query
	tokens   []string // The Authorization header of each request.
}

func (a *settingsAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	a.requests = append(a.requests, r.Method+" "+r.URL.RequestURI())
	a.tokens = append(a.tokens, r.Header.Get("Authorization"))
	a.mu.Unlock()
	if a.status != 0 {
		http.Error(w, `{"message":"Server Error"}`, a.status)
		return
	}
	body, ok := a.answers[r.URL.RequestURI()]
	if !ok || r.Method != http.MethodGet {
		http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, body)
}

// The paths of the settings of version-fox/vfox-plus.
const (
	environmentPath = "/repos/version-fox/vfox-plus/environments/release"
	refsPath        = "/repos/version-fox/vfox-plus/environments/release/deployment-branch-policies?per_page=100"
	rulesPath       = "/repos/version-fox/vfox-plus/rules/branches/main?per_page=100"
)

// settingsAsTheyMustBe are the answers of GitHub for a repository whose settings are those of ReleaseSettings.
func settingsAsTheyMustBe() map[string]string {
	return map[string]string{
		environmentPath: `{"id": 1, "name": "release", "can_admins_bypass": false,
			"protection_rules": [
				{"id": 2, "type": "required_reviewers", "prevent_self_review": true, "reviewers": [
					{"type": "Team", "reviewer": {"name": "vfox-maintainers", "id": 9659231, "slug": "vfox-maintainers"}},
					{"type": "Team", "reviewer": {"name": "vfox-committers", "id": 9619992, "slug": "vfox-committers"}}]},
				{"id": 3, "type": "branch_policy"}],
			"deployment_branch_policy": {"protected_branches": false, "custom_branch_policies": true}}`,
		refsPath: `{"total_count": 2, "branch_policies": [{"id": 1, "name": "main", "type": "branch"}, {"id": 2, "name": "v*", "type": "tag"}]}`,
		rulesPath: `[{"type": "deletion", "ruleset_source_type": "Repository", "ruleset_id": 7},
			{"type": "non_fast_forward", "ruleset_source_type": "Repository", "ruleset_id": 7},
			{"type": "creation", "ruleset_source_type": "Organization", "ruleset_id": 8}]`,
	}
}

// checkSettingsOf checks the settings that api answers, against ReleaseSettings.
func checkSettingsOf(t *testing.T, api *settingsAPI, token string) (SettingsReport, error) {
	t.Helper()
	server := httptest.NewServer(api)
	t.Cleanup(server.Close)
	reader, err := newGitHubSettings("version-fox/vfox-plus", token, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	return CheckSettings(context.Background(), reader, ReleaseSettings)
}

// The settings as they must be hold, each of them, and the check reads them with GET requests alone, which change nothing.
func TestTheSettingsAsTheyMustBeHold(t *testing.T) {
	api := &settingsAPI{answers: settingsAsTheyMustBe()}
	report, err := checkSettingsOf(t, api, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Drifts) > 0 {
		t.Errorf("drifts of the settings as they must be: %q", report.Drifts)
	}
	if len(report.Holds) != 6 {
		t.Errorf("holds %d settings, want 6 (the approval, of whom, no administrator around it, the refs, two rules): %q",
			len(report.Holds), report.Holds)
	}
	want := []string{"GET " + environmentPath, "GET " + refsPath, "GET " + rulesPath}
	if !slices.Equal(api.requests, want) {
		t.Errorf("requests %q, want %q", api.requests, want)
	}
	if slices.ContainsFunc(api.tokens, func(token string) bool { return token != "" }) {
		t.Errorf("a request without a token sent %q", api.tokens)
	}
}

// Each setting that the release relies on is reported when GitHub says otherwise, and says what to change.
func TestEachSettingThatDiffersIsReported(t *testing.T) {
	for _, c := range []struct {
		name    string
		change  func(answers map[string]string)
		reports []string // What the drifts say, one each.
	}{
		{"the person who starts a run approves it", replace(environmentPath, `"prevent_self_review": true`, `"prevent_self_review": false`),
			[]string{"the person who starts a run of release can approve it: turn Prevent self-review on"}},
		{"an administrator goes around the approval", replace(environmentPath, `"can_admins_bypass": false`, `"can_admins_bypass": true`),
			[]string{"an administrator can run release without the approval: turn Allow administrators to bypass configured protection rules off"}},
		{"no approval", replace(environmentPath, `"type": "required_reviewers"`, `"type": "wait_timer"`),
			[]string{"a run of release waits for no approval: it needs the Required reviewers vfox-committers, vfox-maintainers"}},
		{"another approver", replace(environmentPath, `"type": "Team", "reviewer": {"name": "vfox-committers", "id": 9619992, "slug": "vfox-committers"}`,
			`"type": "User", "reviewer": {"login": "someone", "id": 1}`),
			[]string{"a run of release is approved by User someone, vfox-maintainers, not by the teams vfox-committers, vfox-maintainers"}},
		{"every branch", replace(environmentPath, `{"protected_branches": false, "custom_branch_policies": true}`, `null`),
			[]string{"every branch and tag can use release: limit it to main (branch) and v* (tag)"}},
		{"the protected branches", replace(environmentPath, `{"protected_branches": false, "custom_branch_policies": true}`,
			`{"protected_branches": true, "custom_branch_policies": false}`),
			[]string{"release is for the protected branches, not for main (branch) and v* (tag) alone"}},
		{"another branch", replace(refsPath, `{"id": 2, "name": "v*", "type": "tag"}`, `{"id": 2, "name": "v*", "type": "tag"}, {"id": 3, "name": "*", "type": "branch"}`),
			[]string{"main (branch), v* (tag) and * (branch) can use release, where only main (branch) and v* (tag) should"}},
		{"a tag of a branch", replace(refsPath, `"name": "v*", "type": "tag"`, `"name": "v*", "type": "branch"`),
			[]string{"main (branch) and v* (branch) can use release, where only main (branch) and v* (tag) should"}},
		{"main can be deleted", replace(rulesPath, `{"type": "deletion", "ruleset_source_type": "Repository", "ruleset_id": 7},`, ``),
			[]string{"no rule set of main has Restrict deletions (deletion): the branch that the release checks and pushes to can be deleted"}},
		{"main has no rule set", func(answers map[string]string) { answers[rulesPath] = `[]` },
			[]string{"no rule set of main has Restrict deletions (deletion)", "no rule set of main has Block force pushes (non_fast_forward)"}},
		{"no environment", func(answers map[string]string) { delete(answers, environmentPath) },
			[]string{"the repository has no environment release"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			answers := settingsAsTheyMustBe()
			c.change(answers)
			report, err := checkSettingsOf(t, &settingsAPI{answers: answers}, "")
			if err != nil {
				t.Fatal(err)
			}
			if len(report.Drifts) != len(c.reports) {
				t.Fatalf("drifts %q, want %d", report.Drifts, len(c.reports))
			}
			for i, want := range c.reports {
				if !strings.Contains(report.Drifts[i], want) {
					t.Errorf("drift %q, want %q in it", report.Drifts[i], want)
				}
			}
		})
	}
}

// replace changes the answer of a path, which must have old in it.
func replace(path, old, new string) func(map[string]string) {
	return func(answers map[string]string) {
		if !strings.Contains(answers[path], old) {
			panic("the answer of " + path + " has no " + old)
		}
		answers[path] = strings.Replace(answers[path], old, new, 1)
	}
}

// The settings as GitHub said them for version-fox/vfox-plus on 2026-12-07, read without a token, in the form of its API: the
// approval was there, of the two teams, and the refs; the person who started a run could approve it, an administrator could
// go around the approval, and main had no rule set.
func TestTheSettingsAsGitHubSaidThemAreReported(t *testing.T) {
	answers := map[string]string{
		environmentPath: `{"id":27310501645,"node_id":"EN_kwDOU2FjnM8AAAAGW9UvDQ","name":"release",
			"url":"https://api.github.com/repos/version-fox/vfox-plus/environments/release",
			"created_at":"2026-11-14T17:24:40Z","updated_at":"2026-11-14T18:08:24Z","can_admins_bypass":true,
			"protection_rules":[{"id":72516572,"node_id":"GA_kwDOU2FjnM4EUoPc","type":"required_reviewers","prevent_self_review":false,
				"reviewers":[{"type":"Team","reviewer":{"name":"vfox-maintainers","id":9659231,"slug":"vfox-maintainers","privacy":"closed",
					"permission":"pull","parent":null}},
				{"type":"Team","reviewer":{"name":"vfox-committers","id":9619992,"slug":"vfox-committers","privacy":"closed",
					"permission":"pull","parent":null}}]},
				{"id":72516573,"node_id":"GA_kwDOU2FjnM4EUoPd","type":"branch_policy"}],
			"deployment_branch_policy":{"protected_branches":false,"custom_branch_policies":true}}`,
		refsPath: `{"total_count":2,"branch_policies":[{"id":66723513,"node_id":"MDE2OkdhdGVCcmFuY2hQb2xpY3k2NjcyMzUxMw==","name":"main","type":"branch"},
			{"id":66723716,"node_id":"MDE2OkdhdGVCcmFuY2hQb2xpY3k2NjcyMzcxNg==","name":"v*","type":"tag"}]}`,
		rulesPath: `[]`,
	}
	report, err := checkSettingsOf(t, &settingsAPI{answers: answers}, "")
	if err != nil {
		t.Fatal(err)
	}
	var drifts []string
	for _, drift := range report.Drifts {
		drifts = append(drifts, regexp.MustCompile(`\(([a-z_]+)`).FindStringSubmatch(drift)[1])
	}
	if want := []string{"prevent_self_review", "can_admins_bypass", "deletion", "non_fast_forward"}; !slices.Equal(drifts, want) {
		t.Errorf("drifts of %q, want of %q:\n%s", drifts, want, strings.Join(report.Drifts, "\n"))
	}
	if len(report.Holds) != 2 {
		t.Errorf("holds %q, want the approval of the two teams and the refs", report.Holds)
	}
}

// A token is sent as GitHub asks, and a setting that cannot be read is an error, not a drift: an answer of the server that is not
// 200 or 404 says nothing of the settings.
func TestTheSettingsAreReadWithTheTokenAndAFailureIsAnError(t *testing.T) {
	api := &settingsAPI{answers: settingsAsTheyMustBe()}
	if _, err := checkSettingsOf(t, api, "a-token"); err != nil {
		t.Fatal(err)
	}
	for _, token := range api.tokens {
		if token != "Bearer a-token" {
			t.Errorf("a request sent the Authorization %q", token)
		}
	}
	for _, status := range []int{http.StatusForbidden, http.StatusInternalServerError} {
		report, err := checkSettingsOf(t, &settingsAPI{answers: settingsAsTheyMustBe(), status: status}, "")
		if err == nil || !strings.Contains(err.Error(), http.StatusText(status)) {
			t.Errorf("an answer %d: err = %v, report %+v", status, err, report)
		}
	}
	answers := settingsAsTheyMustBe()
	answers[refsPath] = `{"total_count": 101, "branch_policies": [{"name": "main", "type": "branch"}]}`
	if _, err := checkSettingsOf(t, &settingsAPI{answers: answers}, ""); err == nil || !strings.Contains(err.Error(), "more than one page") {
		t.Errorf("101 refs on one page: err = %v", err)
	}
	if _, err := newGitHubSettings("vfox-plus", "", ""); err == nil {
		t.Error("a repository without its owner is taken")
	}
}

// vfxtool check-settings says what holds, reports each drift as an error of the workflow, and ends with an error when one
// setting differs; with GITHUB_API_URL it asks that API, and with GITHUB_REPOSITORY of that repository.
func TestCheckSettingsRun(t *testing.T) {
	for _, c := range []struct {
		name    string
		answers func() map[string]string
		wantErr bool
	}{
		{"as they must be", settingsAsTheyMustBe, false},
		{"one differs", func() map[string]string {
			answers := settingsAsTheyMustBe()
			replace(environmentPath, `"can_admins_bypass": false`, `"can_admins_bypass": true`)(answers)
			return answers
		}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			server := httptest.NewServer(&settingsAPI{answers: c.answers()})
			defer server.Close()
			t.Setenv("GITHUB_API_URL", server.URL)
			t.Setenv("GITHUB_REPOSITORY", "version-fox/vfox-plus")
			t.Setenv("GH_TOKEN", "")
			stdout, stderr := captureOutput(t, func() error { return CheckSettingsRun(nil) })
			err := stdout.err
			if c.wantErr != (err != nil) {
				t.Fatalf("err = %v, want an error %t\n%s%s", err, c.wantErr, stdout.text, stderr)
			}
			if c.wantErr {
				if !errors.Is(err, ErrReported) || !strings.Contains(stderr, "::error::an administrator can run release without the approval") ||
					!strings.Contains(stderr, "::error::1 of the settings of version-fox/vfox-plus") {
					t.Errorf("err = %v, and said:\n%s", err, stderr)
				}
			} else if !strings.Contains(stdout.text, "are as docs/en/dev/repository-settings.md says") || strings.Count(stdout.text, "holds: ") != 6 {
				t.Errorf("said:\n%s", stdout.text)
			}
		})
	}
	if err := CheckSettingsRun([]string{"extra"}); !errors.Is(err, ErrReported) {
		t.Errorf("an operand: err = %v", err)
	}
}

// captured is what a function wrote to its standard output, and what it returned.
type captured struct {
	text string
	err  error
}

// captureOutput runs run with its standard output and error going to files, and returns what it wrote there.
func captureOutput(t *testing.T, run func() error) (captured, string) {
	t.Helper()
	dir := t.TempDir()
	stdout, err := os.Create(dir + "/stdout")
	if err != nil {
		t.Fatal(err)
	}
	stderr, err := os.Create(dir + "/stderr")
	if err != nil {
		t.Fatal(err)
	}
	oldOut, oldErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = stdout, stderr
	result := run()
	os.Stdout, os.Stderr = oldOut, oldErr
	_ = stdout.Close()
	_ = stderr.Close()
	out, _ := os.ReadFile(dir + "/stdout")
	errText, _ := os.ReadFile(dir + "/stderr")
	return captured{text: string(out), err: result}, string(errText)
}
