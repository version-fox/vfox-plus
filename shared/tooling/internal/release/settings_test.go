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
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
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
	branchPath      = "/repos/version-fox/vfox-plus/branches/main"
	tagSetsPath     = "/repos/version-fox/vfox-plus/rulesets?targets=tag&includes_parents=true&per_page=100"
)

// tagSet is the answers of GitHub for the rule sets of tags: the list of them, with how each is enforced, and each of them
// that is enforced, with its rules and the names that it applies to.
func tagSet(answers map[string]string, sets ...string) {
	listed := make([]string, len(sets))
	for i, set := range sets {
		id := 7 + i
		enforcement, rest, _ := strings.Cut(set, " ")
		listed[i] = fmt.Sprintf(`{"id": %d, "target": "tag", "enforcement": %q}`, id, enforcement)
		if enforcement == "active" {
			answers[fmt.Sprintf("/repos/version-fox/vfox-plus/rulesets/%d?includes_parents=true", id)] = rest
		}
	}
	answers[tagSetsPath] = "[" + strings.Join(listed, ",") + "]"
}

// ofTags is the rule set of source that has rules for the names that include names, and not for those that exclude names.
func ofTags(source, include, exclude, rules string) string {
	return fmt.Sprintf(`{"source": %q, "target": "tag", "conditions": {"ref_name": {"include": [%s], "exclude": [%s]}}, "rules": [%s]}`,
		source, include, exclude, rules)
}

// reviewersRule is the approval of the environment of the release, as the API of GitHub says it.
const reviewersRule = `{"id": 2, "type": "required_reviewers", "prevent_self_review": false, "reviewers": [
	{"type": "Team", "reviewer": {"name": "vfox-maintainers", "id": 9659231, "slug": "vfox-maintainers"}},
	{"type": "Team", "reviewer": {"name": "vfox-committers", "id": 9619992, "slug": "vfox-committers"}}]}`

// unprotected is the answer of GitHub for a branch without a classic protection.
const unprotected = `{"name": "main", "protected": false,
	"protection": {"enabled": false, "required_status_checks": {"enforcement_level": "off", "contexts": [], "checks": []}}}`

// settingsAsTheyMustBe are the answers of GitHub for a repository whose settings are those of ReleaseSettings.
func settingsAsTheyMustBe() map[string]string {
	return map[string]string{
		environmentPath: `{"id": 1, "name": "release", "can_admins_bypass": true,
			"protection_rules": [` + reviewersRule + `, {"id": 3, "type": "branch_policy"}],
			"deployment_branch_policy": {"protected_branches": false, "custom_branch_policies": true}}`,
		refsPath:    `{"total_count": 2, "branch_policies": [{"id": 1, "name": "main", "type": "branch"}, {"id": 2, "name": "v*", "type": "tag"}]}`,
		rulesPath:   `[]`,
		branchPath:  unprotected,
		tagSetsPath: `[]`,
	}
}

// checkSettingsOf checks the settings that api answers, against the record.
func checkSettingsOf(t *testing.T, api *settingsAPI, token string, record Settings) (SettingsReport, error) {
	t.Helper()
	server := httptest.NewServer(api)
	t.Cleanup(server.Close)
	reader, err := newGitHubSettings("version-fox/vfox-plus", token, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	return CheckSettings(context.Background(), reader, record)
}

// The settings as they must be hold, each of them, and the check reads them with GET requests alone, which change nothing.
func TestTheSettingsAsTheyMustBeHold(t *testing.T) {
	api := &settingsAPI{answers: settingsAsTheyMustBe()}
	report, err := checkSettingsOf(t, api, "", ReleaseSettings)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Drifts) > 0 || len(report.Breaks) > 0 {
		t.Errorf("drifts %q and breaks %q of the settings as they must be", report.Drifts, report.Breaks)
	}
	if len(report.Holds) != 7 {
		t.Errorf("holds %d settings, want 7 (self-review, the approval, the bypass, the refs, no rule set of main, no protection, "+
			"no rule set of the tags): %q", len(report.Holds), report.Holds)
	}
	want := []string{"GET " + environmentPath, "GET " + refsPath, "GET " + rulesPath, "GET " + branchPath, "GET " + tagSetsPath}
	if !slices.Equal(api.requests, want) {
		t.Errorf("requests %q, want %q", api.requests, want)
	}
	if slices.ContainsFunc(api.tokens, func(token string) bool { return token != "" }) {
		t.Errorf("a request without a token sent %q", api.tokens)
	}
}

