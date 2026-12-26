# Contributing to vfox-plus

> [简体中文](../../zh-CN/dev/contributing.md)

Thank you for helping! This repository holds the vfox-plus application (see
the [user guide](../user/index.md)); most of what follows applies to all of its parts.

## Ground rules

- A commit names the people who wrote and reviewed it. Do not add
  `Co-authored-by` trailers for AI agents or tools; the repository workflow
  rejects them (`vfxtool check-coauthors`, which knows the names and the addresses
  that the tools write, so that a person called Claude or Devin is not refused).
- Code comments, commit messages and pull requests are written in
  **English**. User-visible texts go through the translation catalogues in
  [`shared/i18n`](../../../shared/i18n) and are available in English and Simplified
  Chinese.
- Documentation is written in **English with a Simplified Chinese translation**:
  every document of `docs/`, and every `README.md` and `CONTRIBUTING.md`, has a Chinese
  counterpart (see [Documentation languages](#documentation-languages)). `AGENTS.md`, which
  coding agents read, is the one Markdown file in English only.
- Every source file starts with the Apache-2.0 license header used in this
  repository. Check with
  `docker run --rm -v "$PWD:/github/workspace" apache/skywalking-eyes:0.9.0@sha256:cd89ccbbcba2e87d3fb0e34b156b1da208d6c5ac1ada4e2d335e920022c765b8 header check`
  and add missing headers with `header fix`.
- Runtime dependencies must be licensed under terms compatible with the Apache
  License 2.0.
- Behaviour shared by the layers — the vfox CLI contract, screens,
  design tokens, translations, icons, settings — is specified in this `dev/`
  directory and in [`shared/`](../../../shared/). Change the specification together with the code.
- Files use UTF-8, LF line endings and a final newline (see
  [`.editorconfig`](../../../.editorconfig) and [`.gitattributes`](../../../.gitattributes)).
- Binary files are not committed. Upload screenshots and other images to an
  image host and link them (see [Screenshots](#screenshots)); generate binary
  build inputs, such as the logos of the Windows package, at build time.
  CI rejects binary files.

## Workflow

To set up a machine (Ubuntu 26.04, on its own or in WSL2), or to work in the dev
container, see [Development environment](environment.md).

1. Open an issue or comment on an existing one before large changes.
2. Create a branch from `main` and keep pull requests focused.
3. Run the checks of the Go code as the jobs `lint`, `unit` and `screens` of CI run them (the web interface
   has its own, see [Web interface](#web-interface)); they are listed in the
   [mygo README](implementation-mygo.md#everyday-commands):

   ```sh
   cd mygo
   golangci-lint fmt --diff
   golangci-lint run && golangci-lint run --build-tags e2e
   go vet ./...
   ../shared/scripts/test-mygo.sh && vfxtool coverage coverage.out
   go test ./ui -run TestTheScreensAreWithinTheBudgets
   ```

   [`shared/scripts/test-mygo.sh`](../../../shared/scripts/test-mygo.sh) runs the unit tests as CI does:
   with the race detector, but for the packages that start no goroutine (`ui/picture` and `phone/screens`),
   which it runs without, and with half an hour for each of the two runs. A third run takes the tests that hold the time of a frame to a
   budget (the pictures, the pages and the controls of the desktop, the screens of the phone: the list `timed` of the script), without the
   race detector and without the counters of the coverage, under which they skip, as both slow down the code that their budgets are held to,
   and one package after another, so that no test is timed beside another; its results are never taken from the cache of the tests
   (`-count=1`), which would replay the times of an earlier run. A budget is the number of the machine that it was set on, and a
   test stretches it for the machine that it runs on, up to three times, by how much slower that machine paints an empty window and does a
   fixed amount of the work that drawing asks of the processor (`mygo/internal/testsupport/frametime`; `go test -v` logs the machine and the
   budgets that it gave): a runner of CI, or a computer that other work keeps busy, is held to what a frame costs it and not to what it
   costs a faster one, and a frame that costs more than three times its budget is over it. The frames in which a page is drawn for the
   first time or a dialog opens cost more on fewer processors, which that measure does not see: on the runners of CI the 95th percentile of the
   page of the projects as it is shown is 7 to 9 ms with 4 processors, 8 to 9 with 2 and 14 to 15 with 1, and that of the notes of a release
   opening 9 to 13, 11 to 14 and 16 to 20 ms, against the 16 ms of their budgets. The application is kept to four
   processors (`limitProcessors` of `main.go`), so a test that times frames keeps its process to four at the most while it runs, as a runner
   with more would time them faster than the application draws them, and with fewer the budgets stretch by how many times fewer than four
   the process has: 4/3 with three and 2 with two. With one, the tests skip and say why: painting, the collector and the goroutines of the
   program take turns on it, and a budget stretched that far would hold nothing. The two stretches multiply, and only the speed's is held
   to three times, so that a test that runs is stretched six times at the most; the tests that stretch by a rule of their own (the overview
   of the desktop, the projects tab and the pages of the plugins of the phone) stretch for the processors in the same way, their ratios to
   the frames that they are drawn beside too; the log of each measure says both, and how many processors the process had (`GOMAXPROCS`). A
   container of two processors, such as the sandbox's, or a runner of three is held to what a frame costs it and not to what it costs four.
   `TestTheProcessorsOfTheBudgetsAreThoseThatTheApplicationIsKeptTo` fails when the four of the budgets and the cap of the application
   differ. A plain `go test -race ./...` runs those
   two under the detector as well, several times slower, and stops a package at the ten minutes that `go test`
   gives it by default, which the tests of the screens of the desktop (`ui`) ran past under the detector on the
   runners of CI.

   To run every check, the end-to-end tests and the packaging without installing
   anything but Docker, and without any risk for the vfox installation on your
   machine, use the sandbox, `vfxtool sandbox all` (see
   [shared/sandbox](sandbox.md)).

4. Describe what changed and how you tested it in the pull request. Include
   screenshots for visual changes, in light and dark themes.

## The phone app

The phone app is [`mygo/phone`](../../../mygo/phone), built for Android by the mygo CLI
([Packaging the phone app](packaging-android.md)). On a machine that has the tools that
[`mygo/phone/versions.env`](../../../mygo/phone/versions.env) pins, or in the
[dev container](environment.md#the-dev-container), which has them, build it from the root of
the repository:

```sh
vfxtool prepare --root mygo
vfxtool appicon mygo/phone/resources
cd mygo/phone && mygo build -platform android/amd64
```

`vfxtool prepare` collects the translations, the icons and the licenses that the `mygo` module compiles in
and the phone app imports, and `vfxtool appicon` writes the icons of the app; git ignores both (the dev
container runs both when it is created). The APK and the AAB land in
`mygo/phone/dist/android/`, signed with the debug key of the machine. To look at the screens on
Linux without an emulator, `go run ./phone` from `mygo/` opens the app in a window of a phone's
size. To pair it with the desktop application on an emulator, see
[Run the app](environment.md#run-the-app).

Neither is needed to check a change: [`phone.yml`](../../../.github/workflows/phone.yml) builds the
app for every change of `mygo/`, `shared/` and the actions of the repository, drives it on an emulator against the fake vfox and keeps
the APK, the screenshots, the logs and the memory as artifacts of the run, so the Android build and
emulator, which take a lot of a computer, can stay in CI.

## Continuous integration

| Workflow | Runs on | Checks |
| --- | --- | --- |
| [`repository.yml`](../../../.github/workflows/repository.yml) | every change | No `Co-authored-by` trailer of an AI agent or tool, license headers (SkyWalking Eyes), workflows (actionlint), the shell scripts of `shared/scripts` (ShellCheck, from the pinned release: `shellcheck -S warning shared/scripts/*.sh`), vfxtool (`gofmt`, `go vet`, `go test`; its tests that drive Chrome fail where there is none, as `VFOX_PLUS_REQUIRE_CHROME=1` is set there, and skip on a computer that has none), documentation languages and links (`vfxtool docs-check`), Markdown (markdownlint), shared JSON, no committed binary files, and the [workflow that plugin repositories call](profiles.md) on a plugin of the repository |
| [`memory.yml`](../../../.github/workflows/memory.yml) | the end of the `mygo` or `phone` workflow, on pull requests | One comment on the pull request with the memory of the application, and the difference from `main` (see [Memory in pull requests](memory.md#memory-in-pull-requests)) |
| [`mygo.yml`](../../../.github/workflows/mygo.yml) | `mygo/`, `shared/`, `snap/`, `.github/actions/`, `.github/census-matrix.json`, and every night | Formatting and lint (golangci-lint, with and without the end-to-end build tag) and the web interface in one job, and the unit tests in another, with the race detector where code starts goroutines and without it where none does (`shared/scripts/test-mygo.sh`), and the coverage gates, the licenses of the Go modules, end-to-end scenarios that drive the built application against captured output and against the real vfox, the real vfox in [development containers, in a distribution of WSL and on hosts over SSH](environments.md#tests), and the sign-in of the SSH clients of Windows and macOS, the installation of vfox from the installed Windows package, and of the latest vfox from GitHub with the SDKs that other tools installed found on runners of Linux, macOS and Windows, the [activation of each shell](vfox-cli-contract.md#activating-a-shell) and the [health check](vfox-cli-contract.md#health-aliases-and-linked-versions) with the real vfox on Linux, macOS and Windows, the Docker image of the gateway built and run against the application, and built on an ARM machine, the web interface driven in a headless Chrome against the application and the gateway, through its flows and the census of its pages ([Auditing the interface](#auditing-the-interface)), the memory measurement, the application against the fake vfox on Windows and its icon in the tray there and on GNOME, the census of the screens of the desktop, on Linux in every run, and on Windows (Server 2025 and 2022, and 11 on ARM) and on macOS (26 and 15, and 15 on Intel) in a push to `main`, in the run of every night and in a run started by hand, while a pull request that changes what draws the screens takes a reduced set on Linux, Windows and macOS, and any other pull request none beside Linux ([Auditing the interface](#auditing-the-interface)), release build with a smoke test, `.deb` and `.tar.gz` for amd64 validated with lintian and installed into a clean Ubuntu container, the classic snap packed from that `.deb` on core26 and started, and the arm64 `.deb` and `.tar.gz` validated with lintian and by the machine type of their program, as no arm64 machine installs them, unsigned `.msix` and `.msixbundle` for Windows 11 (x64 and arm64) validated with `vfxtool validate-msix` on Linux, signed there by a real osslsigncode in the test of `vfxtool sign-msix`, and validated plus installed/uninstalled on Windows Server 2025 (x64) and Windows 11 on ARM (arm64) |
| [`sandboxes.yml`](../../../.github/workflows/sandboxes.yml) | `mygo/sandbox/`, `mygo/versions.env`, `shared/sandbox/`, `shared/scripts/test-mygo.sh`, `shared/tooling/` | Builds the Docker sandbox and runs its parts in it (`vfxtool sandbox check`, `e2e` and `package`, and the four groups of the census), each in a job of its own |
| [`phone.yml`](../../../.github/workflows/phone.yml) | `mygo/`, `shared/`, `.github/actions/` | Builds the APK and the AAB of the [phone app](#the-phone-app) for the x86_64 emulator, signed with the debug key, and drives it on an emulator against the fake vfox: it pairs the app with the desktop application through the deep link, visits its four tabs, checks that a restored backup of it asks to pair again, and measures it cold (the median of five starts) and paired (see [The phone app](memory.md#the-phone-app)); on a second emulator, whose back camera shows the pairing code of the computer, it has the app read that code and pair, and picks, previews, applies and undoes a plan and searches its command palette in English and in Chinese (see [Continuous integration](packaging-android.md#continuous-integration)); and in a run started by hand takes the pictures of its guide, against a machine with every official plugin ([Screenshots](#screenshots)). A job on a Windows runner rehearses the signing of the APK of the release ([Signing status](packaging-android.md#signing-status)) |
| [`devcontainer.yml`](../../../.github/workflows/devcontainer.yml) | `.devcontainer/`, `.github/devcontainer-cli/`, `mygo/versions.env`, `mygo/phone/versions.env`, `shared/scripts/android-build.sh`, `shared/scripts/maven-central-mirror.gradle` | Builds the [dev container](environment.md#the-dev-container), starts it the way an editor does and uses it: the tools against the pinned versions, lint, the end-to-end scenarios in the virtual display, the build of the phone app, and the checks that use Docker |
| [`settings.yml`](../../../.github/workflows/settings.yml) | every Monday, and by hand | The settings of the repository on GitHub that the release relies on, against [The settings of the repository](repository-settings.md) (`vfxtool check-settings`) |
| [`release.yml`](../../../.github/workflows/release.yml) | by hand, from `main`, or a `v*` tag; a pull request that changes what it builds with, as a rehearsal ([Release](#release)) | Sets the version and commits it to `main`, tags `v<version>`, packages and publishes the GitHub release that the self-update check reads, with the phone app's APK and the Linux arm64 packages |

Dependabot keeps the Go modules, the npm packages, the GitHub Actions, the images
of the Dockerfiles and the features of the dev container up to date; actions
are pinned to commit SHAs, and the tools that the workflows run as images
(markdownlint, SkyWalking Eyes) to their digest. The images of the Dockerfiles are
named by tag and digest: their bases, and the official images of Go and golangci-lint,
which the gateway, the sandbox and the dev container take their Go and golangci-lint
from; one pull request raises an image in every Dockerfile that has it, and a test of
vfxtool holds Go to the `go` line of `mygo/go.mod` and golangci-lint to the
`GOLANGCI_LINT_VERSION` of `mygo/versions.env`, which the `lint` job installs.
The npm packages are those of the web interface and the dev container CLI, which
[`devcontainer.yml`](../../../.github/workflows/devcontainer.yml) installs with
`npm ci` from the lock file of
[`.github/devcontainer-cli`](../../../.github/devcontainer-cli/package.json). What
Dependabot does not read is pinned in [`mygo/versions.env`](../../../mygo/versions.env)
and [`mygo/phone/versions.env`](../../../mygo/phone/versions.env) and raised by hand:
the tools by their version and the checksum of their download, and Snapcraft by its
revision in the Snap Store, which is the same build for ever. The workflows download the
archives of the releases with `gh release download`, through the API of GitHub, and check
them against those checksums (`sha256sum --check`, and `shasum -a 256 --check` on macOS,
which has no `sha256sum`); a Dockerfile downloads them with `ADD --checksum`. The version of Go is
the one that the `go` line of `mygo/go.mod` asks for, and is pinned nowhere else: every job
of CI sets it up from a `go.mod` (`go-version-file` of `actions/setup-go`), and a test of
vfxtool keeps the `go` line of `shared/tooling/go.mod` and the images of Go of the
Dockerfiles at it, so that a change of one without the others fails. That line is the
source because both of what raises a version read it, Dependabot (with the modules) and
`setup-go`, where a version in `mygo/versions.env` was a copy that only a person raised. A
checkout of the repository drops its token (`persist-credentials: false`), so that
the code that a job runs after it cannot read the token from `.git/config`; only the
job of the release that pushes keeps it (a test of vfxtool checks every checkout).

Code scanning is the default setup of CodeQL, which has no workflow file in the repository: it analyzes `actions`, `go` and
`javascript-typescript` on every push to `main`, on every pull request and every week. When it finds a language that it does not
analyze yet, it starts a run that only validates it (the workflow of that run says `VALIDATION RUN ONLY`), takes the language in
when that succeeds and drops it when it fails.

The workflows install their Ubuntu packages with
[`install-linux-packages`](../../../.github/actions/install-linux-packages/action.yml), which
keeps the downloaded archives in a cache (one for each list of packages and each
week) and downloads what the cache lacks eight files at a time, continuing what was cut
and trying the next mirror when one is slow or sends more bytes than the file has (it is
dropped at the first byte past the end, and what it sent is removed), in 15 minutes at most. The Ubuntu mirror of
the runners is slow for some of them at times: on 2026-10-23 a job got 40 KB/s for a
connection while others downloaded 90 MB in seconds. apt does not check an archive that is in the
directory, so the action checks every archive by its hash. A run that cannot finish
saves what it downloaded, so that the next one gets further. A job whose result is
released passes `cache: false`, and the action then restores and saves nothing: restoring
an entry of the cache unpacks whatever it holds, wherever its names say, which the hashes of
the archives do not cover.

Two more actions of the repository hold the steps that many jobs run.
[`build-vfxtool`](../../../.github/actions/build-vfxtool/action.yml) builds vfxtool into
`$RUNNER_TEMP/vfxtool` with the Go of the job, and
[`prepare-assets`](../../../.github/actions/prepare-assets/action.yml) builds it and runs
`vfxtool prepare --root mygo`, with the npm package of the icons in a cache by
`shared/icons.json`, which pins its version and its checksum. The test that holds the tasks
of the sandbox to the jobs of CI (`TestTheTasksRunWhatTheJobsOfCIRun`) reads the steps of
these actions as steps of the jobs that use them.

The builds of the phone app, in `phone.yml`, `devcontainer.yml` and `release.yml`, read Maven
Central at Google's mirror of it, `https://maven-central.storage-download.googleapis.com/maven2/`,
which serves its files as they are: Maven Central answers `429 Too Many Requests` to the runners
of GitHub, on purpose, for the traffic that they make, and the rehearsal of a release failed on it
three times in a row on 2026-12-07. The workflows name the mirror in `VFOX_PLUS_MAVEN_MIRROR` (the
dev container job hands it into the container), and
[`shared/scripts/android-build.sh`](../../../shared/scripts/android-build.sh) puts the init script
[`maven-central-mirror.gradle`](../../../shared/scripts/maven-central-mirror.gradle) into the Gradle
user home for the build ([Continuous integration](packaging-android.md#continuous-integration) of the
phone app). Without the variable, as on your machine, it does not, and Gradle reads Maven Central
itself.

A pull request that rebuilds the application gets a comment with its memory and
the difference from `main`, which the next commit replaces instead of adding
another one. A change that is more than the noise between CI runs is in bold; read
[Memory in pull requests](memory.md#memory-in-pull-requests) before you trust a small
one.

## Release

A release is one manual run of the Release workflow:

1. Actions, Release, Run workflow. Keep the branch `main`: the job refuses any
   other branch. Type the version without the `v`, for example `1.0.0`.
2. The job checks the request before it changes anything. The version must have
   the form `major.minor.patch`, with a minor and a patch number below 100 (they
   make the `versionCode` of the phone app, see [Versions and
   updates](packaging-android.md#versions-and-updates)), be newer than the newest
   tag, and have no tag yet. The four repository variables of the signing must be
   set ([Signing the release](packaging-windows.md#signing-the-release)); the
   secrets of the `release` environment can be read only by the job that signs, which
   checks them first. The release vets and smoke-tests the build, but runs no tests, so
   [`mygo`](#continuous-integration), `phone` and `repository` must have passed for
   the released commit (`vfxtool check-ci mygo.yml phone.yml repository.yml`):
   `repository` runs the tests of vfxtool, which include those of the code that
   makes the release. Only a run of a push to `main`
   of this repository counts: not a pull request, also not one from the branch
   `main` of a fork, and not a run started by hand. A run started by hand has a
   concurrency group of its own in each of the three workflows, so that it does not
   cancel the run of the push, which the gate would then find cancelled. When the released commit has
   no run of a workflow, because it changes nothing that the workflow runs on, the
   run of its latest ancestor that has one counts, provided no commit in between
   changes such a path; the commit of an earlier release that set the version is
   passed over, as it starts no run (below). A run that has not passed, or a commit that no run has
   tested, stops the release, and the job names both.
3. The build job sets the version in `mygo/VERSION`, in the `Version` constant of
   `mygo/ui/app.go`, in the `version` of `mygo/phone/mygo.json`, and in the `<releases>` list of the
   [metainfo](../../../shared/packaging/linux/dev.vfox.VfoxPlus.metainfo.xml), and
   commits that in the name of the person who started the run. It builds the
   packages that [`mygo.yml`](#continuous-integration) builds, for amd64 and for
   arm64, the Windows `.msix` packages with the publisher of their certificate, the
   APK of the phone app, which the next step signs, and the classic snap from `snap/snapcraft.yaml`. It pushes
   nothing.
4. The `sign-windows` job, which waits for the approval, signs the Windows packages
   with Artifact Signing and installs the bundle to check it ([Signing the
   release](packaging-windows.md#signing-the-release)). It signs the APK with the
   release key too ([Signing status](packaging-android.md#signing-status)). It
   builds the `vfxtool` that it runs from the commit of the run: the build job ran
   code that is not ours (the mygo CLI, Gradle, snapcraft as root), so no program
   that it made runs in the job that holds the identity of the release. The
   packages that it made are signed as they come: a signature says that this
   workflow made them. Neither this job nor the publish job restores anything from
   the Actions cache: the build job can write to it, and an entry that is restored
   is unpacked over whatever files it names. So `setup-go` and the signing action
   run without their caches, which a test of vfxtool holds every job with
   credentials to. Nor does the build job of a release, whose packages are signed as
   they come: every job that runs on `main` can write the entries that it would read.
   So its `setup-go` and `install-linux-packages` use the cache in the rehearsal on a
   pull request alone (below), which signs and publishes nothing, which a test of
   vfxtool holds the job to.
5. The publish job checks the files of the release and attests the Linux packages.
   It takes the version commit of the build job only when it is the commit that it
   derives itself: `vfxtool check-version-commit` accepts a commit whose only parent
   is the commit of the run, whose message is `Release v<version>`, and whose tree is
   that of the commit of the run with the four files that carry the version as
   `vfxtool set-version` writes them, down to their modes, and nothing else, because
   the build job hands the commit over in an artifact, `main` has no protection, and
   this job pushes to it. (The author and the dates of the commit are the build job's:
   the date of the entry in the release list, which the build job sets the day it
   starts, is the only thing that the check takes from the commit. A release list
   that has an entry for the version already, written by hand in whatever order of
   its attributes, gets no other, and the check takes nothing from the commit then.)
   A run that sets no version has no commit, and its files must say the version
   already.
   Only then does it push the commit
   to `main`, tag `v<version>`, and publish the GitHub release with
   `--generate-notes`. The release holds the `.deb` and the `.tar.gz` of Linux for
   amd64 and for arm64, the APK, the snap (amd64), and the signed `.msix` of each
   architecture with the signed `.msixbundle`. The self-update check reads the
   `.deb`, the `.snap` or the `.tar.gz` that suits how the copy was installed (see
   [Self updates](architecture.md#self-updates)), and the `.msix` or the `.msixbundle`;
   the rest is for manual use.

The APK is signed with the release key, the same one for every release (see [Signing status](packaging-android.md#signing-status)): a release installs over the one before it, and the job refuses to run without the key. The secrets of the release and the signing identity are in the `release` environment. A run waits there once, for an approval from a member of `@version-fox/vfox-maintainers` or `@version-fox/vfox-committers`, before `sign-windows` signs the Windows packages and the APK: the publishing follows without a second approval. Who approves, that the person who starts a run may approve it (the one maintainer starts and approves every release) and that an administrator may start it without the approval are settings of the environment on GitHub. [The settings of the repository](repository-settings.md) records them, and that `main` has no rule set and no protection, so that nothing refuses the push of the version commit; [`settings.yml`](../../../.github/workflows/settings.yml) checks them every week, and fails while one of them is not as the document says or would break the release.

Set `dry-run` to build, sign and install everything without attesting the Linux
packages, pushing, tagging or publishing: an attestation is public and stays, and
would vouch for packages that no release holds. Start a release that way first
when its signing or its secrets change. The signing
of the APK is rehearsed before that, on every change, by the `signing` job of
[`phone.yml`](../../../.github/workflows/phone.yml), with the script of the release and a key
that the job makes: what a dry run adds is what only the release has, its secrets, the steps of
Azure and the approval ([Signing status](packaging-android.md#signing-status)).

A pull request that changes what the release builds with rehearses it, without a secret: the
workflow itself, the code of the release in vfxtool, the tools that make the packages, the
packaging, and the build of the phone app, with the versions that it pins and the Go modules
that it compiles (the paths of `pull_request` in
[`release.yml`](../../../.github/workflows/release.yml)). The build job runs as it runs for a
release, with every ABI of the phone app and the Snapcraft of its revision, on the version
after the newest one (`vfxtool check-version` gives it, and `set-version` writes it and makes
the version commit), and with a publisher of its own in the place of the subject of the
certificate. It leaves out the gate of `check-ci` and the check of the variables of the
signing, and checks at its end what the publish job checks before it pushes: the version
commit (`check-version-commit`) and the files of the release (`check-assets`), with the
unsigned packages standing in for the signed ones. `sign-windows` and `publish` do not run, and
the job that runs names no environment, reads no secret but the token of the run and has no
permission to write, which a test of vfxtool holds the workflow to. What a rehearsal cannot
reach is what only a release has: the approval, the login to Azure, the signing, the
attestation and the push.

The version commit starts no CI run on `main`, because GitHub starts no workflow
for a push made with a workflow's own token. So no test runs on that commit: the
next release counts the runs of the commits before it, and `check-ci` passes the
version commit over, whose message and changed files it knows.

Pushing a `v*` tag runs the same jobs without setting the version: the commit of
the tag must say the version already, or the job refuses it.

If a run fails before the push, nothing has changed on GitHub: fix the cause and
run it again. If it fails after the push, the version commit may already be on
`main`. The next run finds the files saying the version, and does not commit
again. Delete what the failed run left behind: the tag, with `git push origin
--delete v<version>`, and the release if one was published, with `gh release
delete v<version>`. Then run again.

## Documentation languages

Every Markdown document lives under `docs/`, first by language, then by
audience, with English canonical and Simplified Chinese translated in the same
pull request. The Chinese translation follows the English section by section,
keeping code blocks, command lines, file paths and the glossary of
[i18n.md](i18n.md) unchanged.

| English (canonical) | Simplified Chinese |
| --- | --- |
| `docs/en/user/*.md` | `docs/zh-CN/user/*.md` (same base name) |
| `docs/en/dev/*.md` | `docs/zh-CN/dev/*.md` (same base name) |

User guides (`user/`) are for people who run vfox-plus: installing, using the
desktop application, the browser and the phone app. They never mention
building from source, the repository layout, the vfox CLI contract or any
other developer topic. Developer specification (`dev/`) is for contributors:
architecture, contracts, UI and design specifications, packaging and tooling.

The repository root and the source directories keep only thin entry points
(`README.md` and `CONTRIBUTING.md`, `mygo/README.md`, and the `README.md` of `shared/` and of
its folders) that link into `docs/`; the substance lives in `docs/`. `AGENTS.md`, the
instructions for coding agents, is the one Markdown file that has no counterpart, and
`vfxtool docs-check` does not ask it for one.

Each document links to its counterpart at the top (`[简体中文](…)` in English,
`[English](…)` in Chinese) and `vfxtool docs-check` verifies the mapping; the
repository workflow fails when a document has no counterpart. Future documents
follow the same table: add both files together.

`vfxtool docs-check` also checks the links of every Markdown document: a relative
link, an image or an HTML `href` or `src` (double-quoted, single-quoted or bare) must go
to a file or a directory of the repository, and the anchor of a link to a Markdown
document must be one that GitHub gives it, from its headings (`## 在 Windows 11 安装`
is `#在-windows-11-安装`) or its HTML `id`s. A link whose path leaves the repository is
an error, because GitHub resolves it against `/OWNER/REPO/blob/BRANCH/`, where no
file of the repository is: `../docs/x.md` from `README.md` is a page that is not there.
The two pages of GitHub that the repository links to are the exception, `../../releases`
and `../../issues` from the root, and so everything below them (`../../issues/123`),
which GitHub resolves against the URL of the repository; from `docs/en/dev` they are
`../../../../../releases` and `../../../../../issues`. Links to addresses, such as
`https://`, are not followed.

## Markdown

CI checks every document with [markdownlint](https://github.com/DavidAnson/markdownlint),
configured in [`.markdownlint.yaml`](../../../.markdownlint.yaml). Run the check
before you push, with the image that CI uses (pinned by its digest):

```sh
docker run --rm --volume "$PWD:/workdir" \
  ghcr.io/igorshubovych/markdownlint-cli:v0.50.1@sha256:a5c590cf2782823187f45dc49c40c0e51c7343133b0a3a49b293767e58f88767 \
  --ignore-path .gitignore "**/*.md"
```

Two habits matter most:

- **Write a URL in angle brackets**, `<https://vfox.dev/>`, or as the target of a
  link, `[vfox](https://vfox.dev/)`. GitHub turns a bare URL into a link up to
  the next space, so the `)` after it, and in Chinese text the full-width `）`, `，`
  and `。`, become part of the address and the preview shows a wrong URL.
- **Close every link with `]`**: `[text](target)`. A `[text(target)` is no link and
  shows as it is; `vfxtool docs-check` fails on it.

A `|` ends the cell of a table even inside code; write `\|` there.

## Common changes

### Texts

Add or change messages in [`shared/i18n/app_en.arb`](../../../shared/i18n/app_en.arb)
with a `description` (and placeholder metadata), then translate them in
[`app_zh.arb`](../../../shared/i18n/app_zh.arb). See [docs/i18n.md](i18n.md),
including the glossary. The desktop application and the phone app both read them,
from the copies that `vfxtool prepare --root mygo` makes in `mygo/assets`: run it
again before the tests, which read the copies, and fail where a copy is not the file
of the repository.

### Icons

Add the Material Symbol to [`shared/icons.json`](../../../shared/icons.json) under a
name that describes its meaning, with the name of the symbol as at
<https://fonts.google.com/icons> (`history`, `folder_open`). Nothing else is to be
added: `vfxtool prepare` cuts the SVGs out of the pinned npm package when it builds,
and fails, naming the icons, for a symbol that the package does not have.

The phone app takes its symbols from the same package, through the same embedded icons, so nothing is
added for it. Its launcher icon is drawn by `vfxtool appicon mygo/phone/resources`: the files
`icon.png` and `icon-foreground.png`, which [`mygo/phone/mygo.json`](../../../mygo/phone/mygo.json)
names (see [Application icon](design-system.md#application-icon)).

To move to a newer version of the package, change `version` and `sha512` in the
`source` of that file. The registry says the checksum in base64; the file wants it
in hexadecimal:

```sh
version=1.2.98
curl -fsS "https://registry.npmjs.org/@iconify-json%2fmaterial-symbols/$version" |
  grep -o '"integrity":"sha512-[^"]*"' | cut -d- -f2 | tr -d '"' | base64 -d | od -An -v -tx1 | tr -d ' \n'
```

### Web interface

The web interface is TypeScript built with Vite, in [`mygo/web`](../../../mygo/web).
Its build bundles the page into the single `mygo/gateway/webapp.html` that the gateway
embeds: edit the sources, run `npm run build` there, and commit the page
with them. `npm test` runs the unit tests of the page; `npm run dev` serves it
with hot reload against a running application (see
[Node and the web interface](environment.md#node-and-the-web-interface)).
The Go tests in `mygo/gateway` still guard the contract of the built page: the
design tokens and the springs, which fail when the theme moves without them,
and the favicon placeholders. Copy of the page lives in its i18n catalogs
(`mygo/web/src/i18n-*`), typed per language, not in `shared/i18n`; tests keep the words
that it shares with the desktop the same ([i18n](i18n.md#using-the-catalogues)). A test that needs what a checkout may not have (the icons that `vfxtool prepare` cuts,
or a shell of Unix) skips on your machine and fails where `CI` is set (`mygo/web/src/needing.ts`): a skip is a green run that checked nothing.

### vfox output

When vfox changes, recapture the fixtures with
`vfxtool capture` and follow
[`shared/fixtures/README.md`](fixtures.md). Document the change in
[docs/vfox-cli-contract.md](vfox-cli-contract.md).

### Diagrams

Draw a diagram in [Mermaid](https://mermaid.js.org/), in a fenced `mermaid`
block that GitHub renders; do not draw it as text art and do not commit an
image. The diagrams of the [architecture](architecture.md),
the [fixtures](fixtures.md) and the [remote protocol](remote-protocol.md#tasks)
set the style: copy the front matter of one of them, which carries the theme, so
that every diagram looks alike in the light and the dark theme of GitHub, and give
it an `accTitle` and an `accDescr` for screen readers.

Colours stand for roles: indigo (`#E4E0FF`) the user interface and waiting,
orange (`#FFE9D0`) state, resources and running, teal (`#D9F2EA`) the core and
success, red (`#FFDAD6`) failure, grey (`#ECEBF3`) automation and what was
cancelled, ink (`#17123F`) what lives outside the application. Break long labels
yourself with `<br/>` (`wrappingWidth` only sets the widest line), write the angle
brackets of a placeholder as `#lt;version#gt;`, and give a subgraph a row of nodes
by chaining them with `~~~`. Look at the result with Mermaid 11 and 12 (the
[live editor](https://mermaid.live) or `mmdc`) before you commit: GitHub shows an
error instead of a diagram that it cannot parse.

### Screenshots

The images of the documentation are not committed: they are hosted on
[freeimage.host](https://freeimage.host), a free image host that needs no account (it
takes uploads with the key that it publishes for everyone), and linked.

**The desktop application.** `vfxtool sandbox screenshots` renders the pictures
into `dist/sandbox/mygo/screenshots/`, reproducibly, as Ubuntu 26.04 draws a window: in
GNOME Shell 50, which runs with no screen in a container of
[`gnome.Dockerfile`](../../../shared/sandbox/gnome.Dockerfile), with the settings of the Ubuntu
session (the package `ubuntu-settings`) and its Yaru themes, which GTK 4 takes through the settings portal of the
session, as on Ubuntu. On Wayland the window has the title bar that
GTK draws, with the buttons that Ubuntu puts in it (minimize, maximize and close: `button-layout` is
`:minimize,maximize,close`) and its shadow, over the default wallpaper of Ubuntu. A picture of the dark theme
is taken with the desktop in its dark style (the GTK theme `Yaru-dark`, the color scheme `prefer-dark`), so its title
bar is dark, and so is the wallpaper. GTK 4 draws a window with no theme at all once the style changes while the window
is open, so the pictures are taken in two sessions, one that starts in the light style and one that starts in the dark
style, which run the same scenarios: each takes the pictures of its style, and leaves the others to the other.

The end-to-end build and a static `vfxtool` are built in the sandbox image (the task `screenshots-build`). The container
of the shell, which has no network, runs `vfxtool gnome-session` with the monitor and the settings that the pictures
need (`SessionArguments` in
[`shared/tooling/internal/screenshots/capture.go`](../../../shared/tooling/internal/screenshots/capture.go)), and
`vfxtool screenshots` in that session. It starts the end-to-end build thirteen times against the fake vfox, drives it to
every page through the automation plugin of mygo, and when the page has settled asks the shell where the window is (a
client on Wayland does not know) and for a picture of that part of the screen (`org.gnome.Shell.Screenshot`, which the
shell serves in unsafe mode). The session is set so that nothing but the window is in the picture: no banner of a
notification, no animation, no blanking of the screen, and a window that opens as large as it asks, not maximized.
`vfxtool screenshots` refuses a session that has not those settings, so run it through `vfxtool sandbox screenshots`.

CI does not take the pictures, and the scenes wait for what the pages say: the list of the notices, the percent of a download
(`automation.Tree.Downloading` reads the three ways in which the window says it: *Downloading 45%* in the rows of a version, *Download
45%* on the conveyor, *Running · 45%* in the list of the tasks), the texts that a scene presses. A change of those words, or of the
order of a page, can stop a scene or leave its page where a press moved it: after one, run `vfxtool sandbox screenshots` once (about
five minutes) and look at the pictures of the overview. The scene of the conveyor ended at 30 s that way when the list of the
tasks changed its words, and the Chinese picture of the overview was taken scrolled.

The pictures show a machine that has every official plugin of vfox, with several versions of
each (`VFOX_PLUS_FAKE_INVENTORY=official`, see [the fake vfox](fixtures.md#the-fake-vfox)), and
five projects: `polyglot-monorepo`, whose `.vfox.toml` asks for all twenty plugins and misses four
versions, and `payments-api`, `mobile-app`, `ml-research` and `legacy-services`, which use a few
that are installed. Its lists are long, so the window of these pictures is 1280 by 1120 dp, taller
than the 1280 by 820 dp that the application opens in, except in the
run of the registry and the settings and in the compact ones. The monitor of the shell is 1440 by 1300 px, which
shows the tallest window whole, with its title bar of 37 px, under the panel of 32 px. A picture is the window
with its title bar and its shadow, and 48 px of the wallpaper around it on every side: 1376 by 1253 px for
the tall window, 1376 by 953 for the one that the application opens in. A window that the monitor leaves no such margin around
fails the run instead of being cut short. The machine has the SDKs that other
tools installed too (`VFOX_PLUS_E2E_MACHINE=1`), which the application lists by SDK.

| Run | What it shows |
| --- | --- |
| the toolchain | the toolchain and the versions of Node.js that can be downloaded, the overview with the labels of the navigation, and the versions of Java and of Node.js in the dark theme: `toolchain`, `download`, `dark-expanded`, `dark-toolchain`, `dark-download` |
| the registry and the settings, in the window that the application opens in | `plugins`, `dialog`, `settings`, and the settings in Simplified Chinese, `zh-settings` |
| `VFOX_PLUS_FAKE_DELAY=20` | an installation in progress, `installing`, the conveyor of the overview with others waiting behind it, `conveyor`, and the list of the tasks, `tasks` |
| the projects | the projects, and the overview at its top, with the title of the page and what needs attention, in both themes and languages: `projects`, `overview`, `dark-overview`, `zh-overview`, `zh-projects` |
| `VFOX_PLUS_E2E_SHELLS=windows` | the overview with all the findings of the doctor, `system-overview`; what a version that changed says, `finding-drift`; the SDKs of the computer that vfox does not manage, `system`; the shells of Windows, Windows PowerShell opened, `terminals`; and those that the computer lacks, opened, `terminals-more` |
| `VFOX_PLUS_E2E_ENVIRONMENTS` | two distributions of WSL and a development container beside the computer, and an SSH host of the settings: the overview of one distribution, `environment`, and the list of them all, `environments` |
| a computer without vfox, whose releases the pictures serve | the page that says so and offers to install it, `vfox-missing`, and what installing it would do, in English and in Simplified Chinese: `install-vfox`, `zh-install-vfox`, and in English with the ways that need an administrator opened, `install-vfox-more`; with *Advanced* opened, `install-vfox-advanced` and `zh-install-vfox-advanced`, and with a version typed in its field, `install-vfox-chosen` |
| the profiles | what vfox-plus offers for the plugins that it knows, Java, Flutter and Node.js: `java-installed`, `java-available`, `java-choose`, `java-temurin`, `java-install-name`, `java-all`, `flutter-available`, `options`, `options-mirror`, `zh-options`, `zh-java-available`, `options-aliases`, `alias-set`, `link-manual` |
| Python | the options of Python and the filter of the GraalPy builds: `python-options`, `python-install-method` and `python-graalpy-community`, and in the dark theme `dark-python-options` |
| `VFOX_PLUS_E2E_WINDOW=540x960` | the compact layout, where the window is narrower than 600 dp, and as wide as the emblem in the middle of the wallpaper, which would show around a narrower one: the overview scrolled to what is in use and the page of a plugin, `compact-overview`, `compact-detail` |
| the same, with Java | the distributions of Java in the compact layout: `compact-java` |
| `VFOX_PLUS_E2E_ADDRESSES=192.168.1.20`, on the default machine of the fake vfox | the settings of other devices, as a person goes through them: the section while other devices are not allowed, the question that asks before they may connect, the settings that come with them, and the code that pairs a phone: `web-interface`, `web-allow`, `web-remote`, `web-pair` |
| the same, with the language chosen first | the same four in Simplified Chinese: `zh-web-interface`, `zh-web-allow`, `zh-web-remote`, `zh-web-pair` |

The end-to-end build can be told the addresses of the computer with `VFOX_PLUS_E2E_ADDRESSES`, a list
separated by commas, instead of reading them from the network interfaces. The pictures show `192.168.1.20`,
an address of the kind that a home network has, the same at every run and the address of no machine, and
a sandbox that has no network, and so no address of its own, still has one to pair a phone with. It can be
told environments that are not there, too: `VFOX_PLUS_E2E_ENVIRONMENTS`, a JSON array (see
[`mygo/environments_e2e.go`](../../../mygo/environments_e2e.go)), makes each of them run the fake vfox on
this computer, as it does the SSH hosts of its settings; one of the kind `ssh` can say why it cannot be
connected to (`Failure`). So that no picture depends on the programs of the machine, it finds no command on the PATH
for the plugins that could be added or the programs that the ways to install vfox need, but those that
`VFOX_PLUS_E2E_COMMANDS` lists, such as `python3=/usr/bin/python3,go=/usr/local/go/bin/go`
([`mygo/commands_e2e.go`](../../../mygo/commands_e2e.go)); and it plays the shells of the system that
`VFOX_PLUS_E2E_SHELLS` names (`linux`, `windows` or `darwin`; that of the machine without it) rather than those that
the machine has ([`mygo/commands_shells_e2e.go`](../../../mygo/commands_shells_e2e.go)); it looks for no SDKs
of other tools, but for those of the fake machine of its operating system
([`mygo/internal/fakemachine`](../../../mygo/internal/fakemachine/fakemachine.go)) where `VFOX_PLUS_E2E_MACHINE` is
set ([`mygo/installs_e2e.go`](../../../mygo/installs_e2e.go)); and installing vfox reads releases from the address of
`VFOX_PLUS_E2E_VFOX_RELEASES`, and from nowhere without it
([`mygo/releases_e2e.go`](../../../mygo/releases_e2e.go)). The machine of every official plugin has SDKs of its
own, which the plugins find, and `vfox doctor` has findings about it. The fake vfox and the folders of the projects
of the pictures are in `vfox-plus-demo` in the temporary directory, so that the pictures show the same paths at
every run; the command refuses to start while that folder is there already, and removes it when it ends, also when
a Ctrl-C or a SIGTERM interrupts it.

The scenarios of `vfxtool e2e-run` use the same build, and they need to see and to answer what the application does
outside of its window, which the elements of the window do not show. The end-to-end build has a variable for each,
and none of them does anything in the other builds: `VFOX_PLUS_E2E_CLIPBOARD` names a file that the application
writes what it copies to, as the clipboard gives it back (a runner has no program that reads the clipboard of its
desktop); `VFOX_PLUS_E2E_CHOOSER` names a directory in which the application asks, where it would open the file chooser
of the desktop (a window of its own, which no tool answers): it writes the options of the chooser to `question.json`
there (its title, where it starts, whether it saves a file or chooses a folder, the filter), and waits for a file
`answer` with the path that the person chooses, or an empty one for a chooser that is closed, and removes both once it
has the answer; `VFOX_PLUS_E2E_UPDATE_API` names the address that it asks for the newest release, which answers as the
API of GitHub does, where the other builds ask GitHub ([`mygo/ui/e2e.go`](../../../mygo/ui/e2e.go) and
[`mygo/ui/update_e2e.go`](../../../mygo/ui/update_e2e.go) for the window, and
[`mygo/updates_e2e.go`](../../../mygo/updates_e2e.go) for the web interface that the application serves, which
`vfxtool web-check` gives a stand-in of GitHub to, and which keeps nothing of what the stand-in answers, so that each flow
is answered with what the stand-in serves then). The programs that the application starts on the computer are
copies of `vfxtool` as well: run under any name but its own with `VFOX_PLUS_FAKE_LAUNCH_LOG` naming a file, it appends
the name it was started under, its arguments and its folder to that file as one line of JSON, and ends with 0, which is
how a scenario sees the terminal that *Open terminal here* starts (`x-terminal-emulator`, the first that the application
tries on Linux) and the editor of the settings; and `VFOX_PLUS_FAKE_LOG` names the file that the
[fake vfox](fixtures.md#the-fake-vfox) appends each command it is asked for to, with the folder it ran in, and
`VFOX_PLUS_FAKE_STATE` the file in which it remembers what it installed, uninstalled, added and removed, which its `vfox list`
then says, and what it used and unused globally, which its `vfox current` then says (the undo of a plan takes back only what it
sees the plan add and what is still as the plan set it). A scenario
that needs them gives `appsession.Config` a `Stage`
([`shared/tooling/internal/appsession/stage.go`](../../../shared/tooling/internal/appsession/stage.go)), which makes
the stand-ins and the files in the sandbox of the session, sets these variables, and reads what they hold
(`s.Calls()`, `s.Launches()`, `s.Clipboard()`, `s.AwaitChooser()`, `s.Answer(path)` and `s.Listed()`, the `vfox list` that the
fake says); the report of a failed
scenario lists what they hold. The scenario `features` of `e2e-run fake` is the one that uses them.

To take another picture, add a `c.shot(s, "name")` to the function of the run in
`shared/tooling/internal/screenshots/screenshots.go` (`toolchainPages`, `settingsPages`, `installing`,
`projects`, `findings`, `installingVfox`, `environments`, `profiles`, `pythonPages`, `compactPages`, `compactProfiles` or
`webInterface`). The steps before it click and wait the way a
person with a screen reader does, through the names that the user sees (the label
of a button, the key that a component gave it), so a renamed button fails the
scenario instead of taking a wrong picture. A list that builds only the rows near what it shows, as the list of
the plugins does, is turned with the wheel until the row shows (`choose`).

The README and the [user guide](../user/index.md) link `overview` (`zh-overview` in Simplified
Chinese), `projects` (`zh-projects`), `dark-overview`, `environments`, `conveyor`, `toolchain`,
`dark-download`, `installing`, `tasks`, `plugins`, `settings` (`zh-settings`), `compact-overview`,
`compact-detail`, `java-choose`, `java-temurin`, `flutter-available` and `options`; the web interface in a
browser, `web-wide-overview`, and on a phone, `webapp-en`, `web-phone-project` and
`web-phone-java-temurin` (`webapp-zh`, `web-phone-zh-project` and `web-phone-zh-java-temurin` in
Simplified Chinese; see below); and the Android app, `android-overview`, `android-projects` and
`android-sdk`. The [usage guide](../user/using.md) links `environments`, `projects` (`zh-projects`),
`system`, `java-install-name`, `options-mirror`, `install-vfox` and `install-vfox-advanced`, and `zh-java-available`, `zh-options`,
`zh-install-vfox` and `zh-install-vfox-advanced` in Simplified Chinese.
The [guide to other devices](../user/remote.md) links `web-allow`, `web-remote` and `web-pair` (with the
prefix `zh-` in Simplified Chinese), and the web interface on a phone: `web-connections-pair` and
`web-connections` (`web-zh-connections-pair` and `web-zh-connections` in Simplified Chinese). The
[guide to the Android app](../user/android.md) links the eleven pictures of the app, and the
[guide to the gateway](../user/gateway.md) the pictures of the gateway (see below). The other pictures are
there to look at when the interface changes; nothing links them.

**The web interface.** Render it with the end-to-end build of the application, in a virtual
display, and headless Chrome, in a language pinned for the picture, with the locale `C.UTF-8`
(`export LC_ALL=C.UTF-8`), as CI runs the web check: the pages fall back to `system-ui` and `monospace`,
which Chrome asks fontconfig for by the language of the locale, so that in a Chinese locale even the
English pages are drawn in a Chinese font. `vfxtool webheap` takes the screenshot of the page
that `--tab` opens (`overview`, `projects`, `toolchain`, `registry`, `tasks`, `settings`) or of a scene
that `--scene` plays: `home`, `map` (the overview scrolled to what is in use, which a window as high as a phone's
shows under what needs attention), `project`, `connections`, `connections-pair`, `flutter-chips`, `java-available`,
`java-choose`, `java-temurin`, `java-install-name`, `options`, `options-mirror`, `options-aliases`,
`options-legacy`, `settings-languages`, `alias-set`, `link-manual`, `python-options`, `python-available`, and,
on a machine with SDKs of its own, such as that of every official plugin, `system` (the SDKs of the computer),
`finding` (what a version that changed says), `terminals` (Windows PowerShell opened when the computer has it,
and else its first shell) and `terminals-more` (the shells that the computer lacks, opened), and the sheets of what the
pages got last: `plan-preview` (a plugin of the registry and a link in the plan, with what may stand in the way),
`palette-plan` (the command palette asked for the plan), `backup-preview` (what importing a file of an export would
change), `release-notes` (the notes of a newer release, for which the application has to be told one, see below) and
`group-sheet` (the first group of projects, which has to exist) (see
`shared/tooling/internal/webheap/scenes.go`, whose test checks
the elements that the scenes click against `mygo/gateway/webapp.html`). A scene ends by waiting for the page to fit its
window, so a layout that overflows fails the shot instead of making a picture. Every picture gets
an application and a home of its own, because choosing a distribution is kept in the settings of
the application, and a scene that chooses one would change every picture after it. The application
allows other devices, which the connections and the code that pairs a phone need
(`{"webRemote":true}`); it is
told the addresses of the documentation (see above); and the end-to-end build writes a pairing link
to the file that `VFOX_PLUS_E2E_LINK` names, because it has no command line to print it on. The pictures are of the pages that the gateway serves,
so `shoot` starts the gateway as well: it pairs with the application by that link, as a person does on the
page of the gateway (`--application`). The pictures are taken on the machine of every official plugin, with its
five projects, which `vfxtool demo-projects` makes, which is why the inventory of the fake vfox is a variable
of the call; the connections, which need no projects, are taken without them:

```sh
go -C shared/tooling build -o /tmp/vfxtool ./cmd/vfxtool
/tmp/vfxtool prepare --root mygo && /tmp/vfxtool build --e2e --root mygo /tmp/vfox-plus-e2e
go -C mygo build -o /tmp/vfox-plus-gateway ./cmd/vfox-plus-gateway

# The fake vfox, and the folders of the projects of the pictures, whose paths the pictures show, with the settings
# that list them.
demo=/tmp/vfox-plus-demo
/tmp/vfxtool demo-projects $demo /tmp/demo-settings.json
mkdir -p $demo/bin && cp /tmp/vfxtool $demo/bin/vfox

# shoot NAME LANGUAGE WIDTH,HEIGHT [options of webheap]
# INVENTORY=official shoot ... plays the machine of every official plugin with the SDKs of other tools,
# NOPROJECTS=1 one without projects, SHELLS=windows one with the shells of Windows.
shoot() {
  name=$1 lang=$2 window=$3; shift 3
  home=/tmp/shot-home
  rm -rf $home && mkdir -p $home/run $home/.config/vfox-plus && chmod 700 $home/run
  # The settings of demo-projects, {"projects":[...]}, after the others.
  projects=$(cat /tmp/demo-settings.json)
  projects=",${projects#\{}"
  [ -n "${NOPROJECTS:-}" ] && projects='}'
  echo '{"webRemote":true,"vfoxExecutable":"'$demo'/bin/vfox"'"$projects" > $home/.config/vfox-plus/settings.json
  (
    export HOME=$home XDG_CONFIG_HOME=$home/.config XDG_RUNTIME_DIR=$home/run PATH=$demo/bin:$PATH NO_COLOR=1 \
      VFOX_PLUS_FIXTURES=$PWD/shared/fixtures/vfox-1.1.1 VFOX_PLUS_E2E_LINK=$home/link.txt \
      VFOX_PLUS_E2E_ADDRESSES=192.168.1.20
    [ -n "${INVENTORY:-}" ] && export VFOX_PLUS_FAKE_INVENTORY=$INVENTORY
    [ "${INVENTORY:-}" = official ] && export VFOX_PLUS_E2E_MACHINE=1
    [ -n "${SHELLS:-}" ] && export VFOX_PLUS_E2E_SHELLS=$SHELLS
    exec setsid xvfb-run -a dbus-run-session -- /tmp/vfox-plus-e2e >$home/app.log 2>&1
  ) &
  app=$!
  for i in $(seq 1 30); do
    LINK="$(grep -o 'http://127\.0\.0\.1:[0-9]*/auth/connect/[0-9a-f]*' $home/link.txt 2>/dev/null | head -1)"
    [ -n "$LINK" ] && break
    sleep 1
  done
  # The gateway serves the page: it runs with a home of its own, and prints the link that pairs a browser with it.
  gw=/tmp/shot-gateway
  rm -rf $gw && mkdir -p $gw/config
  (export HOME=$gw XDG_CONFIG_HOME=$gw/config; exec /tmp/vfox-plus-gateway >$gw/log 2>&1) &
  gateway=$!
  for i in $(seq 1 30); do
    PAIR="$(grep -o 'https://localhost:8080/auth/connect/[A-Za-z0-9_-]*' $gw/log 2>/dev/null | head -1)"
    [ -n "$PAIR" ] && break
    sleep 1
  done
  /tmp/vfxtool webheap --server https://localhost:8080 --pairing "$PAIR" --application "$LINK" \
    --output /tmp/shot.txt --screenshot "$name.png" \
    --lang "$lang" --window "$window" --idle 0 --chrome "$(which google-chrome)" "$@"
  kill $gateway; wait $gateway 2>/dev/null
  kill -- -$app
}
INVENTORY=official shoot webapp-en en 412,915 --scene map
INVENTORY=official shoot webapp-zh zh 412,915 --scene map
INVENTORY=official shoot web-phone-java-temurin en 412,915 --scene java-temurin
INVENTORY=official shoot web-phone-zh-java-temurin zh 412,915 --scene java-temurin
INVENTORY=official shoot web-phone-project en 412,915 --scene project
INVENTORY=official shoot web-phone-zh-project zh 412,915 --scene project
INVENTORY=official shoot web-wide-overview en 1280,1150 --scene home
NOPROJECTS=1 shoot web-connections en 412,915 --scene connections
NOPROJECTS=1 shoot web-connections-pair en 412,915 --scene connections-pair
NOPROJECTS=1 shoot web-zh-connections zh 412,915 --scene connections
NOPROJECTS=1 shoot web-zh-connections-pair zh 412,915 --scene connections-pair
INVENTORY=official shoot web-python-options en 412,915 --scene python-options
INVENTORY=official shoot web-python-available en 412,915 --scene python-available
INVENTORY=official shoot web-zh-python-options zh 412,915 --scene python-options
INVENTORY=official shoot web-zh-python-available zh 412,915 --scene python-available
# Pictures to look at, which no guide links.
INVENTORY=official shoot web-system en 1280,800 --scene system
INVENTORY=official shoot web-finding en 1280,800 --scene finding
INVENTORY=official SHELLS=windows shoot web-terminals en 1280,800 --scene terminals
rm -rf $demo /tmp/shot-home /tmp/shot-gateway /tmp/shot.txt /tmp/demo-settings.json
```

(The fake vfox, a copy of `vfxtool` that replays the fixtures, is first on the `PATH` and is the one that the
settings name, so that the pages have content and show the same paths at every run, and
`INVENTORY=official` makes it the machine of every official plugin, with the SDKs of other tools;
`setsid` makes the application the leader of a group of processes of its own, which `kill -- -$app`
ends together with the virtual display;
`--lang` pins the interface language; `--window 412,915` shoots the phone portrait
and defaults to the 1280 by 800 desktop window, which `web-wide-overview` makes higher, to show the map
under what needs attention; `--idle 0` skips
the twenty seconds on the open page that the local heap diagnosis waits (the
heap numbers stay local, out of the CI report); `--dark`
takes the picture in the dark theme; `--chrome` takes any Chrome that speaks CDP, and
the tool looks for one in `$CHROME_BIN` and on `PATH` when it is left out; the tests of vfxtool that drive Chrome skip where they find none, unless `VFOX_PLUS_REQUIRE_CHROME=1` says that this is a machine that has one, as the job of CI does, where they fail then, so that a runner that lost its Chrome is not a green run of nothing.) Look at the
size of the picture before you upload it (`file webapp-en.png`): not every
Chrome keeps a window that small. Chrome for Testing 156 answered
`--window 412,915` with a picture of 500 by 715, and `chrome-headless-shell` of
the same version gives exactly 412 by 915, so pass that one with `--chrome` when
the size is wrong.

The Chrome of the tool keeps its sandbox, except as root and in a container, where it cannot have it and goes
without; `--no-sandbox` makes it go without on another computer that does not let Chrome have its sandbox, such as
one whose kernel does not let it make the namespaces of the sandbox. It takes the certificate of the gateway, which
nobody signed, and so it only goes to the gateway of this computer: `--server` and `--pairing` must be addresses of
the loopback interface (`localhost`, `127.0.0.1`, `[::1]`), and the tool refuses others before it starts Chrome,
which resolves no other name or address.

The scene `install-vfox` is of a computer without vfox, whose settings name a `vfoxExecutable` that is
not there: it opens the dialog that installs vfox.

**The gateway.** `vfxtool gateway-shots` takes the pictures of its pages: it does what
`vfxtool gateway-check` does (see [the implementation guide](implementation-mygo.md)), with a headless
Chrome in the place of the person, and keeps what the Chrome shows at each step. It writes
`gateway-intro` (a browser that is not paired), `gateway-connect` (the page of the pairing link of a browser,
which asks before its button pairs the browser), `gateway-home` (paired with the gateway, and the gateway
paired with nothing), `gateway-link` (the link of the application pasted), `gateway-trust` (the
fingerprint to compare), `gateway-paired` (the gateway paired with the application), `gateway-another` (the row
that folds the form that pairs again, opened), `gateway-forget` (the question before the gateway forgets its application),
`gateway-invite` (the link of another browser) and `gateway-error` (a pairing link that does not work), each as high as its page, and
`gateway-app` (the interface of the application through the gateway, a window of a desktop). The pages of the gateway are in
one language at a time, so each has a second picture in Simplified Chinese whose name has `zh-` after `gateway-`
(`gateway-zh-intro`, … and `gateway-zh-app`, the interface in Chinese), which the Chinese guide shows. The Chinese page is chosen as a person
chooses it: with the buttons that the page has (the page that compares the fingerprint and the page of the link are shown
again in Chinese by the form that those buttons are), or with the link `?lang=zh`. `--dark` takes the pictures in
the dark theme, as a browser that prefers it shows them, and `--width 360` as wide as a phone; the pages are
looked at in the four of them (light and dark, a column and a phone) before they change. The pictures show
the address of the application, which the gateway really connects to, so the computer has to have it:
`unshare -rn` runs a command in a network namespace of its own, in which you are root, that has nothing
but a loopback interface, and the address goes to that interface, without touching your network. The
command stops before it starts anything, and says so, when the computer lacks the address.

```sh
go -C mygo build -o /tmp/vfox-plus-gateway ./cmd/vfox-plus-gateway
LC_ALL=C.UTF-8 unshare -rn sh -c 'ip link set lo up && ip addr add 192.168.1.20/32 dev lo &&
  xvfb-run -a -s "-screen 0 1280x800x24" dbus-run-session -- \
  /tmp/vfxtool gateway-shots --binary /tmp/vfox-plus-gateway --output /tmp/gateway-shots /tmp/vfox-plus-e2e'
```

(The build of the application is the one above, run from the root of the repository, which the
command needs for the fixtures of the fake vfox; `--chrome` names the Chrome as it does for `webheap`, and
`--no-sandbox` makes it go without its sandbox as it does there. The locale is that of the pictures of the
web interface, for the same reason.)

**Android.** The pictures of the [guide to the phone app](../user/android.md) come from a run of the
`emulator` job of [`phone.yml`](../../../.github/workflows/phone.yml) that is started by hand (*Run
workflow* on its page, or `gh workflow run phone.yml --ref BRANCH`); a pull request and a push take none: they took
pictures of a small machine in a second run, which drove the app through the same tabs again and took twelve of the
twenty-five minutes of the job. The job drives the app, installed anew, against a computer of its own: the end-to-end
build of the desktop application against the fake vfox,
which [`shared/scripts/phone-desktop.sh`](../../../shared/scripts/phone-desktop.sh) starts as the pictures of
the desktop are taken, with a home of its own, a copy of `vfxtool` named `vfox` first on the `PATH`,
`VFOX_PLUS_FIXTURES`, `VFOX_PLUS_FAKE_INVENTORY` and the projects of that machine, which `vfxtool
demo-projects` makes and lists in the settings of that home. `VFOX_PLUS_E2E_ADDRESSES=10.0.2.2` is the address
at which the emulator reaches the runner. The run measures the memory of the app (see [The phone
app](memory.md#the-phone-app)) against `profiles`, a machine that has Node.js, Java and Flutter installed, with
two projects, so that the memory is measured against the same computer whatever the pictures show. A run
started by hand takes the pictures afterwards, against `official`, the machine of every official plugin and its
five projects, which the pictures of the desktop show, so that the tabs show what a person has, on an emulator of
its own. The emulators of the memory run, of the plan session of the flows (the plan and the command palette) and of the guide's
pictures are started with `-gpu lavapipe`, under which OpenGL ES, which the app uses, is drawn by ANGLE on
SwiftShader's Vulkan, and Vulkan by Mesa's lavapipe: with SwiftShader's own OpenGL ES renderer
(`-gpu swiftshader_indirect`) the process of the emulator ended, or froze, while the map of the 20 plugins was on screen,
and in six of the nine sessions of the memory run on 23 December (see [the renderer of the
emulator](memory.md#the-renderer-of-the-emulator)). Only the camera session, which shows a picture as its camera, still draws
with SwiftShader, with which the camera was read. Where an emulator breaks under the memory run or under a session of the flows
([`shared/scripts/phone-broken.sh`](../../../shared/scripts/phone-broken.sh)), it runs once more on a new one: while
the overview with its map was scrolled, the process of the emulator has ended, and System UI has stopped answering
for minutes; on one that was starved of the processor after its boot, Android has restarted, with every app, as
its `system_server` ended; and one whose mobile network never came up, while its WiFi came and went, was left without
a network to reach the computer by. The emulator of the guide's pictures runs
AOSP's system image (`default`), which has none of Google's apps to compete with
that slower drawing after the first boot, with navigation by gestures. The drawing is still slow enough that
such a run can fail where the system says that processes do not answer: start it again. The guide's pictures are
taken also after a memory run that failed. When an emulator fails, or a session of the flows says that its emulator broke,
the job prints what the core dumps and the kernel of the runner say of it, with the details of the last core dump
(`coredumpctl info`), and keeps the crash database of the emulator in the artifact where it is under 20 MB. The memory run and the run of the
pictures each run `vfxtool measure-apk`, the second with `--pictures DIR`. With `--loopback-link-file` and `--link-host`, the
tool first pairs with the computer over its loopback server, allows other devices, and then asks it for a new
pairing link for `10.0.2.2` each time it opens one. With `--mobile-network` the device keeps to its mobile network
from the paired session on: the WiFi that the emulator plays drops every few seconds on some emulators, and each
switch between the two networks breaks the connections of the app. The commands that switch the networks are given
again where they fail, as one did while the system started the telephony process of an emulator again; where the
device cannot be switched, or does not reach the computer so, the WiFi stays. It installs the APK, starts the app
cold, and pairs it through the deep link `vfoxplus://pair?link=…`: it taps *Trust and pair*, visits the four tabs,
and keeps a screenshot and a dump of the accessibility tree of each. Once the pairing succeeds, the app writes the
line `vfoxplus: paired host=… fingerprint=…` to its log, and `measure-apk` waits for that line. The first
screen is the artifact `screenshot-android`. The screenshots and dumps of the tabs, those of
the pictures of a run started by hand (in `shots-of-the-pictures`), those of the flows that need a camera or a keyboard (in
`shots-of-the-flows-scan`: the pairing by the camera, with the picture that each try gave the camera and the screenshots of what the preview showed of it, and
`shots-of-the-flows-plan`: the plan and the command palette; the two sessions run on emulators of their own between
the memory run and the pictures, and each has a `-again` of its own where its emulator broke and it ran again on a new one, see
[Continuous integration](packaging-android.md#continuous-integration)), the logs of the desktop
application, the log of the app and the memory after pairing are the artifact `phone-e2e-android`.

The pictures are taken on the way, the dark ones in the dark theme of the system, which the tool gives
back when it ends. Those of the pairing and of the three tabs below come before the tool reads the memory of the
paired session, the others after it. There are eleven:

| Picture | What it shows |
| --- | --- |
| `android-pairing`, `android-dark-pairing` | the pairing page, in the light theme and in the dark one |
| `android-trust` | the question *Trust this computer?*, with the address and the fingerprint, before its button is tapped |
| `android-projects`, `android-toolchain`, `android-settings` | three of the tabs |
| `android-dark-overview` | the overview, in the dark theme, at its top, with what needs attention |
| `android-overview` | the overview, scrolled to what is in use: the map of the projects, their versions and the plugins |
| `android-sdk` | the page of an SDK (`nodejs`), which the key BACK closes |
| `android-add-plugin` | the dialog that adds a plugin, with the source and the upload of a file |
| `android-tasks` | the list of the tasks: the update of the plugin of the page of the SDK, and the installations that the button of a project that misses versions starts |

What makes the pictures alike is the tool's work, because the app and the system draw what they show seconds after they are
asked, and an emulator is slow. After each change of theme it looks at the screen under the status bar until the screen has changed
and has then stayed as it is for four looks in a row, not for a time that a slower emulator would overrun. A page
that is longer than the screen is swiped until what the picture needs is at its place on the screen: the
title of what is in use at the head of the overview, the row of `nodejs` in the toolchain, and the button that
installs, which two reads in a row must find in the same place: a page that a swipe took past its end springs
back. A screen that is as it was before a swipe is read again for ten seconds before another swipe is made: a busy app shows
what was there before for a while, and a second swipe on its word would take the page past what it looks for. A tab is
waited for until its page shows, and tapped again where it does not. A swipe is the press, a move past the slop, a move
to its end, the moves of a finger that rests there and the release, each a motion event of its own
(`input motionevent`): `input swipe` waits for the app to take each event, and on a busy emulator the press alone has taken
longer than the whole swipe, which then had no move, so that the app opened what lay where it ended; and a busy app,
which takes the events of a swipe at once, throws a page whose finger did not rest far past the end. A swipe that takes
it out of the screen, as one that flings the page on a slow emulator does, is made back, and where the way back flings
the page to its end, two swipes that leave the screen as it is turn the search the other way, and so do four swipes one
way that never show it, twice as many the next time: the dumps of a busy app leave elements out, so that two of the end
of a page need not be alike. A dump of the screen without any label, as that of an app too busy to say what it shows, is
read again. It closes the soft keyboard that an emulator without a hardware keyboard shows over the dialog that adds a
plugin: the key of Android that goes back closes the keyboard and keeps the dialog. It takes a picture again, up to
three times, while the app shows the strip that says that the computer did not answer, which a change of theme on a slow
emulator can make it show when the connection stays broken for a few seconds. A check of the health that failed so says
the same in its place on the overview, and stays: the tool checks it again before the picture. A tap that is lost, as
one on a slow emulator of CI was, is made again: the button that installs is tapped again where no installation shows
for 90 seconds, which a busy computer and app have taken more than ten of, on the overview shown anew, as a tap that
missed it can have opened another page, and the plugin is updated once more when the list of the tasks has no update. A
tap that opens a page or a dialog is made again only while two looks at the screen, both ten seconds or more after it,
still show what was tapped: a slow emulator can show the screen of before a tap, and a second tap on its word would land
on what the first one opened. The key BACK that leaves a page above the tabs is pressed again on the same terms, while
the screen still shows such a page, which has the button that goes back and no bar of the tabs: a dialog of the system
that comes over the app takes the key, and the page stays. The tool leaves a page for the overview only where the screen
shows one, too: a dump of an app that draws anew can lack the bar of the tabs, and the key would then close the app from
the page of a tab. And when the system covers the screen with the dialog of a process that does not answer (*System UI
isn't responding*, which a loaded machine makes it show), it taps *Wait* as a person does, wherever it is looking at the
screen, and with that of another app that crashed, as Google's did on a starved emulator (*Google keeps stopping*), it
taps the button that ends that app. Where such dialogs come one after another, a swipe waits for them to go, for six
minutes at most, and a picture that shows one is taken again.

The artifact `phone-pictures` has each of them twice: in `raw/` as it came, 1080 by 2400, with the status bar of
the emulator, and in `framed/`. `vfxtool frame-phone --top 118 NAME.png OUT.png` makes the framed one. It cuts off the
status bar, which is 118 px high on this emulator: it shows the real time, and what the system draws there is not the
same from one run to the next (the demo mode of Android, which would fix it, throws an exception in System UI at every
`enter` and `exit` on the image of CI, and leaves some of what listens to it out of the demo mode, at random: two icons
of the wifi in one run and one in the next). What the guide shows is the app. Then it gives the picture the rounded corners
of a phone display (a radius of 96 px, transparent outside) and a grey border of 5 px (`#7A7A84`) over the edge, as the
cream screens of the light theme have no edge against the white page of GitHub. The pictures are in English, which both
guides use. CI uploads nothing to the image host: download the artifact from the run that you started by hand
(`gh run download RUN -n phone-pictures`), upload the pictures of `framed/` as below, and replace the links in the two guides to the app, the READMEs
and the start pages of the user guides.

To take them on an emulator of your own ([An emulator of your own](environment.md#an-emulator-of-your-own):
API 37.0, 1080 by 2400 at 420 dpi), do what the run started by hand does. Put `vfxtool` and the end-to-end build in a
directory, as `vfxtool` and `vfox-plus-e2e`, and from the root of the repository run
`RUNNER_TEMP=DIRECTORY shared/scripts/phone-desktop.sh official` (on Linux, with `xvfb-run` and
`dbus-run-session`; it stops any end-to-end build that runs, and makes `/tmp/vfox-plus-demo` and the home of the
computer anew). Then run `vfxtool measure-apk` on the APK that CI makes (its artifact
`vfox-plus-android-amd64`), with the options of [The phone app](memory.md#the-phone-app), `--pictures DIR`, and
`--loopback-link-file DIRECTORY/phone-e2e/official/loopback-link.txt --link-host 10.0.2.2`.
The loopback link of the end-to-end build works once, and for five minutes from the start of the application, so
start the application again just before every run, and uninstall the app first (`adb uninstall
dev.vfox.vfoxplus`) when one that another key signed is on the emulator. The controls that
the tool taps are in the accessibility tree (`adb exec-out uiautomator dump /dev/tty`), found by their
labels in English and in Simplified Chinese: when the app changes a label, the tool changes with it
([Notes for maintainers](packaging-android.md#notes-for-maintainers)).

**Uploading.** Upload a new image with

```sh
curl -s -F key=6d207e02198a847aa98d0a2a901485a5 -F action=upload -F format=json \
  -F source=@dist/sandbox/mygo/screenshots/overview.png https://freeimage.host/api/1/upload | jq -r '.image.url'
```

which prints its URL (`https://iili.io/EW4KyCDZ.png`: the picture itself, with no page or redirect in between, which
GitHub shows through its image proxy), and replace the link in the documentation. The key is the one that the host
publishes for anonymous uploads, and is no secret. The host gives no key to delete an image with, so upload nothing that
must not stay public. An image stays until the host removes it, which its terms allow: the pictures can be taken again
with the commands of this section, and a link that breaks is replaced by the link of a new upload.

basepic.com, which the guides used before, took a free upload with `curl -F image=@FILE https://basepic.com/api/v1/images`
(and `image_url` in the answer), until in December 2026 it answered every form upload with a 500 and cut every other upload
over some 16 KB: it took the pictures of this section from nothing but small ones. A host that needs a login is no host for
this: the pictures are taken again by whoever maintains the guides, and an account is one more thing to hand over.

Upload each picture once, and read the answer before you send the next: a host may answer a computer that sends many
pictures with uploads that it takes and does not serve, and then with a refusal of every upload. freeimage.host did both to
one computer that sent about 200 pictures in an hour and a half, because a script repeated each upload when it could not read
the answer (`jq` was not installed). Check that `jq` is installed before a script of yours depends on it, and open the link of
one picture before you upload the rest; after the upload of the pictures of the guides, request each of the links once and
look at its status and content type (`200 image/png`).

### Auditing the interface

`vfxtool webheap` can take the census of the page that it shoots: `-audit census.json`
next to a `-screenshot` writes, in JSON, what a person reads and what could not be read:
the words, the sentences of eight words or more and the small lines under a title, the
texts under the contrast of WCAG AA, the rows of a list that have two buttons with words
on them, the lists in which three rows start with the same icon, the sizes off the type
scale, the controls under 24 px, the titles and the texts of controls that an ellipsis cuts
short, the controls and the texts that a row holds beyond its padding, and whether the page is wider than
its window (the expression is `shared/tooling/internal/webheap/audit.js`), and names what each number is made
of. A screen that has a dialog open is the dialog: what is behind it is inert, and is the census of its own
screen, as on the desktop. The budgets that a screen is held to are in [the design system](design-system.md#budgets).

CI holds the web interface to them with `vfxtool web-check`, in the `gateway` job of `mygo.yml`. It starts the
end-to-end build on the machine of every official plugin of the fake vfox, with the SDKs of other tools and the five
projects of the pictures, and the program of the gateway, and drives the page in a headless Chrome. It takes the
census of the seven pages (the four of the navigation, the registry of the plugins, the list of the tasks and the notices) and of thirteen scenes (`project`, `java-choose`, `options`, `alias-set`,
`connections-pair`, `finding`, `system`, `terminals`, and the sheets of what the pages got last: `plan-preview`,
`palette-plan`, `release-notes`, `group-sheet` and `backup-preview`) in five windows, 360 by 800, 412 by 915, 915 by 412,
740 by 360 and 1280 by 800, in English and in Chinese and in the light and the dark scheme: 400 screens, each from the
page loaded anew in its window, and the four blocks of a language and a scheme at once, each in a browser context of
its own. A screen over a budget fails the job, with what it is over; every page and every scene is held to every
budget, and in Chinese to those of the layout. A screen that reads as over a budget is measured once more after its
page has stood still for a second, and the second measure counts (the text of a row that is still fading in is as
faint as the fade); the run says which screens that let off. Before the census it pairs as a person does, on the pages of the
gateway; installs a version of Node.js, which its fake vfox remembers (`VFOX_PLUS_FAKE_STATE`: the version is on the machine
afterwards, and what the later flows install is another one) and waits for the task to be done in the list of the tasks; and answers the
request of an installation with the page of HTML of a proxy (a 502 of nginx), in English and in Chinese, where the page
has to say *Request failed (502).* in its own words. It then drives what the pages got last, as a person does, by the
words and the labels that a person reads and not by the structure of the page, so that a renamed button fails the
step that presses it with what the page showed
([`webflows.go`](../../../shared/tooling/internal/gatewaycheck/webflows.go)):

- **The command palette** offers *Preview a plan* (*预演安装计划*) when it is asked for it, in each language, and the
  entry opens the sheet of the plan over the registry.
- **The plan.** It adds a plugin from the registry to the plan, opens the plan, which counts it, writes
  `nodejs@22.20.0` and `flutter@system` (a link on this machine) in it, to be used globally, and previews it: the
  preview lists what is installed, what is put in effect, what may stand in the way (the link) and the commands. It
  applies it, waits for the commands to end, and undoes them with the *Undo* of the snack bar, after which the uninstall
  is in the list of the tasks.
- **The newest release.** The application is told the address of a stand-in of GitHub
  (`VFOX_PLUS_E2E_UPDATE_API`, which only the end-to-end build reads). While the stand-in cuts the connection, as an
  offline computer finds GitHub, the application answers the page with 200 and no version, the *About* group of the
  settings has no row of a version, and the console has no failed request. Once the stand-in publishes a release whose
  notes are `<script>`, `<img onerror>`, `<svg onload>` and a link of `javascript:`, the sheet of the notes shows each
  line as the text that was written, nothing of it runs, and no element is made of it.
- **The motion** ([`webmotion.go`](../../../shared/tooling/internal/gatewaycheck/webmotion.go)). It records what the page
  draws in every frame that follows a click, and holds it to the springs of the [motion](design-system.md#motion): on the
  registry, the sheet of the plan goes from its field to its preview and back; on the page of the projects, where there is no
  group yet, a group is made (the section that holds the groups grows in, and the sheet goes from asking for the name to the
  group), a project is added to it and taken out, a second group is made, and the first and then the last are deleted (a row
  folds away, and then the section). Each part is seen in several frames between where it began and where it came to rest,
  going one way, past its end by no more than a spring that overshoots does, and the page runs no more animations afterwards
  than before; the run says what it saw, frame by frame. With the browser made to ask for less motion (`prefers-reduced-motion`)
  the same steps are seen in no frame on their way, and a part that arrives is in its place in the first frame that has it (a
  step that began from its start offset for one frame, as the style sheet would have made it, fails). The plan is only previewed,
  and no group is left.
- **The awake pictures** ([`webawake.go`](../../../shared/tooling/internal/gatewaycheck/webawake.go), with the checks of
  [`awakecheck.go`](../../../shared/tooling/internal/chrome/awakecheck.go) in `chrome`). It counts the calls of
  `requestAnimationFrame` of the overview in a tab of its own (`chrome.CountFrames`, on before the page loads), and holds the
  pictures to [awake on touch](design-system.md#awake-on-touch): the page has asked for its last frame within the entrance of 1.4 s
  and the tail of 8 s after it was shown, and then asks for none for 10 s; the pointer that comes to a picture has it ask for frames
  (at least a quarter of its 30 a second), and keeps it asking for as long as the pointer is over it, longer than the tail;
  the pointer that leaves it has it ask for its last frame within the tail and for none after; a hidden tab (the window of the tab
  is minimised, `chrome.Hide`) asks for none, with the pointer on the picture and in the tail of a touch; and with the browser asking
  for less motion (`prefers-reduced-motion`) a touch has the picture paint one frame and ask for no more. The map of what is in use is
  held to the same rule as the picture of the installations, crowded or not. The checks have tests of their own on pages that keep
  the policy and pages that break it in one place (`awakecheck_test.go` and `webawake_test.go`), and run against
  the page of the gateway of the build: the gateway embeds `webapp.html`, which `npm run build` makes from the sources of the web
  interface. The page says that it is ready a moment before its pictures draw their first frame, where their entrance begins, and a
  computer that is busy makes the moment long: the flow waits for that frame (the canvas of the picture has the size that it was
  drawn at) before it takes the time that the page was shown, and again after the page is loaded with less motion. When the flow fails it keeps a picture of the tab that counted the
  frames, `pictures/flow-awake-tab.png`, which shows the overview that the problem is on, beside `flow-awake.png`, which is the
  tab that the other flows go on in.
- **The groups of projects.** It first makes a group that holds nothing, which stands first, deletes it and presses
  *Undo* (it has no project and no version to say that it is put back, so only its place does: it stands first again),
  and removes it for good. Then it makes two groups, adds a project to one and sets a version, deletes it and presses
  *Undo*; the projects of the group, its version and its place in the list are those of before, in what the
  application keeps and in the list of the page.
- **The backup.** It exports the settings, changes the theme, the editor and a group, and imports the file: the preview
  names the three differences in the words of the page of the settings (*Theme: Dark → System*, *Editor command: …*,
  *Groups backend: …*) and nothing changes until it is applied; applying it brings them back, and *Undo* brings the changes
  back.

The groups and the release that these leave are what the scenes `group-sheet` and `release-notes` open in the census
that follows. After the census, it makes the
gateway forget the application from another tab, and the page, which shows the interface, has to go to the page of the
gateway within 20 seconds. An error in the console of the browser fails it too: a call of `console.error`, an
exception that nothing caught, an error that the browser writes for the page, and a request of the page that failed or
that its server refused, which the console of DevTools shows, but for those that a step causes on purpose. With
`--output DIR` it writes the census of every screen, the pictures of the screens over a budget and of a step that
failed, and `summary.txt`, which the job keeps as the artifact `web-check` when it fails. On four cores, as a runner of
CI has them (`taskset -c 0-3`), the run took 264 to 305 seconds before the motion was recorded (which adds about 20 seconds,
as measured on sixteen cores, and the awake pictures about 100 more, nearly all of it waiting: two entrances and their 8 s tails, and 10 s
of a page at rest), of which the census took 241 to 278, its four blocks at once: most of what they do is wait for the pages, so that sixteen cores took about as long as four. Run it as the
job does, in the locale of the job, since the lines that the budgets
count depend on the fonts that it chooses (the build of the application and of the gateway as in
[Screenshots](#screenshots)):

```sh
LC_ALL=C.UTF-8 xvfb-run -a -s "-screen 0 1280x800x24" dbus-run-session -- \
  /tmp/vfxtool web-check --binary /tmp/vfox-plus-gateway --output /tmp/web-check /tmp/vfox-plus-e2e
```

The gateway listens on port 8080 and the application gives the addresses of the computer, so on a computer where
something else listens on that port, run it in a network namespace of its own, with an address for the application
(`unshare -rn`, as for [the pictures of the gateway](#screenshots)):

```sh
LC_ALL=C.UTF-8 unshare -rn sh -c 'ip link set lo up && ip addr add 192.168.1.20/32 dev lo &&
  VFOX_PLUS_E2E_ADDRESSES=192.168.1.20 xvfb-run -a -s "-screen 0 1280x800x24" dbus-run-session -- \
  /tmp/vfxtool web-check --binary /tmp/vfox-plus-gateway --output /tmp/web-check /tmp/vfox-plus-e2e'
```

To audit the whole interface, shoot every tab (`-tab`) and every scene (`-scene`) as
described above, in the two colour schemes (`-dark`), on a phone (`-window 412,915`) and
in a wide window (`-window 1280,800`), each with its own `-audit` file, and read the files
together: the totals show where the words are, and a screen over a budget shows where to
look. Look at the pictures too, side by side on one sheet: the census has no number for a
layout that is bad in a way that nobody has measured yet.

The desktop application has the census in its tests (`mygo/ui/census_test.go`,
`mygo/ui/kit/census.go`). It draws each screen without a window, in the windows that
[the design system](design-system.md#budgets) names, and reads from the nodes that every
text, icon and control registered where it is, how a text is set (size, weight, colour)
and, for a text of a single line, the width that it wants, and from the picture of the
window what a text stands on. That gives it what the web census has not: an icon that the
table of the icons lacks, and where a text is drawn over another, or beyond its control, which the picture does not say
in numbers. A screen that has a dialog or a menu open is the dialog or the menu. A page that is taller than the windows is drawn in a window as tall as it is (the settings, the options
of a plugin, the lists of the plugins and of the distributions of Java: `censusWindow.heightFor`), so that what is below the fold
counts as well, and the census is over a budget when a page is still taller than its window (`Census.Taller`; a page that has a
list with more rows than any window shows, the versions of Node.js, is counted by the rows that it shows). Six of the windows
have the text scale of the system at 130, 150 and 200 %, and three show the Chinese text (a scene goes to its screen in
English, and the language is changed there). A scene is drawn in the fourteen windows unless it names windows of its own
(`windows`: the rail with its labels, `environments-expanded`, is drawn in the six windows that have a rail). The scenes that end
in a dialog, a menu or a tooltip (`modal`, `tooltip`) are drawn in three windows more, the
shortest that the application opens in: the scene goes to its screen in a window as tall as it needs, the window is made
shorter (`censusWindow.shrunk`), and a menu that the scene opens (`open`) is opened from a button that it has scrolled to, as a
person does. The lists that scroll (`toEnd`) are drawn at their end as well, and so is the content of a dialog in a window that is
shorter than it, and to the middle of what it scrolled. The 131 scenes make 1826 screens in the fourteen windows and 1994 with the
short ones, and 235 ends and 162 middles, which take
about five minutes: every frame of every screen is drawn by a software
renderer, and three times slower under the race detector, which the census does not need, so
the unit tests skip it there and CI and the sandbox take it in a step of its own. A new scene
costs fourteen drawings at least (a dialog, 23 with its short windows, its ends and its middles), and a new window a drawing
for each scene, so weigh them; they are not worth a thread
more, as the renderer uses the cores already. The addresses that a computer has are told to
the web interface by the test (`pair.HostOptions.Addresses`), an IPv4 and an IPv6 one of the
ranges that are kept for documentation, so that the screen of the pairing is the same on every machine.

```sh
cd mygo
go test ./ui -run TestTheScreensAreWithinTheBudgets
```

fails with the budgets that a screen is over, each with the texts, rows or controls that
make it so. `VFOX_PLUS_CENSUS=dir` writes the census of every screen to `dir`, one JSON
file for each and `summary.txt` with a row for each, and the picture of each screen that is over a
budget (`census.<screen>.<window>.png`), to look at what the numbers are about; `VFOX_PLUS_SNAPSHOTS=dir`
writes the picture of every screen too. A new screen is a new entry of `censusScenes`. The scenes named
`official-*` show the [machine with every official plugin](fixtures.md#a-machine-with-every-official-plugin),
with five projects and a long line of installations: a screen that holds with a plugin or two and not with
twenty of them breaks their budgets.

Five more tests take the scenes in other windows, and in other text. `TestTheScreensAreWithinTheBudgetsInTheFontsThatTheSystemChooses` draws
them in the font that the system gives for `sans-serif` and `monospace` (its log says which one that is),
in three windows; `TestTheScreensAreWithinTheBudgetsInTheWidestFontsThatTheSystemHas` draws them in the same
three windows in the three widest of the families that systems and desktops set their interface in (Verdana, DejaVu Sans,
Geneva, Inter and the like, as the text engine measures them), and in the three Chinese windows in the widest of them, twelve
windows in all; `TestTheScreensAreWithinTheBudgetsInATextThatIsWider` makes every text wider by letter spacing (`kit.Tracking`), by
two fifths at every size of text, in ten windows; and
`TestTheScreensAreWithinTheBudgetsAtEverySizeOfText` takes the sizes of text that the census does not, 115, 130, 150 and 175 %,
in four widths, in English and in Chinese, 32 windows. Each draws every scene in each of its windows, with no short window, end
or middle: the 131 scenes are 393 screens, 1572 at most (a system with fewer wide families has fewer), 1310 and 4192, twice
the screens of the census. These three run only when asked, with
`VFOX_PLUS_CENSUS_SWEEP=1 go test ./ui -run 'TestTheScreensAreWithinTheBudgets(AtEverySizeOfText|InTheWidestFonts|InATextThatIsWider)'`.
`TestTheScreensAreWithinTheBudgetsMeasureWhatTheyDraw` is quick and always runs: it asks the text engine for the width of the labels of
the navigation bar and draws them in a box of that width, which the census relies on to say that a label is cut.

CI asks for them. The job `census` of `mygo.yml` takes them on seven machines, each in the text engine and the fonts of its own platform (DirectWrite and Core Text, where Linux has Pango): Windows Server 2025 and Windows Server 2022 (x64), Windows 11 on ARM (arm64), macOS 26 and macOS 15 (arm64) and macOS 15 on Intel, the newest and the oldest Windows and macOS that GitHub has, and the other architecture of each. It is four jobs on each machine, and five on Intel — the screens (the census, the fonts of the system and the wider text, which on Intel is a job of its own), the widest fonts, and the sweep in two jobs, the windows of 1280 dp and the others — which run at once, so that a run of the census takes as long as the longest of them and not as long as their sum. They are the 29 jobs of `full` in [`.github/census-matrix.json`](../../../.github/census-matrix.json), and most of the minutes of the workflow. A public repository gets 20 jobs at a time from GitHub and five of macOS, so a pull request does not take them all: the job `changes` looks at what the pull request changes, and one that changes what draws the screens of the desktop (`mygo/ui/`, `mygo/state/`, `mygo/core/`, `mygo/internal/`, the Go files of `mygo/`, `mygo/go.mod` and `mygo/go.sum`, `mygo/assets/`, and the translations, the icons (`icons.json`), the profiles and the fixtures of `shared/`, and the workflow and the matrix themselves) takes `reduced`, six jobs: the screens and the widest fonts on Ubuntu, on Windows Server 2025 and on macOS 26, where the three text engines differ. Any other pull request takes none of them. A push to `main`, the run of every night (at 03:17 UTC) and a run started by hand take `full`, so that what a pull request left out is taken within a day. The census of Linux in the fonts of the runner is the job `screens`, which every run takes, and the unit tests of the packages without goroutines run without the race detector, and so take every window of the census of the phone app and measure what the pictures hold (`raceDetector`, `shared/scripts/test-mygo.sh`). On Linux the fonts that the desktops set their text in are installed beside the ones of the application. The census waits for no job but `changes`, which takes seconds; it runs the tests of the kit on each platform, too; it prints the version of the system that it runs on; a group that runs no screen fails; and it keeps the pictures as an artifact: the pictures of the screens that are over a budget when a run fails, and the pictures of every screen when the workflow is run by hand (`workflow_dispatch`). The sandbox takes the same four groups of the census, each in a job of its own, in the fonts of its container. Ask for them yourself after a change of a layout, to know before the push.
