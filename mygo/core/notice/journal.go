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

package notice

import (
	"cmp"
	"reflect"
	"slices"
	"strconv"
	"time"
)

// How long the notices that stopped to need attention are kept, and the most notices that a journal keeps: the ones that
// need attention are never dropped.
const (
	KeepResolved = 30 * 24 * time.Hour
	MaxEntries   = 200
)

// Entry is a notice with what the journal keeps of it between runs.
type Entry struct {
	Notice
	// Facts are what the notice said when it was last seen, and ReadFacts what it said when it was marked as read.
	Facts     []string `json:"facts,omitempty"`
	ReadFacts []string `json:"readFacts,omitempty"`
}

// Changes say what an observation or a mark changed.
type Changes struct {
	// Shown says that what a snapshot gives changed, and Stored that what the journal keeps does: a notice that is seen
	// again after a run is no change of what is kept.
	Shown, Stored bool
}

// Journal keeps the notices of an environment: those that need attention, with whether the person marked them as read,
// and those that stopped to need it, for a while. It is not safe for use by several goroutines at once.
//
// What it was told in an earlier run is not shown until the sources of the notices say it again: a notice that it kept
// is checked by the first observation that has its source, so that a problem that was put right while the application was
// not running shows as resolved and not as one that needs attention.
type Journal struct {
	entries []*entry
	byID    map[string]*entry
}

// entry is an Entry as the journal has it.
type entry struct {
	Entry
	// present says that a source said that the notice needs attention in this run, and order where it listed it.
	present bool
	order   int
}

// NewJournal makes a journal of the entries that an earlier run kept.
func NewJournal(kept []Entry) *Journal {
	j := &Journal{byID: map[string]*entry{}}
	for _, e := range kept {
		if e.ID == "" || j.byID[e.ID] != nil {
			continue
		}
		one := &entry{Entry: e}
		j.entries = append(j.entries, one)
		j.byID[e.ID] = one
	}
	return j
}

// Entries are the entries to keep, the oldest first.
func (j *Journal) Entries() []Entry {
	kept := make([]Entry, len(j.entries))
	for i, e := range j.entries {
		kept[i] = e.Entry
		kept[i].State = ""
	}
	slices.SortStableFunc(kept, func(a, b Entry) int { return a.First.Compare(b.First) })
	return kept
}

// Observe tells the journal what needs attention now, from the sources that have said it, in the order in which they
// listed it: a notice that is new appears at now; one that stopped to need attention, and was not that long ago, appears
// again as a new occurrence; one that was marked as read and says something that it did not say then is new again; and one
// that is not in current is resolved at now, unless unknown says that the source that would have listed it has not said
// yet, such as a health check that is being read again. Those are left as they are.
func (j *Journal) Observe(now time.Time, current []Item, unknown func(Entry) bool) Changes {
	var changes Changes
	seen := make(map[string]bool, len(current))
	for i, item := range current {
		// Two that are alike are told apart by the order in which they were listed, so that neither takes the place of the other.
		for n, first := 2, item.ID; seen[item.ID]; n++ {
			item.ID = first + "#" + strconv.Itoa(n)
		}
		seen[item.ID] = true
		e := j.byID[item.ID]
		switch {
		case e == nil:
			e = &entry{Entry: Entry{Notice: item.Notice, Facts: item.Facts}}
			e.First = now
			j.entries = append(j.entries, e)
			j.byID[e.ID] = e
			changes.Shown, changes.Stored = true, true
		case !e.Resolved.IsZero():
			// It came back: what the person read before was another occurrence.
			e.Entry = Entry{Notice: item.Notice, Facts: item.Facts}
			e.First = now
			changes.Shown, changes.Stored = true, true
		default:
			if same := e.holds(item); !same {
				first, read := e.First, e.Read
				e.Notice, e.Facts = item.Notice, item.Facts
				e.First, e.Read = first, read
				changes.Shown, changes.Stored = true, true
			}
			if !e.Read.IsZero() && news(item.Facts, e.ReadFacts) {
				e.Read, e.ReadFacts = time.Time{}, nil
				changes.Shown, changes.Stored = true, true
			}
		}
		if !e.present {
			e.present = true
			changes.Shown = true
		}
		e.order = i
	}
	for _, e := range j.entries {
		if seen[e.ID] || !e.Resolved.IsZero() || unknown != nil && unknown(e.Entry) {
			continue
		}
		e.Resolved, e.present = now, false
		changes.Shown, changes.Stored = true, true
	}
	if j.trim(now) {
		changes.Shown, changes.Stored = true, true
	}
	return changes
}

// holds reports whether the notice that item is says what the entry says, as far as what the person sees goes.
func (e *entry) holds(item Item) bool {
	a, b := e.Notice, item.Notice
	return a.ID == b.ID && a.Kind == b.Kind && a.Severity == b.Severity && a.Path == b.Path && a.Name == b.Name &&
		a.Found == b.Found && slices.Equal(a.Missing, b.Missing) && reflect.DeepEqual(a.Finding, b.Finding) &&
		slices.Equal(e.Facts, item.Facts)
}

