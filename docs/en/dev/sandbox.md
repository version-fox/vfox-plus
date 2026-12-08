# Shared sandbox

> [简体中文](../../zh-CN/dev/sandbox.md)

The parts of the Docker sandbox that the implementation builds on. The sandbox
runs the checks of CI, the end-to-end tests and the packaging in throw-away
containers, so that nothing on the host changes: neither its toolchains and
their caches, nor the vfox installation and the home directory of whoever runs
it.

| File | Role |
| --- | --- |
| [`base.Dockerfile`](../../../shared/sandbox/base.Dockerfile) | The base image: Ubuntu 26.04, a virtual display, fonts, the Debian packaging tools, a pinned vfox and the unprivileged user `tester` |
| [`../../mygo/sandbox/Dockerfile`](../../../mygo/sandbox/Dockerfile) | The sandbox image of the application, on the base image: GTK 4, a pinned Go and golangci-lint |
| [`gnome.Dockerfile`](../../../shared/sandbox/gnome.Dockerfile) | The image of a GNOME Shell with no screen (Ubuntu's, with its AppIndicator extension, the Yaru themes, the settings of the Ubuntu session and the settings portal, through which GTK 4 takes them) and the unprivileged user `tester`, in which `vfxtool gnome-session` runs the end-to-end scenario of the icon in the tray (the `tray-gnome` job of CI) and `vfxtool sandbox screenshots` takes the pictures of the documentation. It is not the sandbox image of the implementation: `vfxtool sandbox screenshots` builds it, and the build and vfxtool are mounted into it |
| [`../tooling/internal/sandbox`](../../../shared/tooling/internal/sandbox) | Host side (`vfxtool sandbox`): builds the images, runs tasks in containers, runs the installation test |
| [`../tooling/internal/runtask`](../../../shared/tooling/internal/runtask) | Container side (`vfxtool runtask`): copies the repository, runs commands as `tester`, publishes results, starts a virtual display, smoke-tests and installation-tests packages |

## How the sandbox works

- The image is layered on the base image. It is tagged with a hash of its
  Dockerfile, which names the images of Go and golangci-lint that it copies them
  from by digest, its pinned versions (`mygo/versions.env`), the vfxtool sources
  and its parent, so it is rebuilt exactly when one of them changes. The base
  image is tagged with a hash of its Dockerfile, which names the release of vfox
  that it downloads and checks against the checksum (`ADD --checksum`), of what the
  Dockerfile copies from the repository, which is nothing now, of the vfxtool
  sources and the version of vfox, so a change of any of them is tried by the next
  run and not by an image that still has the old one.
- The census of the screens (`vfxtool sandbox census <group>`, and `all`) runs its
  tests with `-v`, as the jobs of CI do, and fails when no screen was drawn: for
  `go test`, a pattern that matches no test passes.
- The tasks run what the jobs of CI run: `check` the jobs `lint` and `unit` of
  `mygo.yml` and the checks of vfxtool of `repository.yml`, `build`, `e2e`, `measure`
  and `package` the jobs `build` and `windows-builds`, and the census the jobs of the
  census on Linux. A test of vfxtool, `TestTheTasksRunWhatTheJobsOfCIRun`, runs every
  task with stand-ins for the programs that it starts, reads the scripts of those jobs,
  and fails when one side runs a command that the other does not, unless it says why
  the sandbox cannot (the snap, which needs snapd, the web interface, which needs
  Node.js, the containers of Docker) or why CI does not.
- Every task runs in a new container that sees the repository read-only at
  `/src`, copies it and works on the copy as `tester`. Results go to
  `dist/sandbox/mygo/<task>/`.
- A task starts by deleting the results of its last run. Under rootless Docker the
  files that `tester` wrote belong to a subordinate user of the host, whom you may
  not delete from; a throw-away container of the image deletes them then, as root
  in a container may. `vfxtool sandbox clean` does the same before it deletes the
  image.
- The `deps` task downloads the dependencies into Docker volumes (the Go module
  cache, and the npm package of the icons) with network access; the checks, the
  tests and the builds then run with `--network none`.
- The pictures of the documentation are not taken in that image, which has no
  desktop. `vfxtool sandbox screenshots` builds the end-to-end application and a
  static `vfxtool` in it (the task `screenshots-build`, offline like the others),
  and takes the pictures in containers of `gnome.Dockerfile`, one for the light
  style of the desktop and one for the dark style, which see the
  repository and the build read-only, have no network and write the pictures to
  `dist/sandbox/mygo/screenshots/` (see [Screenshots](contributing.md#screenshots)).
  `vfxtool sandbox clean` deletes that image too.
- The installation test installs the `.deb` into a clean `ubuntu:26.04`
  container, which downloads the declared dependencies, and starts the
  application there: GUI toolkits load some libraries at run time, which `ldd`
  does not show, so only a clean system proves that the dependencies are
  complete.

## Commands

`vfxtool sandbox` accepts at least `check`, `e2e`, `package`, `all`,
`measure`, `screenshots`, `shell`, `image` and `clean`; its usage text lists
what it does.
Behind a slow connection, set `SANDBOX_UBUNTU_MIRROR` (for example
`http://mirrors.aliyun.com/ubuntu/`) and the mirror variables of the
implementation, such as `SANDBOX_GOPROXY` and `SANDBOX_NPM_REGISTRY`.
