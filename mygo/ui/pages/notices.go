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

// The notices (docs/en/dev/ui-spec.md#notices): what the overview lists of them, how the page of them groups them, and
// what each one says, so that the desktop and the phone decide it alike and say it in the same words. What a notice is
// and when it is new is decided on the computer (package core/notice); here is only how it is told.

import (
	"strconv"
	"strings"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/notice"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
)

// OverviewShown is how many notices that are new the overview lists before it offers the rest.
const OverviewShown = 5

// missingNamed is how many of the versions that a project misses its row names before it counts the rest.
const missingNamed = 3

// OverviewList is what the section of the overview lists of the notices.
type OverviewList struct {
	// Shown are the notices that are new that the section lists, the worst first: the first OverviewShown of them, or all
	// of them where the person asked for it.
	Shown []notice.Notice
	// Unread is how many are new, and Hidden how many of those the section does not list.
	Unread, Hidden int
	// Read is how many were marked as read and still need attention, and Resolved how many do not need it any more.
	Read, Resolved int
}

// OverviewOf is what the overview lists of a snapshot: the notices that are new, and none of those that were read or are
// resolved, which are on the page of the notices. all lists every one that is new.
func OverviewOf(snapshot notice.Snapshot, all bool) OverviewList {
	var list OverviewList
	for _, n := range snapshot.Notices {
		switch n.State {
		case notice.StateNew:
			list.Unread++
			if all || len(list.Shown) < OverviewShown {
				list.Shown = append(list.Shown, n)
			}
		case notice.StateRead:
			list.Read++
		case notice.StateResolved:
			list.Resolved++
		}
	}
	list.Hidden = list.Unread - len(list.Shown)
	return list
}

// Empty says what the section says when it lists no notice: that nothing needs attention, or that nothing is new while
// the notices that were marked as read still need it. It is empty where the section lists some.
func (l OverviewList) Empty(text Text) string {
	switch {
	case len(l.Shown) > 0:
		return ""
	case l.Read > 0:
		return text("noticesNothingNew", "count", l.Read)
	}
	return text("noticesNothing")
}

// Group is one of the groups of the page of the notices.
type Group struct {
	// State is what its notices have in common.
	State notice.State
	// Title says what they are, with how many, and Note how a notice gets into the group and out of it, and is empty for
	// the group of those that are new.
	Title, Note string
	// Notices are those of the group, in the order of the snapshot.
	Notices []notice.Notice
}

// Groups are the groups of the page of the notices: the notices that are new, those that were read and those that are
// resolved, each in the order of the snapshot, and none for a group that has none.
func Groups(text Text, snapshot notice.Snapshot) []Group {
	var groups []Group
	for _, state := range []notice.State{notice.StateNew, notice.StateRead, notice.StateResolved} {
		found := snapshot.Of(state)
		if len(found) == 0 {
			continue
		}
		group := Group{State: state, Notices: found}
		switch state {
		case notice.StateNew:
			group.Title = text("noticesGroupNew", "count", len(found))
		case notice.StateRead:
			group.Title, group.Note = text("noticesGroupRead", "count", len(found)), text("noticesNoteRead")
		case notice.StateResolved:
			group.Title = text("noticesGroupResolved", "count", len(found))
			group.Note = text("noticesNoteResolved", "days", int(notice.KeepResolved/(24*time.Hour)))
		}
		groups = append(groups, group)
	}
	return groups
}

// Title says in a few words what a notice is about: the versions that a project misses, the SDKs of the system that vfox
// could manage, or what a finding of vfox is.
func Title(text Text, n notice.Notice) string {
	switch n.Kind {
	case notice.KindProject:
		return text("overviewMissing", "name", n.Name, "count", len(n.Missing))
	case notice.KindSystem:
		return text("systemOverview", "count", n.Found)
	case notice.KindMissing:
		return text("noticeMissingTitle", "count", len(n.Missing))
	case notice.KindFinding:
		if n.Finding != nil {
			return FindingTitle(text, n.Finding.DoctorFinding)
		}
	}
	return n.ID
}

// Detail is the line under the title of a notice: the versions that a project misses, which it names the first of, how bad
// a finding is, and none for the SDKs of the system. The global versions that are not installed have two lines: which they
// are, and what that means.
func Detail(text Text, n notice.Notice) string {
	switch n.Kind {
	case notice.KindProject:
		return MissingSummary(text, n.Missing)
	case notice.KindMissing:
		return MissingSummary(text, n.Missing) + "\n" + text("noticeMissingBody")
	case notice.KindFinding:
		return SeverityLabel(text, n.Severity)
	}
	return ""
}

