# Packaging the phone app

> [简体中文](../../zh-CN/dev/packaging-android.md)

The phone app is [`mygo/phone`](../../../mygo/phone): a native application of
mygo for Android. Its screens are the native user interface of mygo, not Android
Views and not a WebView. It pairs with a computer that runs vfox-plus, and then
shows the SDKs, plugins and tasks of that computer, over
[the remote protocol](remote-protocol.md). Users install the APK and pair it as
described in [Install](../user/install.md#android) and
[The Android app](../user/android.md).

mygo builds the app: `mygo build -platform android` writes the Android project
from `mygo/phone`, runs Gradle on it, and writes the APK and the AAB to
`mygo/phone/dist/android/`. The repository holds no Android project of its own.

## Layout

| Path | Content |
| --- | --- |
| `main.go` | The entry point. On Linux, `go run ./phone` (from `mygo/`) opens the app in a window of a phone's size, for development. |
| `app/` | The model of the app: the pages, the tabs and the backend that the screens show. |
| `screens/` | The screens, drawn by mygo: the pairing screen and the four tabs, Overview, Projects, Toolchain and Settings, with the pages above them, and the command palette (`palette.go`, the matching of [`ui/palette`](../../../mygo/ui/palette) and the dialog of the kit). |
| `pairing/` | The pairing link, the fingerprint of the certificate of the computer, and the reading of a QR code that carries a link, from a photo or a picture. The live reading of the camera is mygo's camera plugin (CameraX and ZXing, Apache-2.0), which the app has built in already: it tells each code that comes into view, and `screens/pairing_camera.go` takes it. |
| `remote/` | The client of [the remote protocol](remote-protocol.md). |
| `store/` | What the app keeps between launches. |
| `i18n/` | The language of the screens, which say the messages of the catalogues of `shared/i18n` in English and Simplified Chinese ([Internationalisation](i18n.md)). |
| `resources/` | The sources of the icons. `vfxtool appicon` writes them before a build ([Icons](#icons)). |
| `mygo.json` | The application: its name, the identifier `dev.vfox.vfoxplus`, the slug, the version, the URL scheme `vfoxplus`, and the adaptive icon of Android. |
| `versions.env` | The pinned versions ([Pinned versions](#pinned-versions)). |

## Pairing

A pairing link starts the pairing. The address `vfoxplus://pair?link=<link>`, with
the scheme of `mygo.json`, opens the pairing screen with the link filled in. The
person checks the address and the fingerprint of the certificate and taps *Trust and pair* (信任并配对
in Chinese). That is the one button that trusts the certificate and pairs the phone.
When the pairing succeeds, the app logs one line: `vfoxplus: paired host=<host>
fingerprint=<fingerprint>`.

`vfxtool measure-apk` drives this path, and it looks for that line and for the labels
of the button and of the tabs ([Notes for maintainers](#notes-for-maintainers)).

## Building

The build needs the tools that [`mygo/phone/versions.env`](../../../mygo/phone/versions.env)
pins ([Pinned versions](#pinned-versions)): a JDK 17, the Android SDK with platform 36
and the build-tools 37.0.0 and 35.0.0, the NDK 30.0.16248370 (r30; its clang compiles the Go code of the app
for Android), and the mygo CLI. [Android](environment.md#android) says how to install
them, and [The dev container](environment.md#the-dev-container) has all of them. Gradle,
which mygo runs on the Android project, downloads its distribution and the libraries on
the first build, which takes minutes. They stay in its user home: `~/.gradle`, or
`/home/vscode/.gradle` in the container.

From the root of the repository, with `vfxtool` built as [The sandbox](environment.md#the-sandbox)
says:

```sh
vfxtool prepare --root mygo
vfxtool appicon mygo/phone/resources
cd mygo/phone
mygo build -platform android
```

`mygo build -platform android` makes the APK, which the release signs and ships, and the AAB.
`-platform android/amd64` makes the same pair for x86_64 only, which is the one that the
emulator runs; CI builds that one. Prepare the assets and write the icons first, from the root
of the repository. The phone app compiles the `mygo` module, which embeds `mygo/assets`, so
`vfxtool prepare` comes first (the dev container runs it when it is created); the path of
`vfxtool appicon` is relative to the root, and from `mygo/phone` the icons would land under
`mygo/phone/mygo/phone`.

The configuration names no keystore, so `mygo build` signs the APK with the debug key of
the machine, which Gradle creates at the first build. Such an APK is for testing: the
release replaces its signature ([Signing status](#signing-status)). The output is
git-ignored, in `mygo/phone/dist/`. To install the APK on an emulator or a phone, use
`adb install -r`, as [Run the app](environment.md#run-the-app) describes.

Where Maven Central refuses or stalls what Gradle downloads, build as CI does, through the
script of CI with a mirror of it, which Gradle reads for that build only
([Continuous integration](#continuous-integration)):

```sh
cd mygo/phone
VFOX_PLUS_MAVEN_MIRROR=https://maven-central.storage-download.googleapis.com/maven2/ \
  ../../shared/scripts/android-build.sh -platform android
```

On Linux, `go run ./phone` (from `mygo/`) opens the same app in a window of a phone's
size, which is quicker than an emulator for the screens.

## Pinned versions

| Variable | Pins |
| --- | --- |
| `MYGO_VERSION` | The mygo CLI, installed with `go install github.com/egoist/mygo/cmd/mygo@v<version>`. It is the version of the `mygo` module in `mygo/go.mod`, which must match: a test of vfxtool fails when they differ, such as on an update of Dependabot, which moves the module alone. |
| `JAVA_VERSION` | The JDK, 17: the least that Gradle 9.1.0, which mygo 1.0 runs on the Android project as 0.11 did, and the Android Gradle plugin 8.13 need (mygo builds it on 17 through 25). CI uses Temurin 17, and the dev container the OpenJDK 17 of the Ubuntu archive. |
| `ANDROID_CLI_VERSION`, `ANDROID_CLI_SHA256` | The Android CLI (`android`), which Google ships in the place of the deprecated `sdkmanager`: the dev container and the jobs of `phone.yml` and `release.yml` install the packages of the SDK with this version, checked against its checksum, and turn off the usage data that it would send to Google (`--no-metrics`). |
| `ANDROID_SDK_PLATFORM`, `ANDROID_SDK_BUILD_TOOLS` | The platform `android-36` and the build tools 37.0.0, which hold `aapt2` and `apksigner`. |
| `ANDROID_GRADLE_BUILD_TOOLS` | The build tools 35.0.0, which the Android Gradle plugin asks for besides the ones above, and which it would else download in the middle of the build, past this pin. |
| `ANDROID_NDK_VERSION` | The NDK, 30.0.16248370 (r30). |
| `ANDROID_EMULATOR_API`, `ANDROID_SYSTEM_IMAGE_TARGET` | The emulators of [CI](#continuous-integration): API 37.0 (Android 17), for x86_64, with AOSP's image, `default`, which has none of Google's apps to compete for the processor after the boot. |
| `ANDROID_PICTURES_IMAGE_TARGET` | The system image of the emulator that takes the pictures of the guide, also AOSP's, `default`. |

CI, the dev container and its check ([`devcontainer.yml`](../../../.github/workflows/devcontainer.yml))
all read this file, so a change reaches every one of them.

## Icons

The repository holds no binary files. `vfxtool appicon mygo/phone/resources` draws
`icon.png` and `icon-foreground.png` from the paths of the application icon
([Application icon](design-system.md#application-icon)), and git ignores both. The
background of the adaptive icon is `#1B1268`, which `mygo.json` names. CI and the
[dev container](environment.md#the-dev-container) write the icons before they build.

## Licenses

The license of a module that the app compiles in asks for its notice where the app is given to
people, so the app carries them. `licenses.txt`, which `vfxtool prepare` writes into
`mygo/assets` and the app embeds, holds them, and the Settings tab shows them under
*About → Open-source licenses*. The phone app is a main package of its own, and the modules that it
compiles in may differ from those of the desktop application. So `vfxtool prepare` checks and lists
the modules of `./phone` for each ABI that mygo builds, as well as those of the desktop builds, and one
file serves every build
([Dependencies](architecture.md#dependencies)).

The APK holds Java and Kotlin libraries too, which are no Go modules, and which Gradle builds
into it: mygo's host of the app asks for AndroidX, Material and the coroutines of Kotlin, and
the plugins that the app imports for CameraX and ZXing, with what these depend on. Their notices
are in [`notices.txt`](../../../mygo/phone/internal/androidnotices/notices.txt), which the app
shows after `licenses.txt`: each library with its version, under the Apache License 2.0 but where
the file says otherwise, with the BSD license of libyuv, which CameraX builds into its native
code, the MIT license of the Checker Framework's qualifiers and the `NOTICE` file of Jakarta
Dependency Injection. A test holds the list to what mygo and the plugins declare, so that an
update of mygo, or a plugin that the app comes to import, fails it until the list follows; and
`phone.yml` holds it to the libraries that the APK it builds names in `META-INF`, which says what
Gradle resolved. To take the list anew, run `gradlew :app:dependencies --configuration
releaseRuntimeClasspath` in the Android project that mygo writes, and read the licenses of what it
adds in its POM and its files: a license other than the Apache License 2.0, or a `NOTICE` file,
gets a section of its own.

## Signing status

Android installs an update only over an app that is signed with the same key, and it
refuses another one (`INSTALL_FAILED_UPDATE_INCOMPATIBLE`). So every release of
vfox-plus is signed with the **release key**: one key, kept as secrets of the `release`
environment of the repository, the same for every release. A release installs over the
one before it, and the data and the pairing with the computer stay.

The APK is signed in two steps, in [`release.yml`](../../../.github/workflows/release.yml):

- The `build` job makes the APK with mygo, with the debug key of its runner, and uploads
  it as `vfox-plus-android-unsigned`. That job holds no secrets, so the release key never
  reaches it.
- The `sign-windows` job, after the approval, signs the APK with
  [`shared/scripts/sign-apk.ps1`](../../../shared/scripts/sign-apk.ps1). `zipalign -f -P 16 4`
  aligns it again, with 16 KB pages for its native libraries, and `apksigner sign` replaces
  the debug signature with the release key. The script checks the signature, that no
  `CN=Android Debug` certificate is left, and with `zipalign -c` that the alignment is still
  there after the signing. The job writes the APK to `dist-android/vfox-plus_<version>.apk`.
  `vfxtool check-assets` requires exactly one such file before anything is published.

**The rehearsal.** The signing of the release cannot be tried before it is merged: its key is
in an environment that only `main` and the tags can use, and a pull request that rehearses the
release builds it without the key ([Release](contributing.md#release)). So the
`signing` job of [`phone.yml`](../../../.github/workflows/phone.yml) runs the same script on
a Windows runner, as the release does, whenever the phone app or the script changes. The key
is made by the job (a PKCS12 keystore, with a password that nothing else knows), and the APK
is the one that the `build` job makes with the debug key. The job checks that the APK of the
build is signed with the debug key of mygo, signs it, and checks that the result has the
certificate of the rehearsal and no debug one. What the rehearsal cannot reach is what is
the release's alone: where the key comes from (the four secrets below), the steps of Azure
that sign the Windows packages, the approval, and the version. A dry run of the Release
workflow on `main` tries them: Actions, Release, Run workflow, with `dry-run` (it builds and
signs everything, and pushes nothing). Run one after a change of the signing, and once
after the environment is set up.

The job refuses to run without the four secrets: `ANDROID_RELEASE_KEYSTORE_BASE64` (the
keystore, in base64), `ANDROID_RELEASE_STORE_PASSWORD`, `ANDROID_RELEASE_KEY_ALIAS` and
`ANDROID_RELEASE_KEY_PASSWORD`. They are in the `release` environment and nowhere else in
the repository, and only `sign-windows` reads them. The keystore goes to a temporary file
of the runner, which is removed whatever the outcome.

A run waits for a member of `@version-fox/vfox-maintainers` or `@version-fox/vfox-committers`
to approve it once, before `sign-windows` signs the Windows packages and the APK; the
publishing then follows without a second approval. An administrator of the repository may
start a run without the approval. Only a run from `main` or from a tag `v*` can use the
environment. GitHub does not show the values of the secrets, and the maintainers do not
share them. If you need the actual values of these four secrets, contact
<https://github.com/linghengqian>.

To set the release key up, once. Create the `release` environment in the repository
settings (Environments): the required reviewers are the teams `vfox-maintainers` and
`vfox-committers`, "Allow administrators to bypass configured protection rules" is on, and
the deployment branches and tags are `main` and `v*`. Keep the keystore and its passwords in
a password manager, and a copy somewhere else: without them no later release can update an
installed app.

```sh
keytool -genkeypair -v -keystore vfox-plus-release.jks -alias vfox-plus \
  -keyalg RSA -keysize 4096 -validity 10000
base64 -w0 vfox-plus-release.jks | gh secret set ANDROID_RELEASE_KEYSTORE_BASE64 --env release -R version-fox/vfox-plus
gh secret set ANDROID_RELEASE_STORE_PASSWORD --env release -R version-fox/vfox-plus
gh secret set ANDROID_RELEASE_KEY_ALIAS --env release -R version-fox/vfox-plus
gh secret set ANDROID_RELEASE_KEY_PASSWORD --env release -R version-fox/vfox-plus
```

Keep the `.jks` file out of the repository: `*.jks` and `*.keystore` are ignored.

## Versions and updates

Android accepts an update only from the same signing key, and only with a higher
`versionCode`. The release sets the version in the files that carry it, `mygo/VERSION` and
the `version` of `mygo/phone/mygo.json` among them (`vfxtool set-version`), so the phone
shows the version of the desktop application. The `versionCode` is mygo's default,
`major × 10000 + minor × 100 + patch`: 1.2.3 is 10203. The minor and the patch numbers must
therefore stay below 100, or the codes stop following the versions: 0.100.0 would have the
code of 1.0.0. `vfxtool check-version` and `vfxtool set-version` refuse such a version, so
a release of it stops before anything is built.

An APK that the debug key signs, such as the one of CI or of `mygo build` on your machine,
is not a release. It does not update to a release, and a release does not update it. Uninstall
it first, which also forgets the pairing with the computer.

## Continuous integration

[`phone.yml`](../../../.github/workflows/phone.yml) builds the app and drives it on an
emulator. It runs for every change of `mygo/`, which holds the app, the code that it pairs
with and the pinned versions, of `shared/`, of the actions of the repository and of the
workflow itself:

- The `build` job makes the APK and the AAB for x86_64, with the debug key, checks the
  [notices of the libraries](#licenses) against the APK, and uploads them as
  `vfox-plus-android-amd64`. It and the `emulator` job install what they need of the
  Android SDK with [`shared/scripts/android-packages.sh`](../../../shared/scripts/android-packages.sh),
  which tries up to three times: Google has cut such downloads (`Premature EOF`). The build itself,
  here, in the dev container job and in the release, is [`shared/scripts/android-build.sh`](../../../shared/scripts/android-build.sh).
  It has mygo compile the Go code of the app with the pinned NDK: mygo takes the NDK that `ANDROID_NDK_HOME`
  names, else the newest one of the SDK, and the runners of GitHub set `ANDROID_NDK_HOME` to an NDK of their own
  (the APK of this workflow on 2026-12-07 was built with their r27d, while the job had installed the pinned r28c),
  so where the workflow has `ANDROID_NDK_VERSION`, the script points `ANDROID_NDK_HOME` at that NDK in the SDK,
  and ends when the SDK does not hold it.
  Maven Central answers `429 Too Many Requests` to the runners of GitHub, on purpose, for the traffic that
  they make (it failed a dev container job on 2026-12-06, and the rehearsal of a release three times in a row
  on 2026-12-07), so the three workflows name Google's mirror of it, which serves its files as they are, in
  `VFOX_PLUS_MAVEN_MIRROR`, and the script then puts the init script
  [`shared/scripts/maven-central-mirror.gradle`](../../../shared/scripts/maven-central-mirror.gradle) into the
  `init.d` of the Gradle user home (`GRADLE_USER_HOME`, else `~/.gradle`) for the build, and takes it away after
  it. The init script has every repository of Maven Central that the project of mygo declares, for its plugins
  (`pluginManagement`, `buildscript`) and its dependencies (`dependencyResolutionManagement`), read at the
  mirror, and puts the mirror before the Gradle Plugin Portal, which answers what it does not host with a
  redirect to Maven Central; it adds no repository to a project, which the project forbids, and leaves
  `google()` as it is. Without the variable, as on your machine, nothing is put into the Gradle user home. The
  script still builds again, after a minute and then after two, when a download is refused; any other failure
  ends it at once.
- The `emulator` job starts the end-to-end build of the desktop application with
  `VFOX_PLUS_E2E_ADDRESSES=10.0.2.2`, the address at which the emulator reaches the runner,
  in a virtual display, against the fake vfox: the tabs hold what a person's do, SDKs that are
  installed, projects (`vfxtool demo-projects`) and plugins to offer
  ([`shared/scripts/phone-desktop.sh`](../../../shared/scripts/phone-desktop.sh)). It starts an emulator (API 37.0, AOSP's image, x86_64, with a software
  GPU), and drives the app, installed anew, with `vfxtool measure-apk`, which pairs with the
  desktop application over its loopback server and asks it for a new pairing link for `10.0.2.2` each time it
  opens one (`--loopback-link-file`, `--link-host`): a link lasts five minutes, which the cold starts and the
  checks before the pairing can take. For the paired session it keeps the device to its mobile network
  (`--mobile-network`), where it reaches the computer so: the WiFi that the emulator plays drops every few seconds
  on some emulators, and each switch between the two networks breaks the connections of the app. The cold starts
  stay on the network that the device starts with.
- The run, [`shared/scripts/phone-memory.sh`](../../../shared/scripts/phone-memory.sh), is against a machine that
  has Node.js, Java and Flutter installed. The tool installs the APK,
  starts it cold five times and measures it after each start (the line is the median, see
  [the phone app](memory.md#the-phone-app)), presses the key back with the dialog of the pairing open (it
  must close the dialog and leave the app in front, `--check-back-key`), reads what the field of the pairing link asks of the
  keyboard (addresses, no capitalization, no corrections, `--check-input-type`), then pairs it through the deep link, visits the four tabs with a
  screenshot of each, measures the paired session, opens the chooser of the distributions of Java, which must stand between the status bar
  and the navigation bar (`--check-dialog-insets`), taps a project on the map of what is in use, whose page must
  open (`--check-map-tap`), has Android make the activity again on the plugin registry, with the bold text of the
  accessibility, after which the registry must still show and the key back must lead to the toolchain with the app in
  front (`--check-back-after-recreation`), and last starts the paired app again, has the system back it up, clears
  its data and restores the backup, as on a new phone, after which the app must ask to pair again
  (`--check-restore`); it fails when the log of the app has an error. A pull request and a push take no pictures.
  A run started by hand then pairs the app in the same way, on an emulator of its own and against a machine with
  every official plugin, and takes the pictures of the [guide to the phone app](../user/android.md) on the way
  (`--pictures`, see [Screenshots](contributing.md#screenshots)). Where the run fails on an emulator that broke
  under it, one that no longer answers, as where its process ended, whose Android restarted, with every app, as its
  `system_server` ended, whose System UI or launcher did not answer, or that was left with no network to reach the
  computer by ([`shared/scripts/phone-broken.sh`](../../../shared/scripts/phone-broken.sh)), the job runs it once
  more on a new one, with its memory. What the failed run left is in `phone-e2e-android` as `first-measurement`.
- When the dialog of the
  pairing says that the computer did not answer, which an emulator whose network is not up yet
  can cause, before the button that trusts the computer or after it, where the network broke as the
  app paired, the tool closes it and opens the link again, three attempts in all, and says so in its
  output; a message that gave way to the dialog of the trust before the tool could close it, as a
  slow emulator shows the one of the attempt before, is confirmed there instead, and where no dialog
  comes, as where the emulator takes the tap that closed the message after the link was opened
  again, the tool opens the link once more. A dialog of the trust that two dumps in a row, 10 s or more
  after its button was tapped, still show is tapped again, three taps in all, as a tap that opens a
  page is: a dialog of the system, such as one that says the launcher does not answer, can come
  over the app between the reading of the screen and the tap, and takes it. A run that fails keeps the screen, the log of the app and what the device says of its
  network. A cold start whose memory is not read, as where the app ended before the reading, keeps the log of the
  device, the screen and the report of `dumpsys activity exit-info`, and its error names the latest exit of a
  process of the app, and a restart of Android. The cold measurement of the run is the artifact `memory-android`. The screenshots, the log of
  the app, the evidence of a failure, the measurement of the paired session and the five readings
  of the cold starts, with the whole `dumpsys meminfo` report of each, are the artifact
  `phone-e2e-android`, and the pictures are the artifact `phone-pictures`, which only a run started by hand
  makes: it is where the guide takes them from.
- The flows that need a camera or a keyboard run after the memory run, in two sessions, each on an emulator of its own
  and against a computer of its own, as
  [`shared/scripts/phone-flows.sh`](../../../shared/scripts/phone-flows.sh) runs them, so that the memory run keeps
  its emulator and its options (`-camera-back none`; it draws with lavapipe, as [the renderer of the
  emulator](memory.md#the-renderer-of-the-emulator) says) and with them the memory that the report compares. The camera
  session (`phone-flows.sh scan`, the computer `flows-scan`) runs `--check-live-scan FILE`. Its emulator is started
  with `-gpu swiftshader_indirect` (the memory run's was too, and it is the one with which the camera was read), and with `-camera-back imagefile:FILE`, which shows the
  picture in `FILE` as its back camera, and reads the file again each time that a camera opens. The step before it
  writes a white picture of 1280 by 960 pixels there (the emulator reads the file when it starts) and asks the
  emulator whether `-help-camera-back` lists `imagefile`: the emulator 37.3 does and 36.5 did not, and one that does
  not know it would not start. It keeps the answer, and the version of the emulator, which it reads from the package
  of the emulator (`emulator -version` starts QEMU, which needs `libpulse`, and the runner has none). The plan session
  (`phone-flows.sh plan`, the computer `flows-plan`) runs `--check-plan` and `--check-palette`, with the phone paired
  by the deep link as the memory run pairs it: the camera is not what they are for. Its computer is started with
  `phone-desktop.sh --remember`, so that the fake vfox remembers the plugin that the plan adds (`VFOX_PLUS_FAKE_STATE`): the undo
  of a plan takes away only what it sees the plan add in the lists that it reads before and after, and a fake vfox that
  keeps no state would show it none. Its emulator has the options of
  the one of the pictures, `-gpu lavapipe` and `-camera-back none` on the same system image, and waits for what the
  boot has queued, as that step does. Before, the emulator of the memory run and the one that drove the plan,
  both drawn by SwiftShader, ended with SIGSEGV of QEMU in their RenderThread, 63 seconds into the plan for the
  second; the plan session has run on lavapipe in three runs since without a crash, and the memory run draws with it
  too (see [the renderer of the emulator](memory.md#the-renderer-of-the-emulator)). `vfxtool measure-apk` runs in each session with the flags of its checks, which come after everything
  else that it measures and checks. Each check says `START` at the start of a line of its log (`live scan:`, `plan:`,
  `palette:`), and then `PASS`, or `FAIL:` and why. The checks are each their own: where the camera pairs nothing,
  the phone is paired with the link instead, so that the checks after it run, and the tool ends with all of what
  failed. The script prints the lines of the checks again, makes a `warning:` line an annotation of the run, writes how
  each check ended to `results.tsv`, and fails its step where one of them never said `PASS`. One more step, which runs
  whatever the sessions did, lists the three checks in the summary of the run, in one table with the session and the
  attempt that each ended in, the reason of each that did not pass and what the calibration of the camera measured,
  and fails where a check did not pass or did not run: a session that its timeout stopped, or that never started,
  leaves no result, which only that step says.
- Where the emulator of a session breaks under it, as an emulator of CI sometimes does, the session runs once more on a
  new one, and the files of the two attempts stay apart. The tool finds out within seconds. A command of adb that fails
  as one on a missing device does (`device 'emulator-5554' not found`, `device offline`, `error: closed`, or one that
  did not end in time) is followed by two looks at the device, two seconds apart (`adb get-state` and a command run on
  it), and where it is gone both times, the run ends with `the emulator no longer answers`: the commands after it fail
  at once without being run, the next wait for a screen leaves the run, nothing is put back on a device that is not
  there, the checks after the one that it was in are not run (the phone is not paired with the link instead, either),
  and the log of the device is read in at most 20 seconds. A connection that drops for a moment and is back by the
  second look is no loss. Before, in the last run, the plan check waited for a screen that was not coming until its
  ninety seconds were out, the palette ninety more, and the reads of the log of the device four minutes more: the tool
  ended six minutes after the crash. The script
  (`--report-broken`) then asks [`phone-broken.sh`](../../../shared/scripts/phone-broken.sh), given the time at which
  the script began, whether the emulator broke: the process of QEMU ended with a signal since then (`coredumpctl`, whose
  records of the emulators of the steps before it are older), `adb get-state` does not say `device`, the emulator
  runs no command, or one of the older rules holds (Android restarted, System UI or the launcher stopped answering,
  no network); what the tool says of its device is enough too. The step then ends well with an annotation that says so,
  writes `measure-again=true` to its outputs and `broke.txt` beside the files of the attempt, and the next step runs
  the session again on a new emulator (`--again`), once: where the second attempt fails, whatever the reason, its step
  fails. The first attempt keeps its files (`flows-scan`, `flows-plan`) and the second one's go to `flows-scan-again`
  and `flows-plan-again`, so that the evidence of the break stays beside what the new emulator did, and the summary says
  for each check which session and which attempt it passed in.
- The camera session takes about three minutes where nothing breaks (in the last run, about a minute for the emulator
  to start, 30 seconds for the camera to read the code, and 40 more for the memory of the paired app), and its step is
  held to 12 minutes: three tries of a camera that reads nothing take up to seven more. The plan session is held to 18,
  which is a guess: no run has seen it end, and the summary of the run says how long the script of each session took.
  The job is held to 100 minutes, which is the sum of what its steps are allowed where every emulator that can break
  breaks once and runs again: 4 for the steps before the first emulator (2 in the last run), 13 for each of the two
  memory runs (7m43s and 6m48s, in steps that have no timeout of their own), 12 for each of the two camera sessions,
  18 for each of the two plan sessions, and 4 for the steps after them, which makes 94 (`TestThePhoneJobHoldsItsWorstCase`
  adds the timeouts of `phone.yml` up and holds the comment above the job to the sum). A run in which nothing breaks takes a
  second emulator more than before, which starts in about a minute and pairs in about one more.
- Where a session fails, the screens, the dumps, the log of the app and the report on the camera of each attempt are in
  `shots-of-the-flows-scan` and `shots-of-the-flows-plan`, and for the second attempts in `shots-of-the-flows-scan-again`
  and `shots-of-the-flows-plan-again`, of the artifact `phone-e2e-android`. Beside them are the log of the tool
  (`flows-scan-measure-apk.log` and the like), the log of the desktop application (`desktop-flows-scan.log`), how each
  check ended (`flows-scan-results.tsv`), why the emulator broke (`flows-scan-broke.txt`), how long the script took
  (`flows-scan-seconds.txt`), the table of the three checks (`flows-summary.md`), and what the emulator answered about
  its back camera (`camera-help.txt`, `emulator-version.txt`). Where the check of the camera passes,
  `live-scan-camera.txt` of `shots-of-the-flows-scan` says which part of the picture the calibration measured and where
  in the picture the code was that the camera read. The screenshots of the camera show the code of a pairing link,
  which works once and for five minutes, at an address that only that emulator reaches. The step that says how an
  emulator ended runs where a step failed and where a session said that its emulator broke: it prints the last core
  dumps of the runner, what `coredumpctl info` says of the latest one (80 lines), and the lines of the kernel log that
  name QEMU or a segfault, and it keeps the crash database that the emulator writes (`emu-crash-*.db` under
  `/tmp/android-*`) in the artifact as a `.tar.gz` where it is under 20 MB, and only lists it where it is larger.
- What the three checks do. `--check-live-scan FILE` pairs the phone through its camera in the place of the deep
  link, which fills the link in with no camera. First it checks the reading of a photo (mygo's
  `camera.ReadCodes`, which only a phone has): the camera shows the code light on dark, which the live reading does
  not read, the tool taps *Photo* and *Take the photo*, and the dialog of the trust has to open with the address of
  the code; the dialog is closed without pairing (`photoread.go`; `live scan: photo:` in the log). The preview of the app shows only a zoomed part of the picture that
  the camera is given (on the emulator of CI, 995 by 735 pixels of the screen show about 718 by 531 pixels of the
  1280 by 960, from x 1 and y 214: the code in the middle of the picture, 540 pixels wide, was cut by it, and the
  first run read nothing), and which part depends on the emulator. So a try that draws the code in a window of the
  picture has the camera show a gradient first (red is the x of a pixel over five, green its y over four, blue is 128),
  photographs the preview, fits the map from the screen to the picture to its colours (a scale and a shift, with the
  axes straight, swapped or mirrored), and takes the part that the preview shows as the window: the line
  `calibration:` of the log says where it is, and `live-scan-N-calibration.png` is the screenshot (with the dump,
  `.xml`, where the measure failed). It then asks the computer for a pairing link and for the code of it that the web interface draws (an SVG),
  draws the code whole in the middle of the window (a whole number of pixels to a module, with a quiet zone; at most
  60% of the shorter side of the window in the first try, 80% in the third), writes the picture over `FILE` (a new
  file renamed, so that the emulator never reads half of one; it is kept as `live-scan-N-picture.png`), grants the
  camera to the app (`pm grant`; the dialog of the system is answered where that fails), taps *Photo*, and waits for
  the app to read the code as it comes into view, fill in the link and ask whether to trust the computer. Once the
  preview shows the picture (it is black until the camera gives a frame), a screenshot of it is kept
  (`live-scan-N-viewfinder.png`), and the log says where the black of the code is on the screen and where the
  calibration says that it should be, with a warning where the code touches the edge of the preview or is not where it
  should be. The second try needs no window: its picture has the code as many times as fit (tiles of 225 pixels, five
  pixels to a module), so that whole codes are in the preview wherever it is; so has the picture of a try whose window
  could not be measured (the preview stayed black, or the camera changed the colours), with a warning. The dialog must
  name the address of the link, and the fingerprint that it shows must be the one that the app logs when it has
  paired. Where no dialog comes within 45 s, the tool tries again with a new code, three tries in all, and keeps what
  the emulator says of its cameras, under the notes of the tries (`live-scan-camera.txt`, which a scan that passes leaves too, with
  the notes of its tries alone). `--check-plan` picks `deno` in the plugin registry of the toolchain, opens the plan,
  previews it (it must say that it adds `deno` and show the command that does), applies it, waits until its task is
  done, and taps *Undo* in the message that offers it, which stays for eight seconds: the list of tasks must then show
  the task that removes `deno`. `--check-palette` presses Ctrl+K on the overview
  (`adb shell input keycombination KEYCODE_CTRL_LEFT KEYCODE_K`; where that opens nothing within 10 s, the tool opens the
  palette with the button of the header and says so in a warning, which does not prove the shortcut), types
  `install java 21`, which must offer *Install java@21 by name*, then switches the language of the screens of the app
  to Chinese in its settings (the *Interface language* group, not the application language, which the computer keeps),
  opens the palette and types `plan`, which must offer *预演安装计划* and not *Preview a plan*, and switches the
  language back, also where the check fails. `adb shell input text` types ASCII only, which is why the Chinese
  half types the word that the entry holds in English and not its Chinese title.
- The `signing` job rehearses the signing of the release on a Windows runner, with the script
  of the release and a key that it makes ([Signing status](#signing-status)). It runs when
  `shared/scripts/sign-apk.ps1` changes too.

[`release.yml`](../../../.github/workflows/release.yml) makes the APK of the release and
signs it ([Signing status](#signing-status)). [`memory.yml`](../../../.github/workflows/memory.yml)
reports the memory of a pull request when `mygo` or `phone` ends
([Memory in pull requests](memory.md#memory-in-pull-requests)).

## Notes for maintainers

- `vfxtool measure-apk` looks for what the app shows and logs, in English and in Simplified
  Chinese: the label of the confirmation, the message that the computer did not answer and
  the label of the button that closes it, the label of the field of the pairing link
  (`--check-input-type`), the labels of the four tabs, those of the chooser of the distributions of Java and the way to it
  (`--check-dialog-insets`, `insets.go`), those of the map of what is in use, of the page of the project that it opens
  and of its button that goes back (`--check-map-tap`, `mapcheck.go`, which also knows where that project stands on
  the map; `--check-back-after-recreation`, `recreation.go`, which opens the registry as the run that takes the
  pictures does), and the line that the
  pairing logs (see `shared/tooling/internal/measureapk/measureapk.go`). The run that takes the
  pictures looks for the title of what is in use on the overview (*In use*), for the row of the SDK that
  it opens (`nodejs`) and the button of its page that updates the plugin (*Update*), for the buttons of the
  toolchain, of the registry and of the dialog that adds a plugin (*Add plugin*, *Add from source* and
  *Cancel*), for the button of the overview that installs what a project misses (*Install*) and the one
  that opens the list of tasks (*All tasks*), and for the names of the tasks that update the plugin and
  install a version (`pictures.go`, beside it). The flows of `phone-flows.sh` look for more: the *Photo* button of the
  pairing page, the hint, the note and the buttons of its viewfinder, the title, the *Address* and *Fingerprint* lines
  and the buttons of the dialog of the trust, and the dialogs about the camera (`--check-live-scan`, `livescan.go`);
  the buttons *Add to plan* and *Remove from plan* with the name of the plugin, *Plan (N)*, *Preview* and *Apply*, the texts
  of the preview, the names of the tasks (*Add plugin deno*, and *Remove deno* for its undoing: the phone says what an operation does) and the message *1 command done.* with its
  *Undo* (`--check-plan`, `plancheck.go`); and the title *Command palette*, the entries *Install java@21 by name* and
  *预演安装计划* (found by the word `plan` that it holds in English), the *Search* button of the header and the *Interface
  language* group of the settings with its *简体中文* button (`--check-palette`, `palettecheck.go`). Change them in the
  app and in those files in one commit, or the measurement fails.
- `mygo/phone/versions.env` and `mygo/go.mod` pin the same mygo version. `JAVA_VERSION` follows
  the Gradle that mygo runs for the project: raise it only together with a mygo that runs a
  Gradle which accepts the newer JDK.
- Do not edit the `version` of `mygo.json` by hand: `vfxtool set-version` writes it together with
  `mygo/VERSION`.
