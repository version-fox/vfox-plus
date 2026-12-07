# The settings of the repository

> [简体中文](../../zh-CN/dev/repository-settings.md)

The [release](contributing.md#release) relies on settings of the repository on
GitHub that no file of the repository holds: who approves a release, that the
person who starts it does not approve it too, that no administrator goes around the
approval, which branches and tags may use the environment that holds the secrets of
the release, and that `main` keeps its history. This document says what they must
be. A change of them is made on GitHub, by an administrator of the repository, and
this document and the check below change with it, in one pull request.

`vfxtool check-settings` reads them and compares them with this document, and
[`settings.yml`](../../../.github/workflows/settings.yml) runs it every Monday and
whenever it is started by hand. It reads with GET requests and the token of the run,
which can read these settings and change none, and it fails, naming each setting that
is not as it must be and what to change, so that a change of them shows as a failed
run. A pull request cannot change a setting, so the workflow does not run on one.

## The environment of the release

The `release` environment (Settings, Environments, `release`) holds the secrets of
the release and its identity in Azure, and the job that signs, `sign-windows`, is the
only one that names it. A run of the release waits there for its approval.

| Setting | Must be | Because |
| --- | --- | --- |
| Required reviewers | the teams `@version-fox/vfox-maintainers` and `@version-fox/vfox-committers` | a member of one of them approves a run before it signs the packages, and the publishing follows |
| Prevent self-review (`prevent_self_review`) | on | the person who starts a release is not the one who approves it: a second person looks at the run before it signs and publishes |
| Allow administrators to bypass configured protection rules (`can_admins_bypass`) | off | an administrator waits for the approval too |
| Deployment branches and tags | selected: the branch `main` and the tags `v*`, and nothing else | only a run of `main` or of the tag of a version reaches the secrets; the federated credential of Azure is bound to the environment ([Signing the release](packaging-windows.md#signing-the-release)) |

## The branch main

The publish job of the release pushes the commit that sets the version to `main`,
and the gate of the release (`vfxtool check-ci`) and the check of that commit
(`vfxtool check-version-commit`) reason about the history of `main`. A rule set
(Settings, Rules, Rulesets) that is active and targets `main` must have:

| Rule | Type in the API | Because |
| --- | --- | --- |
| Restrict deletions | `deletion` | `main` cannot be deleted |
| Block force pushes | `non_fast_forward` | the history of `main`, which the gate reads and the release pushes onto, is not rewritten |

Neither keeps the release from pushing: it pushes a fast-forward of `main` with the
token of its run, which neither forces nor deletes. A rule that requires a pull
request, or checks that have passed, before a push to `main` would refuse that push,
as the commit that the release makes has neither, so the rule set has no such rule as
long as the release pushes its commit itself. Checks that a rule set requires must
also run on every pull request, and `mygo.yml` and `phone.yml` run only on the
changes of their paths.

The check reads the rules that apply to `main` (`GET /repos/{owner}/{repo}/rules/branches/main`),
those of the rule sets of the repository and of the organization, which the token of
a run can read; the settings of a classic protection of a branch can be read only with
the token of an administrator, so the rules are those of a rule set.

## The rules of agents

An agent that works in the repository with [OpenCode](https://opencode.ai) is held by
[`opencode.jsonc`](../../../opencode.jsonc), which is in the repository and is tested
there: it lets the agent push its branch, open the pull request and comment on it,
and refuses a push that forces, deletes, reaches `main` or sends tags, whatever the
rules of the user are. A test of vfxtool reads the rules as OpenCode reads them and
holds them to the commands that they allow and refuse. Patterns do not know every way
to write a command, so the rule set of `main` is what holds it.

## Checking the settings

```sh
go -C shared/tooling run ./cmd/vfxtool check-settings
```

The settings of a public repository can be read without a token. GitHub answers 60
requests in an hour to a computer without one, and the check makes three: with
`GH_TOKEN` set, it sends the token, and the limit is that of the token.
`--repository OWNER/NAME` checks another repository (by default `GITHUB_REPOSITORY`,
or `version-fox/vfox-plus`). The settings themselves are in `ReleaseSettings`
([`shared/tooling/internal/release/settings.go`](../../../shared/tooling/internal/release/settings.go)).
