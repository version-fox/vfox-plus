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

import { afterEach, describe, expect, it } from "vitest";
import type { Notice, Projects } from "./api";
import { setLang } from "./i18n";
import {
  ago as agoText,
  applyMark,
  badgeCount,
  badgeName,
  changing,
  emptyText,
  findingNoticeId,
  groupsOf,
  markName,
  marked,
  missingSummary,
  newIds,
  noticeDetail,
  noticesOf,
  noticeTitle,
  normalizeNotices,
  opensNotice,
  OVERVIEW_SHOWN,
  overviewOf,
  sourcesOf,
  timeOf,
  unreadOf,
  untilChange,
  when,
} from "./notices-model";
import { ago, asRead, asResolved, found, NOW, project, storeOf, system } from "./notice-fixtures";
import { emptyDoctor, state } from "./state";

afterEach(() => {
  setLang("en");
  state.projects = null;
  state.doctor = emptyDoctor();
});

// The cases of mygo/ui/pages/notices_test.go, which the desktop and the phone say the notices by: the page says them alike.
const many = (...states: ("new" | "read" | "resolved")[]): Notice[] =>
  states.map((state, i) => {
    const one = project("p" + i, [["nodejs", "22"]], { first: ago((i + 1) * 60) });
    return state === "read" ? asRead(one) : state === "resolved" ? asResolved(one) : one;
  });

// vfox+ hides what the person ignores: the computer keeps the notice of a finding that is ignored as one that was resolved,
// which would say that it was put right.
// A finding said only how bad it was, which told nothing of what to do.
describe("the line of a finding", () => {
  it("says how bad it is and the first thing that vfox suggests", () => {
    expect(noticeDetail(found({ severity: "error", hints: ["Reinstall it", "Or unlink it"] }))).toBe("Error · Reinstall it");
    expect(noticeDetail(found({ severity: "warn", hints: [] }))).toBe("Warning");
  });
});

describe("the notices of the findings that the person ignores", () => {
  it("are not listed, resolved or not, while the report says that they are ignored", () => {
    const drift = found();
    const shadowed = found({ id: "path.shadowed", sdk: "", version: "", detail: { directory: "/usr/bin" } }, { id: "finding:path.shadowed:@:/usr/bin" });
    const store = storeOf([drift, asResolved(shadowed), project("shop")]);
    expect(noticesOf(store)!.map((notice) => notice.id)).toEqual([drift.id, shadowed.id, "project:/work/shop"]);
    state.doctor.report = { ok: true, findings: [{ ...drift.finding!, ignored: true }, { ...shadowed.finding!, ignored: true }] };
    expect(noticesOf(store)!.map((notice) => notice.id)).toEqual(["project:/work/shop"]);
    state.doctor.report = { ok: false, findings: [drift.finding!] };
    expect(noticesOf(store)).toHaveLength(3);
  });
});

describe("what the overview lists of the notices", () => {
  const states = [...Array<"new">(7).fill("new"), "read", "read", "resolved"] as ("new" | "read" | "resolved")[];

  it("is the first of those that are new, and none that were read or are resolved", () => {
    const notices = many(...states);
    const list = overviewOf(notices, false);
    expect(OVERVIEW_SHOWN).toBe(5);
    expect([list.shown.length, list.unread, list.hidden, list.read, list.resolved]).toEqual([5, 7, 2, 2, 1]);
    expect(list.shown.map((n) => n.id)).toEqual(notices.slice(0, 5).map((n) => n.id));
    expect(list.shown.every((n) => n.state === "new")).toBe(true);
  });

  it("is all of those that are new where the person asks, and no more", () => {
    const all = overviewOf(many(...states), true);
    expect([all.shown.length, all.hidden, all.unread]).toEqual([7, 0, 7]);
    const few = overviewOf(many("new", "new"), false);
    expect([few.shown.length, few.hidden]).toEqual([2, 0]);
  });
});

