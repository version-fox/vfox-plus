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

package screens

// The backend of the shared pages (mygo/ui/pages) on the phone: the computer that it is
// paired with, through the service, whose calls go to the place where an action was
// started (Service.StartTaskAt, Service.InstallProjectAt), or nowhere.

import (
	"context"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// pageBackend is the Backend of the shared pages on the phone.
type pageBackend struct {
	service *app.Service
}

// backend is where the actions of the shared pages go.
func (r *Root) backend() pages.Backend {
	return pageBackend{service: r.service}
}

// Here is the computer and the environment that the phone shows.
func (b pageBackend) Here() pages.Place {
	place := b.service.Place()
	return pages.Place{Computer: place.Computer, Environment: place.Environment}
}

// Install queues the installation of a version at place.
func (b pageBackend) Install(ctx context.Context, at pages.Place, sdk, version string) error {
	_, err := b.service.StartTaskAt(ctx, appPlace(at), remote.TaskRequest{Operation: remote.RequestInstall, Sdk: sdk, Version: version})
	return err
}

// InstallMissing has the computer install what the project in folder misses, at place.
func (b pageBackend) InstallMissing(ctx context.Context, at pages.Place, folder string) error {
	_, err := b.service.InstallProjectAt(ctx, appPlace(at), folder)
	return err
}

// appPlace is the place of the service that place names.
func appPlace(place pages.Place) app.Place {
	return app.Place{Computer: place.Computer, Environment: place.Environment}
}
