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

package i18n

// The messages of the group of the settings that says what the app is built from.
// They say what the desktop application says under the same words (settingsAbout and
// aboutLicenses).
func init() {
	Register(map[string][2]string{
		"setAbout": {
			"About",
			"关于",
		},
		"setLicenses": {
			"Open-source licenses",
			"开源许可",
		},
	})
}