describe("what the section says where it lists nothing", () => {
  const says = (...states: ("new" | "read" | "resolved")[]) => emptyText(overviewOf(many(...states), false));

  it("tells nothing at all, or only what is resolved, from what was read and still needs attention", () => {
    expect(emptyText(overviewOf([], false))).toBe("Nothing needs attention.");
    expect(says("resolved", "resolved")).toBe("Nothing needs attention.");
    expect(says("read")).toBe("Nothing new. 1 notice that you marked as read still needs attention.");
    expect(says("read", "read", "resolved")).toBe("Nothing new. 2 notices that you marked as read still need attention.");
    setLang("zh");
    expect(says("read", "read")).toBe("没有新事项。你标为已读的 2 项仍需处理。");
    expect(says()).toBe("没有需要处理的事项。");
  });

  it("says nothing where a notice that is new is listed", () => {
    expect(says("new", "read")).toBe("");
  });
});

describe("the groups of the page", () => {
  it("are the notices that are new, those that were read and those that are resolved, with how a notice gets into each", () => {
    const groups = groupsOf(many("new", "new", "read", "resolved", "resolved", "resolved"));
    expect(groups.map((g) => [g.state, g.title, g.note, g.notices.length])).toEqual([
      ["new", "New · 2", "", 2],
      ["read", "Read · 1", "You marked these as read. They turn new again when there is news about them.", 1],
      ["resolved", "Resolved · 3", "These no longer need attention. They are kept for 30 days.", 3],
    ]);
  });

  it("leave out a group that has none", () => {
    expect(groupsOf(many("resolved")).map((g) => g.state)).toEqual(["resolved"]);
    expect(groupsOf([])).toEqual([]);
    setLang("zh");
    expect(groupsOf(many("new", "read")).map((g) => g.title)).toEqual(["未读 · 1", "已读 · 1"]);
  });
});

describe("what a notice says", () => {
  const missing: [string, string][] = [["nodejs", "22"], ["maven", "3.9.16"], ["go", "1.27"], ["java", "21"], ["zig", "0.16"]];
  const cases: [string, Notice, string, string, string, string][] = [
    ["a project", project("api", missing), "api: 5 versions are missing", "nodejs 22, maven 3.9.16, go 1.27 +2", "api 缺少 5 个版本", "nodejs 22、maven 3.9.16、go 1.27 +2"],
    ["the SDKs of the system", system(3), "3 SDKs not managed by vfox", "", "3 个 SDK 未由 vfox 管理", ""],
    ["a finding of a check", found(), "flutter@3.47.7 changed", "Warning", "flutter@3.47.7 有改动", "警告"],
    ["a check without words", found({ id: "something.new", sdk: "", version: "", severity: "error", message: "vfox says so" }), "vfox says so", "Error", "vfox says so", "错误"],
    ["a finding with no words", found({ id: "something.else", sdk: "", version: "", severity: "info", message: "" }), "something.else", "Notice", "something.else", "提示"],
  ];

  it.each(cases)("names %s in a few words, in English and in Chinese", (_name, notice, title, detail, zhTitle, zhDetail) => {
    expect([noticeTitle(notice), noticeDetail(notice)]).toEqual([title, detail]);
    setLang("zh");
    expect([noticeTitle(notice), noticeDetail(notice)]).toEqual([zhTitle, zhDetail]);
  });

  it("names the one version of a project, and all of four, with no more counted for one that is left", () => {
    expect(noticeTitle(project("one", [["nodejs", "22"]]))).toBe("one: 1 version is missing");
    expect(noticeDetail(project("a", missing.slice(0, 4)))).toBe("nodejs 22, maven 3.9.16, go 1.27, java 21");
    expect(missingSummary([])).toBe("");
  });

  it("falls back on the ID of a notice that has nothing to say it by", () => {
    expect(noticeTitle({ ...found(), finding: undefined })).toBe("finding:sdk.drift:flutter@3.47.7");
    expect(noticeDetail({ ...system(), kind: "project" })).toBe("");
  });
});

