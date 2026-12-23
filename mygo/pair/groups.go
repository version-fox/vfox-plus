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

// The groups of the projects of an environment (see docs/en/dev/remote-protocol.md#groups-of-projects).

package pair

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// GroupMemberDTO is a project of a group.
type GroupMemberDTO struct {
	Path string `json:"path"`
	Name string `json:"name"`
	// Problem says why the project cannot take a version of its group, left out where it can: missing for a folder that is not
	// there, readonly for one that cannot be written.
	Problem string `json:"problem,omitempty"`
}

// GroupDTO is a group of projects.
type GroupDTO struct {
	Name     string           `json:"name"`
	Projects []GroupMemberDTO `json:"projects"`
	// Versions are the versions that the group holds, by the name of the plugin.
	Versions map[string]string `json:"versions"`
}

// GroupsDTO are the groups of an environment.
type GroupsDTO struct {
	Groups []GroupDTO `json:"groups"`
}

// GroupUseDTO is what a change of a version of a group queued.
type GroupUseDTO struct {
	Tasks []TaskDTO `json:"tasks"`
	// Skipped are the projects that cannot take the version, with why.
	Skipped []GroupMemberDTO `json:"skipped"`
	// Before is what each project asked for before, by its path, left out for a project that asked for nothing: the version
	// that undoes the change by a use in the project (an unuse for one that is not there).
	Before map[string]string `json:"before"`
}

func groupsDTO(model *state.EnvModel) GroupsDTO {
	dto := GroupsDTO{Groups: []GroupDTO{}}
	for _, group := range model.Groups() {
		one := GroupDTO{Name: group.Name, Projects: []GroupMemberDTO{}, Versions: map[string]string{}}
		for key, value := range group.Versions {
			one.Versions[key] = value
		}
		for _, member := range model.Members(group.Name) {
			one.Projects = append(one.Projects, GroupMemberDTO{
				Path: member.Path, Name: state.ProjectRef{Path: member.Path}.Name(), Problem: string(member.Problem),
			})
		}
		dto.Groups = append(dto.Groups, one)
	}
	return dto
}

// refuseGroup answers the refusal that err is, and false for any other error.
func refuseGroup(writer http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, state.ErrGroupNameEmpty):
		refuse(writer, http.StatusBadRequest, CodeGroupNameEmpty, "A group needs a name.")
	case errors.Is(err, state.ErrGroupNameLong):
		refuse(writer, http.StatusBadRequest, CodeGroupNameLong, "The name of the group is too long.")
	case errors.Is(err, state.ErrGroupNameTaken):
		refuse(writer, http.StatusConflict, CodeGroupNameTaken, "Another group has this name.")
	case errors.Is(err, state.ErrNoGroup):
		refuse(writer, http.StatusNotFound, CodeNoSuchGroup, "No such group.")
	default:
		return false
	}
	return true
}

// serveGroups lists the groups (GET), makes one (POST {name}, or puts back a forgotten one with {projects, versions, index}: any
// of the three does, an index of 0 too), renames one (PUT {name, newName}) and forgets one (DELETE ?name=); its projects stay
// projects.
func (s *Server) serveGroups(writer http.ResponseWriter, request *http.Request) {
	if !s.requireSession(writer, request) {
		return
	}
	model := s.modelOf(request)
	if request.Method != http.MethodGet {
		if !s.requireSameOrigin(writer, request) {
			return
		}
	}
	var err error
	switch request.Method {
	case http.MethodGet:
	case http.MethodPost, http.MethodPut:
		var req struct {
			Name    string `json:"name"`
			NewName string `json:"newName"`
			// Projects, Versions and Index are what puts back a group that was forgotten (POST only): its listed projects
			// in their order, the versions that it held, and its place among the groups. Index is a pointer so that a request
			// that has it, 0 included, is told from one that has none: a group that held nothing has no project and no version
			// to say that it is put back, and its place is all that does, also where it is the first.
			Projects []string          `json:"projects"`
			Versions map[string]string `json:"versions"`
			Index    *int              `json:"index"`
		}
		if err := json.NewDecoder(request.Body).Decode(&req); err != nil {
			refuseBody(writer, err, CodeMissingFields, "A name is required.")
			return
		}
		if request.Method == http.MethodPost && (req.Index != nil || len(req.Projects) > 0 || len(req.Versions) > 0) {
			back := settings.ProjectGroup{Name: req.Name, Versions: req.Versions}
			for _, path := range req.Projects {
				if folder, ok := listed(model, path); ok {
					back.Projects = append(back.Projects, folder)
				}
			}
			// With projects or versions and no place, the group has always been put back first; RestoreGroup keeps a place
			// within the list (the end where there are fewer groups).
			at := 0
			if req.Index != nil {
				at = *req.Index
			}
			err = model.RestoreGroup(back, at)
		} else if request.Method == http.MethodPost {
			err = model.CreateGroup(req.Name)
		} else {
			err = model.RenameGroup(req.Name, req.NewName)
		}
	case http.MethodDelete:
		_, err = model.DeleteGroup(request.URL.Query().Get("name"))
	default:
		refuseMethod(writer)
		return
	}
	if err != nil {
		if !refuseGroup(writer, err) {
			writeTaskError(writer, &userError{err.Error()})
		}
		return
	}
	if request.Method != http.MethodGet && refuseUnsaved(writer, model.Settings) {
		return
	}
	writeJSON(writer, groupsDTO(model))
}

