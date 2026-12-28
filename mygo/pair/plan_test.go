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
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/pair"
)

func TestWebPlanPreviewsAndAppliesAsOneRun(t *testing.T) {
	runner := testsupport.FixtureRunner().
		On("list", core.ProcessOutput{Stdout: "All installed sdk versions\n└─┬nodejs\n  └──20.19.0\n"}).
		On("current", core.ProcessOutput{Stdout: "nodejs -> N/A \n"}).
		// As vfox writes the project file, which the undo of the use reads before it puts anything back.
		PlayProjectUse("nodejs", map[string]string{"20.19.0": "20.19.0"})
	model := testModel(t, runner)
	server := webServer(t, model)
	session := webSession(t, server)
	folder := filepath.Join(t.TempDir(), "app")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := model.Projects.Add(folder); err != nil {
		t.Fatal(err)
	}
	call := func(method, path, body string) (int, string) {
		t.Helper()
		return send(t, method, server.BaseURL()+path, session, body, "")
	}
	entries := func(list ...pair.PlanEntryDTO) string {
		raw, _ := json.Marshal(map[string]any{"entries": list})
		return string(raw)
	}

	// The preview runs nothing, and says what applying would run.
	status, text := call(http.MethodPost, "/api/plan", entries(
		pair.PlanEntryDTO{Sdk: "nodejs", Version: "20.19.0", Scope: "project", Project: folder},
		pair.PlanEntryDTO{Sdk: "nodejs", Version: "22.1.0", Scope: "global"},
	))
	var plan pair.PlanDTO
	decodeJSON(t, text, &plan)
	if status != http.StatusOK || len(plan.Versions) != 2 || !plan.Versions[0].Installed || plan.Versions[1].Installed {
		t.Fatalf("preview: %d %s", status, text)
	}
	lines := []string{}
	for _, command := range plan.Commands {
		lines = append(lines, command.Line)
	}
	if got := strings.Join(lines, "|"); got != "vfox install --yes nodejs@22.1.0|vfox use --project nodejs@20.19.0|vfox use --global nodejs@22.1.0" {
		t.Errorf("the commands: %s", got)
	}
	if status, text = call(http.MethodGet, "/api/tasks", ""); !strings.Contains(text, "[]") {
		t.Errorf("the preview queued something: %d %s", status, text)
	}

	// What a remote client may not ask for is refused.
	for name, body := range map[string]string{
		"a file of the computer": entries(pair.PlanEntryDTO{Sdk: "x", Source: "/etc/passwd"}),
		"a project not listed":   entries(pair.PlanEntryDTO{Sdk: "nodejs", Version: "20.19.0", Scope: "project", Project: "/etc"}),
		"a scope that is none":   entries(pair.PlanEntryDTO{Sdk: "nodejs", Version: "20.19.0", Scope: "universe"}),
		"no entries":             entries(),
	} {
		if status, text := call(http.MethodPost, "/api/plan", body); status < 400 || status >= 500 {
			t.Errorf("%s: %d %s", name, status, text)
		}
	}
	if status, _ := send(t, http.MethodPost, server.BaseURL()+"/api/plan/apply", session, entries(pair.PlanEntryDTO{Sdk: "nodejs"}), "https://evil.example"); status != http.StatusForbidden {
		t.Errorf("cross-site: %d", status)
	}

	// A plan with nothing to do queues nothing.
	if status, text = call(http.MethodPost, "/api/plan/apply", entries(pair.PlanEntryDTO{Sdk: "nodejs"})); status != http.StatusConflict || !strings.Contains(text, "planEmpty") {
		t.Errorf("nothing to do: %d %s", status, text)
	}

	// Applying queues one task for each command, in their order, under one run.
	status, text = call(http.MethodPost, "/api/plan/apply", entries(pair.PlanEntryDTO{Sdk: "nodejs", Version: "20.19.0", Scope: "project", Project: folder}))
	var run pair.PlanRunDTO
	decodeJSON(t, text, &run)
	if status != http.StatusCreated || run.ID == "" || len(run.Tasks) != 1 || run.Tasks[0].CommandLine != "vfox use --project nodejs@20.19.0" {
		t.Fatalf("apply: %d %s", status, text)
	}
	// The use has succeeded before the run is cancelled: where the cancel comes first, nothing is left to take back below.
	waitTaskStatus(t, server, session, fmt.Sprintf(`{"id":%d}`, run.Tasks[0].ID), `"status":"succeeded"`)
	settled(t, model)
	id, _ := json.Marshal(map[string]string{"id": run.ID})
	if status, text = call(http.MethodPost, "/api/plan/cancel", string(id)); status != http.StatusCreated || !strings.Contains(text, `"tasks"`) {
		t.Errorf("cancel: %d %s", status, text)
	}
	if status, text = call(http.MethodPost, "/api/plan/cancel", `{"id":"nothing"}`); status != http.StatusNotFound || !strings.Contains(text, "noSuchPlanRun") {
		t.Errorf("cancel of an unknown run: %d %s", status, text)
	}

	// Undoing is done once.
	deadline := time.Now().Add(5 * time.Second)
	for {
		status, text = call(http.MethodPost, "/api/plan/undo", string(id))
		if status == http.StatusCreated && !strings.Contains(text, `"tasks":[]`) || time.Now().After(deadline) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if status != http.StatusCreated {
		t.Fatalf("undo: %d %s", status, text)
	}
	if status, text = call(http.MethodPost, "/api/plan/undo", string(id)); status != http.StatusConflict && status != http.StatusBadRequest || !strings.Contains(text, "planUndone") {
		t.Errorf("undo again: %d %s", status, text)
	}
}
