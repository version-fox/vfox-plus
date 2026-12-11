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

// Package golicenses checks the licenses of the Go modules that the programs of
// an implementation compile in, for each system and processor that they are built
// for, and of the Go standard library, and collects their texts into one file,
// which the application shows and the packages install.
//
// What a build compiles in depends on where it is built for: the Windows program
// reaches modules that the Linux one does not, and the phone app, a program of its
// own, reaches others. So the modules are listed for every target that ships, and
// each module is checked and written once.
//
// It replaces shared/tools/go_licenses.py. Run `go mod download` first.
package golicenses

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/google/go-licenses/v2/licenses"
	classifier "github.com/google/licenseclassifier/v2"
	"github.com/google/licenseclassifier/v2/assets"
)

// licenseFile matches the names of files that may hold a license text.
var licenseFile = regexp.MustCompile(`(?i)^(UNLICENSE|LICEN[CS]E|COPYING|NOTICE)`)

// noticeFile matches the names of the files that give notices rather than a license, which need not hold one.
var noticeFile = regexp.MustCompile(`(?i)^NOTICE`)

// isLicenseFile reports whether the file with this name in a directory of a package holds a license text: one of
// the names above, and not Go code, which a package about licenses has in license.go.
func isLicenseFile(name string) bool {
	return licenseFile.MatchString(name) && !strings.HasSuffix(name, ".go")
}

// shippable lists the license names, as the go-licenses classifier reports them,
// that a module may be under: those of Category A and B of the license
// classification of the Apache Software Foundation that the classifier knows and
// docs/en/dev/architecture.md (Dependencies) names as the policy. The Unlicense
// and the weak-copyleft MPL-2.0 and EPL-2.0 are in it as well as the permissive
// licenses, so that the gate refuses what the policy refuses, and no more. A license
// that is not in it, such as GPL and LGPL, fails the module that has a file with it,
// and so does a license file in which the classifier recognises none, but a NOTICE.
// A notice that puts something under such a license without its text, as the header
// of the GPL does, or an SPDX identifier of the GPL family, fails it too, also in the
// file of a license that can be shipped (see notices).
var shippable = map[string]bool{
	"Apache-2.0":   true,
	"MIT":          true,
	"BSD-3-Clause": true,
	"BSD-2-Clause": true,
	"ISC":          true,
	"Unlicense":    true,
	"MPL-2.0":      true,
	"EPL-2.0":      true,
}

// allowed names the modules that may have a license file with a license that is not
// in shippable, or with none that the classifier recognises, each with the reason: a
// module that is dual-licensed, "GPL-2.0 OR MIT", has the text of both licenses, and
// is used under the one that can be shipped. The module still needs a license file
// with a license that is. Nothing is allowed today; an entry is added in the change
// that adds the dependency, and the reason says which license the application uses
// it under.
var allowed = map[string]string{}

// newClassifier builds the go-licenses classifier, which reads the notices of a file too (noticeReader). It is a
// variable so that tests can substitute a stub.
var newClassifier = func() (licenses.Classifier, error) {
	identified, err := licenses.NewClassifier()
	if err != nil {
		return nil, err
	}
	headers, err := assets.DefaultClassifier()
	if err != nil {
		return nil, err
	}
	return noticing{identified, headers}, nil
}

// noticeReader is a classifier that also names the licenses that the notices in a file put something under, which
// Identify of go-licenses leaves out.
type noticeReader interface {
	Notices(path string) ([]string, error)
}

// noticing is the classifier of go-licenses, and one of licenseclassifier, which tells the headers apart.
type noticing struct {
	licenses.Classifier
	headers *classifier.Classifier
}

// spdxGPL is an SPDX identifier that names a license of the GPL family, wherever it stands in an expression.
var spdxGPL = regexp.MustCompile(`SPDX-License-Identifier:[^\r\n]*?\b((?:A|L)?GPL-[0-9][^\s()]*)`)

