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

package pages

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// The pages refuse a path as the computer does, without being told: a computer from
// before it said so answers a tool whose version is a path with no reason (Refused), and
// such a tool is no tool to install. A name that is none of vfox's but no path is left
// to the computer.
func TestAToolThatIsAPathIsRefusedWhateverTheComputerSays(t *testing.T) {
	for name, tc := range map[string]struct {
		tool        Tool
		refusal     Refusal
		installable bool
	}{
		"a version that is a path":      {Tool{Sdk: "testsdk", Required: "x/../../../../Documents", Plugin: true}, RefusedPath, false},
		"a version of two dots":         {Tool{Sdk: "nodejs", Required: ".."}, RefusedPath, false},
		"a version of one dot":          {Tool{Sdk: "nodejs", Required: "."}, RefusedPath, false},
		"a version of a Windows path":   {Tool{Sdk: "gradle", Required: `C:\Users\me`}, RefusedPath, false},
		"a plugin that is a path":       {Tool{Sdk: "../x", Required: "1.0.0"}, RefusedPath, false},
		"a version that is no path":     {Tool{Sdk: "nodejs", Required: "20 || 22", Plugin: true}, "", true},
		"what the computer says":        {Tool{Sdk: "nodejs", Required: "22", Refused: RefusedName}, RefusedName, false},
		"what the computer says of one": {Tool{Sdk: "nodejs", Required: "22", Refused: RefusedPath}, RefusedPath, false},
		"a version that is fine":        {Tool{Sdk: "nodejs", Required: "22.21.0", Plugin: true}, "", true},
		"a version to look for":         {Tool{Sdk: "nodejs", Required: "latest"}, "", true},
		"a version that stands for one": {Tool{Sdk: "java", Required: "21", Candidates: []string{"21.0.8-tem"}}, "", false},
		"a version in effect":           {Tool{Sdk: "nodejs", Required: "22", Current: "22.21.0"}, "", false},
	} {
		if got := tc.tool.Refusal(); got != tc.refusal {
			t.Errorf("%s: the refusal of %+v is %q, want %q", name, tc.tool, got, tc.refusal)
		}
		if got := tc.tool.Installable(); got != tc.installable {
			t.Errorf("%s: %+v is installable: %t, want %t", name, tc.tool, got, tc.installable)
		}
	}
}

// The row of a tool offers one thing to put it right, and a refused tool of a plugin
// that is not added offers nothing, not even the menu that takes it out of the project.
func TestTheRowOfAToolOffersWhatPutsItRight(t *testing.T) {
	for name, tc := range map[string]struct {
		tool  Tool
		offer Offer
		bare  bool
	}{
		"in effect":                     {Tool{Sdk: "nodejs", Required: "22", Current: "22.21.0", Plugin: true}, OfferInEffect, false},
		"a version in effect of a path": {Tool{Sdk: "nodejs", Required: "x/..", Current: "x"}, OfferInEffect, false},
		"an installed version for it":   {Tool{Sdk: "java", Required: "21", Plugin: true, Candidates: []string{"21.0.8-tem"}}, OfferCandidate, false},
		"installed versions for a path": {
			Tool{Sdk: "java", Required: "21/..", Plugin: true, Candidates: []string{"21.0.8-tem", "21.0.7-tem"}}, OfferCandidate, false,
		},
		"to install":                         {Tool{Sdk: "nodejs", Required: "22.21.0", Plugin: true}, OfferInstall, false},
		"to install with its plugin":         {Tool{Sdk: "golang", Required: "1.27.0"}, OfferInstall, false},
		"a path of an added plugin":          {Tool{Sdk: "gradle", Required: "x/../..", Plugin: true}, OfferRefused, false},
		"a path of a plugin that is missing": {Tool{Sdk: "gradle", Required: "x/../.."}, OfferRefused, true},
		"a name that the computer refuses":   {Tool{Sdk: "nodejs", Required: "-x", Refused: RefusedName}, OfferRefused, true},
	} {
		if got := tc.tool.Offer(); got != tc.offer {
			t.Errorf("%s: %+v offers %d, want %d", name, tc.tool, got, tc.offer)
		}
		if got := tc.tool.Bare(); got != tc.bare {
			t.Errorf("%s: the row of %+v is bare: %t, want %t", name, tc.tool, got, tc.bare)
		}
		if installs := tc.tool.Offer() == OfferInstall; installs != tc.tool.Installable() {
			t.Errorf("%s: %+v offers to install: %t, but is installable: %t", name, tc.tool, installs, tc.tool.Installable())
		}
	}
}

// keys is a Text that says the key of a message and its arguments, and separates the
// items of a list with a comma.
func keys(key string, pairs ...any) string {
	switch {
	case key == "listSeparator":
		return ", "
	case len(pairs) == 0:
		return key
	}
	return fmt.Sprint(key, pairs)
}

