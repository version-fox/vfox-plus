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

// The backend of the shared pages (mygo/ui/pages) on the desktop: the state of the
// application, which reaches every environment that the pages have shown, so that an
// action goes to the environment where the person started it, whatever the pages show
// by the time that it runs.

import (
	"context"
	"errors"
	"fmt"

	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// errReadOnly is a change that an action asks of an environment whose vfox is too old to
// make one, which the pages say with environmentReadOnly.
var errReadOnly = errors.New("vfox is only read in this environment")

// pageBackend is the Backend of the shared pages on the desktop.
type pageBackend struct {
	app *App
}

// backend is where the actions of the shared pages go.
func (a *App) backend() pages.Backend {
	return pageBackend{app: a}
}

// Here is the environment that the pages show. It reads the shell, so it is called on
// the main thread, as pages.Begin is.
func (b pageBackend) Here() pages.Place {
	return pages.Place{Environment: b.app.model().ID()}
}

// modelAt is the state of the environment of place, which can make a change: the
// workspace keeps the model of every environment that the pages have shown, also
// of one that the machine no longer lists, which Workspace.Models leaves out.
func (b pageBackend) modelAt(at pages.Place) (*state.EnvModel, error) {
	model, ok := b.app.workspace.Model(at.Environment)
	switch {
	case !ok:
		return nil, fmt.Errorf("no environment %q", at.Environment)
	case model.Vfox.Availability() == state.VfoxOutdated:
		return nil, errReadOnly
	}
	return model, nil
}

// Install queues the installation of a version at place.
func (b pageBackend) Install(_ context.Context, at pages.Place, sdk, version string) error {
	model, err := b.modelAt(at)
	if err != nil {
		return err
	}
	command, err := model.Cli.Install(sdk, version)
	if err != nil {
		return err
	}
	model.Run(command)
	return nil
}

// InstallMissing queues at place the installation of what the project in folder misses,
// which asks vfox about the project first, and so takes a while.
func (b pageBackend) InstallMissing(_ context.Context, at pages.Place, folder string) error {
	model, err := b.modelAt(at)
	if err != nil {
		return err
	}
	_, err = model.Projects.InstallMissing(folder)
	return err
}

// actionProblem says why an action of the pages was not done: refused says why the pages
// refused it.
func (a *App) actionProblem(err error, refused string) string {
	switch {
	case errors.Is(err, errReadOnly):
		return a.T("environmentReadOnly")
	case errors.Is(err, pages.ErrRefused):
		return refused
	}
	return a.describeProjectError(err)
}
