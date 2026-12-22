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
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
)

func TestWebBackupPreviewsAppliesAndUndoes(t *testing.T) {
	model := testModel(t, testsupport.FixtureRunner())
	server := webServer(t, model)
	session := webSession(t, server)
	call := func(method, path, body string) (int, string) {
		t.Helper()
		return send(t, method, server.BaseURL()+path, session, body, "")
	}
	status, exported := call(http.MethodGet, "/api/backup", "")
	if status != http.StatusOK || !strings.Contains(exported, `"kind": "settings"`) || strings.Contains(exported, "webPort") {
		t.Fatalf("%d %s", status, exported)
	}
	file := `{"app":"vfox-plus","kind":"settings","version":1,"settings":{"theme":"dark","editor":"code","extraEnvironment":{"GITHUB_TOKEN":"x"}}}`
	body, _ := json.Marshal(map[string]any{"bundle": json.RawMessage(file), "apply": false})
	status, text := call(http.MethodPost, "/api/backup", string(body))
	if status != http.StatusOK || !strings.Contains(text, `"applied":false`) || !strings.Contains(text, `"field":"theme"`) || strings.Contains(text, "GITHUB_TOKEN") {
		t.Fatalf("preview: %d %s", status, text)
	}
	if model.Settings.Settings().Theme == settings.ThemeDark {
		t.Fatal("a preview changes nothing")
	}
	body, _ = json.Marshal(map[string]any{"bundle": file, "apply": true})
	if status, text = call(http.MethodPost, "/api/backup", string(body)); status != http.StatusOK || !strings.Contains(text, `"applied":true`) {
		t.Fatalf("apply: %d %s", status, text)
	}
	if got := model.Settings.Settings(); got.Theme != settings.ThemeDark || got.Editor != "code" {
		t.Errorf("%+v", got)
	}
	if status, text = call(http.MethodPost, "/api/backup/undo", ""); status != http.StatusOK {
		t.Fatalf("undo: %d %s", status, text)
	}
	if model.Settings.Settings().Theme == settings.ThemeDark {
		t.Error("the import is taken back")
	}
	if status, text = call(http.MethodPost, "/api/backup/undo", ""); status != http.StatusConflict || !strings.Contains(text, "nothingToUndo") {
		t.Errorf("twice: %d %s", status, text)
	}
	if status, text = call(http.MethodPost, "/api/backup", `{"bundle":"nonsense"}`); status != http.StatusBadRequest || !strings.Contains(text, "notExport") {
		t.Errorf("something else: %d %s", status, text)
	}
}