func TestTheLineUnderAToolSaysHowVfoxAnswersIt(t *testing.T) {
	for want, tool := range map[string]Tool{
		"projectsUses[version 22.21.0]":                   {Sdk: "nodejs", Required: "22", Current: "22.21.0", Plugin: true},
		"projectsCandidates[versions 21.0.8, 21.0.7]":     {Sdk: "java", Required: "21", Plugin: true, Candidates: []string{"21.0.8", "21.0.7"}},
		"projectsCandidates[versions 21.0.8]":             {Sdk: "java", Required: "21/..", Plugin: true, Candidates: []string{"21.0.8"}},
		"projectsRefusedPath":                             {Sdk: "gradle", Required: "x/../../../../Documents"},
		"projectsRefusedName":                             {Sdk: "nodejs", Required: "20 || 22", Plugin: true, Refused: RefusedName},
		"projectsPluginMissing":                           {Sdk: "golang", Required: "1.27.0"},
		"projectsNotInstalled":                            {Sdk: "nodejs", Required: "24", Plugin: true},
		"projectsRefusedPath (what the computer says)":    {Sdk: "nodejs", Required: "22", Plugin: true, Refused: RefusedPath},
		"projectsUses[version x] (in effect, so allowed)": {Sdk: "nodejs", Required: "x/..", Current: "x"},
		// Terminals use another version while the one that is written is missing, which a line of its own says.
		"projectsNotInstalled\nprojectToolFallback[version 20.19.0]": {Sdk: "nodejs", Required: "24", Plugin: true, Fallback: "20.19.0"},
		// A version file asks for the tool: said under the answer of vfox.
		"projectsUses[version 22.21.0]\nprojectToolLegacy": {Sdk: "nodejs", Required: "22.21.0", Current: "22.21.0", Plugin: true, Legacy: true},
	} {
		want, _, _ = strings.Cut(want, " (")
		if got := tool.State(keys); got != want {
			t.Errorf("the line under %+v is %q, want %q", tool, got, want)
		}
	}
}

// What asks the computer to install what a project misses leaves the choice of the tools
// to the computer, so it is safe only where the computer refuses the tools that the pages
// do.
func TestAProjectIsGuardedWhereTheComputerRefusesWhatThePagesRefuse(t *testing.T) {
	path := Tool{Sdk: "testsdk", Required: "x/../../../../Documents", Plugin: true}
	fine := Tool{Sdk: "nodejs", Required: "22.21.0", Plugin: true}
	guarded := path
	guarded.Refused = RefusedPath
	inEffect := path
	inEffect.Current = "x"
	covered := path
	covered.Candidates = []string{"21.0.8-tem"}
	name := Tool{Sdk: "nodejs", Required: "-x", Refused: RefusedName}
	for what, tc := range map[string]struct {
		tools   []Tool
		guarded bool
		install []string
	}{
		"no tool":             {nil, true, nil},
		"tools that are fine": {[]Tool{fine}, true, []string{"nodejs"}},
		"a path that the computer does not refuse":   {[]Tool{path}, false, nil},
		"a path among tools that are fine":           {[]Tool{fine, path}, false, nil},
		"a path that the computer refuses":           {[]Tool{fine, guarded}, true, []string{"nodejs"}},
		"a path that is in effect, so not installed": {[]Tool{fine, inEffect}, true, []string{"nodejs"}},
		"a path that an installed version covers":    {[]Tool{fine, covered}, true, []string{"nodejs"}},
		"a name that the computer refuses":           {[]Tool{name, fine}, true, []string{"nodejs"}},
	} {
		project := Project{Path: "/work/app", Tools: tc.tools}
		if got := project.Guarded(); got != tc.guarded {
			t.Errorf("%s: guarded is %t, want %t", what, got, tc.guarded)
		}
		var installs []string
		for _, tool := range project.Installable() {
			installs = append(installs, tool.Sdk)
		}
		if !slices.Equal(installs, tc.install) {
			t.Errorf("%s: the button installs %v, want %v", what, installs, tc.install)
		}
	}
}

