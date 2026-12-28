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

// The projects of an environment (see docs/en/dev/remote-protocol.md#projects).

package pair

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// ProjectToolDTO is a version that a project asks for.
type ProjectToolDTO struct {
	Sdk      string `json:"sdk"`
	Required string `json:"required"`
	// Unlink says the project file asks vfox not to make a symlink for this version.
	Unlink bool `json:"unlink,omitempty"`
	// Current is the version that vfox puts in effect in the project, left out when
	// it cannot.
	Current string `json:"current,omitempty"`
	// Fallback is the version in effect instead of Required where that is not
	// installed, left out where none is.
	Fallback string `json:"fallback,omitempty"`
	// Legacy reports that a version file such as .nvmrc asks for the version, and
	// not the .vfox.toml or vfox.toml.
	Legacy bool `json:"legacy,omitempty"`
	// Plugin reports whether the plugin is added.
	Plugin bool `json:"plugin"`
	// Candidates are installed versions that the project could use instead of a
	// version that vfox cannot use.
	Candidates []string `json:"candidates,omitempty"`
	// Refused says why vfox may not be asked to install the tool, left out where it
	// may: path, for a plugin or a version that is a path, or invalid, for one that
	// vfox does not take (see vfox.Refusal).
	Refused string `json:"refused,omitempty"`
}

// ProjectDTO is one project for the web interface.
type ProjectDTO struct {
	Path string `json:"path"`
	Name string `json:"name"`
	// Source is added, or container for the project of a development container.
	Source string `json:"source"`
	// Group is the name of the group that holds the project, left out where it is in none.
	Group   string `json:"group,omitempty"`
	Loading bool   `json:"loading"`
	Error   string `json:"error,omitempty"`
	// File reports whether it has a .vfox.toml or a vfox.toml.
	File  bool             `json:"file"`
	Tools []ProjectToolDTO `json:"tools"`
	// Missing counts the tools that vfox cannot put in effect.
	Missing int `json:"missing"`
}

// ProjectsDTO are the projects of an environment, with the folders that the
// computer suggests to add.
type ProjectsDTO struct {
	Projects    []ProjectDTO `json:"projects"`
	Suggestions []string     `json:"suggestions"`
}

// projectsDTO lists the projects of model, with what vfox says of each that
// answers until ctx is done. With fresh, it asks vfox again about every one, as
// their .vfox.toml files change by hand, too.
func projectsDTO(ctx context.Context, model *state.EnvModel, fresh bool) ProjectsDTO {
	within(ctx, model.Vfox.EnsureChecked)
	availability := model.Vfox.Availability()
	usable := availability.Usable()
	// While vfox is being probed, which another request may do, the projects are
	// being read; the events tell when it is.
	probing := availability == state.VfoxUnknown || availability == state.VfoxChecking
	refs := model.Projects.List()
	var resources []*state.AsyncResource[state.Project]
	var loads []<-chan struct{}
	if usable {
		for _, ref := range refs {
			var resource *state.AsyncResource[state.Project]
			var done <-chan struct{}
			if fresh {
				resource = model.Projects.Status(ref.Path)
				done = resource.Load()
			} else {
				resource, done = model.Projects.Ensure(ref.Path)
			}
			resources, loads = append(resources, resource), append(loads, done)
		}
		await(ctx, allDone(loads))
	}
	dto := ProjectsDTO{Projects: []ProjectDTO{}, Suggestions: orEmpty(model.Projects.Suggestions())}
	groups := model.Groups()
	for i, ref := range refs {
		one := ProjectDTO{Path: ref.Path, Name: ref.Name(), Source: string(ref.Source), Tools: []ProjectToolDTO{}}
		if index := settings.GroupOf(groups, ref.Path); index >= 0 {
			one.Group = groups[index].Name
		}
		switch {
		case probing:
			one.Loading = true
		case !usable:
			one.Error = errText(model.Vfox.Error())
		default:
			project, _ := resources[i].Value()
			one.Loading, one.Error, one.File = resources[i].IsLoading(), errText(resources[i].Error()), project.File
			for _, tool := range project.Tools {
				one.Tools = append(one.Tools, ProjectToolDTO{
					Sdk: tool.Sdk, Required: tool.Required, Unlink: tool.Unlink, Current: tool.Current, Fallback: tool.Fallback, Legacy: tool.Legacy,
					Plugin: tool.Plugin, Candidates: tool.Candidates, Refused: string(tool.Refusal()),
				})
			}
			one.Missing = project.Missing()
		}
		dto.Projects = append(dto.Projects, one)
	}
	return dto
}

// allDone is closed once every one of channels is.
func allDone(channels []<-chan struct{}) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		for _, channel := range channels {
			<-channel
		}
		close(done)
	}()
	return done
}

// projectRequest names a project.
type projectRequest struct {
	Path string `json:"path"`
}

