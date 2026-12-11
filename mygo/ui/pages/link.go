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

// The SDKs of the system that vfox could link (docs/en/dev/ui-spec.md#sdks-of-the-system), linked a batch at a time: which
// links the batch makes, which plugins it adds first, and what the question that asks the person says. The desktop carries
// the batch out over its state (it adds a plugin and links its SDKs, one at a time), and the phone over the requests of the
// remote protocol (a task for each link, and one that adds a plugin and links its SDKs); what they decide here is the same.

import (
	"cmp"
	"slices"
	"strings"
)

// systemName is the name that an install is linked under where the computer proposes none.
const systemName = "system"

// LinkPick is an install of the system that the person chose to link.
type LinkPick struct {
	// Plugin is the plugin that links it, and Added says whether that plugin is added.
	Plugin string
	Added  bool
	// Name is the version name that vfox links it under, which the computer proposes, and Version the version that the
	// install has: the name falls back to it, and then to `system`.
	Name, Version string
	// Path is the folder of the install.
	Path string
}

// Line says what linking the pick does: `<plugin>@<name> ← <folder>`.
func (p LinkPick) Line() string {
	return p.Plugin + "@" + cmp.Or(p.Name, p.Version, systemName) + " ← " + p.Path
}

// LinkPlan is what linking a batch of picks does.
type LinkPlan struct {
	// Picks are the installs that are linked, in the order in which the person chose them.
	Picks []LinkPick
	// Adding are the plugins of the picks that are not added, which are added first, each once, in the order of their first
	// pick.
	Adding []string
}

// PlanLinks plans the linking of picks.
func PlanLinks(picks []LinkPick) LinkPlan {
	plan := LinkPlan{Picks: slices.Clone(picks)}
	for _, pick := range picks {
		if !pick.Added && !slices.Contains(plan.Adding, pick.Plugin) {
			plan.Adding = append(plan.Adding, pick.Plugin)
		}
	}
	return plan
}

// Lines are the lines of the question, a link on each.
func (p LinkPlan) Lines() []string {
	lines := make([]string, len(p.Picks))
	for i, pick := range p.Picks {
		lines[i] = pick.Line()
	}
	return lines
}

// Title is the title of the question: how many SDKs are linked.
func (p LinkPlan) Title(text Text) string { return text("systemLinkTitle", "count", len(p.Picks)) }

// Adds says which plugins are added first, and is empty where none is.
func (p LinkPlan) Adds(text Text) string {
	if len(p.Adding) == 0 {
		return ""
	}
	return text("systemAddsPlugins", "names", strings.Join(p.Adding, text("listSeparator")))
}

// Body is the text of the question: what linking does, which plugins are added first, and each link.
func (p LinkPlan) Body(text Text) string {
	return join("\n\n", join(" ", text("systemLinkBody"), p.Adds(text)), strings.Join(p.Lines(), "\n"))
}
