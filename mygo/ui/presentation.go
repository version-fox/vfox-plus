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

package ui

import (
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
)

// taskTitle names a task: what vfox is doing, in the language of the user
// interface.
func (a *App) taskTitle(command vfox.VfoxCommand) string {
	subject := command.Subject()
	if source := command.CopyOf(); source != "" {
		return a.T("taskInstallCopy", "name", command.Sdk, "version", source, "copy", command.Version)
	}
	switch command.Operation {
	case vfox.OperationInstall:
		return a.T("taskInstall", "subject", subject)
	case vfox.OperationInstallUse:
		return a.T("taskInstallUse", "subject", subject)
	case vfox.OperationUninstall:
		return a.T("taskUninstall", "subject", subject)
	case vfox.OperationUse:
		return a.T("taskUse", "subject", subject)
	case vfox.OperationUnuse:
		return a.T("taskUnuse", "subject", subject)
	case vfox.OperationAddPlugin:
		if subject == "" {
			return a.T("taskAddPluginFromSource")
		}
		return a.T("taskAddPlugin", "subject", subject)
	case vfox.OperationRemovePlugin:
		return a.T("taskRemovePlugin", "subject", subject)
	case vfox.OperationUpdatePlugin:
		return a.T("taskUpdatePlugin", "subject", subject)
	case vfox.OperationLink:
		return a.T("taskLink", "subject", subject)
	case vfox.OperationLinkDetect:
		return a.T("taskLinkDetect", "subject", subject)
	case vfox.OperationAliasSet:
		return a.T("taskAliasSet", "alias", command.Alias(), "subject", subject)
	case vfox.OperationAliasUnset:
		return a.T("taskAliasUnset", "alias", command.Alias(), "subject", subject)
	case vfox.OperationDoctorAdopt:
		if subject == "" {
			return a.T("taskDoctorAdoptAll")
		}
		return a.T("taskDoctorAdopt", "subject", subject)
	case vfox.OperationMigrate:
		return a.T("taskMigrate", "path", command.Arguments[len(command.Arguments)-1])
	default:
		return a.T("taskUpdateAllPlugins")
	}
}