describe("how long ago", () => {
  const minute = 60_000;
  const hour = 60 * minute;
  const day = 24 * hour;
  const cases: [number, string, string][] = [
    [-hour, "just now", "刚刚"],
    [0, "just now", "刚刚"],
    [59_000, "just now", "刚刚"],
    [minute, "a minute ago", "1 分钟前"],
    [59 * minute, "59 minutes ago", "59 分钟前"],
    [hour, "an hour ago", "1 小时前"],
    [23 * hour + 59 * minute, "23 hours ago", "23 小时前"],
    [day, "yesterday", "昨天"],
    [47 * hour, "yesterday", "昨天"],
    [48 * hour, "2 days ago", "2 天前"],
    [400 * day, "400 days ago", "400 天前"],
  ];

  it.each(cases)("says %i milliseconds as the page does on the desktop", (elapsed, en, zh) => {
    const time = new Date(NOW - elapsed).toISOString();
    expect(agoText(NOW, time)).toBe(en);
    setLang("zh");
    expect(agoText(NOW, time)).toBe(zh);
  });

  it("says a time that cannot be read as just now", () => {
    expect(agoText(NOW, "not a time")).toBe("just now");
  });

  it("is the line of a notice by where it stands: since when it is new, when it was read, when it was resolved", () => {
    const notices = [project("a", [["nodejs", "22"]], { first: ago(60) }), asRead(project("b")), asResolved(project("c"))];
    expect(notices.map((n) => when(NOW, n))).toEqual(["First seen an hour ago", "Read a minute ago", "Resolved 2 days ago"]);
    setLang("zh");
    expect(when(NOW, notices[2])).toBe("2 天前已解决");
    expect(when(NOW, notices[0])).toBe("1 小时前首次出现");
  });

  it("takes the time that the line says from the state, and the time of its appearing where another is missing", () => {
    expect(timeOf(asRead(project("a"), 5))).toBe(ago(5));
    expect(timeOf(asResolved(project("a"), 7))).toBe(ago(7));
    expect(timeOf({ ...project("a"), state: "read" })).toBe(ago(60));
  });
});

describe("what marking says", () => {
  it("is said with how many, in the singular for one, and comes with Undo", () => {
    expect([marked(true, 1), marked(true, 4), marked(false, 1), marked(false, 3)]).toEqual([
      "Marked as read",
      "4 marked as read",
      "Marked as unread",
      "3 marked as unread",
    ]);
    setLang("zh");
    expect([marked(true, 1), marked(true, 4), marked(false, 1), marked(false, 3)]).toEqual(["已标为已读", "已将 4 项标为已读", "已标为未读", "已将 3 项标为未读"]);
  });

  it("names the button for assistive technology by the notice, by its name or else by what it says", () => {
    expect(markName(true, project("p0"))).toBe("Mark p0 as read");
    expect(markName(true, system(2))).toBe("Mark 2 SDKs not managed by vfox as read");
    setLang("zh");
    expect(markName(false, project("p0"))).toBe("将 p0 标为未读");
  });

  it("counts the badge up to 99, and says what it counts", () => {
    for (const [count, want] of [[0, 0], [7, 7], [99, 99], [100, 99], [5000, 99], [-3, 0]]) expect(badgeCount(count), String(count)).toBe(want);
    expect([badgeName(1), badgeName(12)]).toEqual(["1 new notice", "12 new notices"]);
    setLang("zh");
    expect([badgeName(1), badgeName(12)]).toEqual(["1 项新通知", "12 项新通知"]);
  });
});

