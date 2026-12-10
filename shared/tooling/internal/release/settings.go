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
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// The release relies on settings of the repository on GitHub that no file of the repository holds
// (docs/en/dev/repository-settings.md, their record): the approval of a run in the environment of the release, who gives it,
// whether the person who starts a run may give it and an administrator may go around it, which refs may use the environment,
// and what protects main, which the release pushes its version commit to, and the tags of the versions, which it pushes
// too. vfxtool check-settings reads them, through requests
// that change nothing, reports each one that differs from the record, in either direction, so that a change is noticed and the
// record changes with it, and reports what would break the release whatever the record says.

// DeploymentRef is a branch or a tag that may use an environment, by its pattern.
type DeploymentRef struct {
	Name string `json:"name"`
	Type string `json:"type"` // branch or tag
}

func (r DeploymentRef) String() string { return r.Name + " (" + r.Type + ")" }

// Settings are the settings of a repository on GitHub that the release relies on.
type Settings struct {
	// Environment is the environment of the release, which holds its secrets and its identities.
	Environment string
	// Reviewers are the slugs of the teams that approve a run of the release, one of them being enough.
	Reviewers []string
	// PreventSelfReview is whether the person who starts a run is kept from approving it (prevent_self_review).
	PreventSelfReview bool
	// AdminsBypass is whether an administrator can start a run that waits for the approval without it (can_admins_bypass).
	AdminsBypass bool
	// Refs are the branches and the tags that may use the environment, and no others.
	Refs []DeploymentRef
	// Branch is the branch that the release is made from, and pushes its version commit to.
	Branch string
	// BranchRules are the types of the rules that rule sets apply to Branch, none when no rule set targets it.
	BranchRules []string
	// BranchProtection is whether Branch has a classic branch protection.
	BranchProtection bool
	// TagRules are the types of the rules that rule sets apply to the tags of the versions, v*, none when no rule set targets them.
	TagRules []string
}

// ReleaseSettings are the settings that the release of vfox-plus relies on (docs/en/dev/repository-settings.md). The
// repository has one maintainer, who starts a release and approves it, and main has no rule set and no protection, which
// lets the publish job push the version commit with the token of its run.
var ReleaseSettings = Settings{
	Environment:       "release",
	Reviewers:         []string{"vfox-committers", "vfox-maintainers"},
	PreventSelfReview: false,
	AdminsBypass:      true,
	Refs:              []DeploymentRef{{Name: "main", Type: "branch"}, {Name: "v*", Type: "tag"}},
	Branch:            "main",
	BranchRules:       nil,
	BranchProtection:  false,
	TagRules:          nil,
}

// What a rule does to the push of the version commit, which the publish job makes with the token of its run: a
// fast-forward of the branch by one new commit, which no pull request brings, no check or workflow has run on, no
// environment had a deployment of and nobody signed.
const (
	letsThrough = iota // the rule lets the push through
	refuses            // the rule refuses it
	mayRefuse          // the rule refuses it or not by its parameters, which the check does not judge
)

