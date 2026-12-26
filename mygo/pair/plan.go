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

// The plan of an environment: a preview of what a set of plugins and versions would do, which runs nothing, and its application as one run
// that can be cancelled and undone as a whole (see docs/en/dev/remote-protocol.md#plan-a-preview).

package pair

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"sync"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// maxPlanEntries is how many entries a plan takes, and maxPlanRuns how many applied plans are kept to cancel and undo.
const (
	maxPlanEntries = 100
	maxPlanRuns    = 20
)

// PlanEntryDTO is one thing that the person wants: a plugin, and of it a version to install and to use.
type PlanEntryDTO struct {
	Sdk string `json:"sdk"`
	// Source is a plugin URL to add the plugin from, left out for the registry.
	Source  string `json:"source,omitempty"`
	Version string `json:"version,omitempty"`
	// Scope is global or project, left out to only install the version; Project is the listed folder of the project.
	Scope   string `json:"scope,omitempty"`
	Project string `json:"project,omitempty"`
}

// PlanPluginDTO is what the plan does with a plugin.
type PlanPluginDTO struct {
	Name     string `json:"name"`
	Source   string `json:"source,omitempty"`
	Official bool   `json:"official,omitempty"`
	Added    bool   `json:"added,omitempty"`
	Known    bool   `json:"known,omitempty"`
	Command  string `json:"command,omitempty"`
}

// PlanVersionDTO is what the plan does with a version.
type PlanVersionDTO struct {
	Sdk       string   `json:"sdk"`
	Version   string   `json:"version"`
	Installed bool     `json:"installed,omitempty"`
	Alias     string   `json:"alias,omitempty"`
	Linked    string   `json:"linked,omitempty"`
	UsedBy    []string `json:"usedBy,omitempty"`
	Command   string   `json:"command,omitempty"`
}

// PlanUseDTO is a version that the plan puts in effect; Was is the version in effect there now, left out for none.
type PlanUseDTO struct {
	Sdk     string `json:"sdk"`
	Version string `json:"version"`
	Scope   string `json:"scope"`
	Project string `json:"project,omitempty"`
	Was     string `json:"was,omitempty"`
	Same    bool   `json:"same,omitempty"`
	Command string `json:"command"`
}

// PlanEnvDTO is a variable that using a version changes.
type PlanEnvDTO struct {
	Sdk      string `json:"sdk"`
	Variable string `json:"variable"`
}

// PlanConflictDTO is something that may make a version not the one that runs: Kind is shadowed, system or linked.
type PlanConflictDTO struct {
	Sdk     string `json:"sdk"`
	Kind    string `json:"kind"`
	Path    string `json:"path,omitempty"`
	Version string `json:"version,omitempty"`
}

// PlanProblemDTO is an entry that the plan cannot do: Reason is vfox's own words, and Unknown says that the plugin is not known.
type PlanProblemDTO struct {
	Entry   PlanEntryDTO `json:"entry"`
	Reason  string       `json:"reason,omitempty"`
	Unknown bool         `json:"unknown,omitempty"`
}

// PlanCommandDTO is a command that applying the plan queues.
type PlanCommandDTO struct {
	Line      string `json:"line"`
	Operation string `json:"operation"`
}

// PlanDTO is what applying a set of entries would do. Its lists are always there.
type PlanDTO struct {
	Plugins   []PlanPluginDTO   `json:"plugins"`
	Versions  []PlanVersionDTO  `json:"versions"`
	Uses      []PlanUseDTO      `json:"uses"`
	Env       []PlanEnvDTO      `json:"env"`
	Conflicts []PlanConflictDTO `json:"conflicts"`
	Problems  []PlanProblemDTO  `json:"problems"`
	Commands  []PlanCommandDTO  `json:"commands"`
}

// PlanRunDTO is a plan that was applied: the run that it is, with the tasks that it queued in their order.
type PlanRunDTO struct {
	ID    string    `json:"id"`
	Plan  PlanDTO   `json:"plan"`
	Tasks []TaskDTO `json:"tasks"`
}

// PlanTasksDTO are the tasks that cancelling or undoing a run touched. For an undo, Undone are the ids of the tasks of the run
// that this undo dealt with, which an undo that comes later does not deal with again, and Skipped the tasks of the run that
// succeeded and that are not taken back, with why.
type PlanTasksDTO struct {
	Tasks   []TaskDTO        `json:"tasks"`
	Undone  []int            `json:"undone,omitempty"`
	Skipped []PlanSkippedDTO `json:"skipped,omitempty"`
}