describe("a mark that the computer has not answered", () => {
  const list = [project("a"), found({ id: "sdk.drift", sdk: "dart", version: "3", severity: "warn" }), system(), asRead(project("old")), asResolved(project("gone"))];
  const mark = (ids: string[], read = true) => ({ ids, read, at: "2026-12-09T10:00:00.000Z" });

  it("moves a notice that is new to those that were read, as read now, with the others where they were", () => {
    const after = applyMark(list, mark([list[1].id]));
    // Those that were read stay in the order of their severity: the error of the project that was read before the warning that is read now.
    expect(after.map((n) => n.id + ":" + n.state)).toEqual([
      "project:/work/a:new",
      "system:new",
      "project:/work/old:read",
      "finding:sdk.drift:dart@3:read",
      "project:/work/gone:resolved",
    ]);
    expect(after.find((n) => n.id === list[1].id)?.read).toBe("2026-12-09T10:00:00.000Z");
  });

  it("puts a notice that moved among those of its new state with the worst first", () => {
    const errors = [project("a"), found({ sdk: "dart", severity: "warn" }), asRead(found({ sdk: "java", id: "sdk.link-dangling", severity: "error" })), asRead(found({ sdk: "zig", severity: "info" }))];
    const after = applyMark(errors, mark([errors[0].id]));
    expect(after.map((n) => n.state)).toEqual(["new", "read", "read", "read"]);
    // An error of a project goes before the error that was read already, and a warning goes before a notice.
    expect(after.slice(1).map((n) => n.severity)).toEqual(["error", "error", "info"]);
  });

  it("makes a notice that was read new again, without the time that it was read", () => {
    const after = applyMark(list, mark(["project:/work/old"], false));
    const again = after.find((n) => n.id === "project:/work/old")!;
    expect([again.state, "read" in again]).toEqual(["new", false]);
    expect(after.slice(0, 4).every((n) => n.state === "new")).toBe(true);
  });

  it("leaves alone what is not in the state that it changes, what it does not name and what is resolved, and the list that it was given", () => {
    const copy = JSON.parse(JSON.stringify(list));
    expect(applyMark(list, mark(["project:/work/old", "project:/work/gone", "no-such-notice"])).map((n) => n.state)).toEqual(list.map((n) => n.state));
    expect(applyMark(list, mark(["project:/work/a"], false)).map((n) => n.state)).toEqual(list.map((n) => n.state));
    applyMark(list, mark([list[0].id]));
    expect(list).toEqual(copy);
  });

  it("is shown over what the computer said, in the order that the marks were made in, and is none before it said anything", () => {
    // The first notice is read and then new again, and the SDKs of the system are read: the second mark undoes the first.
    const store = storeOf(list, [mark([list[0].id]), mark([list[0].id], false), mark([list[2].id])]);
    expect(noticesOf(store)!.map((n) => n.id + ":" + n.state)).toEqual([
      "project:/work/a:new",
      "finding:sdk.drift:dart@3:new",
      "project:/work/old:read",
      "system:read",
      "project:/work/gone:resolved",
    ]);
    expect(noticesOf(storeOf(list))).toEqual(list);
    expect(noticesOf({ ...storeOf(list), confirmed: null })).toBeNull();
    // The computer's own copy is not touched by a mark that waits for it.
    expect(store.confirmed!.notices[0].state).toBe("new");
  });

  it("counts what is new, and names what a mark would change", () => {
    expect(unreadOf(list)).toBe(3);
    expect(unreadOf(null)).toBe(0);
    expect(newIds(list)).toEqual([list[0].id, list[1].id, list[2].id]);
    expect(changing(list, [list[0].id, "project:/work/old", "none"], true)).toEqual([list[0].id]);
    expect(changing(list, [list[0].id, "project:/work/old", "none"], false)).toEqual(["project:/work/old"]);
  });
});

