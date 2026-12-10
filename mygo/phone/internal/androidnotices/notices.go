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

// Package androidnotices holds the notices of the Java and Kotlin libraries that
// Gradle builds into the Android app, which the licenses of the settings show
// after those of the Go modules (assets/licenses.txt, which vfxtool prepare
// writes). They are not Go modules, and the gate of vfxtool golicenses does not
// see them.
//
// The list is the release runtime classpath of the Android project that mygo
// writes: the dependencies of the host of mygo and of the plugins that the app
// imports, the Kotlin standard library of the Kotlin plugin, and what these
// depend on, at the versions that Gradle resolves, without the platforms (BOMs),
// which hold no code. Its tests hold it to what mygo and the plugins declare, so
// that an update of mygo or a new plugin fails them until the list follows, and
// the phone workflow holds it to the libraries that the APK that it builds names
// in META-INF. To take the list anew, run the Gradle task dependencies on the app
// of the project that mygo writes, for the configuration releaseRuntimeClasspath,
// and read the licenses and the NOTICE files of what it adds (a license other than
// the Apache License 2.0, or a notice, gets a section of its own).
package androidnotices

import _ "embed"

// Text is the notices, which follow those of the Go modules.
//
//go:embed notices.txt
var Text string
