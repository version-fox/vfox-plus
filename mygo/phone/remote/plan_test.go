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
	"errors"
	"strings"
	"testing"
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