// A notice that a mark moves is put where the computer will put it, so that the answer does not move it again: in front of the others
// of its state that come after it, which are as bad and are of a kind that comes after, or are of its kind and come after it in the
// order of the page and of the report.
describe("where a mark puts a notice", () => {
  const at = "2026-12-09T10:00:00.000Z";
  const mark = (ids: string[], read: boolean) => ({ ids, read, at });
  const names = (notices: Notice[]) => notices.map((n) => n.name ?? n.finding?.sdk ?? n.id);

  it("is among the projects in the order that the page lists them, where it comes back", () => {
    const [a, b, c] = ["a", "b", "c"].map((name) => project(name));
    // The page lists c, a, b: of these, c was read, and the others are new, in the order of the page.
    const sources = { projects: ["/work/c", "/work/a", "/work/b"], findings: [] };
    const list = [a, b, asRead(c)];
    expect(names(applyMark(list, mark([c.id], false), sources))).toEqual(["c", "a", "b"]);
    // And as a notice that it is, where the page knows no order, after those that are as far as it is.
    expect(names(applyMark(list, mark([c.id], false)))).toEqual(["a", "b", "c"]);
    // One that is read goes among those that were read, in the same order.
    expect(names(applyMark([c, a, b], mark([a.id], true), sources))).toEqual(["c", "b", "a"]);
    expect(names(applyMark([c, b, asRead(a)], mark([b.id], true), sources))).toEqual(["c", "a", "b"]);
  });

  it("is among the findings in the order of the report, after the projects and the SDKs of the system that are as bad", () => {
    const dart = found({ sdk: "dart", version: "3", severity: "warn" });
    const java = found({ sdk: "java", version: "21", severity: "warn" });
    const zig = found({ sdk: "zig", version: "0.16", severity: "warn" });
    // The report has java, zig, dart: java and dart are new, in that order, and zig was read.
    const sources = { projects: [], findings: [java.id, zig.id, dart.id] };
    expect(names(applyMark([java, dart, asRead(zig)], mark([zig.id], false), sources))).toEqual(["java", "zig", "dart"]);
    // A project and the SDKs of the system go before a finding as bad as they are, as the computer reads them first.
    const warned = project("w", [["nodejs", "22"]], { severity: "warn" });
    const mild = system(2, { severity: "warn" });
    expect(names(applyMark([java, dart, asRead(warned), asRead(mild)], mark([warned.id, mild.id], false), sources))).toEqual(["w", "system", "java", "dart"]);
    // A worse notice goes first whatever its kind, and a milder one last.
    const worse = found({ sdk: "zz", version: "1", severity: "error" });
    expect(names(applyMark([java, dart, asRead(worse)], mark([worse.id], false), sources))).toEqual(["zz", "java", "dart"]);
  });

  it("is last among those of its kind that the page does not know the source of", () => {
    const listed = project("listed");
    const other = project("other");
    expect(names(applyMark([listed, asRead(other)], mark([other.id], false), { projects: ["/work/listed"], findings: [] }))).toEqual(["listed", "other"]);
  });

  it("is told by what the page has of the projects and of the report, which every list of notices is shown in", () => {
    const shop = project("shop");
    const api = project("api");
    state.projects = { projects: [{ path: "/work/api" }, { path: "/work/shop" }], suggestions: [] } as unknown as Projects;
    state.doctor = { ...emptyDoctor(), report: { ok: false, findings: [{ id: "sdk.drift", severity: "warn", sdk: "dart", version: "3", message: "m", action: "none", alias: "old" }] } };
    expect(sourcesOf(state.projects, state.doctor.report)).toEqual({ projects: ["/work/api", "/work/shop"], findings: ["finding:sdk.drift:dart@3:old"] });
    expect(sourcesOf(null, null)).toEqual({ projects: [], findings: [] });
    const store = storeOf([shop, asRead(api)], [{ ids: [api.id], read: false, at }]);
    expect(names(noticesOf(store)!)).toEqual(["api", "shop"]);
  });

  it("names a finding as the computer does, by its check, its plugin and version, and its alias where it is about one", () => {
    expect(findingNoticeId({ id: "sdk.drift", severity: "warn", sdk: "dart", version: "3", message: "m", action: "none" })).toBe("finding:sdk.drift:dart@3");
    expect(findingNoticeId({ id: "alias.dangling", severity: "warn", sdk: "java", version: "21", message: "m", action: "unsetAlias", alias: "lts" })).toBe("finding:alias.dangling:java@21:lts");
    expect(findingNoticeId({ id: "path.shadowed", severity: "warn", sdk: "java", version: "21", message: "m", action: "none", detail: { directory: "/usr/bin" } })).toBe(
      "finding:path.shadowed:java@21:/usr/bin",
    );
    expect(findingNoticeId({ id: "path.unusable", severity: "error", sdk: "", version: "", message: "m", action: "none", detail: { path: "/opt/x" } })).toBe("finding:path.unusable:@:/opt/x");
    expect(found().id).toBe(findingNoticeId(found().finding!));
  });
});

