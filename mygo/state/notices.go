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

// What needs the person in an environment, and what became of it (docs/en/dev/ui-spec.md#notices): the projects that miss
// versions, the SDKs of the system that vfox could link, and the findings of the health check of vfox. It is decided here,
// once, from what the models of the environment have read, and every interface draws it: the desktop from this model, and
// the other devices from the route /api/notices (docs/en/dev/remote-protocol.md#notices).

package state

import (
	"log"
	"sync"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core/notice"
)

// noticeSettle is how long the notices wait for the sources to stop telling of changes before they read them again, so that
// a burst of changes, as the end of a task makes (the projects, the health check and the SDKs of the system load again),
// is one reading.
const noticeSettle = 100 * time.Millisecond

// noticeSave is how long a change waits before it is written, so that the marks of a person who reads many notices at once
// are one write.
const noticeSave = time.Second

// Notices keeps the notices of an environment. Its listeners are told when what Snapshot answers changes.
//
// It reads nothing of its own: the sources are what the pages of the environment load (the projects, the SDKs of the
// system and the health of vfox), and it takes what they say as they say it. A source that has not said, as a health check
// that is read again, leaves what it said before as it is; once it says that it finds nothing, the notices that it listed
// are resolved.
type Notices struct {
	Notifier
	model *EnvModel
	store notice.Store
	clock func() time.Time

	mu       sync.Mutex
	journal  *notice.Journal
	queued   bool
	disposed bool
	// dirty says that what the store keeps is not what the journal holds, and save is the timer of its writing.
	dirty bool
	save  *time.Timer
	// writing orders the writes, so that the latest content is the one that stays.
	writing sync.Mutex
	// refreshing has one reading of the sources at a time be put into the journal, so that what an earlier one read is
	// not put over what a later one read.
	refreshing sync.Mutex
	stops      []Unsubscribe
}

// newNotices makes the notices of the environment of model, from what the workspace kept of them.
func newNotices(model *EnvModel) *Notices {
	w := model.workspace
	n := &Notices{model: model, store: w.options.NoticesStore, clock: w.options.Clock}
	if n.clock == nil {
		n.clock = time.Now
	}
	var kept []notice.Entry
	if n.store != nil {
		kept = n.store.Load(model.id)
	}
	n.journal = notice.NewJournal(kept)
	return n
}

// follow has the notices read their sources again as these tell of a change.
func (n *Notices) follow() {
	m := n.model
	for _, source := range []Listenable{m.Projects, m.System, m.Doctor, m.Vfox, m.Installed} {
		n.stops = append(n.stops, source.AddListener(n.request))
	}
}

// request has the sources read again, once, a moment later.
func (n *Notices) request() {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.disposed || n.queued {
		return
	}
	n.queued = true
	time.AfterFunc(noticeSettle, func() {
		n.mu.Lock()
		n.queued = false
		n.mu.Unlock()
		n.Refresh()
	})
}

// Snapshot is the notices as they stand: what needs attention first, new and then read, and what does not any more.
func (n *Notices) Snapshot() notice.Snapshot {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.journal.Snapshot()
}

// Refresh reads the sources again now, which it does as they tell of a change.
func (n *Notices) Refresh() {
	if n.observe().Shown {
		n.NotifyListeners()
	}
}

// observe puts what the sources say now into the journal.
func (n *Notices) observe() notice.Changes {
	n.refreshing.Lock()
	defer n.refreshing.Unlock()
	items, unknown, ignored := n.sources()
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.disposed {
		return notice.Changes{}
	}
	changes := n.journal.Observe(n.now(), items, unknown)
	if n.journal.Forget(ignored) {
		changes.Shown, changes.Stored = true, true
	}
	n.keepLocked(changes.Stored)
	return changes
}

// now is the time of the clock of the notices in UTC, which the protocol gives them in.
func (n *Notices) now() time.Time { return n.clock().UTC() }

