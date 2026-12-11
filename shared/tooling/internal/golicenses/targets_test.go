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

package golicenses

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/go-licenses/v2/licenses"
)

// unlicenseText is the text of the Unlicense, which the classifier recognises as it is.
const unlicenseText = `This is free and unencumbered software released into the public domain.

Anyone is free to copy, modify, publish, use, compile, sell, or
distribute this software, either in source code form or as a compiled
binary, for any purpose, commercial or non-commercial, and by any
means.

In jurisdictions that recognize copyright laws, the author or authors
of this software dedicate any and all copyright interest in the
software to the public domain. We make this dedication for the benefit
of the public at large and to the detriment of our heirs and
successors. We intend this dedication to be an overt act of
relinquishment in perpetuity of all present and future rights to this
software under copyright law.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND,
EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF
MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT.
IN NO EVENT SHALL THE AUTHORS BE LIABLE FOR ANY CLAIM, DAMAGES OR
OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE,
ARISING FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR
OTHER DEALINGS IN THE SOFTWARE.

For more information, please refer to <https://unlicense.org>`

// gplNotice is what a COPYING file says that has the GPL in it, in short. The classifier recognises the GPL by its
// whole text of 35 KB, which a test does not carry, so the tests that need it say what the classifier finds in the
// file (see overridden).
const gplNotice = `This program is free software: you can redistribute it and/or modify
it under the terms of the GNU General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.`

// gplHeader is the whole notice that the GPL asks a file to have, which the classifier knows.
const gplHeader = gplNotice + `

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
GNU General Public License for more details.

You should have received a copy of the GNU General Public License
along with this program.  If not, see <https://www.gnu.org/licenses/>.`

var (
	realClassifierOnce sync.Once
	realClassifier     licenses.Classifier
	realClassifierErr  error
)

// theClassifier is the classifier of the gate, built once: it takes half a second.
func theClassifier(t *testing.T) licenses.Classifier {
	t.Helper()
	realClassifierOnce.Do(func() { realClassifier, realClassifierErr = newClassifier() })
	if realClassifierErr != nil {
		t.Fatal(realClassifierErr)
	}
	return realClassifier
}

// overridden is the classifier of go-licenses, except for the files that a test says what it finds in, by the end of
// their path: "gpl/LICENSE" is the file LICENSE of a directory gpl.
type overridden struct {
	licenses.Classifier
	names map[string][]string
}

func (o overridden) Identify(path string) ([]licenses.License, error) {
	slashed := filepath.ToSlash(path)
	for suffix, names := range o.names {
		if !strings.HasSuffix(slashed, "/"+suffix) {
			continue
		}
		var out []licenses.License
		for _, name := range names {
			out = append(out, licenses.License{Name: name, Type: licenses.LicenseType(name)})
		}
		return out, nil
	}
	return o.Classifier.Identify(path)
}

// Notices are those of the file, but for the files that a test says what it finds in, which have no real text.
func (o overridden) Notices(path string) ([]string, error) {
	slashed := filepath.ToSlash(path)
	for suffix := range o.names {
		if strings.HasSuffix(slashed, "/"+suffix) {
			return nil, nil
		}
	}
	return o.Classifier.(noticeReader).Notices(path)
}

// withClassifier makes the gate use the classifier of go-licenses, and say what it finds in the files of names, which
// a test has no real text of.
func withClassifier(t *testing.T, names map[string][]string) {
	t.Helper()
	withStub(t, overridden{Classifier: theClassifier(t), names: names})
}

// withAllowed sets the modules that may have a license that cannot be shipped, until the end of the test.
func withAllowed(t *testing.T, modules map[string]string) {
	t.Helper()
	old := allowed
	allowed = modules
	t.Cleanup(func() { allowed = old })
}

// withShippable takes names off the licenses that may be shipped, until the end of the test.
func withShippable(t *testing.T, names ...string) {
	t.Helper()
	old := shippable
	shippable = maps.Clone(old)
	for _, name := range names {
		delete(shippable, name)
	}
	t.Cleanup(func() { shippable = old })
}