describe("what the computer answered", () => {
  it("is kept with a list where it sent none, and the count of those that are new where it sent none", () => {
    expect(normalizeNotices(null)).toEqual({ notices: [], unread: 0, changed: [] });
    expect(normalizeNotices({ notices: null, unread: 0, changed: null } as never)).toEqual({ notices: [], unread: 0, changed: [] });
    const a = project("a");
    expect(normalizeNotices({ notices: [a, asRead(project("b"))], changed: ["x"] } as never)).toEqual({ notices: [a, asRead(project("b"))], unread: 1, changed: ["x"] });
  });
});

describe("when what a time says changes", () => {
  const minute = 60_000;
  const second = 1000;
  const at = (elapsed: number) => [project("a", [["nodejs", "22"]], { first: new Date(NOW - elapsed).toISOString() })];

  it("is the time to the next minute while it counts in them, and to the next hour and day after", () => {
    expect(untilChange(NOW, at(0))).toBe(minute);
    expect(untilChange(NOW, at(20 * second))).toBe(40 * second);
    expect(untilChange(NOW, at(minute + 10 * second))).toBe(50 * second);
    expect(untilChange(NOW, at(59 * minute + 59 * second))).toBe(second);
    expect(untilChange(NOW, at(60 * minute))).toBe(60 * minute);
    expect(untilChange(NOW, at(90 * minute))).toBe(30 * minute);
    expect(untilChange(NOW, at(24 * 60 * minute + 5 * minute))).toBe(24 * 60 * minute - 5 * minute);
  });

  it("is the soonest of the notices, and a time that is not before now is a minute after it is", () => {
    const list = [...at(30 * minute), ...at(2 * minute + 50 * second), ...at(0)];
    expect(untilChange(NOW, list)).toBe(10 * second);
    expect(untilChange(NOW, at(-2 * minute))).toBe(3 * minute);
  });

  it("is never where there is no notice to say it of", () => {
    expect(untilChange(NOW, [])).toBe(Infinity);
    expect(untilChange(NOW, [{ ...project("a"), first: "not a time" }])).toBe(Infinity);
  });
});

describe("what a press on the row of a notice opens", () => {
  const projects = { projects: [{ path: "/work/shop" }], suggestions: [] } as unknown as Projects;

  it("is the project, while the page lists it or does not know yet", () => {
    expect(opensNotice(project("shop"), projects)).toBe(true);
    expect(opensNotice(project("removed"), projects)).toBe(false);
    expect(opensNotice(project("removed"), null)).toBe(true);
    expect(opensNotice({ ...project("shop"), path: undefined }, projects)).toBe(false);
    expect(opensNotice(asResolved(project("shop")), projects)).toBe(true);
    expect(opensNotice(asResolved(project("gone")), projects)).toBe(false);
  });

  it("is the page of the SDKs of the system, and the details of a finding, and nothing once they do not need attention", () => {
    expect(opensNotice(system(), null)).toBe(true);
    expect(opensNotice(asRead(system()), null)).toBe(true);
    expect(opensNotice(asResolved(system()), null)).toBe(false);
    expect(opensNotice(found(), null)).toBe(true);
    expect(opensNotice(asResolved(found()), null)).toBe(false);
    // A finding that was put right is its plugin, while that is installed.
    expect(opensNotice(asResolved(found()), null, ["flutter"])).toBe(true);
    expect(opensNotice(asResolved(found()), null, ["nodejs"])).toBe(false);
    expect(opensNotice(asResolved(found({ id: "path.shadowed", sdk: "" })), null, [""])).toBe(false);
    expect(opensNotice({ ...found(), finding: undefined }, null)).toBe(false);
  });
});
