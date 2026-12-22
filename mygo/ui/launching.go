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

// The buttons that start something on the computer: a terminal in the environment of a version, and the editor on a
// project (docs/en/dev/ui-spec.md#exec-and-the-editor). Only the computer of the application has them: another device
// asks for them in vain, and another environment than the computer has the command to copy only.

package ui

import (
	"errors"

	mui "github.com/egoist/mygo/ui"
	"runtime"
	"strings"

	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// editorMods and editorKey open the selected project in the editor.
var (
	editorMods = mui.Alt
	editorKey  = mui.KeyE
)

// copyExecCommand puts `vfox exec <plugin>@<version> -- ` on the clipboard, for the person to add the command to.
func (a *App) copyExecCommand(model *state.EnvModel, sdk, version string) {
	a.copy(execCommandLine(model.Cli.LaunchConfig().OS, sdk, version))
	a.notify(a.T("versionExecCopied"))
}

// openTerminal opens a terminal whose shell runs in the environment of the version, where the application can start one:
// in the environment of the computer. Where it cannot, it copies the command instead and says so.
func (a *App) openTerminal(model *state.EnvModel, sdk, version string) {
	executable, found := a.mirror.env(model).vfox.Peek().Executable, a.mirror.env(model).vfox.Peek().HasExecutable
	go func() {
		err := errNoTerminalHere
		if model.Local() && found {
			err = openTerminalIn(runtime.GOOS, executable, sdk, version, a.home())
		}
		if err != nil {
			a.post(func() {
				a.copy(execCommandLine(model.Cli.LaunchConfig().OS, sdk, version))
				a.notify(a.T("versionTerminalFailed"))
			})
		}
	}()
}

// openInEditor opens the folder of a project in the editor of the settings, or says where to set one.
func (a *App) openInEditor(model *state.EnvModel, folder string) {
	command := a.workspace.Settings.Settings().Editor
	if strings.TrimSpace(command) == "" {
		a.env.ShowSnackbar(kit.Snack{Text: a.T("editorNotSet"), Action: a.T("navSettings"), OnAction: func() { a.navigate(destSettings) }})
		return
	}
	started, err := editorLaunch(command, folder)
	if err == nil {
		go func() {
			if err := startProgram(started, folder); err != nil {
				a.post(func() { a.mustSee(a.T("editorFailed", "reason", err.Error())) })
			}
		}()
		return
	}
	a.mustSee(a.T("editorFailed", "reason", err.Error()))
}

// openSelectedInEditor is the key of the editor: it opens the project that the page shows.
func (a *App) openSelectedInEditor() {
	model := a.model()
	if folder := a.shell.selectedProject.Peek(); folder != "" && model.Local() && a.shell.destination.Peek() == destProjects {
		a.openInEditor(model, folder)
	}
}

// errNoTerminalHere is why a terminal is not started for an environment other than the computer.
var errNoTerminalHere = errors.New("the terminal of the computer does not run in this environment")