// files are the files of a module, by path.
type files map[string]string

// goFile is a Go file of a package that imports others.
func goFile(pkg string, imports ...string) string {
	var out strings.Builder
	fmt.Fprintf(&out, "package %s\n", pkg)
	for _, path := range imports {
		fmt.Fprintf(&out, "\nimport _ %q\n", path)
	}
	return out.String()
}

// mainFile is the file of a main package that imports others.
func mainFile(imports ...string) string {
	return goFile("main", imports...) + "\nfunc main() {}\n"
}

// put writes the files of a module into dir.
func put(t *testing.T, dir string, tree files) {
	t.Helper()
	for name, text := range tree {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o666); err != nil {
			t.Fatal(err)
		}
	}
}

// workspace makes a main module, example.com/main, and the modules that it imports, each in a directory of a
// temporary one, and returns the directory of the main module. The main module requires the others and replaces each
// with its directory, so that go list needs no network.
func workspace(t *testing.T, main files, dependencies map[string]files) string {
	t.Helper()
	for name, value := range map[string]string{"GOFLAGS": "", "GOWORK": "off", "GOPROXY": "off"} {
		t.Setenv(name, value)
	}
	root := t.TempDir()
	goMod := "module example.com/main\n\ngo 1.21\n"
	for _, name := range slices.Sorted(maps.Keys(dependencies)) {
		put(t, filepath.Join(root, name), dependencies[name])
		put(t, filepath.Join(root, name), files{"go.mod": fmt.Sprintf("module example.com/%s\n\ngo 1.21\n", name)})
		goMod += fmt.Sprintf("\nrequire example.com/%[1]s v0.0.0\n\nreplace example.com/%[1]s => ../%[1]s\n", name)
	}
	dir := filepath.Join(root, "main")
	put(t, dir, main)
	put(t, dir, files{"go.mod": goMod})
	return dir
}

// under is a module of the license text that has one package, which is the module itself.
func under(name, license string) files {
	return files{"LICENSE": license, name + ".go": goFile(name)}
}

// check lists the modules that the targets of the main module in dir compile in and classifies them, as Run does,
// and returns the sections of the file that it would write, and the problems that fail it.
func check(t *testing.T, dir string, targets ...string) (sections, problems []string) {
	t.Helper()
	var parsed []Target
	for _, spec := range targets {
		target, err := ParseTarget(spec)
		if err != nil {
			t.Fatal(err)
		}
		parsed = append(parsed, target)
	}
	entries, err := collectEntries(dir, "", parsed)
	if err != nil {
		t.Fatal(err)
	}
	sections, problems, err = renderSections(entries)
	if err != nil {
		t.Fatal(err)
	}
	return sections, problems
}

func TestParseTarget(t *testing.T) {
	for spec, want := range map[string]Target{
		"linux/amd64":           {Package: ".", GOOS: "linux", GOARCH: "amd64"},
		"windows/arm64":         {Package: ".", GOOS: "windows", GOARCH: "arm64"},
		"./phone:android/arm64": {Package: "./phone", GOOS: "android", GOARCH: "arm64"},
	} {
		got, err := ParseTarget(spec)
		if err != nil || got != want {
			t.Errorf("ParseTarget(%q) = %+v, %v; want %+v", spec, got, err, want)
		}
		if got.String() != spec {
			t.Errorf("String of %q = %q, want it back", spec, got.String())
		}
	}
	for _, spec := range []string{"", "linux", "linux/", "/amd64", ":linux/amd64", "./phone:", "linux/amd64/v2", "./phone:android"} {
		if got, err := ParseTarget(spec); err == nil {
			t.Errorf("ParseTarget(%q) = %+v, want an error", spec, got)
		}
	}
}

