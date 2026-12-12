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

// Notices as the computer says them, for the tests of what draws and marks them. Only tests import it.

import type { Finding, Notice, Notices } from "./api";
import { emptyNotices, type NoticeMark, type NoticeStore } from "./state";

/** The moment that the tests are at, when it matters how long ago something was. */
export const NOW = Date.parse("2026-12-09T10:00:00Z");

/** The time of `minutes` before it, as the computer writes one. */
export const ago = (minutes: number): string => new Date(NOW - minutes * 60_000).toISOString();

/** A notice about a project, new, that misses versions. */
export function project(name: string, missing: [string, string][] = [["nodejs", "22"]], over: Partial<Notice> = {}): Notice {
  return {
    id: "project:/work/" + name,
    kind: "project",
    severity: "error",
    path: "/work/" + name,
    name,
    missing: missing.map(([sdk, required]) => ({ sdk, required })),
    state: "new",
    first: ago(60),
    ...over,
  };
}

/** A notice about the versions that the global settings ask for and that are not installed, new. */
export function absent(missing: [string, string][] = [["nodejs", "22"]], over: Partial<Notice> = {}): Notice {
  return { id: "missing", kind: "missing", severity: "warn", missing: missing.map(([sdk, required]) => ({ sdk, required })), state: "new", first: ago(60), ...over };
}

/** A notice about the SDKs of the system that vfox could link, new. */
export function system(found = 3, over: Partial<Notice> = {}): Notice {
  return { id: "system", kind: "system", severity: "info", found, state: "new", first: ago(60), ...over };
}

/** A finding of the doctor, in the shape of the report. */
export function finding(over: Partial<Finding> = {}): Finding {
  return { id: "sdk.drift", severity: "warn", sdk: "flutter", version: "3.47.7", message: "flutter changed", action: "reinstall", ...over };
}

/** A notice about a finding of the doctor, new. */
export function found(over: Partial<Finding> = {}, notice: Partial<Notice> = {}): Notice {
  const one = finding(over);
  return {
    id: "finding:" + one.id + ":" + one.sdk + "@" + one.version,
    kind: "finding",
    severity: one.severity,
    finding: one,
    state: "new",
    first: ago(60),
    ...notice,
  };
}

/** The same notice, marked as read `minutes` ago. */
export const asRead = (notice: Notice, minutes = 1): Notice => ({ ...notice, state: "read", read: ago(minutes) });

/** The same notice, resolved `minutes` ago. */
export const asResolved = (notice: Notice, minutes = 2 * 24 * 60): Notice => ({ ...notice, state: "resolved", resolved: ago(minutes) });

/** What the computer answers for a list of notices, in the order that it gives. */
export function answerOf(notices: Notice[], changed: string[] = []): Notices {
  return { notices, unread: notices.filter((notice) => notice.state === "new").length, changed };
}

/** The notices of the environment as the page keeps them, once the computer said these, with marks that it has not answered yet. */
export function storeOf(notices: Notice[], marks: NoticeMark[] = []): NoticeStore {
  return { ...emptyNotices(), confirmed: answerOf(notices), marks };
}