// news reports whether the notice that says now says something that it did not say when it was read.
func news(now, read []string) bool {
	return slices.ContainsFunc(now, func(fact string) bool { return !slices.Contains(read, fact) })
}

// trim drops the notices that stopped to need attention long ago, and the oldest of them while there are more than the
// journal keeps. It reports whether it dropped any.
func (j *Journal) trim(now time.Time) bool {
	dropped := false
	drop := func(e *entry) {
		delete(j.byID, e.ID)
		dropped = true
	}
	j.entries = slices.DeleteFunc(j.entries, func(e *entry) bool {
		if !e.Resolved.IsZero() && now.Sub(e.Resolved) > KeepResolved {
			drop(e)
			return true
		}
		return false
	})
	for len(j.entries) > MaxEntries {
		oldest := -1
		for i, e := range j.entries {
			if !e.Resolved.IsZero() && (oldest < 0 || e.Resolved.Before(j.entries[oldest].Resolved)) {
				oldest = i
			}
		}
		if oldest < 0 {
			break
		}
		drop(j.entries[oldest])
		j.entries = slices.Delete(j.entries, oldest, oldest+1)
	}
	return dropped
}

// Forget drops the notices of ids, such as those of findings that the person
// ignores: they are not resolved, since nothing was put right. It reports whether
// it dropped any.
func (j *Journal) Forget(ids map[string]bool) bool {
	before := len(j.entries)
	j.entries = slices.DeleteFunc(j.entries, func(e *entry) bool {
		if !ids[e.ID] {
			return false
		}
		delete(j.byID, e.ID)
		return true
	})
	return len(j.entries) != before
}

// Listed reports whether the notice of id is one that a source said in this run, and that still needs attention.
func (j *Journal) Listed(id string) bool {
	e := j.byID[id]
	return e != nil && e.present && e.Resolved.IsZero()
}

// Snapshot is the notices that the journal has been told of in this run, and that stopped to need attention in it or in an
// earlier one. A notice that it kept from an earlier run, and that no source has said yet, is not in it.
func (j *Journal) Snapshot() Snapshot {
	var needing, gone []*entry
	for _, e := range j.entries {
		switch {
		case !e.Resolved.IsZero():
			gone = append(gone, e)
		case e.present:
			needing = append(needing, e)
		}
	}
	slices.SortStableFunc(needing, func(a, b *entry) int {
		return cmp.Or(
			cmp.Compare(boolRank(!a.Read.IsZero()), boolRank(!b.Read.IsZero())),
			cmp.Compare(SeverityRank(a.Severity), SeverityRank(b.Severity)),
			cmp.Compare(a.order, b.order),
		)
	})
	slices.SortStableFunc(gone, func(a, b *entry) int {
		return cmp.Or(b.Resolved.Compare(a.Resolved), cmp.Compare(a.ID, b.ID))
	})
	snapshot := Snapshot{Notices: make([]Notice, 0, len(needing)+len(gone))}
	for _, e := range needing {
		n := e.Notice
		n.State = StateNew
		if !e.Read.IsZero() {
			n.State = StateRead
		} else {
			snapshot.Unread++
		}
		snapshot.Notices = append(snapshot.Notices, n)
	}
	for _, e := range gone {
		n := e.Notice
		n.State = StateResolved
		snapshot.Notices = append(snapshot.Notices, n)
	}
	return snapshot
}

func boolRank(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Read marks the notices of ids that need attention and are new as read at now, and remembers what each one said, so that
// it is news again only when it says something else. It returns the IDs of those that it marked, which are what Unread takes
// to put them back.
func (j *Journal) Read(now time.Time, ids ...string) []string {
	var marked []string
	for _, id := range ids {
		e := j.byID[id]
		if e == nil || !e.present || !e.Resolved.IsZero() || !e.Read.IsZero() {
			continue
		}
		e.Read, e.ReadFacts = now, slices.Clone(e.Facts)
		marked = append(marked, id)
	}
	return marked
}

// ReadAll marks every notice that is new as read, and returns the IDs of those that it marked.
func (j *Journal) ReadAll(now time.Time) []string {
	var ids []string
	for _, e := range j.entries {
		if e.present && e.Resolved.IsZero() && e.Read.IsZero() {
			ids = append(ids, e.ID)
		}
	}
	return j.Read(now, ids...)
}

// Unread makes the notices of ids that were marked as read and still need attention new again, and returns the IDs of those
// that it changed.
func (j *Journal) Unread(ids ...string) []string {
	var changed []string
	for _, id := range ids {
		e := j.byID[id]
		if e == nil || !e.present || !e.Resolved.IsZero() || e.Read.IsZero() {
			continue
		}
		e.Read, e.ReadFacts = time.Time{}, nil
		changed = append(changed, id)
	}
	return changed
}