// The modules that only the Windows build or the phone app compile in are listed, and listed once. Before, the gate
// listed what the build for the host compiles in, and the licenses of the others were in no notice.
func TestTheModulesOfEveryTargetAreListed(t *testing.T) {
	withClassifier(t, nil)
	dir := workspace(t, files{
		"main.go":           mainFile("example.com/common"),
		"only_windows.go":   goFile("main", "example.com/onwindows"),
		"phone/main.go":     mainFile("example.com/common", "example.com/onphone"),
		"only_android.go":   goFile("main", "example.com/notinthephone"),
		"phone/only_ios.go": goFile("main", "example.com/notinthephone"),
	}, map[string]files{
		"common":        under("common", mitText),
		"onwindows":     under("onwindows", mitText),
		"onphone":       under("onphone", mitText),
		"notinthephone": under("notinthephone", mitText),
	})
	targets := []string{"linux/amd64", "windows/arm64", "./phone:android/amd64"}
	sections, problems := check(t, dir, targets...)
	if len(problems) != 0 {
		t.Fatalf("problems = %q", problems)
	}
	text := strings.Join(sections, "\n")
	for _, title := range []string{"example.com/common@v0.0.0 (MIT)", "example.com/onwindows@v0.0.0 (MIT)", "example.com/onphone@v0.0.0 (MIT)"} {
		if n := strings.Count(text, title); n != 1 {
			t.Errorf("%q is in the notices %d times, want once", title, n)
		}
	}
	if strings.Contains(text, "notinthephone") {
		t.Error("a module that no target compiles in is in the notices")
	}

	// What the gate saw before: the build for the platform of the host.
	sections, _ = check(t, dir, "linux/amd64")
	text = strings.Join(sections, "\n")
	if !strings.Contains(text, "example.com/common@") || strings.Contains(text, "onwindows") || strings.Contains(text, "onphone") {
		t.Errorf("the notices of the Linux build list the modules of the other builds, or miss its own:\n%s", text)
	}
}

// A module that a build other than the host's reaches is refused when it cannot be shipped, and the problem says which build
// it is, so that the person who reads it knows where to look.
func TestAModuleThatOnlyOneBuildReachesIsRefused(t *testing.T) {
	withClassifier(t, map[string][]string{"onwindows/LICENSE": {"GPL-3.0"}, "onphone/LICENSE": {"GPL-3.0"}})
	dir := workspace(t, files{
		"main.go":         mainFile("example.com/common"),
		"only_windows.go": goFile("main", "example.com/onwindows"),
		"phone/main.go":   mainFile("example.com/onphone"),
	}, map[string]files{
		"common":    under("common", mitText),
		"onwindows": under("onwindows", gplNotice),
		"onphone":   under("onphone", gplNotice),
	})
	targets := []string{"linux/amd64", "windows/amd64", "windows/arm64", "./phone:android/arm64"}

	_, problems := check(t, dir, targets...)
	if len(problems) != 2 {
		t.Fatalf("problems = %q, want the two modules", problems)
	}
	for _, want := range []string{
		"example.com/onwindows@v0.0.0 (only in windows/amd64, windows/arm64): no license file with a license compatible with the Apache License 2.0: LICENSE is GPL-3.0",
		"example.com/onphone@v0.0.0 (only in ./phone:android/arm64): no license file with a license compatible with the Apache License 2.0: LICENSE is GPL-3.0",
	} {
		if !slices.Contains(problems, want) {
			t.Errorf("problems = %q, want %q", problems, want)
		}
	}

	// The build for the host alone passes, which is why the gate has to look at the others.
	if _, problems := check(t, dir, "linux/amd64"); len(problems) != 0 {
		t.Errorf("the Linux build has problems: %q", problems)
	}
}