// gplSentence is the sentence that puts something under a license of the GPL family, as its notices do: the classifier
// knows the whole header of one, and not one that is cut short or worded otherwise.
var gplSentence = regexp.MustCompile(
	`(?i)\bunder\s+(?:the\s+terms\s+of\s+)?(?:the\s+)?GNU\s+(?:(Lesser|Library|Affero)\s+)?General\s+Public\s+License`)

// Notices names the licenses that the notices of the file put something under: those of the headers that name a license
// without its text, as that of the GPL does in a file beside a permissive license, the SPDX identifiers of the GPL family,
// and the family that a sentence of its notices names where neither of the others does.
func (n noticing) Notices(path string) ([]string, error) {
	content, err := os.ReadFile(path) //nolint:gosec // A license file of a module of the build.
	if err != nil {
		return nil, err
	}
	var names []string
	for _, match := range n.headers.Match(content).Matches {
		if match.MatchType == "Header" {
			names = append(names, match.Name)
		}
	}
	for _, match := range spdxGPL.FindAllSubmatch(content, -1) {
		names = append(names, string(match[1]))
	}
	for _, match := range gplSentence.FindAllSubmatch(content, -1) {
		family := "GPL"
		switch strings.ToLower(string(match[1])) {
		case "lesser", "library":
			family = "LGPL"
		case "affero":
			family = "AGPL"
		}
		if !slices.ContainsFunc(names, func(name string) bool { return strings.HasPrefix(name, family) }) {
			names = append(names, family)
		}
	}
	return names, nil
}

// fileLicenses is what the classifier finds in one license file: the licenses that may
// be shipped, and those that it recognises and that may not.
type fileLicenses struct {
	shippable, refused []string
}

// classifyFile names the licenses that cover path, using the go-licenses
// classifier, sorted and without repeats. A file that holds nothing that the
// classifier recognises, such as a NOTICE, has none.
func classifyFile(classifier licenses.Classifier, path string) (fileLicenses, error) {
	found, err := classifier.Identify(path)
	if err != nil {
		return fileLicenses{}, err
	}
	var out fileLicenses
	for _, license := range found {
		if shippable[license.Name] {
			out.shippable = append(out.shippable, license.Name)
		} else {
			out.refused = append(out.refused, license.Name)
		}
	}
	// A notice of a license that can be shipped does not make the file hold it: its text does.
	if reader, ok := classifier.(noticeReader); ok {
		noticed, err := reader.Notices(path)
		if err != nil {
			return fileLicenses{}, err
		}
		for _, name := range noticed {
			if !shippable[name] {
				out.refused = append(out.refused, name)
			}
		}
	}
	for _, names := range []*[]string{&out.shippable, &out.refused} {
		sort.Strings(*names)
		*names = slices.Compact(*names)
	}
	return out, nil
}

// Target is a program that is built for people to run: the main package, and the
// system and the processor that it is built for.
type Target struct {
	// Package is the main package, relative to the module: "." or "./phone".
	Package string
	// GOOS and GOARCH are those of the build. Without them it is the platform of the
	// host.
	GOOS, GOARCH string
}

// ParseTarget reads a target as [PACKAGE:]GOOS/GOARCH, such as windows/arm64 or
// ./phone:android/arm64. The package is "." without one.
func ParseTarget(spec string) (Target, error) {
	pkg, platform := ".", spec
	if before, after, ok := strings.Cut(spec, ":"); ok {
		pkg, platform = before, after
	}
	goos, goarch, ok := strings.Cut(platform, "/")
	if !ok || pkg == "" || goos == "" || goarch == "" || strings.Contains(goarch, "/") {
		return Target{}, fmt.Errorf("target %q is not [PACKAGE:]GOOS/GOARCH", spec)
	}
	return Target{Package: pkg, GOOS: goos, GOARCH: goarch}, nil
}

// String is the target as ParseTarget reads it: the package only where it is not ".".
func (t Target) String() string {
	platform := "the host"
	if t.GOOS != "" {
		platform = t.GOOS + "/" + t.GOARCH
	}
	if t.Package == "." || t.Package == "" {
		return platform
	}
	return t.Package + ":" + platform
}

