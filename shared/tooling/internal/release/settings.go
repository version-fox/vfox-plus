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
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// The release relies on settings of the repository on GitHub that no file of the repository holds
// (docs/en/dev/repository-settings.md): who approves a release, that the person who starts a release is not the one who
// approves it, that no administrator goes around the approval, which refs may use the environment of the release, and the
// rules that keep the history of main. vfxtool check-settings reads them, through requests that change nothing, and reports
// each one that is not as it must be.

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
	// Refs are the branches and the tags that may use the environment, and no others.
	Refs []DeploymentRef
	// Branch is the branch that the release is made from, and pushes its version commit to.
	Branch string
	// BranchRules are the types of the rules that a rule set applies to Branch: no force push, no deletion.
	BranchRules []string
}

// ReleaseSettings are the settings that the release of vfox-plus relies on (docs/en/dev/repository-settings.md).
var ReleaseSettings = Settings{
	Environment: "release",
	Reviewers:   []string{"vfox-committers", "vfox-maintainers"},
	Refs:        []DeploymentRef{{Name: "main", Type: "branch"}, {Name: "v*", Type: "tag"}},
	Branch:      "main",
	BranchRules: []string{"deletion", "non_fast_forward"},
}

// branchRules are the rules of a rule set that the release relies on, by their types: the names that the settings of GitHub
// give them, and what a branch without them is open to.
var branchRules = map[string]struct{ name, without string }{
	"deletion":         {"Restrict deletions", "can be deleted"},
	"non_fast_forward": {"Block force pushes", "can have its history rewritten by a force push"},
}

// SettingsReader reads the settings of a repository on GitHub.
type SettingsReader interface {
	// Environment reads an environment of the repository, and found is false when it has none of the name.
	Environment(ctx context.Context, name string) (environment GitHubEnvironment, found bool, err error)
	// DeploymentRefs lists the branches and the tags that may use an environment, when it names them.
	DeploymentRefs(ctx context.Context, environment string) ([]DeploymentRef, error)
	// BranchRules lists the types of the rules that the rule sets of the repository, and of its organization, apply to a branch.
	BranchRules(ctx context.Context, branch string) ([]string, error)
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

// SettingsReport is what CheckSettings found: what holds, and what is not as it must be.
type SettingsReport struct {
	Holds  []string
	Drifts []string
}

// CheckSettings compares the settings that reader reads with want. A setting that differs is a drift of the report; an error is
// a setting that could not be read.
func CheckSettings(ctx context.Context, reader SettingsReader, want Settings) (SettingsReport, error) {
	var report SettingsReport
	holds := func(format string, args ...any) { report.Holds = append(report.Holds, fmt.Sprintf(format, args...)) }
	drifts := func(format string, args ...any) { report.Drifts = append(report.Drifts, fmt.Sprintf(format, args...)) }

	environment, found, err := reader.Environment(ctx, want.Environment)
	if err != nil {
		return report, fmt.Errorf("the environment %s: %w", want.Environment, err)
	}
	if !found {
		drifts("the repository has no environment %s, which holds the secrets of the release and its approval", want.Environment)
	} else {
		reviewers, approved := []string(nil), false
		for _, rule := range environment.ProtectionRules {
			if rule.Type != "required_reviewers" {
				continue
			}
			approved = true
			for _, reviewer := range rule.Reviewers {
				name := reviewer.Reviewer.Slug
				if reviewer.Type != "Team" {
					name = reviewer.Type + " " + reviewer.Reviewer.Login
				}
				reviewers = append(reviewers, name)
			}
			if rule.PreventSelfReview {
				holds("the person who starts a run of %s cannot approve it (prevent_self_review)", want.Environment)
			} else {
				drifts("the person who starts a run of %s can approve it: turn Prevent self-review on (prevent_self_review is false)",
					want.Environment)
			}
		}
		slices.Sort(reviewers)
		wantReviewers := slices.Sorted(slices.Values(want.Reviewers))
		switch {
		case !approved:
			drifts("a run of %s waits for no approval: it needs the Required reviewers %s", want.Environment, strings.Join(wantReviewers, ", "))
		case !slices.Equal(reviewers, wantReviewers):
			drifts("a run of %s is approved by %s, not by the teams %s", want.Environment, orNone(reviewers), strings.Join(wantReviewers, ", "))
		default:
			holds("a run of %s waits for the approval of a member of %s", want.Environment, strings.Join(reviewers, " or "))
		}
		if environment.CanAdminsBypass {
			drifts("an administrator can run %s without the approval: turn Allow administrators to bypass configured protection "+
				"rules off (can_admins_bypass is true)", want.Environment)
		} else {
			holds("an administrator waits for the approval of %s too (can_admins_bypass)", want.Environment)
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
	for _, rule := range want.BranchRules {
		known := branchRules[rule]
		if slices.Contains(rules, rule) {
			holds("a rule set of %s has %s (%s)", want.Branch, known.name, rule)
		} else {
			drifts("no rule set of %s has %s (%s): the branch that the release checks and pushes to %s", want.Branch, known.name, rule, known.without)
		}
	}
	return report, nil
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

func (g gitHubSettings) BranchRules(ctx context.Context, branch string) ([]string, error) {
	var rules []struct {
		Type string `json:"type"`
	}
	if err := g.get(ctx, "/rules/branches/"+url.PathEscape(branch)+"?per_page=100", &rules); err != nil {
		return nil, err
	}
	types := make([]string, 0, len(rules))
	for _, rule := range rules {
		types = append(types, rule.Type)
	}
	return types, nil
}
