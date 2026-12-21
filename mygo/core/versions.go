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

// The order of versions: those of SDKs, which are not semver, and those of the
// releases of programs, vfox and vfox-plus.

package core

import (
	"cmp"
	"regexp"
	"strconv"
	"strings"
)

// versionPattern is a version in a text: three numbers at least, with dots
// between them, and what follows them up to a character that no version has.
var versionPattern = regexp.MustCompile(`\d+\.\d+\.\d+[0-9A-Za-z.+-]*`)

// FindVersion is the first version in text: three numbers at least, with dots
// between them, and what follows them up to a character that no version has,
// such as 21.0.5+11 in temurin-21.0.5+11, or 1.1.0 in `vfox version 1.1.0`. It is
// empty where text holds none.
func FindVersion(text string) string { return versionPattern.FindString(text) }

// bareVersion is a text that is a version of one or two numbers, such as 22 or 3.11, which installs name SDKs by.
var bareVersion = regexp.MustCompile(`^\s*v?(\d+(?:\.\d+)*)\s*$`)

// splitVersion is the numbers that the first version of text begins with, and
// what follows them: 1, 1 and 0, and -beta.1, for 1.1.0-beta.1. There are no
// numbers where text holds no version.
func splitVersion(text string) ([]int, string) {
	version := FindVersion(text)
	if version == "" {
		if match := bareVersion.FindStringSubmatch(text); match != nil {
			version = match[1]
		}
	}
	end := 0
	for end < len(version) && (version[end] >= '0' && version[end] <= '9' || version[end] == '.') {
		end++
	}
	var numbers []int
	for _, part := range strings.Split(version[:end], ".") {
		if part == "" {
			continue
		}
		number, err := strconv.Atoi(part)
		if err != nil {
			break
		}
		numbers = append(numbers, number)
	}
	return numbers, version[end:]
}

// CompareVersions orders a and b by the release that the first version of each
// names, number by number: 1.10.0 is newer than 1.2.0, and a number that one of
// them lacks counts as 0. What follows the numbers, such as -beta.1 or +11, does
// not order them, as SDKs give it meanings of their own (+11 is a build of Java,
// not a pre-release): ComparePrereleases orders it, for the releases of a program
// that marks its pre-releases so. A text that holds no version comes before every
// one that holds one. It returns -1, 0 or 1.
func CompareVersions(a, b string) int {
	x, _ := splitVersion(a)
	y, _ := splitVersion(b)
	switch {
	case len(x) == 0 && len(y) == 0:
		return 0
	case len(x) == 0:
		return -1
	case len(y) == 0:
		return 1
	}
	for i := 0; i < len(x) || i < len(y); i++ {
		var l, r int
		if i < len(x) {
			l = x[i]
		}
		if i < len(y) {
			r = y[i]
		}
		if c := cmp.Compare(l, r); c != 0 {
			return c
		}
	}
	return 0
}

// ComparePrereleases orders two versions that CompareVersions finds equal as
// semver orders a pre-release: one whose numbers something follows, such as
// 0.2.0-rc.1, before the same numbers alone, 0.2.0, and two that something
// follows by what follows, as text. It does not look at the numbers: use it after
// CompareVersions, cmp.Or(CompareVersions(a, b), ComparePrereleases(a, b)). It
// returns -1, 0 or 1.
func ComparePrereleases(a, b string) int {
	_, x := splitVersion(a)
	_, y := splitVersion(b)
	switch {
	case x == y:
		return 0
	case x == "":
		return 1
	case y == "":
		return -1
	}
	return comparePreIdentifiers(x, y)
}

// comparePreIdentifiers compares two pre-release texts the way semver does: dot-separated identifiers,
// numbers as numbers (so rc.10 follows rc.9), a number before text, and a longer list after one it starts with.
func comparePreIdentifiers(x, y string) int {
	xs, ys := strings.Split(x, "."), strings.Split(y, ".")
	for i := 0; i < len(xs) && i < len(ys); i++ {
		a, b := xs[i], ys[i]
		an, aNum := numeric(a)
		bn, bNum := numeric(b)
		var c int
		switch {
		case aNum && bNum:
			c = cmp.Compare(an, bn)
			if c == 0 {
				c = cmp.Compare(len(a), len(b)) // 01 and 1 are one number: the longer text goes last
			}
		case aNum:
			c = -1
		case bNum:
			c = 1
		default:
			c = strings.Compare(a, b)
		}
		if c != 0 {
			return c
		}
	}
	return cmp.Compare(len(xs), len(ys))
}

// numeric reports whether s is a number that a semver pre-release identifier may be, and its value
// when it fits in an int64; a longer one is ordered by its length, not its value.
func numeric(s string) (int64, bool) {
	if s == "" {
		return 0, false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, true
	}
	return n, true
}