// branchRules are the rules that a rule set can apply to a branch, by their types: the names that the settings of GitHub
// give them, and what each does to the push of the version commit, with why it refuses it. A type that is not here may
// refuse it.
var branchRules = map[string]struct {
	name   string
	effect int
	why    string
}{
	"creation":                    {"Restrict creations", letsThrough, ""},
	"update":                      {"Restrict updates", refuses, "only those whom the rule set lets bypass it push to the branch"},
	"deletion":                    {"Restrict deletions", letsThrough, ""},
	"required_linear_history":     {"Require linear history", letsThrough, ""},
	"merge_queue":                 {"Require merge queue", refuses, "the branch takes commits from its merge queue alone"},
	"required_deployments":        {"Require deployments to succeed", refuses, "no environment had a deployment of the commit"},
	"required_signatures":         {"Require signed commits", refuses, "nobody signed the commit"},
	"pull_request":                {"Require a pull request before merging", refuses, "no pull request brings the commit"},
	"required_status_checks":      {"Require status checks to pass", refuses, "no check has run on the commit"},
	"non_fast_forward":            {"Block force pushes", letsThrough, ""},
	"commit_message_pattern":      {"Restrict commit metadata (the message)", mayRefuse, ""},
	"commit_author_email_pattern": {"Restrict commit metadata (the author's e-mail)", mayRefuse, ""},
	"committer_email_pattern":     {"Restrict commit metadata (the committer's e-mail)", mayRefuse, ""},
	"branch_name_pattern":         {"Restrict branch names", mayRefuse, ""},
	"tag_name_pattern":            {"Restrict tag names", letsThrough, ""},
	"workflows":                   {"Require workflows to pass before merging", refuses, "no workflow has run on the commit"},
	"code_scanning":               {"Require code scanning results", mayRefuse, ""},
	"code_quality":                {"Require code quality results", letsThrough, ""},
	"code_coverage":               {"Restrict code coverage", letsThrough, ""},
	"copilot_code_review":         {"Automatically request Copilot code review", letsThrough, ""},
	"license_compliance_scanning": {"Require license compliance results before merging", letsThrough, ""},
	"file_path_restriction":       {"Restrict file paths", mayRefuse, ""},
	"max_file_path_length":        {"Restrict file path length", mayRefuse, ""},
	"file_extension_restriction":  {"Restrict file extensions", mayRefuse, ""},
	"max_file_size":               {"Restrict file size", mayRefuse, ""},
}

// tagRules are what a rule of a rule set for tags does to the push of the tag of a version, which the publish job makes with the
// token of its run: it creates the tag, annotated, on the version commit, which no check or workflow has run on and nobody
// signed. A type that is not here may refuse it.
var tagRules = map[string]struct {
	effect int
	why    string
}{
	"creation":                    {refuses, "only those whom the rule set lets bypass it create such a tag"},
	"update":                      {letsThrough, ""},
	"deletion":                    {letsThrough, ""},
	"required_linear_history":     {letsThrough, ""},
	"non_fast_forward":            {letsThrough, ""},
	"required_signatures":         {refuses, "nobody signed the commit of the tag"},
	"required_status_checks":      {refuses, "no check has run on the commit of the tag"},
	"required_deployments":        {refuses, "no environment had a deployment of the commit of the tag"},
	"tag_name_pattern":            {mayRefuse, ""},
	"commit_message_pattern":      {mayRefuse, ""},
	"commit_author_email_pattern": {mayRefuse, ""},
	"committer_email_pattern":     {mayRefuse, ""},
}

// ruleName names a rule for a person, as "Block force pushes (non_fast_forward)".
func ruleName(rule string) string {
	if known, ok := branchRules[rule]; ok {
		return known.name + " (" + rule + ")"
	}
	return "the rule " + rule
}

// Rule is a rule that a rule set applies to a branch or to a tag.
type Rule struct {
	Type string
	// Ruleset names the rule set that has the rule, as "rule set 7 of OWNER/NAME".
	Ruleset string
	// Checks are the status checks that a rule of the type required_status_checks requires.
	Checks []string
}

// BranchProtection is what GitHub shows of the classic protection of a branch to a token that is not an administrator's:
// whether the branch has one, and the status checks that it requires. The token of an administrator reads the rest.
type BranchProtection struct {
	Enabled bool
	Checks  []string
}

// SettingsReader reads the settings of a repository on GitHub.
type SettingsReader interface {
	// Environment reads an environment of the repository, and found is false when it has none of the name.
	Environment(ctx context.Context, name string) (environment GitHubEnvironment, found bool, err error)
	// DeploymentRefs lists the branches and the tags that may use an environment, when it names them.
	DeploymentRefs(ctx context.Context, environment string) ([]DeploymentRef, error)
	// BranchRules lists the rules that the rule sets of the repository, and of its organization, apply to a branch.
	BranchRules(ctx context.Context, branch string) ([]Rule, error)
	// BranchProtection reads what GitHub shows of the classic protection of a branch.
	BranchProtection(ctx context.Context, branch string) (BranchProtection, error)
	// TagRules lists the rules that the active rule sets of the repository, and of its organization, apply to the tags of the
	// versions, v*.
	TagRules(ctx context.Context) ([]Rule, error)
}

