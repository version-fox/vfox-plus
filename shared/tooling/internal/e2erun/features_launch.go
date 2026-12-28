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

package e2erun

import (
	"fmt"
	"runtime"
	"slices"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/appsession"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/fakelaunch"
)

// execScenario is the menu of an installed version: it copies `vfox exec <plugin>@<version> -- ` for the person to type the
// command after, and, where the application can start a terminal, opens one whose shell runs in the environment of the version. The
// clipboard is read from the file that the end-to-end build writes it to, and the terminal is the stand-in that the application finds
// first on its PATH, which notes the arguments that it was started with and the folder that it was started in.
func execScenario(s *appsession.Session) {
	openToolchain(s)
	s.ClickItem("nodejs")
	s.WaitForText("22.21.0")
	menu := "More actions for 22.21.0"

	s.Step("the command is copied")
	s.Check(s.Clipboard() == "", "the clipboard is as it was: the scenario has copied nothing")
	s.ChooseMenuItem(menu, "Copy vfox exec command")
	s.WaitForClipboard("vfox exec nodejs@22.21.0 -- ")
	s.WaitForSnack("Copied. Type the command after it.")

	if runtime.GOOS != "linux" {
		// The terminal of the other systems is started by a program of the system (cmd, osascript), which no stand-in takes the place of.
		return
	}
	s.Step("a terminal is opened in the environment of the version")
	before := len(s.Launches())
	s.ChooseMenuItem(menu, "Open terminal here")
	launch := s.WaitForLaunch("the terminal", func(launch fakelaunch.Launch) bool { return launch.Program == appsession.TerminalProgram })
	s.Check(len(s.Launches()) == before+1, fmt.Sprintf("one program was started: %+v", s.Launches()[before:]))
	// vfox exec nodejs@22.21.0 -- <the shell of the person>, run by the flag of the terminal.
	args := launch.Args
	s.Check(len(args) == 6 && args[0] == "-e" && samePath(args[1], s.Vfox) && slices.Equal(args[2:], []string{"exec", "nodejs@22.21.0", "--", "/bin/sh"}),
		fmt.Sprintf("the terminal runs `vfox exec nodejs@22.21.0 -- /bin/sh` of the vfox of the settings (%s): %q", s.Vfox, args))
	s.Check(samePath(launch.Dir, s.Home), fmt.Sprintf("the terminal opens in the home folder (%s), not in %s", s.Home, launch.Dir))
}

// editorScenario is the editor of the person on a project: with none set, the button says where to set one, and the snack bar goes
// to the settings; once the command is saved, the project is opened with it, from the button, from the key and from the menu of
// the project, each time as the program of the command with its own arguments and the folder of the project last, started in that
// folder. The program is the stand-in for an editor, which notes how it was started.
func editorScenario(s *appsession.Session, projects featuresProjects) {
	s.Navigate(appsession.Projects)
	s.ClickItem("alpha")
	s.WaitForKey("open-editor")

	s.Step("no editor is set")
	before := len(s.Launches())
	s.PressKey("open-editor")
	s.WaitForSnack("Set an editor command first.")
	s.ClickSnackAction("Set an editor command first.", "Settings")
	s.WaitForText("Editor command")

	s.Step("the command of the editor is set")
	command := s.Stage().Editor() + " --reuse-window"
	s.Fill("Editor command", command, true)
	waitForSettings(s, "the editor in the settings", func(settings map[string]any) bool { return settings["editor"] == command })
	s.Check(len(s.Launches()) == before, "no program was started while no editor was set")

	s.Step("the project is opened in the editor")
	s.Navigate(appsession.Projects)
	s.ClickItem("alpha")
	s.WaitForKey("open-editor")
	s.PressKey("open-editor")
	first := s.WaitForLaunch("the editor, from the button", func(launch fakelaunch.Launch) bool { return launch.Program == "fake-editor" })
	checkEditorLaunch(s, first, projects.alpha)

	s.Step("by its key, and from the menu of the project")
	s.PressShortcut("Alt+E")
	s.WaitFor("the editor, from the key", featuresWait, func() bool { return len(s.Launches()) == before+2 })
	checkEditorLaunch(s, s.Launches()[before+1], projects.alpha)
	s.ClickItem("beta")
	s.WaitForKey("projectMenu")
	s.ChooseMenuItemOf("projectMenu", "Open in editor")
	s.WaitFor("the editor, from the menu", featuresWait, func() bool { return len(s.Launches()) == before+3 })
	checkEditorLaunch(s, s.Launches()[before+2], projects.beta)
}

// checkEditorLaunch checks that the editor was started with the arguments of its command and the folder of the project last, in
// that folder.
func checkEditorLaunch(s *appsession.Session, launch fakelaunch.Launch, folder string) {
	s.Check(len(launch.Args) == 2 && launch.Args[0] == "--reuse-window" && samePath(launch.Args[1], folder),
		fmt.Sprintf("the editor was started with its own argument and the folder %s last: %q", folder, launch.Args))
	s.Check(samePath(launch.Dir, folder), fmt.Sprintf("the editor was started in the folder %s, not in %s", folder, launch.Dir))
}
