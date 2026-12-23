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

package remote

// The plan of a set of plugins and versions, which the computer works out and runs nothing of until it is applied
// (docs/en/dev/remote-protocol.md, "Plan"): POST /api/plan, /api/plan/apply, /api/plan/cancel and /api/plan/undo.

import (
	"context"
	"net/http"
)

// PlanEntry is one thing that a plan is asked for: a plugin, and of it a version to install and to use.
type PlanEntry struct {
	Sdk string `json:"sdk"`
	// Source is a plugin URL to add the plugin from, left out for the registry.
	Source  string `json:"source,omitempty"`
	Version string `json:"version,omitempty"`
	// Scope is global or project, left out to only install the version; Project is the listed folder of the project.
	Scope   string `json:"scope,omitempty"`
	Project string `json:"project,omitempty"`
}

// Where the versions of a plan are used.
const (
	PlanScopeGlobal  = "global"
	PlanScopeProject = "project"
)

// PlanPlugin is what the plan does with a plugin.
type PlanPlugin struct {
	Name     string `json:"name"`
	Source   string `json:"source,omitempty"`
	Official bool   `json:"official,omitempty"`
	Added    bool   `json:"added,omitempty"`
	Known    bool   `json:"known,omitempty"`
	Command  string `json:"command,omitempty"`
}

// PlanVersion is what the plan does with a version.
type PlanVersion struct {
	Sdk       string   `json:"sdk"`
	Version   string   `json:"version"`
	Installed bool     `json:"installed,omitempty"`
	Alias     string   `json:"alias,omitempty"`
	Linked    string   `json:"linked,omitempty"`
	UsedBy    []string `json:"usedBy,omitempty"`
	Command   string   `json:"command,omitempty"`
}

// PlanUse is a version that the plan puts in effect; Was is the version in effect there now, empty for none.
type PlanUse struct {
	Sdk     string `json:"sdk"`
	Version string `json:"version"`
	Scope   string `json:"scope"`
	Project string `json:"project,omitempty"`
	Was     string `json:"was,omitempty"`
	Same    bool   `json:"same,omitempty"`
	Command string `json:"command"`
}

// PlanEnv is a variable that using a version changes.
type PlanEnv struct {
	Sdk      string `json:"sdk"`
	Variable string `json:"variable"`
}

// The kinds of a conflict of a plan.
const (
	PlanConflictShadowed = "shadowed"
	PlanConflictSystem   = "system"
	PlanConflictLinked   = "linked"
)

// PlanConflict is something that may make a version not the one that runs.
type PlanConflict struct {
	Sdk     string `json:"sdk"`
	Kind    string `json:"kind"`
	Path    string `json:"path,omitempty"`
	Version string `json:"version,omitempty"`
}

// PlanProblem is an entry that the plan cannot do: Reason is vfox's own words, and Unknown says that the plugin is not known.
type PlanProblem struct {
	Entry   PlanEntry `json:"entry"`
	Reason  string    `json:"reason,omitempty"`
	Unknown bool      `json:"unknown,omitempty"`
}

// PlanCommand is a command that applying the plan queues.
type PlanCommand struct {
	Line      string `json:"line"`
	Operation string `json:"operation"`
}

// Plan is what applying a set of entries would do.
type Plan struct {
	Plugins   []PlanPlugin   `json:"plugins"`
	Versions  []PlanVersion  `json:"versions"`
	Uses      []PlanUse      `json:"uses"`
	Env       []PlanEnv      `json:"env"`
	Conflicts []PlanConflict `json:"conflicts"`
	Problems  []PlanProblem  `json:"problems"`
	Commands  []PlanCommand  `json:"commands"`
}

// Empty says that applying the plan would queue nothing.
func (p Plan) Empty() bool { return len(p.Commands) == 0 }

// PlanRun is a plan that was applied: its tasks in their order, and the ID that cancels and undoes it as a whole.
type PlanRun struct {
	ID    string `json:"id"`
	Plan  Plan   `json:"plan"`
	Tasks []Task `json:"tasks"`
}

// PlanTasks are the tasks that cancelling or undoing a run touched.
type PlanTasks struct {
	Tasks []Task `json:"tasks"`
}

type planRequest struct {
	Entries []PlanEntry `json:"entries"`
}

type planRunRequest struct {
	ID string `json:"id"`
}

// PreviewPlan asks what applying the entries would do (POST /api/plan). It runs nothing.
func (c *Client) PreviewPlan(ctx context.Context, entries []PlanEntry) (Plan, error) {
	return result[Plan](ctx, c, http.MethodPost, "/api/plan", nil, planRequest{Entries: entries})
}

// ApplyPlan queues the plan of the entries as one run (POST /api/plan/apply).
func (c *Client) ApplyPlan(ctx context.Context, entries []PlanEntry) (PlanRun, error) {
	return result[PlanRun](ctx, c, http.MethodPost, "/api/plan/apply", nil, planRequest{Entries: entries})
}

// CancelPlan cancels the tasks of the run that have not ended (POST /api/plan/cancel).
func (c *Client) CancelPlan(ctx context.Context, id string) ([]Task, error) {
	answer, err := result[PlanTasks](ctx, c, http.MethodPost, "/api/plan/cancel", nil, planRunRequest{ID: id})
	return answer.Tasks, err
}

// UndoPlan queues what takes back what the tasks of the run did (POST /api/plan/undo).
func (c *Client) UndoPlan(ctx context.Context, id string) ([]Task, error) {
	answer, err := result[PlanTasks](ctx, c, http.MethodPost, "/api/plan/undo", nil, planRunRequest{ID: id})
	return answer.Tasks, err
}