// environment is the environment that `go list` runs in so that it sees what the build of
// the target sees. The builds of mygo need no C compiler (vfxtool build sets
// CGO_ENABLED=0), except for Android, where the NDK links them, and where go refuses
// to list a package of android/amd64 without cgo.
func (t Target) environment() []string {
	if t.GOOS == "" {
		return os.Environ()
	}
	cgo := "CGO_ENABLED=0"
	if t.GOOS == "android" {
		cgo = "CGO_ENABLED=1"
	}
	return append(os.Environ(), "GOOS="+t.GOOS, "GOARCH="+t.GOARCH, cgo)
}

// goModule is the Module section of one `go list -json` package.
type goModule struct {
	Path    string
	Version string
	Dir     string
	Main    bool
}

// listedPackage is one package of `go list -deps -json`.
type listedPackage struct {
	Dir      string
	Standard bool
	Module   *goModule
}

// listPackages returns the packages that the main package of the target builds
// with under tags, and the packages of the standard library among them.
func listPackages(dir, tags string, target Target) ([]listedPackage, error) {
	args := []string{"list", "-deps", "-json"}
	if tags != "" {
		args = append(args, "-tags", tags)
	}
	args = append(args, target.Package)
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = target.environment()
	out, err := cmd.Output()
	if err != nil {
		var failed *exec.ExitError
		if errors.As(err, &failed) && len(failed.Stderr) > 0 {
			return nil, fmt.Errorf("go list %s for %s: %w: %s", target.Package, target, err, strings.TrimSpace(string(failed.Stderr)))
		}
		return nil, fmt.Errorf("go list %s for %s: %w", target.Package, target, err)
	}
	var packages []listedPackage
	decoder := json.NewDecoder(bytes.NewReader(out))
	for {
		// A new value for each package, so that a missing Module stays nil.
		var pkg listedPackage
		if err := decoder.Decode(&pkg); err != nil {
			if err == io.EOF {
				return packages, nil
			}
			return nil, fmt.Errorf("go list %s for %s: %w", target.Package, target, err)
		}
		packages = append(packages, pkg)
	}
}

// goEnv runs `go env NAME` in dir, where the toolchain that builds is the one that
// the module asks for, and returns its stripped output.
func goEnv(dir, name string) (string, error) {
	cmd := exec.Command("go", "env", name)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("go env %s: %w", name, err)
	}
	return strings.TrimSpace(string(out)), nil
}

// entry is one section of the output: the license files of one module or of
// the standard library.
type entry struct {
	title string
	files []string
	// path is the path of the module, and dir its directory, which the names of its
	// files in the messages are relative to. The standard library has neither.
	path, dir string
	// builds names the targets that compile the module in, when it is not all of them.
	builds []string
}

// where says which builds a message about the entry is about, when the module is compiled into some of the
// targets only: a problem that only the Windows build has is looked for in the Windows build.
func (e entry) where() string {
	if len(e.builds) == 0 {
		return ""
	}
	return " (only in " + strings.Join(e.builds, ", ") + ")"
}

// name is the name of a license file of the entry for a message: its path in the module.
func (e entry) name(file string) string {
	if e.dir != "" {
		if rel, err := filepath.Rel(e.dir, file); err == nil && !strings.HasPrefix(rel, "..") {
			return filepath.ToSlash(rel)
		}
	}
	return filepath.Base(file)
}

// moduleUse is a module that the builds compile in, with the directories of the
// packages of it that they import, and the targets that import them.
type moduleUse struct {
	goModule
	dirs    map[string]bool
	targets map[string]bool
}

// licenseFiles lists the files that hold the license of a module for the packages
// of it that the builds import, as go-licenses finds them: those of the directory of
// each imported package, and of the directories above it up to the root of the module.
// The files of the root come first.
func licenseFiles(module *moduleUse) ([]string, error) {
	seen := map[string]bool{}
	var files []string
	for _, dir := range slices.Sorted(maps.Keys(module.dirs)) {
		candidates, err := licenses.FindCandidates(dir, module.Dir)
		if err != nil {
			return nil, err
		}
		for _, candidate := range candidates {
			if isLicenseFile(filepath.Base(candidate)) && !seen[candidate] {
				seen[candidate] = true
				files = append(files, candidate)
			}
		}
	}
	depth := func(file string) int {
		rel, err := filepath.Rel(module.Dir, file)
		if err != nil {
			return 0
		}
		return strings.Count(filepath.ToSlash(rel), "/")
	}
	sort.SliceStable(files, func(i, j int) bool {
		if di, dj := depth(files[i]), depth(files[j]); di != dj {
			return di < dj
		}
		return files[i] < files[j]
	})
	return files, nil
}