// serveGroupMembers puts a listed project in a group (PUT {name, path}), which takes it out of the group that it was in, and
// takes it out of its group (DELETE ?path=).
func (s *Server) serveGroupMembers(writer http.ResponseWriter, request *http.Request) {
	if !s.requireSession(writer, request) {
		return
	}
	model := s.modelOf(request)
	if request.Method != http.MethodPut && request.Method != http.MethodDelete {
		refuseMethod(writer)
		return
	}
	if !s.requireSameOrigin(writer, request) {
		return
	}
	var err error
	if request.Method == http.MethodPut {
		var req struct {
			Name string `json:"name"`
			Path string `json:"path"`
		}
		if err := json.NewDecoder(request.Body).Decode(&req); err != nil || req.Path == "" {
			refuseBody(writer, err, CodeMissingFields, "A group and a project are required.")
			return
		}
		folder, ok := listed(model, req.Path)
		if !ok {
			refuseNoSuchProject(writer)
			return
		}
		_, err = model.AddToGroup(req.Name, folder)
	} else {
		folder, ok := listed(model, request.URL.Query().Get("path"))
		if !ok {
			refuseNoSuchProject(writer)
			return
		}
		_, err = model.RemoveFromGroup(folder)
	}
	if err != nil {
		if !refuseGroup(writer, err) {
			writeTaskError(writer, &userError{err.Error()})
		}
		return
	}
	if refuseUnsaved(writer, model.Settings) {
		return
	}
	writeJSON(writer, groupsDTO(model))
}

// serveGroupUse uses a version of a plugin in every project of a group that can take it (POST {name, sdk, version}): 201
// with a task for each project, those that were left out and what the projects used before.
func (s *Server) serveGroupUse(writer http.ResponseWriter, request *http.Request) {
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
		Name, Sdk, Version string
	}
	if err := json.NewDecoder(request.Body).Decode(&req); err != nil || req.Name == "" || req.Sdk == "" || req.Version == "" {
		refuseBody(writer, err, CodeMissingFields, "A group, a plugin and a version are required.")
		return
	}
	ctx, cancel := patience(request)
	defer cancel()
	if !within(ctx, model.Vfox.EnsureChecked) {
		refuseTimeout(writer, "Checking vfox timed out.")
		return
	}
	if err := outdated(model); err != nil {
		writeTaskError(writer, err)
		return
	}
	var use *state.GroupUse
	var err error
	if !within(ctx, func() { use, err = model.UseInGroup(context.WithoutCancel(ctx), req.Name, req.Sdk, req.Version) }) {
		refuseTimeout(writer, "The computer did not answer in time. The change may still be queued.")
		return
	}
	if err != nil {
		if !refuseGroup(writer, err) {
			writeTaskError(writer, invalidInput(err, req.Sdk, "", req.Version))
		}
		return
	}
	dto := GroupUseDTO{Tasks: []TaskDTO{}, Skipped: []GroupMemberDTO{}, Before: map[string]string{}}
	for _, task := range use.Tasks {
		dto.Tasks = append(dto.Tasks, taskDTO(task, 50))
	}
	for _, skipped := range use.Skipped {
		dto.Skipped = append(dto.Skipped, GroupMemberDTO{Path: skipped.Path, Name: state.ProjectRef{Path: skipped.Path}.Name(), Problem: string(skipped.Problem)})
	}
	for folder, before := range use.Before {
		if before.Version != "" {
			dto.Before[folder] = before.Version
		}
	}
	writeJSONStatus(writer, http.StatusCreated, dto)
}