// serveProjects lists the projects (GET, with ?refresh=true asking vfox again),
// adds one that the computer suggests, or that was removed a moment ago (POST), and forgets one that was added
// (DELETE ?path=). A browser cannot name another folder of the computer.
func (s *Server) serveProjects(writer http.ResponseWriter, request *http.Request) {
	if !s.requireSession(writer, request) {
		return
	}
	model := s.modelOf(request)
	switch request.Method {
	case http.MethodGet:
	case http.MethodPost:
		if !s.requireSameOrigin(writer, request) {
			return
		}
		req, ok := readProject(writer, request)
		if !ok {
			return
		}
		folder, found := listed(model, req.Path)
		if !found {
			folder, found = suggested(model, req.Path)
		}
		if !found {
			// The undo of a removal, which no device is asked to confirm: the folder is one that was a project of the person's own a
			// moment ago, and so no folder that the device chooses.
			folder, found = model.Projects.Forgotten(req.Path)
		}
		if !found {
			writeTaskError(writer, rejected(CodeProjectNotSuggested,
				"Only suggested projects, and those that were removed a moment ago, can be added from a device; add others in the desktop application."))
			return
		}
		// Looking at the folder reaches into the environment.
		ctx, cancel := patience(request)
		defer cancel()
		var err error
		if !within(ctx, func() { _, err = model.Projects.Add(folder) }) {
			refuseTimeout(writer, "The computer did not answer in time. The project may still be added.")
			return
		}
		if errors.Is(err, state.ErrNoDirectory) {
			writeTaskError(writer, rejected(CodeNoDirectory, err.Error(), "path", folder))
			return
		}
		if err != nil {
			writeTaskError(writer, &userError{err.Error()})
			return
		}
	case http.MethodDelete:
		if !s.requireSameOrigin(writer, request) {
			return
		}
		folder, ok := listed(model, request.URL.Query().Get("path"))
		if !ok {
			refuseNoSuchProject(writer)
			return
		}
		model.Projects.Remove(folder)
	default:
		refuseMethod(writer)
		return
	}
	// The list of the projects is a setting.
	if request.Method != http.MethodGet && refuseUnsaved(writer, model.Settings) {
		return
	}
	ctx, cancel := patience(request)
	defer cancel()
	writeJSON(writer, projectsDTO(ctx, model, request.Method == http.MethodGet && request.URL.Query().Get("refresh") == "true"))
}

// readProject reads the project that the body of request names, and answers a body that names none.
func readProject(writer http.ResponseWriter, request *http.Request) (projectRequest, bool) {
	const noProject = "A project is required."
	var req projectRequest
	if err := json.NewDecoder(request.Body).Decode(&req); err != nil {
		refuseBody(writer, err, CodeMissingFields, noProject)
		return req, false
	}
	if req.Path == "" {
		refuse(writer, http.StatusBadRequest, CodeMissingFields, noProject)
		return req, false
	}
	return req, true
}

// refuseNoSuchProject answers that the project is not listed.
func refuseNoSuchProject(writer http.ResponseWriter) {
	refuse(writer, http.StatusNotFound, CodeNoSuchProject, "No such project.")
}

// listed is the folder of the project of model that folder names, as the list
// holds it: what a request sends is only compared, and goes no further.
func listed(model *state.EnvModel, folder string) (string, bool) {
	refs := model.Projects.List()
	i := slices.IndexFunc(refs, func(ref state.ProjectRef) bool { return ref.Path == folder })
	if i < 0 {
		return "", false
	}
	return refs[i].Path, true
}

// suggested is the folder that the computer suggests to add and that folder
// names, as the computer holds it, like listed.
func suggested(model *state.EnvModel, folder string) (string, bool) {
	suggestions := model.Projects.Suggestions()
	i := slices.Index(suggestions, folder)
	if i < 0 {
		return "", false
	}
	return suggestions[i], true
}

// serveInstallProject queues the installation of the missing versions of a
// project, and answers the tasks.
func (s *Server) serveInstallProject(writer http.ResponseWriter, request *http.Request) {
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
	req, ok := readProject(writer, request)
	if !ok {
		return
	}
	ctx, cancel := patience(request)
	defer cancel()
	if !within(ctx, model.Vfox.EnsureChecked) {
		refuseTimeout(writer, "Checking vfox timed out.")
		return
	}
	folder, ok := listed(model, req.Path)
	if !ok {
		refuseNoSuchProject(writer)
		return
	}
	if err := outdated(model); err != nil {
		writeTaskError(writer, err)
		return
	}
	var queued []*state.VfoxTask
	var err error
	if !within(ctx, func() { queued, err = model.Projects.InstallMissing(folder) }) {
		refuseTimeout(writer, "The computer did not answer in time. The installations may still start.")
		return
	}
	if err != nil && len(queued) == 0 {
		writeTaskError(writer, projectError(err))
		return
	}
	tasks := make([]TaskDTO, 0, len(queued))
	for _, task := range queued {
		tasks = append(tasks, taskDTO(task, 50))
	}
	writeJSONStatus(writer, http.StatusCreated, tasks)
}