// collectEntries lists the license files of the standard library, when used,
// and of every module that a build of one of the targets compiles in.
func collectEntries(dir, tags string, targets []Target) ([]entry, error) {
	// A build that is named twice is one.
	var distinct []Target
	for _, target := range targets {
		if !slices.Contains(distinct, target) {
			distinct = append(distinct, target)
		}
	}
	targets = distinct
	uses := map[string]*moduleUse{}
	standard := false
	for _, target := range targets {
		packages, err := listPackages(dir, tags, target)
		if err != nil {
			return nil, err
		}
		for _, pkg := range packages {
			if pkg.Standard {
				standard = true
			}
			if pkg.Module == nil || pkg.Module.Main {
				continue
			}
			if pkg.Module.Dir == "" {
				return nil, fmt.Errorf("%s@%s is not in the module cache: run go mod download", pkg.Module.Path, pkg.Module.Version)
			}
			key := pkg.Module.Path + "@" + pkg.Module.Version
			use, ok := uses[key]
			if !ok {
				use = &moduleUse{goModule: *pkg.Module, dirs: map[string]bool{}, targets: map[string]bool{}}
				uses[key] = use
			}
			use.dirs[pkg.Dir] = true
			use.targets[target.String()] = true
		}
	}

	var entries []entry
	if standard {
		root, err := goEnv(dir, "GOROOT")
		if err != nil {
			return nil, err
		}
		version, err := goEnv(dir, "GOVERSION")
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry{
			title: fmt.Sprintf("The Go standard library and runtime, %s", version),
			files: []string{filepath.Join(root, "LICENSE")},
		})
	}
	for _, use := range sortedUses(uses) {
		files, err := licenseFiles(use)
		if err != nil {
			return nil, err
		}
		e := entry{
			title: fmt.Sprintf("%s@%s", use.Path, use.Version),
			files: files,
			path:  use.Path,
			dir:   use.Dir,
		}
		if len(use.targets) < len(targets) {
			e.builds = slices.Sorted(maps.Keys(use.targets))
		}
		entries = append(entries, e)
	}
	return entries, nil
}

// sortedUses returns the modules by path.
func sortedUses(uses map[string]*moduleUse) []*moduleUse {
	list := make([]*moduleUse, 0, len(uses))
	for _, use := range uses {
		list = append(list, use)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Path != list[j].Path {
			return list[i].Path < list[j].Path
		}
		return list[i].Version < list[j].Version
	})
	return list
}

// refusedFile begins the message about a module that has a license file that cannot be shipped.
const refusedFile = "a license file that cannot be shipped with the Apache License 2.0"

// separator joins the sections of the output file.
const separator = "\n\n" + "------------------------------------------------------------------------" + "\n\n"