// sources reads what the models of the environment say now: the notices that they list, and which of those that were kept
// belong to a source that has not said yet, and the IDs of the findings that are ignored.
func (n *Notices) sources() (items []notice.Item, unknown func(notice.Entry) bool, ignored map[string]bool) {
	m := n.model
	availability := m.Vfox.Availability()
	if !availability.Usable() {
		// What vfox cannot be asked is not known: the notices that were kept are not resolved, nor shown.
		return nil, func(notice.Entry) bool { return true }, nil
	}
	unsettledProjects := map[string]bool{}
	for _, ref := range m.Projects.List() {
		status := m.Projects.Status(ref.Path)
		project, has := status.Value()
		if !has || status.IsLoading() || status.Error() != nil {
			unsettledProjects[ref.Path] = true
			continue
		}
		var missing []notice.Missing
		for _, tool := range project.Tools {
			if tool.Missing() {
				missing = append(missing, notice.Missing{Sdk: tool.Sdk, Required: tool.Required})
			}
		}
		if len(missing) > 0 {
			items = append(items, notice.ProjectItem(ref.Path, ref.Name(), missing))
		}
	}
	installed, listed := m.Installed.Value()
	installedSettled := listed && !m.Installed.IsLoading() && m.Installed.Error() == nil
	var missing []notice.Missing
	for _, sdk := range installed {
		if sdk.Missing != "" {
			missing = append(missing, notice.Missing{Sdk: sdk.Name, Required: sdk.Missing})
		}
	}
	if installedSettled && len(missing) > 0 {
		items = append(items, notice.MissingItem(missing))
	}
	system := m.System.Snapshot()
	report, has := m.Health()
	// What is asked of the vfox that is ready alone: the SDKs of the system and the health are not looked at otherwise.
	// vfox may have stopped being ready since it was asked, which empties what is answered: that is no answer.
	ready := availability == VfoxReady && m.Vfox.Availability() == VfoxReady
	systemSettled := ready && !system.Scanning && !system.Wanted && system.Err == nil
	if systemSettled && system.Known > 0 {
		items = append(items, notice.SystemItem(system.Known))
	}
	doctorSettled := ready && has && !m.Doctor.IsLoading() && m.Doctor.Error() == nil
	if doctorSettled {
		for _, finding := range report.Attention() {
			items = append(items, notice.FindingItem(finding))
		}
		ignored = map[string]bool{}
		for _, finding := range report.Findings {
			if finding.Ignored {
				ignored[notice.FindingItem(finding).ID] = true
			}
		}
	}
	return items, func(e notice.Entry) bool {
		switch e.Kind {
		case notice.KindProject:
			return unsettledProjects[e.Path]
		case notice.KindSystem:
			// Where a look failed that none before said anything of, it is not known that there is nothing, unless
			// the notice is listed: what it counted was found in this run. The journal is held as this is asked.
			return !systemSettled || system.Unsure && !n.journal.Listed(e.ID)
		case notice.KindFinding:
			return !doctorSettled
		case notice.KindMissing:
			return !installedSettled
		}
		return false
	}, ignored
}

// Read marks the notices of ids that are new as read, and returns the IDs of those that it marked: what Unread takes to put
// them back.
func (n *Notices) Read(ids ...string) []string {
	return n.mark(func(j *notice.Journal, now time.Time) []string { return j.Read(now, ids...) })
}

// ReadAll marks every notice that is new as read, and returns the IDs of those that it marked.
func (n *Notices) ReadAll() []string {
	return n.mark(func(j *notice.Journal, now time.Time) []string { return j.ReadAll(now) })
}

// Unread makes the notices of ids that were read new again, and returns the IDs of those that it changed.
func (n *Notices) Unread(ids ...string) []string {
	return n.mark(func(j *notice.Journal, _ time.Time) []string { return j.Unread(ids...) })
}

// mark changes the journal and tells of it where it changed.
func (n *Notices) mark(change func(*notice.Journal, time.Time) []string) []string {
	n.mu.Lock()
	if n.disposed {
		n.mu.Unlock()
		return nil
	}
	changed := change(n.journal, n.now())
	n.keepLocked(len(changed) > 0)
	n.mu.Unlock()
	if len(changed) > 0 {
		n.NotifyListeners()
	}
	return changed
}

// keepLocked has what the journal holds written soon, where it changed.
func (n *Notices) keepLocked(stored bool) {
	if !stored || n.store == nil {
		return
	}
	n.dirty = true
	if n.save == nil {
		n.save = time.AfterFunc(noticeSave, n.write)
		return
	}
	n.save.Reset(noticeSave)
}

// flush writes at once what waits to be written.
func (n *Notices) flush() {
	n.mu.Lock()
	if n.save != nil {
		n.save.Stop()
	}
	n.mu.Unlock()
	if n.store != nil {
		n.write()
	}
}

// write has the store keep what the journal holds.
func (n *Notices) write() {
	n.writing.Lock()
	defer n.writing.Unlock()
	n.mu.Lock()
	if !n.dirty {
		n.mu.Unlock()
		return
	}
	n.dirty = false
	entries := n.journal.Entries()
	n.mu.Unlock()
	if err := n.store.Save(n.model.id, entries); err != nil {
		// What the person marked is not lost for this run; it is marked again after a restart.
		log.Printf("vfox-plus: the notices of %q could not be kept: %v", n.model.id, err)
	}
}

// dispose stops following the sources and keeps what is not kept yet.
func (n *Notices) dispose() {
	n.mu.Lock()
	n.disposed = true
	if n.save != nil {
		n.save.Stop()
	}
	n.mu.Unlock()
	for _, stop := range n.stops {
		stop()
	}
	n.stops = nil
	if n.store != nil {
		n.write()
	}
	n.Dispose()
}
