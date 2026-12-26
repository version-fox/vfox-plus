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

package remote

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/pair"
)

func TestThePlanDecodesAsTheClientTypes(t *testing.T) {
	s := startServer(t)
	client, rec := s.paired(t)
	ctx := t.Context()
	entries := []PlanEntry{{Sdk: "nodejs", Version: "99.1.0", Scope: PlanScopeGlobal}}

	plan, err := client.PreviewPlan(ctx, entries)
	if err != nil {
		t.Fatal(err)
	}
	strict := strictly[Plan](t, rec)
	if plan.Empty() || len(strict.Versions) != 1 || strict.Versions[0].Installed || len(strict.Uses) != 1 {
		t.Fatalf("plan = %+v, want an install and a use", strict)
	}
	if !strings.Contains(strict.Commands[0].Line, "install") || !strings.Contains(strict.Commands[len(strict.Commands)-1].Line, "use") {
		t.Errorf("commands = %+v", strict.Commands)
	}

	run, err := client.ApplyPlan(ctx, entries)
	if err != nil {
		t.Fatal(err)
	}
	if applied := strictly[PlanRun](t, rec); applied.ID == "" || len(applied.Tasks) != len(plan.Commands) {
		t.Fatalf("run = %+v, want a task for each command", applied)
	}
	if _, err := client.CancelPlan(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	strictly[PlanTasks](t, rec)
	if _, err := client.CancelPlan(ctx, "nothing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("cancelling a run that is not kept: %v, want not found", err)
	}
	if _, err := client.ApplyPlan(ctx, []PlanEntry{{Sdk: "nodejs"}}); err == nil {
		t.Error("a plan with nothing to do was applied")
	}
}

// undoServer answers the undo of a run with status and body, and keeps the body of what it was asked, as a computer does that has a run
// of the plan to take back.
func undoServer(t *testing.T, status int, body []byte) (*Client, *string) {
	t.Helper()
	var asked string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost || request.URL.Path != "/api/plan/undo" {
			http.NotFound(writer, request)
			return
		}
		var sent bytes.Buffer
		_, _ = sent.ReadFrom(request.Body)
		asked = sent.String()
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(status)
		_, _ = writer.Write(body)
	}))
	t.Cleanup(server.Close)
	base, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	client, err := New(base, nil, "pretend")
	if err != nil {
		t.Fatal(err)
	}
	return client, &asked
}

// The answer of the undo of a run, as the computer writes it (pair.PlanTasksDTO), decodes as the types of the client, which have exactly
// its keys at every level: the tasks that take back, the ids of those that it dealt with, and the tasks that it leaves with why, whatever
// the reason is. A key that the computer adds, or a client that lacks one, is found here and not by a person who is told nothing.
func TestTheAnswerOfTheUndoOfAPlanDecodesAsTheClientTypes(t *testing.T) {
	answer := pair.PlanTasksDTO{
		Tasks:  []pair.TaskDTO{{ID: 9, Environment: "local", Operation: OperationUse, CommandLine: "vfox use --global nodejs@20", Status: TaskQueued}},
		Undone: []int{1, 2, 3, 4},
		Skipped: []pair.PlanSkippedDTO{
			{Task: 2, Line: "vfox install nodejs@22", Reason: "ambiguous", Message: "it did not install exactly one version"},
			{Task: 3, Line: "vfox use --project nodejs@22", Reason: "unknown", Message: "what was there before is not known"},
			{Task: 4, Line: "vfox install nodejs@x y", Reason: "invalid", Message: "invalid version name"},
		},
	}
	raw, err := json.Marshal(answer)
	if err != nil {
		t.Fatal(err)
	}
	client, asked := undoServer(t, http.StatusCreated, raw)
	undo, err := client.UndoPlan(t.Context(), "run-1")
	if err != nil {
		t.Fatal(err)
	}
	if *asked != `{"id":"run-1"}` {
		t.Errorf("the computer was asked %q, want the run", *asked)
	}
	if len(undo.Tasks) != 1 || undo.Tasks[0].ID != 9 || len(undo.Undone) != 4 || undo.Undone[3] != 4 || len(undo.Skipped) != 3 {
		t.Fatalf("the undo is %+v, want one task that takes back, four dealt with and three left", undo)
	}
	if got, want := undo.Skipped[0], (PlanSkipped{Task: 2, Line: "vfox install nodejs@22", Reason: PlanSkipAmbiguous, Message: "it did not install exactly one version"}); got != want {
		t.Errorf("the first task that was left is %+v, want %+v", got, want)
	}
	if undo.Skipped[1].Reason != PlanSkipUnknown || undo.Skipped[2].Reason != PlanSkipInvalid {
		t.Errorf("the reasons are %q and %q, want %q and %q", undo.Skipped[1].Reason, undo.Skipped[2].Reason, PlanSkipUnknown, PlanSkipInvalid)
	}

	// The client's types are the answer, no more and no less.
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var typed PlanTasks
	if err := decoder.Decode(&typed); err != nil {
		t.Fatalf("the answer does not decode strictly as %T: %v\nanswer: %s", typed, err, raw)
	}
	encoded, err := json.Marshal(typed)
	if err != nil {
		t.Fatal(err)
	}
	var want, got any
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(encoded, &got); err != nil {
		t.Fatal(err)
	}
	if where, ok := sameKeys(want, got, "$"); !ok {
		t.Errorf("%T does not have the keys of the answer, first difference at %s\nanswer: %s\nre-encoded: %s", typed, where, raw, encoded)
	}
}

// A computer from before the undo told of what it left answers the tasks only: the client has none of the rest to say, and a run that was
// taken back already is refused with 409 and its code, which the apps say in their own words.
func TestTheUndoOfAPlanOfAnOlderComputerHasNothingLeftAndOneTakenBackIsRefused(t *testing.T) {
	client, _ := undoServer(t, http.StatusCreated, []byte(`{"tasks":[]}`))
	undo, err := client.UndoPlan(t.Context(), "run-1")
	if err != nil || len(undo.Tasks) != 0 || undo.Undone != nil || undo.Skipped != nil {
		t.Errorf("the undo of an older computer is %+v, %v, want no task and nothing said of the rest", undo, err)
	}

	client, _ = undoServer(t, http.StatusConflict, []byte(`{"error":"This plan was taken back already.","code":"planUndone"}`))
	_, err = client.UndoPlan(t.Context(), "run-1")
	var api *APIError
	if !errors.As(err, &api) || api.Status != http.StatusConflict || api.Code != "planUndone" || !errors.Is(err, ErrConflict) {
		t.Errorf("the undo of a run that was taken back is %v, want the 409 with its code", err)
	}
}
