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

package ui

import (
	"errors"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/env"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// An action of the shared pages goes to the environment where the person started it,
// whatever the pages show by the time that it runs, as the dialogs of the desktop do; and
// an environment whose vfox is only read is asked for no change, which the page says.
func TestAnActionOfThePagesGoesToTheEnvironmentWhereItWasStarted(t *testing.T) {
	ta, e := environmentsApp(t, windowWidth, windowHeight)
	install := testsupport.NewFakeRunningProcess()
	e.boxRunner.OnStart("install --yes maven@3.9.16", func() *testsupport.FakeRunningProcess { return install })
	e.box.Change(func(info *env.Info) { info.Running = true })
	<-ta.app.workspace.Discover()
	ta.show(boxID)
	action := pages.Begin(ta.app.backend())
	if got := action.Place(); got != (pages.Place{Environment: boxID}) {
		t.Fatalf("an action of the pages of the container is of %+v", got)
	}
	ta.show(env.LocalID)
	if got := ta.app.backend().Here(); got != (pages.Place{Environment: env.LocalID}) {
		t.Fatalf("the pages of the computer are of %+v", got)
	}
	if err := action.InstallTool(t.Context(), pages.Tool{Sdk: "maven", Required: "3.9.16", Plugin: true}); err != nil {
		t.Fatal(err)
	}
	tasks := ta.app.workspace.Tasks.Tasks()
	if len(tasks) != 1 || tasks[0].Environment != boxID || tasks[0].Command.Sdk != "maven" {
		var queued []string
		for _, task := range tasks {
			queued = append(queued, task.Environment+": "+task.Command.Sdk)
		}
		t.Fatalf("the action queued %q, want maven in the container", queued)
	}
	ta.until("the installation in the container", func() bool { return len(e.boxRunner.Calls("install --yes maven@3.9.16")) == 1 })
	install.Exit(0)
	ta.until("the installation to end", func() bool { return tasks[0].Status() == state.TaskSucceeded })
	if calls := ta.runner.Calls("install"); len(calls) != 0 {
		t.Errorf("the computer was asked to install: %+v", calls)
	}

	// The vfox of the distribution is too old to change anything.
	ta.show(ubuntuID)
	if err := pages.Begin(ta.app.backend()).InstallTool(t.Context(), pages.Tool{Sdk: "nodejs", Required: "22.21.0", Plugin: true}); !errors.Is(err, errReadOnly) {
		t.Errorf("an installation in the distribution ends with %v, want errReadOnly", err)
	}
	ta.app.installTool(pages.Tool{Sdk: "nodejs", Required: "22.21.0", Plugin: true})
	ta.settle()
	ta.mustText(ta.app.T("environmentReadOnly"))
	if n := len(ta.app.workspace.Tasks.Tasks()); n != 1 {
		t.Errorf("%d tasks, want the one of the container", n)
	}
	if calls := e.ubuntuRunner.Calls("install"); len(calls) != 0 {
		t.Errorf("the distribution was asked to install: %+v", calls)
	}
}
