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

package pair_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/pair"
)

// An undo of a change of a version of a group is one request to the computer, which takes the change back whole: the answer names the
// tasks that put the project back, and a second undo of the same change is refused, as is one of a change that the computer does not keep.
func TestWebAGroupUseIsTakenBackOnTheComputerByItsID(t *testing.T) {
	model := testModel(t, testsupport.FixtureRunner().PlayProjectUse("nodejs", map[string]string{"lts": "22.21.0"}))
	server := webServer(t, model)
	session := webSession(t, server)
	call := calling(t, server, session)
	folder := projectWith(t, model, "app", "")
	body, _ := json.Marshal(map[string]string{"name": "g", "path": folder})
	for _, step := range [][3]string{{http.MethodPost, "/api/groups", `{"name":"g"}`}, {http.MethodPut, "/api/groups/members", string(body)}} {
		if status, text := call(step[0], step[1], step[2]); status != http.StatusOK {
			t.Fatalf("%d %s", status, text)
		}
	}
	status, text := call(http.MethodPost, "/api/groups/use", `{"name":"g","sdk":"nodejs","version":"lts"}`)
	if status != http.StatusCreated {
		t.Fatalf("%d %s", status, text)
	}
	var use pair.GroupUseDTO
	decodeJSON(t, text, &use)
	if use.ID == "" {
		t.Fatalf("the change has no id to take it back by: %s", text)
	}
	for _, task := range model.Tasks.Tasks() {
		<-task.Done()
	}

	status, text = call(http.MethodPost, "/api/groups/use/undo", `{"id":"`+use.ID+`"}`)
	if status != http.StatusCreated {
		t.Fatalf("undo: %d %s", status, text)
	}
	var undo pair.GroupUseUndoDTO
	decodeJSON(t, text, &undo)
	if len(undo.Tasks) != 1 || len(undo.Left) != 0 {
		t.Errorf("undo answers %d tasks and %d left, want one task that puts the project back and nothing left: %s", len(undo.Tasks), len(undo.Left), text)
	}

	if status, text = call(http.MethodPost, "/api/groups/use/undo", `{"id":"`+use.ID+`"}`); status != http.StatusConflict {
		t.Errorf("a second undo: %d %s, want 409 groupUseUndone", status, text)
	}
	if status, text = call(http.MethodPost, "/api/groups/use/undo", `{"id":"nothing"}`); status != http.StatusNotFound {
		t.Errorf("an unknown change: %d %s, want 404 noSuchGroupUse", status, text)
	}
}
