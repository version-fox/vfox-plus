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

// The undo of a change of a version of a group, which the computer runs as a whole. A browser that did it project by project went
// on only while the page was open: closed part way, it left the projects that it had not reached on the new version, with no undo to
// offer. The computer keeps the change, as it keeps a plan (see plan.go), and takes it back the way the desktop does (UndoGroupUse).

package pair

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"sync"

	"github.com/version-fox/vfox-plus/mygo/state"
)

// maxGroupUses is how many changes of a version of a group the computer keeps to take back.
const maxGroupUses = 20

// errGroupUseUndone is an undo of a change that was taken back already.
var errGroupUseUndone = errors.New("the change of a group was taken back already")

// GroupUseUndoDTO is what an undo of a change of a version of a group queued.
type GroupUseUndoDTO struct {
	// Tasks are the tasks that put the projects back.
	Tasks []TaskDTO `json:"tasks"`
	// Left are the projects that the undo left as they are, with why.
	Left []GroupLeftDTO `json:"left"`
}

// GroupLeftDTO is a project that an undo of a change of a version of a group left as it is. Reason is unknown (what the project asked
// for before was not read), unwritable (it cannot be written back as it was), changed (it asks for something else now, or cannot be
// read), or refused (the computer refused the command, with its Message).
type GroupLeftDTO struct {
	Path    string `json:"path"`
	Reason  string `json:"reason"`
	Message string `json:"message,omitempty"`
}

// groupUseRun is a change of a version of a group that the computer keeps, and the environment that it is of.
type groupUseRun struct {
	model *state.EnvModel
	use   *state.GroupUse
	// mu orders the undo of the change, and marks it taken back.
	mu     sync.Mutex
	undone bool
}

// groupUseRuns are the changes of a version of a group, the oldest first.
type groupUseRuns struct {
	mu    sync.Mutex
	order []string
	runs  map[string]*groupUseRun
}

// add keeps a change and returns the id that names it.
func (g *groupUseRuns) add(model *state.EnvModel, use *state.GroupUse) string {
	raw := make([]byte, 8)
	_, _ = rand.Read(raw)
	id := hex.EncodeToString(raw)
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.runs == nil {
		g.runs = map[string]*groupUseRun{}
	}
	g.runs[id] = &groupUseRun{model: model, use: use}
	g.order = append(g.order, id)
	for len(g.order) > maxGroupUses {
		delete(g.runs, g.order[0])
		g.order = g.order[1:]
	}
	return id
}

// get finds the change that id names, of the environment of model.
func (g *groupUseRuns) get(id string, model *state.EnvModel) (*groupUseRun, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	run, ok := g.runs[id]
	if !ok || run.model != model {
		return nil, false
	}
	return run, true
}

// serveGroupUseUndo puts back what a change of a version of a group did (POST {id}): the projects that used the version before it
// are put back on what they asked for, and the group holds the version it held before where it still holds the one that the
// change gave it, as the desktop's undo does (UndoGroupUse). It answers 201 with {tasks, left}, and goes on where the client is
// gone, as an undo of a plan does. A change is taken back once: a second undo of it is 409 groupUseUndone, and a change that the
// computer does not keep is 404 noSuchGroupUse.
func (s *Server) serveGroupUseUndo(writer http.ResponseWriter, request *http.Request) {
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
		refuseBody(writer, err, CodeMissingFields, "A change of a group is required.")
		return
	}
	run, ok := s.groupUses.get(req.ID, model)
	if !ok {
		refuse(writer, http.StatusNotFound, CodeNoSuchGroupUse, "No such change of a group.")
		return
	}
	// The undo is not given up with the request: a put back that is half done would leave the projects that it did not reach on the
	// new version, which is what this is for.
	ctx, cancel := regardless(request)
	defer cancel()
	var tasks []*state.VfoxTask
	var err error
	if !within(ctx, func() {
		run.mu.Lock()
		defer run.mu.Unlock()
		if run.undone {
			err = errGroupUseUndone
			return
		}
		tasks, err = run.model.UndoGroupUse(ctx, run.use)
		// A change whose undo queued nothing and was cut short by the deadline can still be taken back.
		if err == nil || len(tasks) > 0 {
			run.undone = true
		}
	}) {
		refuseTimeout(writer, "The computer did not answer in time.")
		return
	}
	if errors.Is(err, errGroupUseUndone) {
		refuse(writer, http.StatusConflict, CodeGroupUseUndone, "This change of a group was taken back already.")
		return
	}
	// The deadline may pass while the projects are read, which queues nothing.
	if errors.Is(err, context.DeadlineExceeded) && len(tasks) == 0 {
		refuseTimeout(writer, "The computer did not answer in time.")
		return
	}
	left := groupUseLeft(err)
	// What an undo could not make a command of is said by what it left, and is no failure of the request.
	if err != nil && len(tasks) == 0 && len(left) == 0 {
		writeTaskError(writer, err)
		return
	}
	dto := GroupUseUndoDTO{Tasks: []TaskDTO{}, Left: left}
	for _, task := range tasks {
		dto.Tasks = append(dto.Tasks, taskDTO(task, 50))
	}
	writeJSONStatus(writer, http.StatusCreated, dto)
}

// groupUseLeft lists the projects that an undo left as they are, by the errors that it joined.
func groupUseLeft(err error) []GroupLeftDTO {
	left := []GroupLeftDTO{}
	var walk func(error)
	walk = func(err error) {
		if err == nil {
			return
		}
		if joined, ok := err.(interface{ Unwrap() []error }); ok {
			for _, inner := range joined.Unwrap() {
				walk(inner)
			}
			return
		}
		var (
			unknown    *state.UndoUnknownError
			unwritable *state.UndoUnwritableError
			changed    *state.UndoChangedError
			refused    *state.UndoRefusedError
		)
		add := func(reason string, folders []string) {
			for _, folder := range folders {
				left = append(left, GroupLeftDTO{Path: folder, Reason: reason})
			}
		}
		switch {
		case errors.As(err, &unknown):
			add("unknown", unknown.Folders)
		case errors.As(err, &unwritable):
			add("unwritable", unwritable.Folders)
		case errors.As(err, &changed):
			add("changed", changed.Folders)
		case errors.As(err, &refused):
			left = append(left, GroupLeftDTO{Path: refused.Folder, Reason: "refused", Message: refused.Err.Error()})
		}
	}
	walk(err)
	return left
}
