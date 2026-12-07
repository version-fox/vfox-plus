# Shared resources

> [简体中文](../../zh-CN/dev/shared-resources.md)

Resources used by vfox-plus. The builds and the tests take them from here (`vfxtool prepare` puts what the
application embeds into `mygo/assets`, which git ignores), so each one exists once in the repository.

| Path | Content | Specification |
| --- | --- | --- |
| [`i18n/`](../../../shared/i18n) | Translation catalogues in ARB (JSON with ICU messages): `app_en.arb` (template) and `app_zh.arb`. | [Internationalisation](i18n.md) |
| [`icons.json`](../../../shared/icons.json) | The Material Symbols Rounded icons of the user interface, by meaning, and the npm package (version and checksum) that `vfxtool prepare` cuts their SVGs out of. | [Icons](design-system.md#icons) |
| [`profile/`](../../../shared/profile) | The plugin profiles of the version-fox organisation (`plugins/`), the [format](../../../shared/profile/schema.json) and the index of the online directory, which `vfxtool profile index` writes. `vfxtool prepare` copies the profiles into the application. | [Plugin profiles](profiles.md) |
| [`fixtures/`](../../../shared/fixtures) | Captured vfox output with the expected parser results, captured by `vfxtool capture`. | [vfox output fixtures](fixtures.md), [vfox CLI contract](vfox-cli-contract.md) |
| [`test-plugin/`](../../../shared/test-plugin) | An offline vfox plugin, and the protocol of the local server it downloads from, for end-to-end tests against the real vfox. | [Offline test plugin](test-plugin.md), [Testing against the real vfox](vfox-cli-contract.md#testing-against-the-real-vfox) |
| [`packaging/linux/`](../../../shared/packaging/linux) | The desktop entry, the AppStream metadata and the icon of the application, packaged as a `.deb` and a `.tar.gz` by `vfxtool build-deb`. | [Packaging](implementation-mygo.md#packaging) |
| [`packaging/windows/`](../../../shared/packaging/windows) | The MSIX manifest, logos and bundle layout of the application, packaged as `.msix` and `.msixbundle` for Windows 11 by `vfxtool build-msix`, signed by the release. | [Windows packaging (MSIX)](packaging-windows.md), [Packaging](implementation-mygo.md#packaging) |
| [`scripts/`](../../../shared/scripts) | The scripts that the workflows run: the unit tests of the application (`test-mygo.sh`, which the sandbox runs too), the download of a pinned release asset (`download-release-asset.sh`, which the dev container and the sandbox build with), the packages of the Android SDK, the build of the phone app and the signing of its APK, and its runs on an emulator. | [Continuous integration](contributing.md#continuous-integration), [The phone app in CI](packaging-android.md#continuous-integration) |
| [`tooling/`](../../../shared/tooling) | `vfxtool`, the Go tool that builds, tests, measures and packages the application: the license collector, the end-to-end runner, the memory measurement, the screenshots, the offline test server, the Debian and MSIX packagers, the sandbox, and the checks of the documents, of CI and of the release. Run without a command, it lists its commands. | [Icons](design-system.md#icons), [How memory is measured](memory.md#how-it-is-measured) |
| [`sandbox/`](../../../shared/sandbox) | The base image of the Docker sandbox of the implementation (driven by `vfxtool sandbox`). | [Shared sandbox](sandbox.md) |

Changing anything here affects the application: run its tests.
