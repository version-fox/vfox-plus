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

package core_test

import (
	"cmp"
	"testing"

	core "github.com/version-fox/vfox-plus/mygo/core"
)

func TestFindVersion(t *testing.T) {
	for text, want := range map[string]string{
		"vfox version 1.1.0":     "1.1.0",
		"\x1b[1mv1.0.13\x1b[0m":  "1.0.13",
		"temurin-21.0.5+11":      "21.0.5+11",
		"1.1.0-beta.1 (current)": "1.1.0-beta.1",
		"21":                     "",
		"1.22":                   "",
		"":                       "",
	} {
		if got := core.FindVersion(text); got != want {
			t.Errorf("FindVersion(%q) = %q, want %q", text, got, want)
		}
	}
}

// The versions of SDKs are ordered by their numbers, and what follows the numbers does not order them.
func TestCompareVersions(t *testing.T) {
	for _, tc := range []struct {
		left, right string
		want        int
	}{
		{"1.1.0", "1.1.0", 0},
		{"1.10.0", "1.2.0", 1},
		{"1.0.13", "1.1.0", -1},
		{"1.1.0-beta.1", "1.1.0", 0},
		{"21.0.5+11", "21.0.5+9", 0},
		{"1.2.3", "1.2.3.4", -1},
		{"v0.2.0", "0.2.0", 0},
		{"temurin-21.0.5", "17.0.9", 1},
		{"", "1.1.0", -1},
		{"garbage", "1.1.0", -1},
		{"1.1.0", "garbage", 1},
		{"garbage", "", 0},
	} {
		if got := core.CompareVersions(tc.left, tc.right); got != tc.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", tc.left, tc.right, got, tc.want)
		}
	}
}

// The releases of a program that marks its pre-releases with what follows the numbers are ordered as semver orders
// them, by CompareVersions and then ComparePrereleases.
func TestComparePrereleasesAfterCompareVersions(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"0.2.0", "0.1.0", 1},
		{"v0.2.0", "0.2.0", 0},
		{"0.10.0", "0.2.0", 1},
		{"0.2.0-rc.1", "0.2.0", -1},
		{"0.2.0", "0.2.0-rc.1", 1},
		{"0.2.0-rc.1", "0.2.0-rc.2", -1},
		{"22", "18", 1},
		{"3.11", "3.9", 1},
		{"22", "22.0.0", 0},
		{"0.2.0-rc.10", "0.2.0-rc.9", 1},
		{"0.2.0-alpha", "0.2.0-1", 1},
		{"0.2.0-alpha", "0.2.0-alpha.1", -1},
		{"0.2.0-rc.1", "0.2.0-rc.1", 0},
		{"0.2.0-rc.1", "0.1.0", 1},
		{"0.1.0", "0.1.0", 0},
		{"nightly", "0.1.0", -1},
	} {
		if got := cmp.Or(core.CompareVersions(c.a, c.b), core.ComparePrereleases(c.a, c.b)); got != c.want {
			t.Errorf("the order of %q and %q is %d, want %d", c.a, c.b, got, c.want)
		}
	}
}
