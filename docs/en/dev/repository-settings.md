# The settings of the repository

> [简体中文](../../zh-CN/dev/repository-settings.md)

The [release](contributing.md#release) relies on settings of the repository on
GitHub that no file of the repository holds. This document is their record: what
each one is, and why it is so. The repository has a single maintainer, who starts
every release and approves it, so the settings let one person make a release and do
not wait for a second one. A change of them is made on GitHub, by an administrator of
the repository, and this document and the check below change with it, in one pull
request.

The release relies on two things:

- **An approval in the `release` environment.** The environment has required
  reviewers: a run of the release stops before `sign-windows`, the job that reads the
  secrets of the release and signs, until a reviewer approves it, and the publishing
  follows without a second approval.
- **The push of the version commit and of its tag.** The `publish` job pushes the
  commit that sets the version to `main` with the token of the workflow (`GITHUB_TOKEN`,
  which pushes as the GitHub Actions app), and then the tag `v<version>`. The push is a
  fast-forward of `main` by one new commit, which no pull request brings, no check has
  run on and nobody signed: a rule of `main` that asks for one of these refuses it, and
  so does a rule of the tags that restricts who creates them or asks for one of these,
  and the release stops after everything is signed.

`vfxtool check-settings` reads the settings and compares them with this record, and
[`settings.yml`](../../../.github/workflows/settings.yml) runs it every Monday and
whenever it is started by hand. It reads with GET requests and the token of the run,
which can read these settings and change none. It reports a setting that differs from
the record whichever way it differs, stricter or looser, so that every change shows as
a failed run, and the setting goes back or this record changes with it. It reports
apart what would break the release whatever the record says: a run that waits for no
approval, and a rule or a protection of `main`, or a rule of the tags of the versions,
that refuses what `publish` pushes. A pull request cannot change a setting, so the
workflow does not run on one.

## The environment of the release

The `release` environment (Settings, Environments, `release`) holds the secrets of
the release and its identity in Azure, and the job that signs, `sign-windows`, is the
only one that names it. A run of the release waits there for its approval.

| Setting | Is | Why |
| --- | --- | --- |
| Required reviewers | the teams `@version-fox/vfox-maintainers` and `@version-fox/vfox-committers` | a member of one of them approves a run before it signs the packages, and the publishing follows; without a required reviewer, a run would sign and publish what nobody approved |
| Prevent self-review (`prevent_self_review`) | off | the maintainer who starts a release approves it; with the setting on, the person who starts a run cannot approve it, and a release would wait for a second person, whom a repository of one maintainer does not have |
| Allow administrators to bypass configured protection rules (`can_admins_bypass`) | on, as GitHub sets it | an administrator can start a run that waits for the approval without it (*Start all waiting jobs*); with one maintainer, who approves the runs that they start, that does no more than their approval does. The owners of the organization are administrators of the repository too |
| Deployment branches and tags | selected: the branch `main` and the tags `v*`, and nothing else | only a run of `main` or of the tag of a version reaches the secrets; the federated credential of Azure is bound to the environment ([Signing the release](packaging-windows.md#signing-the-release)) |

So the approval brings no second person to a release: it is the step at which the
maintainer, having looked at the build, lets the run sign and publish. A person who
can start the release and is in neither team still waits for a member of one of them.

## The branch main

`main` has no rule set (Settings, Rules, Rulesets) and no classic branch protection
(Settings, Branches): no rule against its deletion or a force push, and no required
status checks. The repository has one maintainer, who merges the pull requests and
makes the releases. The release relies on no rule of `main`, and the push of its
version commit relies on there being none that refuses it.

A required status check is a check that a rule of a branch names, such as a job of a
workflow: GitHub takes a commit onto the branch only once that check has passed on the
commit, so a pull request cannot be merged, and a push is refused, until it has. `main`
has none because the release does not need them: before it builds, it runs
`vfxtool check-ci`, which stops it unless `mygo`, `phone` and `repository` have passed
for the released commit ([Release](contributing.md#release)). Required checks would
refuse the version commit, which no check has run on, and hold every pull request that
changes none of the paths of `mygo.yml` or `phone.yml`, whose checks then never report.

The check reads the rules that the active rule sets of the repository and of the
organization apply to `main` (`GET /repos/{owner}/{repo}/rules/branches/main`), and the
branch itself (`GET /repos/{owner}/{repo}/branches/main`), which says whether a classic
protection is on and which status checks it requires; the other settings of a classic
protection only the token of an administrator reads. A rule or a protection of `main`
is a drift from this record, and what it does to the push of the version commit says
whether it breaks the release as well:

- a rule that restricts creations, deletions or the names of tags, blocks force pushes,
  requires a linear history, or asks something of pull requests alone (a review by
  Copilot, or the results of code quality, code coverage or license compliance) lets
  the push through;
- a rule that restricts updates, or requires a pull request, status checks, signed
  commits, a deployment, workflows or a merge queue, refuses it;
- a rule that restricts the metadata of commits, the names of branches or the files of
  a push, or requires the results of code scanning, refuses it or not by what it is set
  to, and so does a rule that the check does not know, and a classic protection that
  requires no status check: the check counts each of them as one that breaks the
  release.

The check cannot see who may bypass a rule set, which GitHub shows to administrators
alone. Should `main` get a protection, make it a rule set, which the check reads, not a
classic protection.

## The tags of the versions

No rule set applies to the tags of the versions, `v*` (Settings, Rules, Rulesets, the
rule sets of tags of the repository and of the organization): the release pushes the tag
`v<version>` after the version commit, and nothing may refuse it. The API lists the
rules that apply to a branch, not those of a tag, so the check reads the rule sets of
tags (`GET /repos/{owner}/{repo}/rulesets?targets=tag`) and each that is active
(`GET /repos/{owner}/{repo}/rulesets/{id}`), and takes those whose names could include a
version tag. A rule of one is a drift from this record, and what it does to the push of
the tag says whether it breaks the release as well:

- a rule that restricts updates or deletions, blocks force pushes or requires a linear
  history lets the new tag through;
- a rule that restricts creations, or requires status checks, a deployment or signed
  commits, refuses it;
- a rule that restricts the names of tags or the metadata of commits refuses it or not
  by what it is set to, and so does a rule that the check does not know.

## The rules of agents

An agent that works in the repository with [OpenCode](https://opencode.ai) is held by
[`opencode.jsonc`](../../../opencode.jsonc), which is in the repository and is tested
there: it lets the agent push its branch, open the pull request and comment on it,
and refuses a push that forces, deletes, reaches `main` or sends tags, whatever the
rules of the user are. A test of vfxtool reads the rules as OpenCode reads them and
holds them to the commands that they allow and refuse. Patterns do not know every way
to write a command, and `main` has no rule set that would refuse what they let
through: GitHub takes the push of an agent as one of the person whose credentials it
uses.

## Checking the settings

```sh
go -C shared/tooling run ./cmd/vfxtool check-settings
```

The settings of a public repository can be read without a token. GitHub answers 60
requests in an hour to a computer without one, and the check makes five, and one
more for each active rule set of tags: with
`GH_TOKEN` set, it sends the token, and the limit is that of the token.
`--repository OWNER/NAME` checks another repository (by default `GITHUB_REPOSITORY`,
or `version-fox/vfox-plus`). The record that the check holds GitHub to is
`ReleaseSettings`
([`shared/tooling/internal/release/settings.go`](../../../shared/tooling/internal/release/settings.go)),
which changes with this document.