// GitHubEnvironment is what the API of GitHub says of an environment.
type GitHubEnvironment struct {
	CanAdminsBypass bool `json:"can_admins_bypass"`
	ProtectionRules []struct {
		Type              string `json:"type"`
		PreventSelfReview bool   `json:"prevent_self_review"`
		Reviewers         []struct {
			Type     string `json:"type"`
			Reviewer struct {
				Slug  string `json:"slug"`
				Login string `json:"login"`
			} `json:"reviewer"`
		} `json:"reviewers"`
	} `json:"protection_rules"`
	DeploymentBranchPolicy *struct {
		ProtectedBranches    bool `json:"protected_branches"`
		CustomBranchPolicies bool `json:"custom_branch_policies"`
	} `json:"deployment_branch_policy"`
}

// SettingsReport is what CheckSettings found: what is as the record says, what differs from it, and what would break the
// release.
type SettingsReport struct {
	Holds []string
	// Drifts are the settings that differ from the record, whichever way: a change of one is set back on GitHub, or
	// changes the record.
	Drifts []string
	// Breaks are what would break the release whatever the record says: a run that waits for no approval, and a rule or a
	// protection of the branch that refuses the push of the version commit.
	Breaks []string
}

// The words of a setting that is on or off, by its value, with %s for the environment.
var (
	selfReview = map[bool]string{
		false: "the person who starts a run of %s can approve it",
		true:  "the person who starts a run of %s cannot approve it, so that a release waits for a second person",
	}
	adminsBypass = map[bool]string{
		false: "an administrator waits for the approval of %s too",
		true:  "an administrator can start a run of %s that waits for the approval without it",
	}
)

