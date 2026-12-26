/*
 * Copyright 2026 Han Li and contributors
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *   http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

// The name of a control for assistive technology (ui.ts: named), which the scenarios of the desktop press by name: the action and what it acts on,
// with a space between and no colon. The desktop joins them as `tooltip + " " + name` (mygo/ui/groups.go), and its scenarios press `Add testsdk`
// and `Change Download mirror`; the documentation names the button of a member of a group "Remove from group Alpha".

import { afterEach, describe, expect, it } from "vitest";
import { setLang, t } from "./i18n";
import { named } from "./ui";

afterEach(() => setLang("en"));

describe("the name of a control", () => {
  it("is the action and what it acts on with a space between, as the desktop names its buttons", () => {
    setLang("en");
    expect(named("Remove from group", "Alpha")).toBe("Remove from group Alpha");
    expect(named(t("registryAdd"), "testsdk")).toBe("Add testsdk");
    expect(named(t("change"), "Download mirror")).toBe("Change Download mirror");
  });

  it.each(["en", "zh"] as const)("has no colon of either width, in %s: the action and the name only", (language) => {
    setLang(language);
    for (const action of [t("cancel"), t("install"), t("actions"), t("projectGroupRemoveMember")]) {
      expect(named(action, "nodejs 22")).toBe(action + " nodejs 22");
    }
  });
});