// The license files of a module are all read, and each of them has to be one that can be shipped: the cases of the
// audit of b0a52d9, a GPL file beside an MIT one, and a GPL file of an imported package below the root of the module.
func TestALicenseFileThatCannotBeShippedFailsTheModule(t *testing.T) {
	gpl := []string{"GPL-3.0"}
	for name, c := range map[string]struct {
		dependency files
		imports    string
		gplFiles   map[string][]string
		want       []string
	}{
		"a GPL file only": {
			dependency: under("gpl", gplNotice),
			imports:    "example.com/gpl",
			gplFiles:   map[string][]string{"gpl/LICENSE": gpl},
			want:       []string{"example.com/gpl@v0.0.0: no license file with a license compatible with the Apache License 2.0: LICENSE is GPL-3.0"},
		},
		"a GPL file beside an MIT one in the root": {
			dependency: files{"LICENSE": mitText, "COPYING": gplNotice, "mixed.go": goFile("mixed")},
			imports:    "example.com/mixed",
			gplFiles:   map[string][]string{"mixed/COPYING": gpl},
			want:       []string{"example.com/mixed@v0.0.0: " + refusedFile + ": COPYING is GPL-3.0"},
		},
		"a GPL file in an imported package": {
			dependency: files{"LICENSE": mitText, "gplpart/LICENSE": gplNotice, "gplpart/gplpart.go": goFile("gplpart"), "partial.go": goFile("partial")},
			imports:    "example.com/partial/gplpart",
			gplFiles:   map[string][]string{"partial/gplpart/LICENSE": gpl},
			want:       []string{"example.com/partial@v0.0.0: " + refusedFile + ": gplpart/LICENSE is GPL-3.0"},
		},
		"a package that is not imported": {
			dependency: files{"LICENSE": mitText, "other/LICENSE": gplNotice, "other/other.go": goFile("other"), "unimported.go": goFile("unimported")},
			imports:    "example.com/unimported",
			gplFiles:   map[string][]string{"unimported/other/LICENSE": gpl},
		},
	} {
		t.Run(name, func(t *testing.T) {
			module := moduleOf(c.imports)
			withClassifier(t, c.gplFiles)
			dir := workspace(t, files{"main.go": mainFile(c.imports)}, map[string]files{module: c.dependency})
			_, problems := check(t, dir, "linux/amd64")
			if !slices.Equal(problems, c.want) {
				t.Errorf("problems = %q\nwant %q", problems, c.want)
			}
		})
	}
}

