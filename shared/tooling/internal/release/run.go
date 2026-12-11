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

package release

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"
)

// checkCITimeout bounds all the requests of check-ci.
const checkCITimeout = 5 * time.Minute

// CheckVersionRun is vfxtool check-version. It prints VERSION=<version>, which the
// workflow appends to its environment file: vfxtool check-version ... >> "$GITHUB_ENV".
func CheckVersionRun(args []string) error {
	fs := flag.NewFlagSet("check-version", flag.ContinueOnError)
	event := fs.String("event", "", "the event of the run (GITHUB_EVENT_NAME)")
	ref := fs.String("ref", "", "the ref of the run (GITHUB_REF)")
	refName := fs.String("ref-name", "", "the name of the ref (GITHUB_REF_NAME)")
	input := fs.String("input", "", "the version typed for a manual run")
	root := fs.String("root", ".", "the checkout")
	if err := fs.Parse(args); err != nil {
		return err
	}
	version, err := CheckVersion(Request{Event: *event, Ref: *ref, RefName: *refName, Input: *input}, Git{Dir: *root})
	if err != nil {
		return reported(err)
	}
	fmt.Printf("VERSION=%s\n", version)
	return nil
}

// SetVersionRun is vfxtool set-version: it writes the version into the files that
// carry it, for a release.
func SetVersionRun(args []string) error {
	fs := flag.NewFlagSet("set-version", flag.ContinueOnError)
	version := fs.String("version", "", "the version, as major.minor.patch")
	date := fs.String("date", "", "the date of the release list entry, as YYYY-MM-DD (default: today, in UTC)")
	root := fs.String("root", ".", "the checkout")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *date == "" {
		*date = time.Now().UTC().Format("2006-01-02")
	}
	if err := SetVersion(*root, *version, *date); err != nil {
		return reported(err)
	}
	return nil
}

// CheckVersionCommitRun is vfxtool check-version-commit: the publish job of the release runs it before it pushes the commit
// that the build job made to set the version, which came in an artifact of a job that ran code that is not ours (see
// CheckVersionCommit). With the commit named it must be the version commit that is derived from the commit of the run; with
// none, the files of the commit of the run must say the version already.
func CheckVersionCommitRun(args []string) error {
	fs := flag.NewFlagSet("check-version-commit", flag.ContinueOnError)
	version := fs.String("version", "", "the version of the release")
	released := fs.String("released", "HEAD", "the commit of the run, which the version commit is made on")
	root := fs.String("root", ".", "the checkout, with its history")
	if err := fs.Parse(args); err != nil {
		return err
	}
	git := Git{Dir: *root}
	switch fs.NArg() {
	case 0:
		if err := CheckSaysVersion(git, *version, *released); err != nil {
			return reported(err)
		}
		commit, _ := git.Commit(*released) // Resolved by CheckSaysVersion.
		fmt.Printf("%s says %s already: the release makes no version commit\n", short(commit), *version)
	case 1:
		if err := CheckVersionCommit(git, *version, *released, fs.Arg(0)); err != nil {
			return reported(err)
		}
		commit, _ := git.Commit(fs.Arg(0)) // Resolved by CheckVersionCommit.
		onTopOf, _ := git.Commit(*released)
		fmt.Printf("%s is the commit that sets %s on top of %s\n", short(commit), *version, short(onTopOf))
	default:
		return reported(errors.New("name the version commit, or none when the run sets no version"))
	}
	return nil
}

