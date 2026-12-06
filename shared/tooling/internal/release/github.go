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
	"strings"

	"github.com/google/go-github/v93/github"
)

// gitHubRuns reads the runs of the workflows of a repository through the API of GitHub.
type gitHubRuns struct {
	client      *github.Client
	owner, name string
}

// newGitHubRuns reads the runs of repository (OWNER/NAME) with token. apiURL is the address of the API, that of
// github.com when empty.
func newGitHubRuns(repository, token, apiURL string) (gitHubRuns, error) {
	owner, name, ok := strings.Cut(repository, "/")
	if !ok || owner == "" || name == "" {
		return gitHubRuns{}, fmt.Errorf("the repository must be OWNER/NAME, got %q", repository)
	}
	if token == "" {
		return gitHubRuns{}, errors.New("GH_TOKEN is empty: it takes a token to read the runs of the workflows")
	}
	options := []github.ClientOptionsFunc{github.WithAuthToken(token)}
	if apiURL != "" {
		options = append(options, github.WithURLs(&apiURL, nil))
	}
	client, err := github.NewClient(options...)
	if err != nil {
		return gitHubRuns{}, err
	}
	return gitHubRuns{client: client, owner: owner, name: name}, nil
}

// PushRuns lists the runs of a workflow for pushes of a commit to a branch.
func (g gitHubRuns) PushRuns(ctx context.Context, workflow, branch, commit string) ([]WorkflowRun, error) {
	listed, _, err := g.client.Actions.ListWorkflowRunsByFileName(ctx, g.owner, g.name, workflow, &github.ListWorkflowRunsOptions{
		Branch:      branch,
		Event:       "push",
		HeadSHA:     commit,
		ListOptions: github.ListOptions{PerPage: 100},
	})
	if err != nil {
		return nil, err
	}
	runs := make([]WorkflowRun, 0, len(listed.WorkflowRuns))
	for _, run := range listed.WorkflowRuns {
		runs = append(runs, WorkflowRun{
			HeadSHA:        run.GetHeadSHA(),
			HeadBranch:     run.GetHeadBranch(),
			HeadRepository: run.GetHeadRepository().GetFullName(),
			Event:          run.GetEvent(),
			Status:         run.GetStatus(),
			Conclusion:     run.GetConclusion(),
			Number:         run.GetRunNumber(),
			URL:            run.GetHTMLURL(),
		})
	}
	return runs, nil
}