// CheckSettings compares the settings that reader reads with want, the record. A setting that differs from it is a drift of
// the report, and what would break the release is a break of it; an error is a setting that could not be read.
func CheckSettings(ctx context.Context, reader SettingsReader, want Settings) (SettingsReport, error) {
	var report SettingsReport
	holds := func(format string, args ...any) { report.Holds = append(report.Holds, fmt.Sprintf(format, args...)) }
	drifts := func(format string, args ...any) { report.Drifts = append(report.Drifts, fmt.Sprintf(format, args...)) }
	breaks := func(format string, args ...any) { report.Breaks = append(report.Breaks, fmt.Sprintf(format, args...)) }
	// compare holds or drifts a setting of the environment that is on or off.
	compare := func(name string, got, record bool, words map[bool]string) {
		said := fmt.Sprintf(words[got], want.Environment)
		if got == record {
			holds("%s (%s is %t)", said, name, got)
		} else {
			drifts("%s (%s is %t, where the record says %t)", said, name, got, record)
		}
	}

	environment, found, err := reader.Environment(ctx, want.Environment)
	if err != nil {
		return report, fmt.Errorf("the environment %s: %w", want.Environment, err)
	}
	if !found {
		drifts("the repository has no environment %s, which holds the secrets of the release and its approval", want.Environment)
		breaks("a run of the release waits for no approval: the repository has no environment %s", want.Environment)
	} else {
		reviewers, approved, others := []string(nil), false, []string(nil)
		for _, rule := range environment.ProtectionRules {
			switch rule.Type {
			case "branch_policy":
				// The refs, below.
			case "required_reviewers":
				approved = true
				for _, reviewer := range rule.Reviewers {
					name := reviewer.Reviewer.Slug
					if reviewer.Type != "Team" {
						name = reviewer.Type + " " + reviewer.Reviewer.Login
					}
					reviewers = append(reviewers, name)
				}
				compare("prevent_self_review", rule.PreventSelfReview, want.PreventSelfReview, selfReview)
			default:
				others = append(others, rule.Type)
			}
		}
		slices.Sort(reviewers)
		wantReviewers := slices.Sorted(slices.Values(want.Reviewers))
		switch {
		case !approved:
			drifts("a run of %s waits for no approval, where the record has the Required reviewers %s", want.Environment,
				strings.Join(wantReviewers, ", "))
			breaks("a run of %s waits for no approval: the release signs and publishes what nobody approved (Required reviewers)",
				want.Environment)
		case !slices.Equal(reviewers, wantReviewers):
			drifts("a run of %s is approved by %s, not by the teams %s", want.Environment, orNone(reviewers), strings.Join(wantReviewers, ", "))
		default:
			holds("a run of %s waits for the approval of a member of %s", want.Environment, strings.Join(reviewers, " or "))
		}
		compare("can_admins_bypass", environment.CanAdminsBypass, want.AdminsBypass, adminsBypass)
		for _, rule := range others {
			drifts("%s has the protection rule %s, which the record does not have", want.Environment, rule)
		}
		policy := environment.DeploymentBranchPolicy
		switch {
		case policy == nil:
			drifts("every branch and tag can use %s: limit it to %s (Deployment branches and tags)", want.Environment, refsText(want.Refs))
		case policy.ProtectedBranches || !policy.CustomBranchPolicies:
			drifts("%s is for the protected branches, not for %s alone (Deployment branches and tags)", want.Environment, refsText(want.Refs))
		default:
			refs, err := reader.DeploymentRefs(ctx, want.Environment)
			if err != nil {
				return report, fmt.Errorf("the branches and tags of %s: %w", want.Environment, err)
			}
			if sameRefs(refs, want.Refs) {
				holds("only %s can use %s", refsText(refs), want.Environment)
			} else {
				drifts("%s can use %s, where only %s should (Deployment branches and tags)", refsText(refs), want.Environment, refsText(want.Refs))
			}
		}
	}

	rules, err := reader.BranchRules(ctx, want.Branch)
	if err != nil {
		return report, fmt.Errorf("the rules of %s: %w", want.Branch, err)
	}
	types, rulesets, checks := byType(rules)
	wantTypes := slices.Sorted(slices.Values(want.BranchRules))
	if len(types) == 0 && len(wantTypes) == 0 {
		holds("%s has no rule set", want.Branch)
	}
	for _, rule := range wantTypes {
		if _, ok := rulesets[rule]; !ok {
			drifts("no rule set of %s has %s, which the record has", want.Branch, ruleName(rule))
		}
	}
	for _, rule := range types {
		by := strings.Join(rulesets[rule], ", ")
		if slices.Contains(wantTypes, rule) {
			holds("%s has %s, of %s", want.Branch, ruleName(rule), by)
		} else {
			drifts("%s has %s, of %s, which the record does not have", want.Branch, ruleName(rule), by)
		}
		known, ok := branchRules[rule]
		switch {
		case ok && known.effect == letsThrough:
		case ok && known.effect == refuses:
			why := known.why
			if len(checks[rule]) > 0 {
				why += " (it requires " + strings.Join(checks[rule], ", ") + ")"
			}
			breaks("%s, of %s, refuses the version commit that publish pushes to %s with the token of its run: %s",
				ruleName(rule), by, want.Branch, why)
		default:
			breaks("%s, of %s, can refuse the version commit that publish pushes to %s with the token of its run, by what it "+
				"is set to, which the check does not judge", ruleName(rule), by, want.Branch)
		}
	}

	protection, err := reader.BranchProtection(ctx, want.Branch)
	if err != nil {
		return report, fmt.Errorf("the protection of %s: %w", want.Branch, err)
	}
	switch {
	case protection.Enabled == want.BranchProtection && protection.Enabled:
		holds("%s has a classic branch protection", want.Branch)
	case protection.Enabled == want.BranchProtection:
		holds("%s has no classic branch protection", want.Branch)
	case protection.Enabled:
		drifts("%s has a classic branch protection, which the record does not have", want.Branch)
	default:
		drifts("%s has no classic branch protection, which the record has", want.Branch)
	}
	switch {
	case !protection.Enabled:
	case len(protection.Checks) > 0:
		breaks("the classic protection of %s refuses the version commit that publish pushes to it with the token of its run: "+
			"it requires the status checks %s, and no check has run on the commit", want.Branch, strings.Join(protection.Checks, ", "))
	default:
		breaks("the classic protection of %s can refuse the version commit that publish pushes to it with the token of its run, "+
			"by settings that only the token of an administrator reads (a pull request, signed commits, who may push)", want.Branch)
	}

	tags, err := reader.TagRules(ctx)
	if err != nil {
		return report, fmt.Errorf("the rules of the tags of the versions: %w", err)
	}
	types, rulesets, checks = byType(tags)
	wantTypes = slices.Sorted(slices.Values(want.TagRules))
	if len(types) == 0 && len(wantTypes) == 0 {
		holds("no rule set applies to the tags of the versions (v*)")
	}
	for _, rule := range wantTypes {
		if _, ok := rulesets[rule]; !ok {
			drifts("no rule set of the tags of the versions has %s, which the record has", ruleName(rule))
		}
	}
	for _, rule := range types {
		by := strings.Join(rulesets[rule], ", ")
		if slices.Contains(wantTypes, rule) {
			holds("the tags of the versions have %s, of %s", ruleName(rule), by)
		} else {
			drifts("the tags of the versions have %s, of %s, which the record does not have", ruleName(rule), by)
		}
		known, ok := tagRules[rule]
		switch {
		case ok && known.effect == letsThrough:
		case ok && known.effect == refuses:
			why := known.why
			if len(checks[rule]) > 0 {
				why += " (it requires " + strings.Join(checks[rule], ", ") + ")"
			}
			breaks("%s, of %s, refuses the tag of the version that publish pushes with the token of its run: %s",
				ruleName(rule), by, why)
		default:
			breaks("%s, of %s, can refuse the tag of the version that publish pushes with the token of its run, by what it is "+
				"set to, which the check does not judge", ruleName(rule), by)
		}
	}
	return report, nil
}