// CheckCIRun is vfxtool check-ci: it looks, for each workflow named, for the passed run of a push to the branch of the
// release that vouches for the released commit (see CheckCI), and prints it. GH_TOKEN reads the runs.
func CheckCIRun(args []string) error {
	fs := flag.NewFlagSet("check-ci", flag.ContinueOnError)
	repository := fs.String("repository", os.Getenv("GITHUB_REPOSITORY"), "the repository of the release, as OWNER/NAME (GITHUB_REPOSITORY)")
	branch := fs.String("branch", "main", "the branch that the release is made from")
	commit := fs.String("commit", "HEAD", "the released commit")
	root := fs.String("root", ".", "the checkout, with its history")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() == 0 {
		return reported(errors.New("name the workflows that have to have passed, such as mygo.yml"))
	}
	runs, err := newGitHubRuns(*repository, os.Getenv("GH_TOKEN"), os.Getenv("GITHUB_API_URL"))
	if err != nil {
		return reported(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), checkCITimeout)
	defer cancel()
	passes, err := CheckCI(ctx, CIRequest{Repository: *repository, Branch: *branch, Commit: *commit, Workflows: fs.Args()}, runs, Git{Dir: *root})
	if err != nil {
		return reported(err)
	}
	for _, pass := range passes {
		of := "the released commit"
		if pass.Commit != pass.Released {
			of = "the latest commit before " + short(pass.Released) + " that has a run of it"
		}
		fmt.Printf("%s passed for %s, %s: %s\n", pass.Workflow, short(pass.Commit), of, pass.URL)
	}
	return nil
}

// checkSettingsTimeout bounds all the requests of check-settings.
const checkSettingsTimeout = time.Minute

// CheckSettingsRun is vfxtool check-settings: it reads the settings of the repository on GitHub that the release relies on
// (ReleaseSettings, docs/en/dev/repository-settings.md), prints those that are as the record says, and reports as an error of
// the workflow each one that differs from it and what would break the release. Its requests read and change nothing;
// GH_TOKEN, when it is set, raises the number that GitHub answers.
func CheckSettingsRun(args []string) error {
	fs := flag.NewFlagSet("check-settings", flag.ContinueOnError)
	repository := os.Getenv("GITHUB_REPOSITORY")
	if repository == "" {
		repository = "version-fox/vfox-plus"
	}
	fs.StringVar(&repository, "repository", repository, "the repository, as OWNER/NAME (GITHUB_REPOSITORY)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return reported(fmt.Errorf("check-settings takes no operand, and was given %q", fs.Args()))
	}
	reader, err := newGitHubSettings(repository, os.Getenv("GH_TOKEN"), os.Getenv("GITHUB_API_URL"))
	if err != nil {
		return reported(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), checkSettingsTimeout)
	defer cancel()
	report, err := CheckSettings(ctx, reader, ReleaseSettings)
	if err != nil {
		return reported(err)
	}
	for _, line := range report.Holds {
		fmt.Printf("holds: %s\n", line)
	}
	for _, line := range report.Drifts {
		fmt.Fprintf(os.Stderr, "::error::%s\n", line)
	}
	for _, line := range report.Breaks {
		fmt.Fprintf(os.Stderr, "::error::the release would break: %s\n", line)
	}
	var failed []string
	if len(report.Drifts) > 0 {
		failed = append(failed, fmt.Sprintf("%d of the settings of %s that the release relies on are not as docs/en/dev/repository-settings.md "+
			"says: set them back on GitHub, or change the document and ReleaseSettings with them", len(report.Drifts), repository))
	}
	if len(report.Breaks) > 0 {
		failed = append(failed, fmt.Sprintf("%d of what the settings of %s do would break the release", len(report.Breaks), repository))
	}
	if len(failed) > 0 {
		return reported(errors.New(strings.Join(failed, "; ")))
	}
	fmt.Printf("The settings of %s that the release relies on are as docs/en/dev/repository-settings.md says.\n", repository)
	return nil
}

// CheckAssetsRun is vfxtool check-assets: it prints the files that a release of the
// version uploads, one per line.
func CheckAssetsRun(args []string) error {
	fs := flag.NewFlagSet("check-assets", flag.ContinueOnError)
	version := fs.String("version", "", "the version of the release")
	root := fs.String("root", ".", "the directory that holds the dist directories")
	if err := fs.Parse(args); err != nil {
		return err
	}
	files, err := CheckAssets(*root, *version)
	if err != nil {
		return reported(err)
	}
	for _, file := range files {
		fmt.Println(file)
	}
	return nil
}