// The row of a tool follows only a task that is about it: one that waits or runs, and
// installs the version that the file asks for, or has the project use a version of the
// plugin or stop using it, as both applications decided it each over its own tasks.
func TestTheRowOfAToolFollowsOnlyItsOwnTasks(t *testing.T) {
	tool := Tool{Sdk: "nodejs", Required: "23.0.0", Plugin: true}
	const folder, other = "/work/app", "/work/other"
	for _, c := range []struct {
		name string
		work Work
		want bool
	}{
		{"the installation of the version", Work{Status: Running, Operation: "install", Sdk: "nodejs", Version: "23.0.0"}, true},
		{"its installation and use, waiting", Work{Status: Queued, Operation: "installUse", Sdk: "nodejs", Version: "23.0.0"}, true},
		{"a use in the project", Work{Status: Running, Operation: "use", Sdk: "nodejs", Version: "22.21.0", Folder: folder}, true},
		{"an unuse in the project", Work{Status: Queued, Operation: "unuse", Sdk: "nodejs", Folder: folder}, true},
		{"the installation that ended", Work{Status: Succeeded, Operation: "install", Sdk: "nodejs", Version: "23.0.0"}, false},
		{"the installation that failed", Work{Status: Failed, Operation: "install", Sdk: "nodejs", Version: "23.0.0"}, false},
		{"the installation of another version", Work{Status: Running, Operation: "install", Sdk: "nodejs", Version: "24.11.1"}, false},
		{"the removal of another version", Work{Status: Running, Operation: "uninstall", Sdk: "nodejs", Version: "24.11.1"}, false},
		{"the removal of the version", Work{Status: Running, Operation: "uninstall", Sdk: "nodejs", Version: "23.0.0"}, false},
		{"a use in another folder", Work{Status: Running, Operation: "use", Sdk: "nodejs", Version: "22.21.0", Folder: other}, false},
		{"a global use", Work{Status: Running, Operation: "use", Sdk: "nodejs", Version: "22.21.0"}, false},
		{"the installation of the version of another plugin", Work{Status: Running, Operation: "install", Sdk: "deno", Version: "23.0.0"}, false},
		{"an update of the plugin", Work{Status: Running, Operation: "updatePlugin", Sdk: "nodejs"}, false},
	} {
		if got := tool.Follows(c.work, folder); got != c.want {
			t.Errorf("%s: the row follows it: %t, want %t", c.name, got, c.want)
		}
	}
}

// The button that installs what a project misses stands where the installations of what it installs stand: it is offered
// while there is something to install, and idle once every installation of it waits or runs.
func TestTheButtonThatInstallsWhatAProjectMissesKnowsWhatIsBeingInstalled(t *testing.T) {
	project := Project{Path: "/p", Tools: []Tool{
		{Sdk: "nodejs", Required: "22"}, {Sdk: "maven", Required: "3.9.16"}, {Sdk: "go", Required: "1.27", Current: "1.27.0"},
		{Sdk: "java", Required: "/opt/jdk", Refused: RefusedPath},
	}}
	none := func(Tool) bool { return false }
	if state := project.InstallStateOf(none); state != (InstallState{Count: 2}) || !state.Offered() || state.Idle() {
		t.Errorf("nothing is installed yet: %+v", state)
	}
	tasks := []Work{
		{Status: Running, Operation: "install", Sdk: "nodejs", Version: "22"},
		{Status: Queued, Operation: "installUse", Sdk: "maven", Version: "3.9.16", Folder: "/p"},
	}
	installing := func(tool Tool) bool {
		for _, work := range tasks {
			if tool.Installs(work) {
				return true
			}
		}
		return false
	}
	if state := project.InstallStateOf(installing); state != (InstallState{Count: 2, Installing: 2}) || !state.Offered() || !state.Idle() {
		t.Errorf("both are being installed: %+v", state)
	}
	tasks = tasks[:1]
	if state := project.InstallStateOf(installing); state != (InstallState{Count: 2, Installing: 1}) || state.Idle() {
		t.Errorf("one is: %+v", state)
	}
	// What is not offered has no button, whatever is going on.
	if state := (Project{Path: "/q", Tools: []Tool{{Sdk: "go", Required: "1", Current: "1.0"}}}).InstallStateOf(installing); state.Offered() || state.Idle() {
		t.Errorf("nothing to install: %+v", state)
	}
}

// A task is the installation of a version of a tool when it waits or runs, installs, and is about that plugin and that version.
func TestWhichTasksInstallAVersionOfATool(t *testing.T) {
	tool := Tool{Sdk: "nodejs", Required: "22"}
	for name, c := range map[string]struct {
		work Work
		want bool
	}{
		"an install that runs":       {Work{Status: Running, Operation: "install", Sdk: "nodejs", Version: "22"}, true},
		"an install that waits":      {Work{Status: Queued, Operation: "install", Sdk: "nodejs", Version: "22"}, true},
		"an install and use":         {Work{Status: Running, Operation: "installUse", Sdk: "nodejs", Version: "22"}, true},
		"an install that ended":      {Work{Status: Succeeded, Operation: "install", Sdk: "nodejs", Version: "22"}, false},
		"an install that failed":     {Work{Status: Failed, Operation: "install", Sdk: "nodejs", Version: "22"}, false},
		"another version":            {Work{Status: Running, Operation: "install", Sdk: "nodejs", Version: "20"}, false},
		"another plugin":             {Work{Status: Running, Operation: "install", Sdk: "go", Version: "22"}, false},
		"a use, which installs none": {Work{Status: Running, Operation: "use", Sdk: "nodejs", Version: "22", Folder: "/p"}, false},
		"an uninstall":               {Work{Status: Running, Operation: "uninstall", Sdk: "nodejs", Version: "22"}, false},
	} {
		if got := tool.Installs(c.work); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
