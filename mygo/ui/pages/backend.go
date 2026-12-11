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

package pages

// Where the actions of the pages go: to the computer, and to the environment of it, that
// the pages showed when the person started the action.

import (
	"context"
	"errors"
	"fmt"
)

// Place is an environment of a computer, which an action acts on. Two places are equal
// only while they are the same: the phone counts the computers that it has shown, so that
// the same environment of another pairing is another place, and the desktop is one
// computer, which it numbers 0.
type Place struct {
	// Computer tells the computers that the pages showed apart.
	Computer int
	// Environment is the ID of the environment (see package env).
	Environment string
}

// Backend is what the actions of the pages ask of the computer whose pages show: the state
// of the application itself on the desktop, and on the phone the computer that it is
// paired with, through the remote protocol. Each call names the place where the action
// was started, and goes there or nowhere: the desktop reaches every environment that it
// has shown, and the phone, whose connection is to the place that it shows, refuses a place
// that it shows no longer. A call that would change vfox in an environment whose vfox is
// only read fails, with the error of the backend.
type Backend interface {
	// Here is the place that the pages show now.
	Here() Place
	// Install queues the installation of version of the plugin sdk at place.
	Install(ctx context.Context, at Place, sdk, version string) error
	// InstallMissing queues at place the installation of what the project in folder
	// misses and that only installing puts right, which the computer reads from the
	// project itself.
	InstallMissing(ctx context.Context, at Place, folder string) error
}

// ErrRefused is an action that the pages did not send, as what it would have asked vfox
// for is refused (Tool.Refusal, Project.Installable).
var ErrRefused = errors.New("vfox may not be asked for this")

// Action is something that a person started on a page. It keeps the place that the pages
// showed when it began, and every call that it makes goes there, or nowhere, whatever the
// pages show by the time of the call: an action whose call waits for the network, or that
// makes more than one, does not follow the person to another environment.
type Action struct {
	backend Backend
	place   Place
}

// Begin starts an action at the place that the pages show now. A page calls it when the
// person presses, on the thread that draws, and not when the calls of the action run.
func Begin(backend Backend) Action {
	return Action{backend: backend, place: backend.Here()}
}

// Place is where the action was started, and where its calls go.
func (a Action) Place() Place { return a.place }

// InstallTool installs the version that a tool of a project asks for. A page offers it
// only where installing is what puts the tool right (Tool.Installable); for any other tool
// nothing is sent, and the error is ErrRefused, so that a version that is a path is never
// sent, whatever a page offers.
func (a Action) InstallTool(ctx context.Context, tool Tool) error {
	if !tool.Installable() {
		return fmt.Errorf("%s %s: %w", tool.Sdk, tool.Required, ErrRefused)
	}
	return a.backend.Install(ctx, a.place, tool.Sdk, tool.Required)
}

// InstallMissing has the computer install what a project misses and that only installing
// puts right. Where the button that does it installs nothing (Project.Installable), as for
// a project whose computer would install a version that is a path, nothing is sent, and
// the error is ErrRefused.
func (a Action) InstallMissing(ctx context.Context, project Project) error {
	if len(project.Installable()) == 0 {
		return fmt.Errorf("%s: %w", project.Path, ErrRefused)
	}
	return a.backend.InstallMissing(ctx, a.place, project.Path)
}