// A license file in which the classifier recognises no license fails the module. A GPL notice, which says that the code is under
// the GPL without the text of it, and an SPDX identifier are no license to the classifier, which recognises the GPL by its whole
// text: they were taken for nothing, and the module passed under the MIT license of the file beside them. The real classifier
// reads every file here, as a stand-in that said what it found in the notice hid this.
func TestALicenseFileInWhichNoLicenseIsRecognisedFailsTheModule(t *testing.T) {
	withClassifier(t, nil)
	const (
		spdx         = "SPDX-License-Identifier: GPL-3.0-only\n"
		unrecognised = " holds no license that the classifier recognises"
	)
	for name, c := range map[string]struct {
		dependency files
		imports    string
		want       []string
	}{
		"a GPL notice beside an MIT license": {
			dependency: files{"LICENSE": mitText, "COPYING": gplNotice, "mixed.go": goFile("mixed")},
			imports:    "example.com/mixed",
			want:       []string{"example.com/mixed@v0.0.0: " + refusedFile + ": COPYING is GPL"},
		},
		"an SPDX identifier beside an MIT license": {
			dependency: files{"LICENSE": mitText, "LICENSE-GPL": spdx, "tagged.go": goFile("tagged")},
			imports:    "example.com/tagged",
			want:       []string{"example.com/tagged@v0.0.0: " + refusedFile + ": LICENSE-GPL is GPL-3.0-only"},
		},
		"a GPL notice in an imported package": {
			dependency: files{"LICENSE": mitText, "part/LICENSE": gplNotice, "part/part.go": goFile("part"), "root.go": goFile("root")},
			imports:    "example.com/root/part",
			want:       []string{"example.com/root@v0.0.0: " + refusedFile + ": part/LICENSE is GPL"},
		},
		"a GPL notice alone": {
			dependency: under("alone", gplNotice),
			imports:    "example.com/alone",
			want: []string{"example.com/alone@v0.0.0: no license file with a license compatible with the Apache License 2.0: LICENSE" +
				" is GPL"},
		},
		"a GPL notice in the file of the MIT license": {
			dependency: files{"LICENSE": mitText + "\n" + gplNotice, "both.go": goFile("both")},
			imports:    "example.com/both",
			want:       []string{"example.com/both@v0.0.0: " + refusedFile + ": LICENSE is GPL"},
		},
		"the whole header of the GPL in the file of the MIT license": {
			dependency: files{"LICENSE": mitText + "\n" + gplHeader, "whole.go": goFile("whole")},
			imports:    "example.com/whole",
			want:       []string{"example.com/whole@v0.0.0: " + refusedFile + ": LICENSE is GPL-3.0"},
		},
		"a sentence of the LGPL of version 2 in the file of the MIT license": {
			dependency: files{"LICENSE": mitText + "\nYou can redistribute it and/or modify it under the terms of the GNU Lesser\nGeneral Public License as published by the Free Software Foundation.\n", "lesser.go": goFile("lesser")},
			imports:    "example.com/lesser",
			want:       []string{"example.com/lesser@v0.0.0: " + refusedFile + ": LICENSE is LGPL"},
		},
		"an SPDX identifier in the file of the MIT license": {
			dependency: files{"LICENSE": mitText + "\n" + "SPDX-License-Identifier: MIT AND LGPL-2.1-or-later\n", "either.go": goFile("either")},
			imports:    "example.com/either",
			want:       []string{"example.com/either@v0.0.0: " + refusedFile + ": LICENSE is LGPL-2.1-or-later"},
		},
		"a NOTICE that is no license beside the license": {
			dependency: files{"LICENSE": mitText, "NOTICE": "This product includes software of Example.\n", "noticed.go": goFile("noticed")},
			imports:    "example.com/noticed",
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := workspace(t, files{"main.go": mainFile(c.imports)}, map[string]files{moduleOf(c.imports): c.dependency})
			_, problems := check(t, dir, "linux/amd64")
			if !slices.Equal(problems, c.want) {
				t.Errorf("problems = %q\nwant %q", problems, c.want)
			}
		})
	}

	// Someone who has read the file can say that the module is used under the license that can be shipped.
	withAllowed(t, map[string]string{"example.com/mixed": "used under the MIT license"})
	dir := workspace(t, files{"main.go": mainFile("example.com/mixed")}, map[string]files{
		"mixed": {"LICENSE": mitText, "COPYING": gplNotice, "mixed.go": goFile("mixed")},
	})
	if sections, problems := check(t, dir, "linux/amd64"); len(problems) != 0 || !strings.Contains(strings.Join(sections, "\n"), gplNotice) {
		t.Errorf("an allowed module: problems = %q, and its notices keep the text of both files:\n%s", problems, sections)
	}
}

// moduleOf is the name of the module that an import path is in: the first element of what follows example.com/.
func moduleOf(importPath string) string {
	name, _, _ := strings.Cut(strings.TrimPrefix(importPath, "example.com/"), "/")
	return name
}

// A module that is dual-licensed is allowed by name, and its notices keep the text of both licenses, those of the root
// first.
func TestADualLicensedModuleIsAllowedByName(t *testing.T) {
	withClassifier(t, map[string][]string{"mixed/COPYING": {"GPL-3.0"}, "partial/gplpart/LICENSE": {"GPL-3.0"}})
	dir := workspace(t, files{"main.go": mainFile("example.com/mixed", "example.com/partial/gplpart")}, map[string]files{
		"mixed":   {"LICENSE": mitText, "COPYING": gplNotice, "mixed.go": goFile("mixed")},
		"partial": {"LICENSE": mitText, "gplpart/LICENSE": gplNotice, "gplpart/gplpart.go": goFile("gplpart")},
	})
	if _, problems := check(t, dir, "linux/amd64"); len(problems) != 2 {
		t.Fatalf("problems = %q, want the two modules refused until they are allowed", problems)
	}

	withAllowed(t, map[string]string{"example.com/mixed": "used under the MIT license", "example.com/partial": "used under the MIT license"})
	sections, problems := check(t, dir, "linux/amd64")
	if len(problems) != 0 {
		t.Fatalf("problems = %q, want none for the modules that are allowed", problems)
	}
	text := strings.Join(sections, "\n")
	for _, want := range []string{"example.com/mixed@v0.0.0 (MIT)", "example.com/partial@v0.0.0 (MIT)", gplNotice} {
		if !strings.Contains(text, want) {
			t.Errorf("the notices miss %q:\n%s", want, text)
		}
	}
	for _, section := range sections {
		if !strings.HasPrefix(section, "example.com/partial@") {
			continue
		}
		if mit, gpl := strings.Index(section, "Permission is hereby granted"), strings.Index(section, gplNotice); mit < 0 || gpl < 0 || mit > gpl {
			t.Errorf("the license of the root of the module is not before the one of its package:\n%s", section)
		}
	}

	// An allowed module still needs a license that can be shipped.
	withClassifier(t, map[string][]string{"gpl/LICENSE": {"GPL-3.0"}})
	dir = workspace(t, files{"main.go": mainFile("example.com/gpl")}, map[string]files{"gpl": under("gpl", gplNotice)})
	withAllowed(t, map[string]string{"example.com/gpl": "no"})
	if _, problems := check(t, dir, "linux/amd64"); len(problems) != 1 {
		t.Errorf("problems = %q, want the module that has only a GPL file refused though it is allowed", problems)
	}
}