// Each setting that differs from the record is reported, whichever way it differs, and so is what would break the release
// whatever the record says: a run that waits for no approval, and a rule or a protection of main that refuses the push of
// the version commit, or can refuse it.
func TestEachSettingThatDiffersIsReported(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(answers map[string]string)
		record func(record *Settings) // A record other than ReleaseSettings.
		drifts []string               // What the drifts say, one each.
		breaks []string               // What the breaks say, one each.
	}{
		{name: "the person who starts a run cannot approve it",
			change: replace(environmentPath, `"prevent_self_review": false`, `"prevent_self_review": true`),
			drifts: []string{"the person who starts a run of release cannot approve it, so that a release waits for a second person " +
				"(prevent_self_review is true, where the record says false)"}},
		{name: "no administrator goes around the approval",
			change: replace(environmentPath, `"can_admins_bypass": true`, `"can_admins_bypass": false`),
			drifts: []string{"an administrator waits for the approval of release too (can_admins_bypass is false, where the record says true)"}},
		{name: "a record that keeps the person who starts a run from approving it",
			record: func(record *Settings) { record.PreventSelfReview, record.AdminsBypass = true, false },
			drifts: []string{"the person who starts a run of release can approve it (prevent_self_review is false, where the record says true)",
				"an administrator can start a run of release that waits for the approval without it (can_admins_bypass is true, where the record says false)"}},
		{name: "no approval", change: replace(environmentPath, reviewersRule+`, `, ``),
			drifts: []string{"a run of release waits for no approval, where the record has the Required reviewers vfox-committers, vfox-maintainers"},
			breaks: []string{"a run of release waits for no approval: the release signs and publishes what nobody approved"}},
		{name: "another approver", change: replace(environmentPath, `"type": "Team", "reviewer": {"name": "vfox-committers", "id": 9619992, "slug": "vfox-committers"}`,
			`"type": "User", "reviewer": {"login": "someone", "id": 1}`),
			drifts: []string{"a run of release is approved by User someone, vfox-maintainers, not by the teams vfox-committers, vfox-maintainers"}},
		{name: "a wait timer", change: replace(environmentPath, `{"id": 3, "type": "branch_policy"}`,
			`{"id": 3, "type": "branch_policy"}, {"id": 4, "type": "wait_timer", "wait_timer": 30}`),
			drifts: []string{"release has the protection rule wait_timer, which the record does not have"}},
		{name: "every branch", change: replace(environmentPath, `{"protected_branches": false, "custom_branch_policies": true}`, `null`),
			drifts: []string{"every branch and tag can use release: limit it to main (branch) and v* (tag)"}},
		{name: "the protected branches", change: replace(environmentPath, `{"protected_branches": false, "custom_branch_policies": true}`,
			`{"protected_branches": true, "custom_branch_policies": false}`),
			drifts: []string{"release is for the protected branches, not for main (branch) and v* (tag) alone"}},
		{name: "another branch", change: replace(refsPath, `{"id": 2, "name": "v*", "type": "tag"}`, `{"id": 2, "name": "v*", "type": "tag"}, {"id": 3, "name": "*", "type": "branch"}`),
			drifts: []string{"main (branch), v* (tag) and * (branch) can use release, where only main (branch) and v* (tag) should"}},
		{name: "a tag of a branch", change: replace(refsPath, `"name": "v*", "type": "tag"`, `"name": "v*", "type": "branch"`),
			drifts: []string{"main (branch) and v* (branch) can use release, where only main (branch) and v* (tag) should"}},
		{name: "no environment", change: func(answers map[string]string) { delete(answers, environmentPath) },
			drifts: []string{"the repository has no environment release"},
			breaks: []string{"a run of the release waits for no approval: the repository has no environment release"}},

		// A rule set makes GitHub say that main is protected, which a classic protection is not.
		{name: "a rule set that keeps main from a deletion and a force push", change: func(answers map[string]string) {
			answers[rulesPath] = `[{"type": "deletion", "ruleset_source_type": "Repository", "ruleset_source": "version-fox/vfox-plus", "ruleset_id": 7},
				{"type": "non_fast_forward", "ruleset_source_type": "Repository", "ruleset_source": "version-fox/vfox-plus", "ruleset_id": 7}]`
			answers[branchPath] = strings.Replace(unprotected, `"protected": false`, `"protected": true`, 1)
		}, drifts: []string{
			"main has Restrict deletions (deletion), of rule set 7 of version-fox/vfox-plus, which the record does not have",
			"main has Block force pushes (non_fast_forward), of rule set 7 of version-fox/vfox-plus, which the record does not have"}},
		{name: "a rule set that requires a pull request", change: func(answers map[string]string) {
			answers[rulesPath] = `[{"type": "pull_request", "parameters": {"required_approving_review_count": 1, "dismiss_stale_reviews_on_push": false,
				"require_code_owner_review": false, "require_last_push_approval": false, "required_review_thread_resolution": false},
				"ruleset_source_type": "Repository", "ruleset_source": "version-fox/vfox-plus", "ruleset_id": 7}]`
		}, drifts: []string{"main has Require a pull request before merging (pull_request), of rule set 7 of version-fox/vfox-plus, which the record does not have"},
			breaks: []string{"Require a pull request before merging (pull_request), of rule set 7 of version-fox/vfox-plus, refuses the version commit " +
				"that publish pushes to main with the token of its run: no pull request brings the commit"}},
		{name: "rule sets of the repository and of the organization that require status checks", change: func(answers map[string]string) {
			answers[rulesPath] = `[{"type": "required_status_checks", "parameters": {"strict_required_status_checks_policy": false,
					"required_status_checks": [{"context": "Lint and unit tests", "integration_id": 15368}, {"context": "Repository"}]},
				"ruleset_source_type": "Repository", "ruleset_source": "version-fox/vfox-plus", "ruleset_id": 7},
				{"type": "required_status_checks", "parameters": {"strict_required_status_checks_policy": true,
					"required_status_checks": [{"context": "Repository"}]},
				"ruleset_source_type": "Organization", "ruleset_source": "version-fox", "ruleset_id": 8}]`
		}, drifts: []string{"main has Require status checks to pass (required_status_checks), of rule set 7 of version-fox/vfox-plus, " +
			"rule set 8 of version-fox, which the record does not have"},
			breaks: []string{"Require status checks to pass (required_status_checks), of rule set 7 of version-fox/vfox-plus, rule set 8 of version-fox, " +
				"refuses the version commit that publish pushes to main with the token of its run: no check has run on the commit " +
				"(it requires Lint and unit tests, Repository)"}},
		{name: "a rule set that restricts the messages of commits", change: func(answers map[string]string) {
			answers[rulesPath] = `[{"type": "commit_message_pattern", "parameters": {"operator": "starts_with", "pattern": "feat"},
				"ruleset_source_type": "Repository", "ruleset_source": "version-fox/vfox-plus", "ruleset_id": 9}]`
		}, drifts: []string{"main has Restrict commit metadata (the message) (commit_message_pattern), of rule set 9 of version-fox/vfox-plus, which the record does not have"},
			breaks: []string{"Restrict commit metadata (the message) (commit_message_pattern), of rule set 9 of version-fox/vfox-plus, can refuse the version " +
				"commit that publish pushes to main with the token of its run, by what it is set to"}},
		{name: "a rule that the check does not know", change: func(answers map[string]string) {
			answers[rulesPath] = `[{"type": "a_rule_of_tomorrow", "ruleset_source_type": "Repository", "ruleset_source": "version-fox/vfox-plus", "ruleset_id": 9}]`
		}, drifts: []string{"main has the rule a_rule_of_tomorrow, of rule set 9 of version-fox/vfox-plus, which the record does not have"},
			breaks: []string{"the rule a_rule_of_tomorrow, of rule set 9 of version-fox/vfox-plus, can refuse the version commit"}},
		{name: "a classic protection that requires status checks", change: func(answers map[string]string) {
			answers[branchPath] = `{"name": "main", "protected": true, "protection": {"enabled": true,
				"required_status_checks": {"enforcement_level": "non_admins", "contexts": ["mygo", "phone"],
					"checks": [{"context": "mygo", "app_id": null}, {"context": "phone", "app_id": null}]}}}`
		}, drifts: []string{"main has a classic branch protection, which the record does not have"},
			breaks: []string{"the classic protection of main refuses the version commit that publish pushes to it with the token of its run: " +
				"it requires the status checks mygo, phone, and no check has run on the commit"}},
		{name: "a classic protection whose other settings an administrator reads", change: func(answers map[string]string) {
			answers[branchPath] = strings.Replace(strings.Replace(unprotected, `"protected": false`, `"protected": true`, 1),
				`"enabled": false`, `"enabled": true`, 1)
		}, drifts: []string{"main has a classic branch protection, which the record does not have"},
			breaks: []string{"the classic protection of main can refuse the version commit that publish pushes to it with the token of its run, " +
				"by settings that only the token of an administrator reads"}},

		// The record of main can say more than GitHub has.
		{name: "a record of a rule set that main does not have",
			record: func(record *Settings) { record.BranchRules = []string{"non_fast_forward", "deletion"} },
			drifts: []string{"no rule set of main has Restrict deletions (deletion), which the record has",
				"no rule set of main has Block force pushes (non_fast_forward), which the record has"}},
		{name: "a record of a classic protection that main does not have",
			record: func(record *Settings) { record.BranchProtection = true },
			drifts: []string{"main has no classic branch protection, which the record has"}},
		// A rule that refuses the version commit breaks the release whatever the record says.
		{name: "a record of a rule that refuses the version commit", change: func(answers map[string]string) {
			answers[rulesPath] = `[{"type": "required_signatures", "ruleset_source_type": "Repository", "ruleset_source": "version-fox/vfox-plus", "ruleset_id": 7}]`
		}, record: func(record *Settings) { record.BranchRules = []string{"required_signatures"} },
			breaks: []string{"Require signed commits (required_signatures), of rule set 7 of version-fox/vfox-plus, refuses the version commit " +
				"that publish pushes to main with the token of its run: nobody signed the commit"}},

		// The tags of the versions, which publish pushes: the record has no rule set of them.
		{name: "rule sets that keep a tag from being moved or deleted", change: func(answers map[string]string) {
			tagSet(answers, "active "+ofTags("version-fox", `"~ALL"`, ``, `{"type": "deletion"}, {"type": "non_fast_forward"}, {"type": "update"}`))
		}, drifts: []string{
			"the tags of the versions have Restrict deletions (deletion), of rule set 7 of version-fox, which the record does not have",
			"the tags of the versions have Block force pushes (non_fast_forward), of rule set 7 of version-fox, which the record does not have",
			"the tags of the versions have Restrict updates (update), of rule set 7 of version-fox, which the record does not have"}},
		{name: "a rule set that restricts who creates the tag of a version", change: func(answers map[string]string) {
			tagSet(answers, "active "+ofTags("version-fox/vfox-plus", `"refs/tags/v*"`, ``, `{"type": "creation"}`))
		}, drifts: []string{"the tags of the versions have Restrict creations (creation), of rule set 7 of version-fox/vfox-plus, which the record does not have"},
			breaks: []string{"Restrict creations (creation), of rule set 7 of version-fox/vfox-plus, refuses the tag of the version that publish pushes " +
				"with the token of its run: only those whom the rule set lets bypass it create such a tag"}},
		{name: "a rule set that requires a deployment and one that restricts tag names", change: func(answers map[string]string) {
			tagSet(answers,
				"active "+ofTags("version-fox/vfox-plus", `"refs/tags/*"`, ``, `{"type": "required_deployments"}`),
				"active "+ofTags("version-fox/vfox-plus", `"refs/tags/v1.*"`, ``, `{"type": "tag_name_pattern"}`))
		}, drifts: []string{"(required_deployments), of rule set 7 of", "(tag_name_pattern), of rule set 8 of"},
			breaks: []string{"(required_deployments), of rule set 7 of version-fox/vfox-plus, refuses the tag",
				"(tag_name_pattern), of rule set 8 of version-fox/vfox-plus, can refuse the tag"}},
		{name: "rule sets of tags that are not enforced, or are not of the tags of the versions", change: func(answers map[string]string) {
			tagSet(answers,
				"disabled "+ofTags("version-fox/vfox-plus", `"~ALL"`, ``, `{"type": "creation"}`),
				"evaluate "+ofTags("version-fox/vfox-plus", `"~ALL"`, ``, `{"type": "creation"}`),
				"active "+ofTags("version-fox/vfox-plus", `"refs/tags/nightly*", "refs/tags/sandbox/*"`, ``, `{"type": "creation"}`),
				"active "+ofTags("version-fox/vfox-plus", `"~ALL"`, `"refs/tags/v*"`, `{"type": "required_signatures"}`))
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			answers := settingsAsTheyMustBe()
			if c.change != nil {
				c.change(answers)
			}
			record := ReleaseSettings
			if c.record != nil {
				c.record(&record)
			}
			report, err := checkSettingsOf(t, &settingsAPI{answers: answers}, "", record)
			if err != nil {
				t.Fatal(err)
			}
			for _, list := range []struct {
				name      string
				got, want []string
			}{{"drifts", report.Drifts, c.drifts}, {"breaks", report.Breaks, c.breaks}} {
				if len(list.got) != len(list.want) {
					t.Errorf("%s %q, want %d", list.name, list.got, len(list.want))
					continue
				}
				for i, want := range list.want {
					if !strings.Contains(list.got[i], want) {
						t.Errorf("%s %q, want %q in it", list.name, list.got[i], want)
					}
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

// The settings as GitHub said them for version-fox/vfox-plus on 2026-12-07, read without a token, in the form of its API, are
// those of the record: the approval of the two teams, which the person who starts a run can give and an administrator can go
// around, the refs, and main without a rule set or a protection. The record of before, which wanted self-review prevented, no
// administrator around the approval and a rule set on main, made settings.yml fail every week on these answers.
func TestTheSettingsAsGitHubSaidThemHold(t *testing.T) {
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
		rulesPath:   `[]`,
		tagSetsPath: `[]`,
		branchPath: `{"name":"main","commit":{"sha":"b0a52d95a09c681461e937223da74f85f42fa33d"},"protected":false,
			"protection":{"enabled":false,"required_status_checks":{"enforcement_level":"off","contexts":[],"checks":[]}},
			"protection_url":"https://api.github.com/repos/version-fox/vfox-plus/branches/main/protection"}`,
	}
	report, err := checkSettingsOf(t, &settingsAPI{answers: answers}, "", ReleaseSettings)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Drifts) > 0 || len(report.Breaks) > 0 {
		t.Errorf("drifts:\n%s\nbreaks:\n%s", strings.Join(report.Drifts, "\n"), strings.Join(report.Breaks, "\n"))
	}
	if len(report.Holds) != 7 {
		t.Errorf("holds %q, want the seven settings of the record", report.Holds)
	}
}

// The record is docs/en/dev/repository-settings.md, and ReleaseSettings is its copy for the check: a setting that changes on
// GitHub changes both, and neither changes alone.
func TestReleaseSettingsAreThoseOfTheDocument(t *testing.T) {
	data, err := os.ReadFile(repositoryFile("docs", "en", "dev", "repository-settings.md"))
	if err != nil {
		t.Fatal(err)
	}
	document := string(data)
	// row is the cells of the row of the table that names a setting.
	row := func(name string) []string {
		for line := range strings.Lines(document) {
			if strings.HasPrefix(line, "| "+name) {
				return strings.Split(strings.Trim(strings.TrimSpace(line), "|"), " | ")
			}
		}
		t.Fatalf("the document has no row of %s", name)
		return nil
	}
	onOff := map[bool]string{true: "on", false: "off"}
	for name, value := range map[string]bool{
		"Prevent self-review (`prevent_self_review`)":                                      ReleaseSettings.PreventSelfReview,
		"Allow administrators to bypass configured protection rules (`can_admins_bypass`)": ReleaseSettings.AdminsBypass,
	} {
		if is := strings.TrimSpace(row(name)[1]); is != onOff[value] && !strings.HasPrefix(is, onOff[value]+",") {
			t.Errorf("the document says %q of %s, and ReleaseSettings %t", is, name, value)
		}
	}
	reviewers := row("Required reviewers")[1]
	for _, team := range ReleaseSettings.Reviewers {
		if !strings.Contains(reviewers, "`@version-fox/"+team+"`") {
			t.Errorf("the document says the reviewers %q, without %s of ReleaseSettings", reviewers, team)
		}
	}
	if strings.Count(reviewers, "`@") != len(ReleaseSettings.Reviewers) {
		t.Errorf("the document says the reviewers %q, ReleaseSettings %q", reviewers, ReleaseSettings.Reviewers)
	}
	for _, ref := range ReleaseSettings.Refs {
		if !strings.Contains(row("Deployment branches and tags")[1], "`"+ref.Name+"`") {
			t.Errorf("the document does not let %s use the environment", ref)
		}
	}
	if len(ReleaseSettings.BranchRules) == 0 != strings.Contains(document, "`main` has no rule set") {
		t.Errorf("ReleaseSettings has the rules %q of main, and the document says otherwise", ReleaseSettings.BranchRules)
	}
	if len(ReleaseSettings.TagRules) == 0 != strings.Contains(document, "No rule set applies to the tags of the versions") {
		t.Errorf("ReleaseSettings has the rules %q of the tags, and the document says otherwise", ReleaseSettings.TagRules)
	}
	if ReleaseSettings.BranchProtection == strings.Contains(document, "no classic branch protection") {
		t.Errorf("ReleaseSettings says %t of the classic protection of main, and the document otherwise", ReleaseSettings.BranchProtection)
	}
}

// A token is sent as GitHub asks, and a setting that cannot be read is an error, not a drift: an answer of the server that is not
// 200 or 404 says nothing of the settings, and neither does a branch that is not there.
func TestTheSettingsAreReadWithTheTokenAndAFailureIsAnError(t *testing.T) {
	api := &settingsAPI{answers: settingsAsTheyMustBe()}
	if _, err := checkSettingsOf(t, api, "a-token", ReleaseSettings); err != nil {
		t.Fatal(err)
	}
	for _, token := range api.tokens {
		if token != "Bearer a-token" {
			t.Errorf("a request sent the Authorization %q", token)
		}
	}
	for _, status := range []int{http.StatusForbidden, http.StatusInternalServerError} {
		report, err := checkSettingsOf(t, &settingsAPI{answers: settingsAsTheyMustBe(), status: status}, "", ReleaseSettings)
		if err == nil || !strings.Contains(err.Error(), http.StatusText(status)) {
			t.Errorf("an answer %d: err = %v, report %+v", status, err, report)
		}
	}
	answers := settingsAsTheyMustBe()
	answers[refsPath] = `{"total_count": 101, "branch_policies": [{"name": "main", "type": "branch"}]}`
	if _, err := checkSettingsOf(t, &settingsAPI{answers: answers}, "", ReleaseSettings); err == nil || !strings.Contains(err.Error(), "more than one page") {
		t.Errorf("101 refs on one page: err = %v", err)
	}
	answers = settingsAsTheyMustBe()
	answers[tagSetsPath] = `[{"id": 7, "enforcement": "active"}]`
	if _, err := checkSettingsOf(t, &settingsAPI{answers: answers}, "", ReleaseSettings); err == nil ||
		err.Error() != "the rules of the tags of the versions: rule set 7: not found" {
		t.Errorf("a rule set that cannot be read: err = %v", err)
	}
	answers[tagSetsPath] = "[" + strings.Repeat(`{"id": 7, "enforcement": "disabled"},`, 99) + `{"id": 7, "enforcement": "disabled"}]`
	if _, err := checkSettingsOf(t, &settingsAPI{answers: answers}, "", ReleaseSettings); err == nil || !strings.Contains(err.Error(), "more than one page") {
		t.Errorf("100 rule sets of tags on one page: err = %v", err)
	}
	answers = settingsAsTheyMustBe()
	delete(answers, branchPath)
	if _, err := checkSettingsOf(t, &settingsAPI{answers: answers}, "", ReleaseSettings); err == nil || err.Error() != "the protection of main: not found" {
		t.Errorf("no branch main: err = %v", err)
	}
	if _, err := newGitHubSettings("vfox-plus", "", ""); err == nil {
		t.Error("a repository without its owner is taken")
	}
}

// vfxtool check-settings says what holds, reports each drift and each break as an error of the workflow, and ends with an error
// when there is one; with GITHUB_API_URL it asks that API, and with GITHUB_REPOSITORY of that repository.
func TestCheckSettingsRun(t *testing.T) {
	for _, c := range []struct {
		name    string
		answers func() map[string]string
		said    []string // What it says on its standard error, when it fails.
	}{
		{"as they must be", settingsAsTheyMustBe, nil},
		{"one differs", func() map[string]string {
			answers := settingsAsTheyMustBe()
			replace(environmentPath, `"can_admins_bypass": true`, `"can_admins_bypass": false`)(answers)
			return answers
		}, []string{"::error::an administrator waits for the approval of release too",
			"::error::1 of the settings of version-fox/vfox-plus that the release relies on are not as docs/en/dev/repository-settings.md says: " +
				"set them back on GitHub, or change the document and ReleaseSettings with them\n"}},
		{"one breaks the release", func() map[string]string {
			answers := settingsAsTheyMustBe()
			answers[rulesPath] = `[{"type": "update", "ruleset_source": "version-fox/vfox-plus", "ruleset_id": 7}]`
			return answers
		}, []string{"::error::main has Restrict updates (update), of rule set 7 of version-fox/vfox-plus, which the record does not have",
			"::error::the release would break: Restrict updates (update), of rule set 7 of version-fox/vfox-plus, refuses the version commit",
			"::error::1 of the settings of version-fox/vfox-plus that the release relies on are not as",
			"; 1 of what the settings of version-fox/vfox-plus do would break the release\n"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			server := httptest.NewServer(&settingsAPI{answers: c.answers()})
			defer server.Close()
			t.Setenv("GITHUB_API_URL", server.URL)
			t.Setenv("GITHUB_REPOSITORY", "version-fox/vfox-plus")
			t.Setenv("GH_TOKEN", "")
			stdout, stderr := captureOutput(t, func() error { return CheckSettingsRun(nil) })
			err := stdout.err
			if (c.said != nil) != (err != nil) {
				t.Fatalf("err = %v, want an error %t\n%s%s", err, c.said != nil, stdout.text, stderr)
			}
			if err == nil {
				if !strings.Contains(stdout.text, "are as docs/en/dev/repository-settings.md says") || strings.Count(stdout.text, "holds: ") != 7 {
					t.Errorf("said:\n%s", stdout.text)
				}
				return
			}
			if !errors.Is(err, ErrReported) {
				t.Errorf("err = %v, not reported", err)
			}
			for _, want := range c.said {
				if !strings.Contains(stderr, want) {
					t.Errorf("said no %q:\n%s", want, stderr)
				}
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