// byType groups rules by their types: the types, in order, the rule sets that apply each, and the status checks that they
// require.
func byType(rules []Rule) (types []string, rulesets, checks map[string][]string) {
	rulesets, checks = map[string][]string{}, map[string][]string{}
	for _, rule := range rules {
		if !slices.Contains(rulesets[rule.Type], rule.Ruleset) {
			rulesets[rule.Type] = append(rulesets[rule.Type], rule.Ruleset)
		}
		for _, check := range rule.Checks {
			if !slices.Contains(checks[rule.Type], check) {
				checks[rule.Type] = append(checks[rule.Type], check)
			}
		}
	}
	return slices.Sorted(maps.Keys(rulesets)), rulesets, checks
}

// sameRefs reports whether two lists hold the same refs, in any order.
func sameRefs(a, b []DeploymentRef) bool {
	key := func(r DeploymentRef) string { return r.Type + " " + r.Name }
	keys := func(refs []DeploymentRef) []string {
		out := make([]string, len(refs))
		for i, r := range refs {
			out[i] = key(r)
		}
		slices.Sort(out)
		return out
	}
	return slices.Equal(keys(a), keys(b))
}

// refsText names refs for a person, as "main (branch) and v* (tag)".
func refsText(refs []DeploymentRef) string {
	names := make([]string, len(refs))
	for i, r := range refs {
		names[i] = r.String()
	}
	if len(names) == 0 {
		return "no branch or tag"
	}
	if len(names) == 1 {
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// orNone is the names joined, or "nobody".
func orNone(names []string) string {
	if len(names) == 0 {
		return "nobody"
	}
	return strings.Join(names, ", ")
}

// gitHubSettings reads the settings of a repository with the REST API of GitHub, with GET requests alone: they read the settings
// and change none. The settings that the release relies on can be read by anyone who can read a public repository, so token may
// be empty; a token raises the number of requests that GitHub answers in an hour.
type gitHubSettings struct {
	api, repository, token string
	client                 *http.Client
}

// newGitHubSettings reads the settings of repository (OWNER/NAME) at the API apiURL, that of github.com when it is empty.
func newGitHubSettings(repository, token, apiURL string) (gitHubSettings, error) {
	owner, name, ok := strings.Cut(repository, "/")
	if !ok || owner == "" || name == "" || strings.Contains(name, "/") {
		return gitHubSettings{}, fmt.Errorf("the repository must be OWNER/NAME, got %q", repository)
	}
	if apiURL == "" {
		apiURL = "https://api.github.com"
	}
	return gitHubSettings{api: strings.TrimSuffix(apiURL, "/"), repository: repository, token: token, client: http.DefaultClient}, nil
}

// errNotFound is what GitHub answers for what the repository does not have.
var errNotFound = errors.New("not found")

// get reads the JSON of a path of the repository into value.
func (g gitHubSettings) get(ctx context.Context, path string, value any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, g.api+"/repos/"+g.repository+path, nil)
	if err != nil {
		return err
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	request.Header.Set("User-Agent", "vfxtool-check-settings")
	if g.token != "" {
		request.Header.Set("Authorization", "Bearer "+g.token)
	}
	response, err := g.client.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return err
	}
	switch {
	case response.StatusCode == http.StatusNotFound:
		return errNotFound
	case response.StatusCode != http.StatusOK:
		return fmt.Errorf("GET %s: %s: %s", request.URL.Path, response.Status, strings.TrimSpace(string(body)))
	}
	return json.Unmarshal(body, value)
}

func (g gitHubSettings) Environment(ctx context.Context, name string) (GitHubEnvironment, bool, error) {
	var environment GitHubEnvironment
	err := g.get(ctx, "/environments/"+url.PathEscape(name), &environment)
	if errors.Is(err, errNotFound) {
		return environment, false, nil
	}
	return environment, err == nil, err
}

func (g gitHubSettings) DeploymentRefs(ctx context.Context, environment string) ([]DeploymentRef, error) {
	var listed struct {
		TotalCount int             `json:"total_count"`
		Policies   []DeploymentRef `json:"branch_policies"`
	}
	if err := g.get(ctx, "/environments/"+url.PathEscape(environment)+"/deployment-branch-policies?per_page=100", &listed); err != nil {
		return nil, err
	}
	if listed.TotalCount > len(listed.Policies) {
		return nil, fmt.Errorf("%s has %d branches and tags, more than one page of them", environment, listed.TotalCount)
	}
	return listed.Policies, nil
}

// apiRule is a rule of a rule set as the API says it.
type apiRule struct {
	Type       string `json:"type"`
	RulesetID  int64  `json:"ruleset_id"`
	Source     string `json:"ruleset_source"`
	Parameters struct {
		Checks []struct {
			Context string `json:"context"`
		} `json:"required_status_checks"`
	} `json:"parameters"`
}

// rule is the rule of the rule set number id of source.
func (r apiRule) rule(id int64, source string) Rule {
	rule := Rule{Type: r.Type, Ruleset: fmt.Sprintf("rule set %d of %s", id, source)}
	for _, check := range r.Parameters.Checks {
		rule.Checks = append(rule.Checks, check.Context)
	}
	return rule
}

// BranchRules reads GET /repos/{owner}/{repo}/rules/branches/{branch}: the rules of the active rule sets that apply to the
// branch, of the repository and of its organization, which a token that is not an administrator's reads too.
func (g gitHubSettings) BranchRules(ctx context.Context, branch string) ([]Rule, error) {
	var listed []apiRule
	if err := g.get(ctx, "/rules/branches/"+url.PathEscape(branch)+"?per_page=100", &listed); err != nil {
		return nil, err
	}
	rules := make([]Rule, 0, len(listed))
	for _, rule := range listed {
		rules = append(rules, rule.rule(rule.RulesetID, rule.Source))
	}
	return rules, nil
}

// TagRules reads the rules that the active rule sets for tags, of the repository and of its organization, apply to the tags
// of the versions: GET /repos/{owner}/{repo}/rulesets?targets=tag lists the rule sets, and GET .../rulesets/{id} says the
// rules of one and the names that it applies to. The API has no list of the rules of a tag, as it has of a branch.
func (g gitHubSettings) TagRules(ctx context.Context) ([]Rule, error) {
	var listed []struct {
		ID          int64  `json:"id"`
		Enforcement string `json:"enforcement"`
	}
	if err := g.get(ctx, "/rulesets?targets=tag&includes_parents=true&per_page=100", &listed); err != nil {
		return nil, err
	}
	if len(listed) == 100 {
		return nil, errors.New("100 rule sets of tags, more than one page of them may be")
	}
	var rules []Rule
	for _, entry := range listed {
		if entry.Enforcement != "active" {
			continue // A disabled rule set, or one that only reports what it would refuse.
		}
		var ruleset struct {
			Source     string `json:"source"`
			Conditions struct {
				RefName struct {
					Include []string `json:"include"`
					Exclude []string `json:"exclude"`
				} `json:"ref_name"`
			} `json:"conditions"`
			Rules []apiRule `json:"rules"`
		}
		if err := g.get(ctx, fmt.Sprintf("/rulesets/%d?includes_parents=true", entry.ID), &ruleset); err != nil {
			return nil, fmt.Errorf("rule set %d: %w", entry.ID, err)
		}
		if !coversVersionTags(ruleset.Conditions.RefName.Include, ruleset.Conditions.RefName.Exclude) {
			continue
		}
		for _, rule := range ruleset.Rules {
			rules = append(rules, rule.rule(entry.ID, ruleset.Source))
		}
	}
	return rules, nil
}

// coversVersionTags reports whether a rule set that applies to the refs that include names and not to those that exclude
// names can apply to the tag of a version, v<version>: GitHub matches the patterns against the whole name, as refs/tags/v*,
// and ~ALL is every ref. It is on the side of reporting: a pattern that starts as a version could.
func coversVersionTags(include, exclude []string) bool {
	if slices.ContainsFunc(exclude, func(pattern string) bool {
		return pattern == "~ALL" || pattern == "refs/tags/*" || pattern == "refs/tags/v*"
	}) {
		return false
	}
	return slices.ContainsFunc(include, func(pattern string) bool {
		name, ofTags := strings.CutPrefix(pattern, "refs/tags/")
		return pattern == "~ALL" || ofTags && name != "" && strings.ContainsRune("v*?[{", rune(name[0]))
	})
}

// BranchProtection reads GET /repos/{owner}/{repo}/branches/{branch}, which says whether the branch has a classic protection
// (protection.enabled; protected is true for a rule set too) and which status checks it requires. The rest of the protection
// (GET .../branches/{branch}/protection) only the token of an administrator reads.
func (g gitHubSettings) BranchProtection(ctx context.Context, branch string) (BranchProtection, error) {
	var read struct {
		Protection struct {
			Enabled bool `json:"enabled"`
			Checks  struct {
				EnforcementLevel string   `json:"enforcement_level"`
				Contexts         []string `json:"contexts"`
			} `json:"required_status_checks"`
		} `json:"protection"`
	}
	if err := g.get(ctx, "/branches/"+url.PathEscape(branch), &read); err != nil {
		return BranchProtection{}, err
	}
	protection := BranchProtection{Enabled: read.Protection.Enabled}
	if protection.Enabled && read.Protection.Checks.EnforcementLevel != "off" {
		protection.Checks = read.Protection.Checks.Contexts
	}
	return protection, nil
}
