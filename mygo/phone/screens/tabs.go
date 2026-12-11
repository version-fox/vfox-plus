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

import (
	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// tabPage builds the page of a tab. The page of each tab is in the file of its
// group (see the comment at the top of each file).
func (r *Root) tabPage(k kit.Ctx, tab app.Tab) {
	switch tab {
	case app.TabOverview:
		r.overviewTab(k)
	case app.TabProjects:
		r.projectsTab(k)
	case app.TabToolchain:
		r.toolchainTab(k)
	case app.TabSettings:
		r.settingsTab(k)
	}
}

// tabKeys are the messages of the titles of the tabs, which are those of the
// destinations of the desktop.
var tabKeys = map[app.Tab]string{
	app.TabOverview:  "navOverview",
	app.TabProjects:  "navProjects",
	app.TabToolchain: "navToolchain",
	app.TabSettings:  "navSettings",
}

// tabTitle is the title of a tab.
func tabTitle(tab app.Tab) string {
	return tr(tabKeys[tab])
}

// destinations returns the destinations of the bar of the tabs, in their order. The name of a tab is the name of its icon. The
// overview has the badge of the notices that are new (pages.BadgeCount), which says how many they are to assistive technology
// as well, since the digits drawn on the icon are no part of the name of the tab.
func destinations(unread int) []kit.NavDestination {
	tabs := app.Tabs()
	out := make([]kit.NavDestination, 0, len(tabs))
	for _, tab := range tabs {
		destination := kit.NavDestination{Icon: tab.String(), Label: tabTitle(tab)}
		if tab == app.TabOverview && unread > 0 {
			destination.Badge, destination.BadgeName = unread, tr("noticesBadgeName", "count", unread)
		}
		out = append(out, destination)
	}
	return out
}
