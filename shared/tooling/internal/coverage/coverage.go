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

// Package coverage reports what the unit tests cover, by area, from a
// coverage profile, and fails when an area that it gates is covered less than its
// minimum, or has no statements in the profile at all: nothing was measured, which
// is no reason to pass. The gates are core and state together, which have no user
// interface, at the minimum that the command line gives; the user interface, which
// the tests of its components and pages cover, at 75%; and the code that other
// devices reach and that most changes are in, pair at 80%, gateway at 85% and
// phone at 85%. The end-to-end scenarios do not count here.
//
// It replaces mygo/tools/coverage.sh.
package coverage

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/tools/cover"
)

// The minimum percent of the statements of an area that the tests must cover. The
// user interface is held to what its tests of components and pages bring it to,
// about 90%, and pair, gateway and phone to a little below what the tests cover of
// them (88%, 96% and 92% when they were first gated), so that a change that leaves
// its code to chance fails and one that adds a little does not.
const (
	uiMinimum      = 75
	pairMinimum    = 80
	gatewayMinimum = 85
	phoneMinimum   = 85
)

// areaStats counts the statements of one area and how many the tests cover.
type areaStats struct {
	statements int
	covered    int
}

// directories maps the directory of a package to the area of its files. A file of
// another directory is in "other", which no gate looks at.
var directories = []struct{ area, directory string }{
	{"core", "/mygo/core/"},
	{"state", "/mygo/state/"},
	{"ui", "/mygo/ui/"},
	{"pair", "/mygo/pair/"},
	{"gateway", "/mygo/gateway/"},
	{"phone", "/mygo/phone/"},
}

// classify maps a file from a coverage profile to its area, like the awk
// script of coverage.sh does.
func classify(file string) string {
	for _, d := range directories {
		if strings.Contains(file, d.directory) {
			return d.area
		}
	}
	return "other"
}

// directoryOf is the directory that the files of an area are in.
func directoryOf(area string) string {
	for _, d := range directories {
		if d.area == area {
			return d.directory
		}
	}
	return area
}

// summarize parses a coverage profile (with the parser of golang.org/x/tools,
// which merges the blocks that several packages report twice) and counts the
// statements and covered statements of every area.
func summarize(r io.Reader) (map[string]*areaStats, error) {
	profiles, err := cover.ParseProfilesFromReader(r)
	if err != nil {
		return nil, err
	}
	stats := map[string]*areaStats{}
	for _, profile := range profiles {
		area := classify(profile.FileName)
		s, ok := stats[area]
		if !ok {
			s = &areaStats{}
			stats[area] = s
		}
		for _, block := range profile.Blocks {
			s.statements += block.NumStmt
			if block.Count > 0 {
				s.covered += block.NumStmt
			}
		}
	}
	return stats, nil
}

// percent returns the covered percent of statements. An area with no statements
// has no percent, and the gates fail on it before they read this one.
func percent(covered, statements int) float64 {
	if statements == 0 {
		return 0
	}
	return float64(covered) / float64(statements) * 100
}

// areaOf returns the stats of an area, treating a missing area as empty.
func areaOf(stats map[string]*areaStats, area string) (covered, statements int) {
	if s, ok := stats[area]; ok {
		return s.covered, s.statements
	}
	return 0, 0
}

// gate is the minimum percent of the statements of the areas that it names together.
type gate struct {
	name  string
	areas []string
	// minimum is the percent, and minimumText how it is written.
	minimum     float64
	minimumText string
}

// gates returns the gates of a run: core and state together at the minimum of the command line, and the others at theirs.
func gates(minimum float64, minimumRaw string) []gate {
	fixed := func(area string, minimum int) gate {
		return gate{name: area, areas: []string{area}, minimum: float64(minimum), minimumText: strconv.Itoa(minimum)}
	}
	return []gate{
		{name: "core and state", areas: []string{"core", "state"}, minimum: minimum, minimumText: minimumRaw},
		fixed("ui", uiMinimum),
		fixed("pair", pairMinimum),
		fixed("gateway", gatewayMinimum),
		fixed("phone", phoneMinimum),
	}
}

// report prints one line per area, with the number of its statements, and one line per gate, and reports
// whether all the gates pass. A gate fails when one of its areas has no statements, and says where the files of it
// are looked for: a profile that holds none of them measured nothing of the area, as when its code was moved to
// another directory, and the area that is left must not make up for it.
func report(stats map[string]*areaStats, minimum float64, minimumRaw string, w io.Writer) bool {
	areas := make([]string, 0, len(stats))
	width := 7
	for area := range stats {
		areas = append(areas, area)
		width = max(width, len(area))
	}
	sort.Strings(areas)
	for _, area := range areas {
		s := stats[area]
		fmt.Fprintf(w, "%-*s %5.1f %% of %d statements\n", width, area, percent(s.covered, s.statements), s.statements)
	}
	ok := true
	for _, g := range gates(minimum, minimumRaw) {
		var covered, statements int
		var missing []string
		for _, area := range g.areas {
			c, n := areaOf(stats, area)
			covered, statements = covered+c, statements+n
			if n == 0 {
				missing = append(missing, directoryOf(area))
			}
		}
		if len(missing) > 0 {
			fmt.Fprintf(w, "%s: no statements in %s, so nothing was measured (minimum %s %%)\n", g.name, strings.Join(missing, " or "), g.minimumText)
			ok = false
			continue
		}
		got := percent(covered, statements)
		fmt.Fprintf(w, "%s: %.1f %% (minimum %s %%)\n", g.name, got, g.minimumText)
		if got < g.minimum {
			ok = false
		}
	}
	return ok
}

// Run reports the coverage of profile and fails when it is below the
// minimum, or when it holds nothing of an area that is gated. It accepts PROFILE
// [minimum percent of core and state], which defaults to 85.
func Run(args []string) error {
	if len(args) < 1 || len(args) > 2 {
		return fmt.Errorf("usage: coverage PROFILE [minimum]")
	}
	minimumRaw := "85"
	if len(args) == 2 {
		minimumRaw = args[1]
	}
	minimum, err := strconv.ParseFloat(minimumRaw, 64)
	if err != nil {
		return fmt.Errorf("invalid minimum %q", minimumRaw)
	}
	profile, err := os.Open(args[0])
	if err != nil {
		return err
	}
	defer profile.Close()
	stats, err := summarize(profile)
	if err != nil {
		return fmt.Errorf("%s: %w", args[0], err)
	}
	if !report(stats, minimum, minimumRaw, os.Stdout) {
		return fmt.Errorf("coverage below the minimum, or not measured")
	}
	return nil
}
