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

// The projects (docs/en/dev/ui-spec.md#projects): what the row of a version that a
// project asks for says and offers, and what the button that installs what a project
// misses installs. A project, and so its .vfox.toml, may come from anyone: a version
// that is a path is never offered.

import (
	"slices"
	"strings"

	"github.com/version-fox/vfox-plus/mygo/core"
)

// Refusal is why vfox may not be asked to install a tool, empty where it may. Its
// values are those of vfox.Refusal and of the remote protocol.
type Refusal string

// The refusals.
const (
	// RefusedPath: the name of the plugin or the version is a path (core.IsPath),
	// which vfox would take into the paths of its folders.
	RefusedPath Refusal = "path"
	// RefusedName: the plugin or the version is not one that vfox takes.
	RefusedName Refusal = "invalid"
)

// Tool is a version that a project asks for, and how vfox answers it.
type Tool struct {
	// Sdk is the name of the plugin, Required the version as the file writes it.
	Sdk, Required string
	// Current is the version that vfox puts in effect in the project, empty when it
	// cannot.
	Current string
	// Plugin reports whether the plugin is added.
	Plugin bool
	// Candidates are the installed versions that the project can use instead of one
	// that vfox cannot use, newest first.
	Candidates []string
	// Refused is why the computer says that vfox may not be asked to install the tool,
	// empty where it says nothing: the desktop decides it itself
	// (vfox.Requirement.Refusal), and a computer from before it said so says nothing
	// of any tool.
	Refused Refusal
	// Fallback is the version that terminals use instead of a missing Required, empty for none.
	Fallback string
	// Legacy reports that the version comes from a version file such as .nvmrc rather than the .vfox.toml of the
	// folder, so that vfox cannot take the tool out of the project.
	Legacy bool
}

// Missing reports whether vfox cannot put a version in effect in the project.
func (t Tool) Missing() bool { return t.Current == "" }

// Refusal says why vfox may not be asked to install the tool, and is empty where it
// may: what the computer says (Refused), and, where it says nothing, RefusedPath for a
// plugin or a version that is a path (core.IsPath), which vfox takes into the paths of
// its folders and removes the folder of. The pages ask for no such tool, whatever the
// computer answers. A name that is no path, but one that vfox does not take, is left
// to the computer, whose answer to the request says so.
func (t Tool) Refusal() Refusal {
	switch {
	case t.Refused != "":
		return t.Refused
	case core.IsPath(t.Sdk) || core.IsPath(t.Required):
		return RefusedPath
	}
	return ""
}

// Installable reports whether installing Required is what puts the tool right: it is
// missing, no installed version stands for it, and vfox may be asked for it.
func (t Tool) Installable() bool {
	return t.Missing() && len(t.Candidates) == 0 && t.Refusal() == ""
}

// Offer is what the row of a tool offers, at its end, to put the tool right.
type Offer int

// The offers.
const (
	// OfferInEffect: nothing, as vfox puts a version in effect; the row has its mark.
	OfferInEffect Offer = iota
	// OfferCandidate: use an installed version that stands for the one that is
	// written, the newest of Candidates, or another of them.
	OfferCandidate
	// OfferInstall: install the version that is written.
	OfferInstall
	// OfferRefused: nothing, as vfox may not be asked for it; the line under the name
	// says why.
	OfferRefused
)

// Offer is what the row of the tool offers.
func (t Tool) Offer() Offer {
	switch {
	case !t.Missing():
		return OfferInEffect
	case len(t.Candidates) > 0:
		return OfferCandidate
	case t.Refusal() != "":
		return OfferRefused
	}
	return OfferInstall
}

// Removable reports whether the tool can be taken out of the project: its plugin is
// added, which vfox asks for, and it is written in the .vfox.toml, not in a version file.
func (t Tool) Removable() bool { return t.Plugin && !t.Legacy }

// Bare reports whether the row of the tool has nothing at its end while no task works
// on it: the tool is refused, and the menu of the row, which takes the tool out of the
// project, is not there (Removable).
func (t Tool) Bare() bool {
	return !t.Removable() && t.Offer() == OfferRefused
}

// State says how vfox answers the tool, in the line under its name: the version in
// effect, the installed versions that stand for the one that is written, joined as a
// list of the language is (listSeparator), why vfox may not be asked for it, or why it
// is missing; on lines of their own, the version that terminals use instead of a missing
// one, and that a version file asks for the tool.
func (t Tool) State(text Text) string {
	said := t.answer(text)
	if t.Missing() && t.Fallback != "" {
		said += "\n" + text("projectToolFallback", "version", t.Fallback)
	}
	if t.Legacy {
		said += "\n" + text("projectToolLegacy")
	}
	return said
}