// PlanSkippedDTO is a task of a run that succeeded and that its undo does not take back. Reason is unknown where what was there
// before the task is not known, unwritable where what a use replaced cannot be written back as it was, ambiguous for an
// installation that did not add exactly one version, invalid for a name that vfox does not take, changed where what a use set
// is not there any more, unread where it cannot be read, and inUse for an installation, or the addition of a plugin, of what a
// use that is not taken back may still point at; Message says it in words.
type PlanSkippedDTO struct {
	Task    int    `json:"task"`
	Line    string `json:"line"`
	Reason  string `json:"reason"`
	Message string `json:"message,omitempty"`
}

func planDTO(plan state.Plan) PlanDTO {
	dto := PlanDTO{
		Plugins: []PlanPluginDTO{}, Versions: []PlanVersionDTO{}, Uses: []PlanUseDTO{}, Env: []PlanEnvDTO{},
		Conflicts: []PlanConflictDTO{}, Problems: []PlanProblemDTO{}, Commands: []PlanCommandDTO{},
	}
	for _, one := range plan.Plugins {
		dto.Plugins = append(dto.Plugins, PlanPluginDTO{Name: one.Name, Source: one.Source, Official: one.Official, Added: one.Added, Known: one.Known, Command: one.Command})
	}
	for _, one := range plan.Versions {
		dto.Versions = append(dto.Versions, PlanVersionDTO{Sdk: one.Sdk, Version: one.Version, Installed: one.Installed, Alias: one.Alias, Linked: one.Linked, UsedBy: one.UsedBy, Command: one.Command})
	}
	for _, one := range plan.Uses {
		dto.Uses = append(dto.Uses, PlanUseDTO{Sdk: one.Sdk, Version: one.Version, Scope: string(one.Scope), Project: one.Project, Was: one.Was, Same: one.Same, Command: one.Command})
	}
	for _, one := range plan.Env {
		dto.Env = append(dto.Env, PlanEnvDTO{Sdk: one.Sdk, Variable: one.Variable})
	}
	for _, one := range plan.Conflicts {
		dto.Conflicts = append(dto.Conflicts, PlanConflictDTO{Sdk: one.Sdk, Kind: one.Kind, Path: one.Path, Version: one.Version})
	}
	for _, one := range plan.Problems {
		dto.Problems = append(dto.Problems, PlanProblemDTO{
			Entry:  PlanEntryDTO{Sdk: one.Entry.Sdk, Source: one.Entry.Source, Version: one.Entry.Version, Scope: string(one.Entry.Scope), Project: one.Entry.Project},
			Reason: one.Reason, Unknown: one.Unknown,
		})
	}
	for _, one := range plan.Commands {
		dto.Commands = append(dto.Commands, PlanCommandDTO{Line: one.Line, Operation: string(one.Operation)})
	}
	return dto
}

// planRun is an applied plan that the server keeps to cancel and to undo, and the environment that it is of. Which of its tasks
// were taken back is kept by the run itself (see state.PlanRun), task by task.
type planRun struct {
	model *state.EnvModel
	run   *state.PlanRun
	// mu orders the cancel and the undo of the run.
	mu sync.Mutex
}

// planRuns are the applied plans, the oldest first.
type planRuns struct {
	mu    sync.Mutex
	order []string
	runs  map[string]*planRun
}

func (p *planRuns) add(run *planRun) string {
	raw := make([]byte, 8)
	_, _ = rand.Read(raw)
	id := hex.EncodeToString(raw)
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.runs == nil {
		p.runs = map[string]*planRun{}
	}
	p.runs[id] = run
	p.order = append(p.order, id)
	for len(p.order) > maxPlanRuns {
		delete(p.runs, p.order[0])
		p.order = p.order[1:]
	}
	return id
}

func (p *planRuns) get(id string, model *state.EnvModel) (*planRun, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	run, ok := p.runs[id]
	if !ok || run.model != model {
		return nil, false
	}
	return run, true
}

