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

// Package notice is what needs the person in an environment of vfox, and what became of it: the projects that miss
// versions, the SDKs of the system that vfox could link, and what the health check of vfox finds wrong
// (docs/en/dev/ui-spec.md#notices).
//
// The application decides what needs attention in one place, the computer that runs vfox, and every interface only
// draws it: a Notice says what it is about in no language, with the data that an interface needs to say it in its own
// and to offer what puts it right. A Journal keeps the notices that appeared, when each did, whether the person marked
// it as read, and when it stopped to need attention, so that the overview lists what is new and the page of the notices
// lists all of it.
package notice

import (
	"encoding/hex"
	"hash/fnv"
	"maps"
	"slices"
	"strconv"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core/vfox"
)

// Kind is what a notice is about.
type Kind string

// The kinds of notices.
const (
	// KindProject is a project whose .vfox.toml asks for versions that vfox cannot put in effect.
	KindProject Kind = "project"
	// KindSystem is the SDKs of the system that other tools installed and that vfox could link.
	KindSystem Kind = "system"
	// KindFinding is a finding of the health check of vfox.
	KindFinding Kind = "finding"
	// KindMissing is the versions that the global settings ask for and that are not installed.
	KindMissing Kind = "missing"
)

// State is where a notice stands.
type State string

// The states of a notice.
const (
	// StateNew is a notice that needs attention now, and that nobody marked as read.
	StateNew State = "new"
	// StateRead is a notice that needs attention still, and that was marked as read.
	StateRead State = "read"
	// StateResolved is a notice that does not need attention any more.
	StateResolved State = "resolved"
)

// The severities of a notice are the words of vfox.
const (
	SeverityError   = "error"
	SeverityWarning = "warn"
	SeverityNotice  = "info"
)

// Missing is a version that a project, or the global settings, ask for and vfox cannot put in effect.
type Missing struct {
	// Sdk is the name of the plugin and Required the version as the file writes it.
	Sdk      string `json:"sdk"`
	Required string `json:"required"`
}

// Finding is a finding of the health check of vfox, with what the application can do about it. It is the shape of a
// finding that the route /api/doctor answers.
type Finding struct {
	vfox.DoctorFinding
	// Action is none, reinstall, adopt, unlink, install, addPlugin or unsetAlias.
	Action vfox.FindingAction `json:"action"`
	// Alias is the alias that unsetAlias removes.
	Alias string `json:"alias,omitempty"`
}

// FindingOf is the finding of the health check of vfox that finding is, with what can be done about it.
func FindingOf(finding vfox.DoctorFinding) Finding {
	return Finding{DoctorFinding: finding, Action: finding.Action(), Alias: finding.AliasName()}
}

// Notice is something that needs the person, or did, in no language: what it says is in the fields of its kind, which
// each interface says in its own words, and what it offers is decided by them.
type Notice struct {
	// ID tells the notice apart from the others and stays the same for as long as the same thing needs attention:
	// `project:<folder>`, `system`, `missing` and `finding:<check>:<plugin>@<version>`, with `:<alias>` for an alias and
	// `:<folder>` for a check that tells of each folder by itself.
	ID   string `json:"id"`
	Kind Kind   `json:"kind"`
	// Severity is how bad it is: error, warn or info.
	Severity string `json:"severity"`

	// Path is the folder of a project, and Name the name that its folder has; Missing are the versions that it asks for
	// and vfox cannot put in effect (KindProject). The global settings have the same list (KindMissing).
	Path    string    `json:"path,omitempty"`
	Name    string    `json:"name,omitempty"`
	Missing []Missing `json:"missing,omitempty"`
	// Found is how many SDKs of the system vfox could link (KindSystem).
	Found int `json:"found,omitempty"`
	// Finding is what the health check found (KindFinding).
	Finding *Finding `json:"finding,omitempty"`

	// State says where the notice stands: it is set by the snapshot of a journal.
	State State `json:"state,omitempty"`
	// First is when the notice appeared, Read when it was marked as read, and Resolved when it stopped to need attention;
	// the last two are zero for a notice that was not marked and one that still needs attention.
	First    time.Time `json:"first"`
	Read     time.Time `json:"read,omitzero"`
	Resolved time.Time `json:"resolved,omitzero"`
}

// Item is a notice as the sources of the application say it now, with the facts that decide whether a notice that was
// marked as read is news again.
type Item struct {
	Notice
	// Facts are what the notice says, as a set: the notice that was marked as read is news again when it says a fact that
	// it did not say then. A fact that goes is no news: the versions that a project misses being fewer, or a finding being
	// less severe, is what the person wants.
	Facts []string
}