// answer is the first line of State: how vfox answers the version that is written.
func (t Tool) answer(text Text) string {
	switch {
	case !t.Missing():
		return text("projectsUses", "version", t.Current)
	case len(t.Candidates) > 0:
		return text("projectsCandidates", "versions", strings.Join(t.Candidates, text("listSeparator")))
	case t.Refusal() == RefusedPath:
		return text("projectsRefusedPath")
	case t.Refusal() != "":
		return text("projectsRefusedName")
	case !t.Plugin:
		return text("projectsPluginMissing")
	}
	return text("projectsNotInstalled")
}

// The operations of the tasks that the row of a tool follows, named as vfox and the remote
// protocol name them.
const (
	operationInstall    = "install"
	operationInstallUse = "installUse"
	operationUse        = "use"
	operationUnuse      = "unuse"
)

// Work is what a task of the queue does, as the row of a tool reads it.
type Work struct {
	// Status is how the task stands.
	Status Status
	// Operation is what vfox is asked, named as vfox and the remote protocol name it:
	// install, installUse, use, unuse and others.
	Operation string
	// Sdk is the plugin, and Version the version, that the task is about.
	Sdk, Version string
	// Folder is the folder of the project that a use or an unuse is in.
	Folder string
}

// Follows reports whether the row of the tool in the project in folder shows the task:
// one that waits or runs, and that installs the very version that the file asks for, or
// that has this project use a version of the plugin or stop using it. Another task of the
// plugin, as the removal of another version or a use in another folder, is none of the
// row's: the row keeps its buttons, and its Cancel does not cancel that task. The task is
// one of the environment that the pages show.
func (t Tool) Follows(work Work, folder string) bool {
	if work.Status != Queued && work.Status != Running || work.Sdk != t.Sdk {
		return false
	}
	switch work.Operation {
	case operationInstall, operationInstallUse:
		return work.Version == t.Required
	case operationUse, operationUnuse:
		return folder != "" && work.Folder == folder
	}
	return false
}

// Installs reports whether the task work installs the very version that the tool asks for: a task that waits or runs, that
// installs (and uses) that version of the plugin of the tool. The task is one of the environment that the pages show.
func (t Tool) Installs(work Work) bool {
	if work.Status != Queued && work.Status != Running || work.Sdk != t.Sdk || work.Version != t.Required {
		return false
	}
	return work.Operation == operationInstall || work.Operation == operationInstallUse
}

// Project is a folder whose .vfox.toml names the versions that it uses.
type Project struct {
	// Path is its folder in the environment.
	Path string
	// Tools are the versions that its file asks for.
	Tools []Tool
}

// Guarded reports whether the computer refuses every tool of the project that the
// pages refuse. Asked to install what a project misses, the computer takes the tools
// from the project itself, and installs each that is missing and that no installed
// version stands for: a computer from before it refused such tools, which says nothing
// of a version that is a path (Refused), would install that version too.
func (p Project) Guarded() bool {
	return !slices.ContainsFunc(p.Tools, func(t Tool) bool {
		return t.Missing() && len(t.Candidates) == 0 && t.Refused == "" && t.Refusal() != ""
	})
}

// InstallState is how the button that installs what a project misses stands.
type InstallState struct {
	// Count is how many tools it installs (Project.Installable), and Installing how many of those a task installs already.
	Count, Installing int
}

// Offered reports whether the page has the button: there is something that installing puts right.
func (s InstallState) Offered() bool { return s.Count > 0 }

// Idle reports whether pressing the button would queue nothing new, as every tool that it installs is being installed
// already: the button is there, and disabled, so that a second press does not queue the same installations again, on the
// desktop and on the phone alike.
func (s InstallState) Idle() bool { return s.Count > 0 && s.Installing == s.Count }

// InstallStateOf is how the button that installs what the project misses stands, where installing says whether a task
// installs a version that a tool asks for (Tool.Installs, over the tasks of the environment that the pages show).
func (p Project) InstallStateOf(installing func(Tool) bool) InstallState {
	tools := p.Installable()
	state := InstallState{Count: len(tools)}
	for _, tool := range tools {
		if installing(tool) {
			state.Installing++
		}
	}
	return state
}

// Installable returns the tools that the button that installs what the project misses
// installs: those that only installing puts right (Tool.Installable). It returns none
// for a project that the computer does not guard (Guarded), where each tool that may be
// installed keeps the button of its row.
func (p Project) Installable() []Tool {
	if !p.Guarded() {
		return nil
	}
	var tools []Tool
	for _, tool := range p.Tools {
		if tool.Installable() {
			tools = append(tools, tool)
		}
	}
	return tools
}