// What the real classifier finds is what decides: a license that the list does not have fails the module that has a file
// with it, whatever the license is.
func TestARealLicenseThatTheListDoesNotHaveFailsTheModule(t *testing.T) {
	withClassifier(t, nil)
	withShippable(t, "ISC")
	dir := workspace(t, files{"main.go": mainFile("example.com/both")}, map[string]files{
		"both": {"LICENSE": mitText, "LICENSE-ISC": iscText, "both.go": goFile("both")},
	})
	_, problems := check(t, dir, "linux/amd64")
	want := "example.com/both@v0.0.0: " + refusedFile + ": LICENSE-ISC is ISC"
	if !slices.Equal(problems, []string{want}) {
		t.Errorf("problems = %q, want %q", problems, want)
	}
}

// The Unlicense is one of the licenses that the policy names, and its file is named UNLICENSE.
func TestAModuleUnderTheUnlicenseIsAccepted(t *testing.T) {
	withClassifier(t, nil)
	dir := workspace(t, files{"main.go": mainFile("example.com/free")}, map[string]files{
		"free": {"UNLICENSE": unlicenseText, "free.go": goFile("free")},
	})
	sections, problems := check(t, dir, "linux/amd64")
	if len(problems) != 0 {
		t.Fatalf("problems = %q", problems)
	}
	if text := strings.Join(sections, "\n"); !strings.Contains(text, "example.com/free@v0.0.0 (Unlicense)") {
		t.Errorf("the notices miss the module under the Unlicense:\n%s", text)
	}
}

// The licenses that may be shipped are those of Category A and B of the policy of docs/en/dev/architecture.md, which
// names the Unlicense, MPL-2.0 and EPL-2.0 as well as the permissive ones, and not the copyleft ones that it excludes.
func TestTheLicensesThatMayBeShippedAreThoseOfThePolicy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "LICENSE")
	for _, name := range []string{"Apache-2.0", "MIT", "BSD-2-Clause", "BSD-3-Clause", "ISC", "Unlicense", "MPL-2.0", "EPL-2.0"} {
		got, err := classifyFile(stubClassifier{names: map[string][]string{path: {name}}}, path)
		if err != nil || !slices.Equal(got.shippable, []string{name}) || len(got.refused) != 0 {
			t.Errorf("%s: classifyFile = %+v, %v; want it shippable", name, got, err)
		}
	}
	for _, name := range []string{"GPL-2.0", "GPL-3.0", "LGPL-2.1", "LGPL-3.0", "AGPL-3.0"} {
		got, err := classifyFile(stubClassifier{names: map[string][]string{path: {name}}}, path)
		if err != nil || len(got.shippable) != 0 || !slices.Equal(got.refused, []string{name}) {
			t.Errorf("%s: classifyFile = %+v, %v; want it refused", name, got, err)
		}
	}
}

