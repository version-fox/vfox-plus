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
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/pair"
)

// A project says the group that holds it (`group`), which a project in no group leaves out, as a computer from before the groups does
// too: the phone reads the name of the group after the name of the project.
func TestWebProjectsSayTheGroupThatHoldsThem(t *testing.T) {
	folder := t.TempDir()
	model := testModel(t, testsupport.FixtureRunner())
	if _, err := model.Projects.Add(folder); err != nil {
		t.Fatal(err)
	}
	if err := model.CreateGroup("Frontend"); err != nil {
		t.Fatal(err)
	}
	server := webServer(t, model)
	session := webSession(t, server)
	status, text := webGet(t, server.BaseURL()+"/api/projects", session)
	if status != 200 || strings.Contains(text, `"group"`) {
		t.Fatalf("a project in no group says a group: %d %s", status, text)
	}
	if _, err := model.AddToGroup("Frontend", folder); err != nil {
		t.Fatal(err)
	}
	status, text = webGet(t, server.BaseURL()+"/api/projects", session)
	var projects pair.ProjectsDTO
	decodeJSON(t, text, &projects)
	if status != 200 || len(projects.Projects) != 1 || projects.Projects[0].Group != "Frontend" || !strings.Contains(text, `"group":"Frontend"`) {
		t.Fatalf("the project in the group Frontend does not say it: %d %s", status, text)
	}
}
