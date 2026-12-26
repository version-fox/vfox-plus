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
	"slices"
	"strings"
	"time"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/appsession"
)

// listWait is how long the scenario waits for vfox to list what a command left: the log of the fake has the last of the commands
// that took a plan back as it starts, and what it left a moment after.
const listWait = 10 * time.Second

// planChangedTheList says what is wrong with the list of vfox after the plan was applied, and nothing where the plan is in it: the
// plugin that it added, with the version that it installed of it, and the other version that it installed. Undoing the plan takes
// back what it sees the plan add, by comparing the lists before and after each installation, so a fake vfox that forgot what it
// installed would have the undo take nothing back, and the scenario take that for right.
func planChangedTheList(before, after string) string {
	switch {
	case after == before:
		return "vfox lists the same after the plan as before it: the fake vfox does not remember what it is asked to install and add"
	case !strings.Contains(after, "golang") || !strings.Contains(after, "1.25.0") || !strings.Contains(after, "26.15.0"):
		return fmt.Sprintf("after the plan vfox lists\n%s\nwithout golang 1.25.0 and nodejs 26.15.0, which the plan installed", after)
	}
	return ""
}

// planTakenBack says what is wrong with the list of vfox after the plan was undone, and nothing where it is what it was before the
// plan: a list that still has what the plan added says that undoing it took too little, one that lacks what was there before it,
// that it took too much.
func planTakenBack(before, after string) string {
	if after == before {
		return ""
	}
	return fmt.Sprintf("undoing the plan did not leave vfox listing what it listed before the plan.\nBefore the plan:\n%s\nAfter undoing it:\n%s", before, after)
}

// waitForTheListToBeAsBefore waits until vfox lists what it listed before the plan, and fails with both lists where it does not.
func waitForTheListToBeAsBefore(s *appsession.Session, before string) {
	deadline := time.Now().Add(listWait)
	for {
		problem := planTakenBack(before, s.Listed())
		if problem == "" {
			return
		}
		if time.Now().After(deadline) {
			s.Fail("%s", problem)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// openToolchain shows the list of the plugins that are added, whichever page of the toolchain is open: the registry of the plugins
// is below it, and the way back from there is its back button.
func openToolchain(s *appsession.Session) {
	s.Navigate(appsession.Toolchain)
	if tree := s.Tree(); !appsession.HasKey(tree, "add-plugin") && appsession.HasKey(tree, "back") {
		s.PressKey("back")
	}
	s.WaitForKey("add-plugin")
}

// planScenario is a plan: a plugin is picked in the registry, which the plan opens with, the entries are written in the field of
// the plan, and the preview says what each would do without running anything (a plugin to add, versions to install and the ones
// that are there, what is put in effect, and what cannot be done). Applying it queues the commands in their order, as one run that
// undoing takes back, the last command first.
func planScenario(s *appsession.Session) {
	openToolchain(s)
	s.PressKey("add-plugin")

	s.Step("a plugin is picked in the registry")
	s.Fill("Search plugins", "golang", false)
	s.ClickButton("Add to plan golang")
	s.WaitForText("Remove from plan golang")
	before := len(s.Calls())
	s.PressShortcut("Alt+P")
	s.WaitForText("Preview a plan")
	s.WaitForKey("plan-text")
	s.Check(appsession.ValueOf(s.Tree(), "plan-text") == "golang", fmt.Sprintf("the plan opens with the plugin that was picked, not %q", appsession.ValueOf(s.Tree(), "plan-text")))

	s.Step("the plan is previewed")
	s.Fill("Plugins and versions", "golang@1.25.0\nnodejs@24.11.1\nnodejs@26.15.0\nnosuchplugin@1.0.0", false)
	s.ChooseMenuItemOf("plan-scope", "Use globally")
	s.PressKey("plan-preview")
	s.WaitForKey("plan-apply")
	tree := s.Tree()
	for key, text := range map[string]string{
		"plugin:golang":          "Add golang from ",
		"version:golang@1.25.0":  "Install golang@1.25.0",
		"version:nodejs@24.11.1": "nodejs@24.11.1 is installed; skipped",
		"version:nodejs@26.15.0": "Install nodejs@26.15.0",
		"problem0":               "nosuchplugin: not in the registry",
	} {
		said := appsession.ValueOf(tree, key)
		s.Check(len(said) >= len(text) && said[:len(text)] == text, fmt.Sprintf("the preview says %q for %s, not %q", text, key, said))
	}
	for _, text := range []string{"golang globally: — → 1.25.0", "nodejs globally: already 24.11.1", "nodejs globally: 24.11.1 → 26.15.0"} {
		s.Check(tree.Shows(text), fmt.Sprintf("the preview says %q", text))
	}
	s.Check(appsession.HasKey(tree, "env:golang") && appsession.HasKey(tree, "env:nodejs"), "the preview names the variables that change")
	s.Check(len(appsession.KeysWith(tree, "command")) == 5 && !appsession.HasKey(tree, "command5"),
		fmt.Sprintf("the preview lists the five commands: %v", appsession.KeysWith(tree, "command")))
	s.Check(len(changesOf(s.CallsAfter(before))) == 0, fmt.Sprintf("a preview runs nothing: %v", commandsOf(changesOf(s.CallsAfter(before)))))

	s.Step("back to the entries, and to the preview again")
	s.PressKey("plan-back")
	s.WaitForKey("plan-preview")
	s.Check(appsession.ValueOf(s.Tree(), "plan-text") != "", "what was written is still in the field")
	s.PressKey("plan-preview")
	s.WaitForKey("plan-apply")

	s.Step("the plan is applied")
	listedBefore := s.Listed()
	s.PressKey("plan-apply")
	s.WaitForSnack("Queued 5 commands.")
	applied := []string{
		"add golang",
		"install --yes golang@1.25.0",
		"install --yes nodejs@26.15.0",
		"use --global golang@1.25.0",
		"use --global nodejs@26.15.0",
	}
	s.WaitForCalls("the commands of the plan", before, len(applied), changes)
	ran := commandsOf(changesOf(s.CallsAfter(before)))
	s.Check(slices.Equal(ran, applied), fmt.Sprintf("the commands of the plan ran in their order: %v, not %v", applied, ran))
	s.WaitForSnack("5 commands done.")
	if problem := planChangedTheList(listedBefore, s.Listed()); problem != "" {
		s.Fail("%s", problem)
	}

	s.Step("undoing it takes it back, the last command first")
	before = len(s.Calls())
	s.ClickSnackAction("5 commands done.", "Undo")
	undone := []string{
		"use --global nodejs@24.11.1",
		"unuse --global golang",
		"uninstall nodejs@26.15.0",
		"uninstall golang@1.25.0",
		"remove --yes golang",
	}
	s.WaitForCalls("what takes the plan back", before, len(undone), changes)
	ran = commandsOf(changesOf(s.CallsAfter(before)))
	s.Check(slices.Equal(ran, undone), fmt.Sprintf("the plan was taken back, the last command first: %v, not %v", undone, ran))
	// And the plan is all that was taken back: what vfox lists is what it listed before it, not more of it and not less.
	waitForTheListToBeAsBefore(s, listedBefore)
	s.CheckNoTaskFailed()
}