// Run takes a target for each build that ships, writes nothing when a module cannot be shipped, and says what a target
// that it cannot read is. Without a target it is the main package for the host.
func TestRunTakesTheTargetsThatShip(t *testing.T) {
	withClassifier(t, map[string][]string{"onwindows/LICENSE": {"GPL-3.0"}})
	dir := workspace(t, files{
		"main.go":         mainFile("example.com/common"),
		"only_windows.go": goFile("main", "example.com/onwindows"),
	}, map[string]files{
		"common":    under("common", mitText),
		"onwindows": under("onwindows", gplNotice),
	})
	out := filepath.Join(t.TempDir(), "out", "licenses.txt")

	if err := Run([]string{"--module", dir, "--output", out, "--target", "linux/amd64"}); err != nil {
		t.Fatalf("the build for Linux: %v", err)
	}
	text, err := os.ReadFile(out)
	if err != nil || !strings.Contains(string(text), "example.com/common@v0.0.0 (MIT)") {
		t.Fatalf("the licenses of the build for Linux: %q, %v", text, err)
	}
	if err := os.Remove(out); err != nil {
		t.Fatal(err)
	}

	err = Run([]string{"--module", dir, "--output", out, "--target", "linux/amd64", "--target", "windows/arm64"})
	if err == nil || !strings.Contains(err.Error(), "1 module(s) with licenses that cannot be shipped") {
		t.Fatalf("Run with the Windows build = %v, want the module that only it reaches refused", err)
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("a run that refused a module wrote the file of the licenses")
	}

	if err := Run([]string{"--module", dir, "--output", out, "--target", "windows"}); err == nil || !strings.Contains(err.Error(), "is not [PACKAGE:]GOOS/GOARCH") {
		t.Errorf("Run with a target that is no platform = %v", err)
	}
}

// Without a target Run lists the main package of the module for the host, as it always did.
func TestRunWithoutATargetIsTheBuildForTheHost(t *testing.T) {
	withClassifier(t, nil)
	dir := workspace(t, files{"main.go": mainFile("example.com/common")}, map[string]files{"common": under("common", mitText)})
	out := filepath.Join(t.TempDir(), "licenses.txt")
	if err := Run([]string{"--module", dir, "--output", out}); err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(out)
	if err != nil || !strings.Contains(string(text), "example.com/common@v0.0.0 (MIT)") || !strings.HasPrefix(string(text), "The Go standard library and runtime, go") {
		t.Errorf("licenses = %q, %v", text, err)
	}
}

// A package that is about licenses has Go code in license.go: it is no license text, and the notices do not hold the code.
func TestGoCodeNamedLikeALicenseIsNoLicenseFile(t *testing.T) {
	withClassifier(t, nil)
	dir := workspace(t, files{"main.go": mainFile("example.com/lib/licenses")}, map[string]files{
		"lib": {"LICENSE": mitText, "licenses/licenses.go": goFile("licenses") + "\nconst Marker = \"code, not a license\"\n"},
	})
	sections, problems := check(t, dir, "linux/amd64")
	if len(problems) != 0 {
		t.Fatalf("problems = %q", problems)
	}
	if text := strings.Join(sections, "\n"); strings.Contains(text, "code, not a license") || !strings.Contains(text, "example.com/lib@v0.0.0 (MIT)") {
		t.Errorf("the notices hold Go code, or miss the module:\n%s", text)
	}
}

// A build that is named twice is one build: a module is "only in" the builds that some of the others lack.
func TestABuildNamedTwiceIsOneBuild(t *testing.T) {
	withClassifier(t, map[string][]string{"gpl/LICENSE": {"GPL-3.0"}})
	dir := workspace(t, files{"main.go": mainFile("example.com/gpl")}, map[string]files{"gpl": under("gpl", gplNotice)})
	_, problems := check(t, dir, "linux/amd64", "linux/amd64")
	if len(problems) != 1 || strings.Contains(problems[0], "only in") {
		t.Errorf("problems = %q, want the one module, in every build", problems)
	}
}
