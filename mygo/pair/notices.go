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

// What needs the person, and what became of it (see docs/en/dev/remote-protocol.md#notices).

package pair

import (
	"encoding/json"
	"net/http"

	"github.com/version-fox/vfox-plus/mygo/core/notice"
)

// maxNoticeIDs is the most notices that a request marks as read by their IDs: more of them are all of them, which all
// names. What a request puts back as new has no such limit, as the undo of all names what that marked, and the notices
// that need attention are never dropped, however many there are.
const maxNoticeIDs = notice.MaxEntries

// noticesRequest is what a request that marks notices says.
type noticesRequest struct {
	// Action is read or unread.
	Action string `json:"action"`
	// IDs are the notices that it marks, and All, for read, every notice that is new.
	IDs []string `json:"ids"`
	All bool     `json:"all"`
}

// noticesAnswer is what a request that marks notices answers: the notices as they stand, and the IDs of those that it
// changed, which the request that undoes it names.
type noticesAnswer struct {
	notice.Snapshot
	Changed []string `json:"changed"`
}

// serveNotices answers what needs attention in an environment and what became of it (GET), and marks notices as read or as
// new again (POST). The notices are those that the application decides on the computer from what its models say, so that
// every device sees the same, and a notice that one device marked as read is read on the others.
func (s *Server) serveNotices(writer http.ResponseWriter, request *http.Request) {
	if !s.requireSession(writer, request) {
		return
	}
	model := s.modelOf(request)
	switch request.Method {
	case http.MethodGet:
		// What the models said since the notices last looked is in the answer.
		model.Notices.Refresh()
		writeJSON(writer, noticesAnswer{Snapshot: model.Notices.Snapshot(), Changed: []string{}})
	case http.MethodPost:
		if !s.requireSameOrigin(writer, request) {
			return
		}
		var req noticesRequest
		if err := json.NewDecoder(request.Body).Decode(&req); err != nil {
			refuseBody(writer, err, CodeMissingFields, "A notices request needs an action and the notices that it marks.")
			return
		}
		var changed []string
		switch {
		case req.Action != "read" && req.Action != "unread" || req.All && req.Action != "read":
			refuse(writer, http.StatusBadRequest, CodeInvalidRequest, "The action is read, or unread; all is for read.")
			return
		case req.Action == "read" && len(req.IDs) > maxNoticeIDs:
			refuse(writer, http.StatusBadRequest, CodeInvalidRequest, "Too many notices.")
			return
		case !req.All && len(req.IDs) == 0:
			refuse(writer, http.StatusBadRequest, CodeMissingFields, "The notices to mark are required.")
			return
		case req.Action == "unread":
			changed = model.Notices.Unread(req.IDs...)
		case req.All:
			changed = model.Notices.ReadAll()
		default:
			changed = model.Notices.Read(req.IDs...)
		}
		writeJSON(writer, noticesAnswer{Snapshot: model.Notices.Snapshot(), Changed: orEmpty(changed)})
	default:
		refuseMethod(writer)
	}
}
