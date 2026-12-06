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

package runtask

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// censusEntry is a job of the census of the screens in .github/census-matrix.json.
type censusEntry struct {
	OS    string `json:"os"`
	Group string `json:"group"`
	Run   string `json:"run"`
	Fonts string `json:"fonts"`
}

// readCensusMatrix reads the two sets of jobs that the census of mygo.yml takes: the full one, which a push to main, the nightly
// run and a run started by hand take, and the reduced one, which a pull request that changes the screens of the desktop takes.
func readCensusMatrix(t *testing.T) (full, reduced []censusEntry) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repositoryRoot, ".github", "census-matrix.json"))
	if err != nil {
		t.Fatal(err)
	}
	var sets map[string]struct {
		Include []censusEntry `json:"include"`
	}
	if err := json.Unmarshal(data, &sets); err != nil {
		t.Fatal(err)
	}
	if len(sets) != 2 {
		t.Fatalf("census-matrix.json has the sets %v, want full and reduced", slices.Sorted(maps.Keys(sets)))
	}
	return sets["full"].Include, sets["reduced"].Include
}

// The groups of the census are the same in the workflow and in the sandbox: a job of the matrix runs the tests of its group, as
// the sandbox does (censusTests), except that the census of macOS on Intel takes the text made wider in a job of its own,
// because the screens of the others take it with them. The full set has every group on every machine, and a group that a machine
// runs in two jobs is taken once.
func TestTheCensusMatrixHasTheGroupsOfTheSandbox(t *testing.T) {
	full, _ := readCensusMatrix(t)
	machines := map[string][]string{}
	for _, entry := range full {
		switch {
		case entry.OS == "macos-15-intel" && entry.Group == "wider":
			if entry.Run != "TestTheScreensAreWithinTheBudgetsInATextThatIsWider" {
				t.Errorf("%s, %s runs %q", entry.OS, entry.Group, entry.Run)
			}
		case entry.OS == "macos-15-intel" && entry.Group == "census":
			if entry.Run != "TestTheScreensAreWithinTheBudgets$|TestTheScreensAreWithinTheBudgetsInTheFontsThatTheSystemChooses" {
				t.Errorf("%s, %s runs %q", entry.OS, entry.Group, entry.Run)
			}
		default:
			if want, ok := censusTests[entry.Group]; !ok || entry.Run != want {
				t.Errorf("%s, %s runs %q, but the sandbox runs %q (a group that it has: %v)", entry.OS, entry.Group, entry.Run, want, ok)
			}
		}
		machines[entry.OS] = append(machines[entry.OS], entry.Group)
	}
	for machine, taken := range machines {
		for _, group := range CensusGroups {
			if !slices.Contains(taken, group) {
				t.Errorf("%s does not take the group %s in the full census", machine, group)
			}
		}
		for group, count := range counts(taken) {
			if count != 1 {
				t.Errorf("%s takes the group %s %d times", machine, group, count)
			}
		}
	}
}

// What a pull request takes is part of what the full census takes: the same job, with the same tests and fonts, and every platform
// of the reduced set is one of the three families of text engines (Pango, DirectWrite, Core Text).
func TestTheReducedCensusIsPartOfTheFullOne(t *testing.T) {
	full, reduced := readCensusMatrix(t)
	if len(reduced) == 0 {
		t.Fatal("the reduced census has no job")
	}
	for _, entry := range reduced {
		if !slices.Contains(full, entry) {
			t.Errorf("%+v is in the reduced census and not in the full one", entry)
		}
	}
	systems := map[string]bool{}
	for _, entry := range reduced {
		switch {
		case entry.OS == "ubuntu-26.04":
			systems["linux"] = true
		case len(entry.OS) >= 7 && entry.OS[:7] == "windows":
			systems["windows"] = true
		case len(entry.OS) >= 5 && entry.OS[:5] == "macos":
			systems["macos"] = true
		}
	}
	for _, system := range []string{"linux", "windows", "macos"} {
		if !systems[system] {
			t.Errorf("the reduced census does not take %s, whose text engine is not that of the others", system)
		}
	}
}

func counts(values []string) map[string]int {
	counted := map[string]int{}
	for _, value := range values {
		counted[value]++
	}
	return counted
}