// MissingItem is the notice of the versions that the global settings ask for and that are not installed, missing of
// them: terminals have no version of these SDKs where no project asks for one. Each one is a fact.
func MissingItem(missing []Missing) Item {
	facts := make([]string, len(missing))
	for i, version := range missing {
		facts[i] = version.Sdk + " " + version.Required
	}
	slices.Sort(facts)
	return Item{Notice: Notice{ID: "missing", Kind: KindMissing, Severity: SeverityWarning, Missing: slices.Clone(missing)}, Facts: facts}
}

// maxFoundFacts is the most facts that the SDKs of the system have.
const maxFoundFacts = 1000

// ProjectItem is the notice of the project in the folder path that is called name, which misses versions. A project that
// misses none has none. Each version that it misses is a fact: a version that goes missing later is news, one that is
// installed is not.
func ProjectItem(path, name string, missing []Missing) Item {
	facts := make([]string, len(missing))
	for i, version := range missing {
		facts[i] = version.Sdk + " " + version.Required
	}
	slices.Sort(facts)
	return Item{
		Notice: Notice{ID: "project:" + path, Kind: KindProject, Severity: SeverityError, Path: path, Name: name, Missing: slices.Clone(missing)},
		Facts:  facts,
	}
}

// SystemItem is the notice of the SDKs of the system that vfox could link, found of them. Each one is a fact, counted
// from one: more of them are news, fewer are not.
func SystemItem(found int) Item {
	facts := make([]string, min(found, maxFoundFacts))
	for i := range facts {
		facts[i] = "found:" + strconv.Itoa(i+1)
	}
	return Item{Notice: Notice{ID: "system", Kind: KindSystem, Severity: SeverityNotice, Found: found}, Facts: facts}
}

// FindingItem is the notice of a finding of the health check of vfox. What it is about is the check, the plugin and the
// version, the alias where it is about one, and the folder where the check tells of each folder by itself (a PATH with
// two folders in front of vfox has two findings of one version): the ID has these. What the finding says, its message and
// its details, are facts, and so is how bad it is, up to the severity that it has: a finding that gets worse is news.
func FindingItem(finding vfox.DoctorFinding) Item {
	id := "finding:" + finding.ID + ":" + finding.Sdk + "@" + finding.Version
	if alias := finding.AliasName(); alias != "" {
		id += ":" + alias
	}
	if folder := finding.Folder(); folder != "" {
		id += ":" + folder
	}
	one := FindingOf(finding)
	facts := []string{"message:" + digest(finding.Message)}
	for _, severity := range []string{SeverityNotice, SeverityWarning, SeverityError} {
		if SeverityRank(severity) >= SeverityRank(finding.Severity) {
			facts = append(facts, "severity:"+severity)
		}
	}
	for _, fact := range slices.Sorted(maps.Keys(finding.Detail)) {
		facts = append(facts, "detail:"+fact+":"+digest(finding.Detail[fact]))
	}
	return Item{Notice: Notice{ID: id, Kind: KindFinding, Severity: finding.Severity, Finding: &one}, Facts: facts}
}

// SeverityRank ranks a severity, the worst first: an error, a warning, a notice, and then any other.
func SeverityRank(severity string) int { return vfox.SeverityRank(severity) }

// digest is a short fingerprint of text, to compare it with another without keeping it.
func digest(text string) string {
	sum := fnv.New64a()
	_, _ = sum.Write([]byte(text))
	return hex.EncodeToString(sum.Sum(nil))
}

// Snapshot is the notices of an environment, as an interface shows them: what needs attention first, the new ones and then
// those that were read, the worst first, and then those that stopped to need it, the newest first.
type Snapshot struct {
	Notices []Notice `json:"notices"`
	// Unread is how many of them are new.
	Unread int `json:"unread"`
}

// Counts are how many notices of the snapshot are in each state.
func (s Snapshot) Counts() (fresh, read, resolved int) {
	for _, n := range s.Notices {
		switch n.State {
		case StateNew:
			fresh++
		case StateRead:
			read++
		case StateResolved:
			resolved++
		}
	}
	return fresh, read, resolved
}

// Of are the notices of the snapshot in state.
func (s Snapshot) Of(state State) []Notice {
	var found []Notice
	for _, n := range s.Notices {
		if n.State == state {
			found = append(found, n)
		}
	}
	return found
}