// renderSections classifies the license of every entry with the go-licenses
// classifier and renders the sections, returning the errors for the entries
// that cannot be shipped: those with no license file with a license that may be
// shipped, and those with a file that has a license that may not, or a license
// file with none that the classifier recognises, unless the module is allowed.
func renderSections(entries []entry) ([]string, []string, error) {
	classifier, err := newClassifier()
	if err != nil {
		return nil, nil, err
	}
	var errs, sections []string
	for _, e := range entries {
		known := map[string]bool{}
		var texts, refused []string
		for _, file := range e.files {
			data, err := os.ReadFile(file)
			if err != nil {
				return nil, nil, err
			}
			texts = append(texts, strings.TrimSpace(string(data)))
			found, err := classifyFile(classifier, file)
			if err != nil {
				return nil, nil, err
			}
			for _, name := range found.shippable {
				known[name] = true
			}
			switch {
			case len(found.refused) > 0:
				refused = append(refused, fmt.Sprintf("%s is %s", e.name(file), strings.Join(found.refused, " and ")))
			case len(found.shippable) == 0 && !noticeFile.MatchString(filepath.Base(file)):
				refused = append(refused, e.name(file)+" holds no license that the classifier recognises")
			}
		}
		if len(e.files) == 0 || len(known) == 0 {
			message := "no license file with a license compatible with the Apache License 2.0"
			if len(refused) > 0 {
				message += ": " + strings.Join(refused, "; ")
			}
			errs = append(errs, fmt.Sprintf("%s%s: %s", e.title, e.where(), message))
			continue
		}
		if _, ok := allowed[e.path]; len(refused) > 0 && !ok {
			errs = append(errs, fmt.Sprintf("%s%s: %s: %s", e.title, e.where(), refusedFile, strings.Join(refused, "; ")))
			continue
		}
		names := slices.Sorted(maps.Keys(known))
		sections = append(sections, fmt.Sprintf("%s (%s)\n\n%s", e.title, strings.Join(names, " AND "), strings.Join(texts, "\n\n")))
	}
	return sections, errs, nil
}

// usage is the command line.
const usage = "usage: golicenses --module DIR [--tags TAGS] [--target [PACKAGE:]GOOS/GOARCH]... --output FILE [--append]"

// Run collects the dependency licenses of the module in dir and writes them
// to the output file. It accepts --module DIR --tags TAGS --target TARGET
// --output FILE --append. A target is the main package and the platform that it is
// built for, as [PACKAGE:]GOOS/GOARCH (windows/arm64, ./phone:android/arm64), and the
// flag is repeated for each build that ships; the licenses of all of them are
// written once. Without a target it is the main package of the module for the host.
func Run(args []string) error {
	fs := flag.NewFlagSet("golicenses", flag.ContinueOnError)
	moduleDir := fs.String("module", "", "the directory of the module")
	tags := fs.String("tags", "", "the build tags")
	output := fs.String("output", "", "the output file")
	appendMode := fs.Bool("append", false, "add to the end of the output file")
	var targets []Target
	fs.Func("target", "a build that ships, as [PACKAGE:]GOOS/GOARCH; repeat it for each", func(spec string) error {
		target, err := ParseTarget(spec)
		if err != nil {
			return err
		}
		targets = append(targets, target)
		return nil
	})
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *moduleDir == "" || *output == "" {
		return errors.New(usage)
	}
	if len(targets) == 0 {
		targets = []Target{{Package: "."}}
	}

	entries, err := collectEntries(*moduleDir, *tags, targets)
	if err != nil {
		return err
	}
	sections, errs, err := renderSections(entries)
	if err != nil {
		return err
	}
	if len(errs) > 0 {
		fmt.Fprintf(os.Stderr, "Modules with licenses that cannot be shipped:\n  %s\n", strings.Join(errs, "\n  "))
		if hasRefusedFile(errs) {
			fmt.Fprintln(os.Stderr, "A module that is dual-licensed, or has a license file that the classifier does not recognise, and is used under a license that can be shipped, is named in `allowed` of shared/tooling/internal/golicenses/golicenses.go.")
		}
		return fmt.Errorf("%d module(s) with licenses that cannot be shipped", len(errs))
	}

	rendered := strings.Join(sections, separator) + "\n"
	if *appendMode {
		if prev, err := os.ReadFile(*output); err == nil {
			rendered = strings.TrimRight(string(prev), "\n") + separator + rendered
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(*output), 0o777); err != nil {
		return err
	}
	if err := os.WriteFile(*output, []byte(rendered), 0o666); err != nil {
		return err
	}
	fmt.Printf("Wrote %s (%d licenses of Go modules and the standard library, for %d builds)\n", *output, len(sections), len(targets))
	return nil
}

// hasRefusedFile reports whether one of the errors is about a license file that cannot be shipped, which a
// dual-licensed module may be allowed.
func hasRefusedFile(errs []string) bool {
	return slices.ContainsFunc(errs, func(err string) bool {
		return strings.Contains(err, refusedFile)
	})
}
