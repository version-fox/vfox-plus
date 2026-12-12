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

package vfox

import (
	"regexp"
	"strings"

	core "github.com/version-fox/vfox-plus/mygo/core"
)

// The scopes that vfox says a version is asked for in.
const (
	ScopeProject = "project"
	ScopeSession = "session"
	ScopeGlobal  = "global"
)

// CurrentDetail is what is in effect of one added plugin in a directory, as
// `vfox current --json` says it.
type CurrentDetail struct {
	Sdk string `json:"sdk"`
	// Required is the version that the settings ask for first, empty where none
	// asks for one, and Scope where it is set: ScopeProject, ScopeSession or
	// ScopeGlobal.
	Required string `json:"required,omitempty"`
	Scope    string `json:"scope,omitempty"`
	// Installed reports whether Required is installed.
	Installed bool `json:"installed"`
	// Active is the version that vfox puts on PATH, which is not Required where
	// that is not installed; empty where no version is.
	Active string `json:"active,omitempty"`
}

// ParseCurrentJSON reads the output of `vfox current --json` without arguments.
func ParseCurrentJSON(output string) ([]CurrentDetail, bool) {
	var raw struct {
		Sdks *[]struct {
			Sdk       string  `json:"sdk"`
			Required  *string `json:"required"`
			Scope     *string `json:"scope"`
			Installed bool    `json:"installed"`
			Active    *string `json:"active"`
		} `json:"sdks"`
	}
	if !decodeJSON(strings.TrimSpace(core.StripANSI(output)), &raw) || raw.Sdks == nil {
		return nil, false
	}
	text := func(value *string) string {
		if value == nil {
			return ""
		}
		return *value
	}
	details := make([]CurrentDetail, 0, len(*raw.Sdks))
	for _, sdk := range *raw.Sdks {
		if sdk.Sdk == "" {
			continue
		}
		details = append(details, CurrentDetail{
			Sdk: sdk.Sdk, Required: text(sdk.Required), Scope: text(sdk.Scope), Installed: sdk.Installed, Active: text(sdk.Active),
		})
	}
	return details, true
}

// notInstalledPattern is what `vfox current` says of a version that is asked for
// and not installed: `N/A (1.11.1 in project scope, not installed)`.
var notInstalledPattern = regexp.MustCompile(`^N/A \((.+) in (project|session|global) scope, not installed\)$`)

// parseNotInstalled reads the version and the scope of a value of `vfox current`
// that says that the version that is asked for is not installed.
func parseNotInstalled(value string) (version, scope string, ok bool) {
	match := notInstalledPattern.FindStringSubmatch(value)
	if match == nil {
		return "", "", false
	}
	return match[1], match[2], true
}

// DetailsOf are the details that the lines of `vfox current` tell, for a vfox
// that has no `--json`: what is in effect, or which version is asked for and not
// installed.
func DetailsOf(current []CurrentVersion) []CurrentDetail {
	details := make([]CurrentDetail, 0, len(current))
	for _, one := range current {
		detail := CurrentDetail{Sdk: one.Name}
		switch {
		case one.HasVersion:
			detail.Required, detail.Installed, detail.Active = one.Version, true, one.Version
		case one.Missing != "":
			detail.Required, detail.Scope = one.Missing, one.MissingScope
		}
		details = append(details, detail)
	}
	return details
}
