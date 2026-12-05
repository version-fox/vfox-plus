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
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
)

// A .vfox.toml may come from anyone, and vfox takes a version into the paths of
// its folders unchecked (version-fox/vfox#899): the server says that it refuses
// such a requirement, and neither installs it nor runs a task that names it.
func TestWebRefusesWhatIsAPath(t *testing.T) {
	folder := t.TempDir()
	content := "[tools]\ngradle = \"x?/../../../../Documents\"\nmaven = \"-x\"\n"
	if err := os.WriteFile(filepath.Join(folder, ".vfox.toml"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	runner := testsupport.FixtureRunner()
	model := testModel(t, runner)
	if _, err := model.Projects.Add(folder); err != nil {
		t.Fatal(err)
	}
	server := webServer(t, model)
	session := webSession(t, server)
	status, text := webGet(t, server.BaseURL()+"/api/projects?refresh=true", session)
	if status != http.StatusOK || !strings.Contains(text, `"required":"x?/../../../../Documents","plugin":false,"refused":"path"`) ||
		!strings.Contains(text, `"refused":"invalid"`) {
		t.Fatalf("%d %s", status, text)
	}
	body, err := json.Marshal(map[string]string{"path": folder})
	if err != nil {
		t.Fatal(err)
	}
	status, text = webPost(t, server, session, "/api/projects/install", string(body), "")
	if status < http.StatusBadRequest || !strings.Contains(text, "Not a valid version, as it is a path") {
		t.Errorf("install: %d %s", status, text)
	}
	status, text = webPost(t, server, session, "/api/tasks", `{"operation":"install","sdk":"gradle","version":"x/../../.."}`, "")
	if status < http.StatusBadRequest || !strings.Contains(text, "Not a valid version, as it is a path") {
		t.Errorf("a task: %d %s", status, text)
	}
	for _, call := range runner.Invocations() {
		for _, argument := range call.Arguments {
			if strings.Contains(argument, "..") {
				t.Errorf("vfox ran %q", call.Arguments)
			}
		}
	}
}