// MissingSummary names the first of the versions that a project misses, in the language of the interface, and counts the
// rest: `nodejs 22, maven 3.9.16 +2`.
func MissingSummary(text Text, missing []notice.Missing) string {
	versions := make([]string, len(missing))
	for i, version := range missing {
		versions[i] = version.Sdk + " " + version.Required
	}
	named, more := core.Summarize(versions, missingNamed)
	summary := strings.Join(named, text("listSeparator"))
	if more > 0 {
		summary += " +" + strconv.Itoa(more)
	}
	return summary
}

// FindingSubject is what a finding is about: `<plugin>@<version>`, the plugin, or the name of the check where it is about
// none.
func FindingSubject(finding vfox.DoctorFinding) string {
	switch {
	case finding.Sdk == "":
		return finding.ID
	case finding.Version == "":
		return finding.Sdk
	}
	return finding.Sdk + "@" + finding.Version
}

// findingTitles are the messages that say what a finding is, by the check that found it.
var findingTitles = map[string]string{
	vfox.FindingDrift: "findingTitleDrift", vfox.FindingNoReceipt: "findingTitleNoReceipt",
	vfox.FindingFingerprintFailed: "findingTitleFingerprint", vfox.FindingLinkDangling: "findingTitleDangling",
	vfox.FindingPayloadEmpty: "findingTitleEmpty", vfox.FindingEnvKeysFailed: "findingTitleEnvKeys",
	vfox.FindingInstallInterrupted: "findingTitleInterrupted", vfox.FindingPluginMissing: "findingTitlePluginMissing",
	vfox.FindingPluginIncompatible: "findingTitleIncompatible", vfox.FindingAliasDangling: "findingTitleAlias",
	vfox.FindingPathShadowed: "findingTitleShadowed", vfox.FindingPathUnusable: "findingTitleUnusable",
}

// FindingTitle says in a few words what a finding is, in the language of the interface; the message of vfox is in its
// details. A check that the interface has no words for is told by the message of vfox, and by its name where it has none.
func FindingTitle(text Text, finding vfox.DoctorFinding) string {
	key := findingTitles[finding.ID]
	switch {
	case key != "" && (finding.Sdk != "" || finding.ID == vfox.FindingPathUnusable):
		return text(key, "name", FindingSubject(finding))
	case finding.Message != "":
		return finding.Message
	}
	return finding.ID
}

// SeverityLabel says how bad a finding is, as vfox ranks it.
func SeverityLabel(text Text, severity string) string {
	switch severity {
	case notice.SeverityError:
		return text("findingSeverityError")
	case notice.SeverityWarning:
		return text("findingSeverityWarning")
	case notice.SeverityNotice:
		return text("findingSeverityNotice")
	}
	return severity
}

// Ago says how long before now t was: just now, in minutes, in hours or in days, as the messages noticesAgo… do. A time
// that is not before now (a clock that was set back) is just now.
func Ago(text Text, now, t time.Time) string {
	elapsed := now.Sub(t)
	switch {
	case elapsed < time.Minute:
		return text("noticesAgoNow")
	case elapsed < time.Hour:
		return text("noticesAgoMinutes", "count", int(elapsed/time.Minute))
	case elapsed < 24*time.Hour:
		return text("noticesAgoHours", "count", int(elapsed/time.Hour))
	}
	return text("noticesAgoDays", "count", int(elapsed/(24*time.Hour)))
}

// When is the line of a notice about its time, in the page of the notices: since when it is new, when it was read, or when
// it was resolved.
func When(text Text, now time.Time, n notice.Notice) string {
	switch n.State {
	case notice.StateRead:
		return text("noticesReadAt", "when", Ago(text, now, n.Read))
	case notice.StateResolved:
		return text("noticesResolvedAt", "when", Ago(text, now, n.Resolved))
	}
	return text("noticesSeen", "when", Ago(text, now, n.First))
}

// Marked is what the snack bar says after count notices were marked as read, or made new again: it comes with Undo, which
// marks them the other way, and never with a question first.
func Marked(text Text, read bool, count int) string {
	if read {
		return text("noticesMarkedRead", "count", count)
	}
	return text("noticesMarkedUnread", "count", count)
}

// MarkName is the name of the button that marks a notice as read, or new again, for assistive technology: it says which
// notice.
func MarkName(text Text, read bool, n notice.Notice) string {
	about := n.Name
	if about == "" {
		about = Title(text, n)
	}
	if read {
		return text("noticesMarkReadNamed", "name", about)
	}
	return text("noticesMarkUnreadNamed", "name", about)
}

// maxBadge is the largest count that a badge writes out.
const maxBadge = 99

// BadgeCount is the count that the badge of the overview shows: how many notices are new, up to maxBadge.
func BadgeCount(snapshot notice.Snapshot) int { return min(snapshot.Unread, maxBadge) }