// planEntries reads the entries of a request, and the refusal of one that a remote client may not ask for: a source that is no plugin
// URL (a file of the computer), a scope that is none, and a project that is not listed.
func planEntries(model *state.EnvModel, dtos []PlanEntryDTO) ([]state.PlanEntry, error) {
	if len(dtos) == 0 || len(dtos) > maxPlanEntries {
		return nil, missingFields("A plan needs between one and a hundred plugins.")
	}
	entries := make([]state.PlanEntry, 0, len(dtos))
	for _, dto := range dtos {
		if dto.Sdk == "" {
			return nil, missingFields("A plugin is required.")
		}
		entry := state.PlanEntry{Sdk: dto.Sdk, Version: dto.Version}
		if dto.Source != "" {
			if !vfox.IsRemotePluginSource(dto.Source) {
				return nil, rejected(CodePluginSourceRefused, "Only plugins of the registry and plugin URLs can be added from the browser; upload local files instead.")
			}
			entry.Source = dto.Source
		}
		switch core.UseScope(dto.Scope) {
		case "":
		case core.UseScopeGlobal:
			entry.Scope = core.UseScopeGlobal
		case core.UseScopeProject:
			folder, ok := listed(model, dto.Project)
			if !ok {
				return nil, rejected(CodeNoSuchProject, "No such project.")
			}
			entry.Scope, entry.Project = core.UseScopeProject, folder
		default:
			return nil, missingFields("A scope is global or project.")
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// planFolders are the folders of the projects that the entries use a version in, which the plan has to read before it is made.
func planFolders(entries []state.PlanEntry) []string {
	var folders []string
	for _, entry := range entries {
		if entry.Scope == core.UseScopeProject && !slices.Contains(folders, entry.Project) {
			folders = append(folders, entry.Project)
		}
	}
	return folders
}

// servePlan previews a plan (POST {entries}): what applying the entries would do, from what the computer knows, which runs nothing.
func (s *Server) servePlan(writer http.ResponseWriter, request *http.Request) {
	s.planRequest(writer, request, false)
}

// servePlanApply queues a plan (POST {entries}): 201 with the run, its plan and its tasks in their order. The plan is worked out again
// from what the computer knows now.
func (s *Server) servePlanApply(writer http.ResponseWriter, request *http.Request) {
	s.planRequest(writer, request, true)
}

func (s *Server) planRequest(writer http.ResponseWriter, request *http.Request, apply bool) {
	if !s.requireSession(writer, request) {
		return
	}
	if request.Method != http.MethodPost {
		refuseMethod(writer)
		return
	}
	if !s.requireSameOrigin(writer, request) {
		return
	}
	model := s.modelOf(request)
	var req struct {
		Entries []PlanEntryDTO `json:"entries"`
	}
	if err := json.NewDecoder(request.Body).Decode(&req); err != nil {
		refuseBody(writer, err, CodeMissingFields, "A plan needs plugins.")
		return
	}
	entries, err := planEntries(model, req.Entries)
	if err != nil {
		writeTaskError(writer, err)
		return
	}
	ctx, cancel := patience(request)
	defer cancel()
	if !within(ctx, model.Vfox.EnsureChecked) {
		refuseTimeout(writer, "Checking vfox timed out.")
		return
	}
	if apply {
		if err := outdated(model); err != nil {
			writeTaskError(writer, err)
			return
		}
	}
	// A plan is made of what vfox says, which a computer that was asked nothing yet has not been asked: what is not loaded
	// reads as nothing, and a plan of nothing adds what is there and takes it away again when it is taken back.
	var awaited error
	if !within(ctx, func() { awaited = model.AwaitPlanInputs(ctx, planFolders(entries)) }) || endedWithTheDeadline(ctx, awaited) {
		refuseTimeout(writer, "vfox did not answer in time.")
		return
	}
	if awaited != nil {
		writeVfoxError(writer, awaited)
		return
	}
	var plan state.Plan
	var run *state.PlanRun
	if !within(ctx, func() {
		plan = model.PlanFor(entries)
		if apply && !plan.Empty() {
			run, err = model.ApplyPlan(plan)
		}
	}) {
		refuseTimeout(writer, "The computer did not answer in time. The plan may still be queued.")
		return
	}
	if !apply {
		writeJSON(writer, planDTO(plan))
		return
	}
	if run == nil {
		refuse(writer, http.StatusConflict, CodePlanEmpty, "The plan has nothing to do.")
		return
	}
	dto := PlanRunDTO{ID: s.plans.add(&planRun{model: model, run: run}), Plan: planDTO(plan), Tasks: []TaskDTO{}}
	for _, task := range run.Tasks {
		dto.Tasks = append(dto.Tasks, taskDTO(task, 50))
	}
	writeJSONStatus(writer, http.StatusCreated, dto)
}

// planOutcome is what the cancel or the undo of a run did: the tasks that it answers, and for an undo the tasks of the run that it
// dealt with and those that it does not take back.
type planOutcome struct {
	tasks   []*state.VfoxTask
	undone  []*state.VfoxTask
	skipped []state.UndoSkip
}

// errPlanUndone is the answer to an undo of a run that was taken back already: 409, as the protocol says.
var errPlanUndone = errors.New("this plan was taken back already")

// servePlanCancel cancels the tasks of a run that have not ended (POST {id}), and answers them.
func (s *Server) servePlanCancel(writer http.ResponseWriter, request *http.Request) {
	s.planRunRequest(writer, request, func(_ context.Context, model *state.EnvModel, run *planRun) (planOutcome, error) {
		run.run.Cancel(model)
		return planOutcome{tasks: run.run.Tasks}, nil
	})
}

// servePlanUndo queues what takes back what the tasks of a run that succeeded did (POST {id}), the last first: 201 with the tasks
// that take back, the tasks of the run that this undo dealt with (undone) and those that succeeded and are not taken back, with
// why (skipped). A task is dealt with once, whenever it ended: an undo that comes after a task that was still running takes that
// one back, and 409 says that the run was taken back only where it has no task left that succeeded and was not dealt with. What a
// use set is read before it is put back, for no longer than the request may take: nothing is taken back where that runs out. It
// goes on where the client is gone.
func (s *Server) servePlanUndo(writer http.ResponseWriter, request *http.Request) {
	s.planRunRequest(writer, request, func(ctx context.Context, model *state.EnvModel, run *planRun) (planOutcome, error) {
		if run.run.TakenBack() {
			return planOutcome{}, errPlanUndone
		}
		undo, err := model.UndoPlanRun(ctx, run.run)
		return planOutcome{tasks: undo.Tasks, undone: undo.Undone, skipped: undo.Skipped}, err
	})
}

func (s *Server) planRunRequest(writer http.ResponseWriter, request *http.Request, act func(context.Context, *state.EnvModel, *planRun) (planOutcome, error)) {
	if !s.requireSession(writer, request) {
		return
	}
	if request.Method != http.MethodPost {
		refuseMethod(writer)
		return
	}
	if !s.requireSameOrigin(writer, request) {
		return
	}
	model := s.modelOf(request)
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(request.Body).Decode(&req); err != nil || req.ID == "" {
		refuseBody(writer, err, CodeMissingFields, "A plan run is required.")
		return
	}
	run, ok := s.plans.get(req.ID, model)
	if !ok {
		refuse(writer, http.StatusNotFound, CodeNoSuchPlanRun, "No such plan.")
		return
	}
	// A cancel or an undo is not given up with the request: an undo would take nothing back, and say nothing of it.
	ctx, cancel := regardless(request)
	defer cancel()
	var outcome planOutcome
	var err error
	if !within(ctx, func() {
		run.mu.Lock()
		defer run.mu.Unlock()
		outcome, err = act(ctx, model, run)
	}) {
		refuseTimeout(writer, "The computer did not answer in time.")
		return
	}
	if errors.Is(err, errPlanUndone) {
		refuse(writer, http.StatusConflict, CodePlanUndone, "This plan was taken back already.")
		return
	}
	// What an undo could not make a command of is said by what it did not take back, and is no failure of the request.
	if err != nil && len(outcome.tasks) == 0 && len(outcome.undone) == 0 && len(outcome.skipped) == 0 {
		writeTaskError(writer, err)
		return
	}
	dto := PlanTasksDTO{Tasks: []TaskDTO{}}
	for _, task := range outcome.tasks {
		dto.Tasks = append(dto.Tasks, taskDTO(task, 50))
	}
	for _, task := range outcome.undone {
		dto.Undone = append(dto.Undone, task.ID)
	}
	for _, skip := range outcome.skipped {
		dto.Skipped = append(dto.Skipped, PlanSkippedDTO{Task: skip.Task.ID, Line: skip.Line, Reason: string(skip.Reason), Message: skip.Message()})
	}
	writeJSONStatus(writer, http.StatusCreated, dto)
}
