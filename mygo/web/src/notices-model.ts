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

// The notices (docs/en/dev/ui-spec.md#notices): what the overview lists of them, how the page of them groups them, and what each
// one says, so that the web interface decides it as the desktop and the phone do and says it in the same words. This is the
// twin of mygo/ui/pages/notices.go. What a notice is and when it is new is decided on the computer that runs vfox
// (mygo/core/notice); here is only how it is told, and how a mark looks before the computer has answered it.

import type { DoctorReport, Finding, Notice, NoticeMissing, Notices, NoticeState, Projects } from "./api";
import { findingTitle, severityText } from "./finding-text";
import { t, tf, tn } from "./i18n";
import { findProject, summarize } from "./project-model";
import { state, type NoticeMark, type NoticeStore } from "./state";

/** How many notices that are new the overview lists before it offers the rest (pages.OverviewShown). */
export const OVERVIEW_SHOWN = 5;

/** How long the computer keeps a notice that does not need attention any more, in days (notice.KeepResolved). */
export const KEEP_RESOLVED_DAYS = 30;

/** The largest count that the badge of the overview writes out (pages.BadgeCount). */
const MAX_BADGE = 99;

const MINUTE = 60_000;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;

// How bad a severity of vfox is, the worst first (vfox.SeverityRank of the application): an error, a warning, a notice, any other.
const SEVERITIES = ["error", "warn", "info"];
const severityRank = (severity: string): number => {
  const rank = SEVERITIES.indexOf(severity);
  return rank < 0 ? SEVERITIES.length : rank;
};

// Where a state comes in the order of the notices: what is new, then what was read, then what is resolved.
const STATES: NoticeState[] = ["new", "read", "resolved"];

/** What the computer answered, as the page keeps it: with a list where it sent none (a list without notices is null in some JSON), and the others as they are. */
export function normalizeNotices(answer: Notices | null): Notices {
  const notices = answer?.notices ?? [];
  return { notices, unread: answer?.unread ?? notices.filter((notice) => notice.state === "new").length, changed: answer?.changed ?? [] };
}

// The folder that a finding is about, for a check that tells of each folder in a finding of its own (vfox.DoctorFinding.Folder).
const findingFolder = (finding: Finding): string =>
  (finding.id === "path.shadowed" ? finding.detail?.directory : finding.id === "path.unusable" ? finding.detail?.path : "") ?? "";

/**
 * The ID that a finding of the report has as a notice (notice.FindingItem): the check, the plugin and the version, the alias
 * where it is about one, and the folder where the check tells of each folder by itself.
 */
export const findingNoticeId = (finding: Finding): string => {
  const folder = findingFolder(finding);
  return "finding:" + finding.id + ":" + finding.sdk + "@" + finding.version + (finding.alias ? ":" + finding.alias : "") + (folder ? ":" + folder : "");
};

/**
 * The order in which the computer reads what the notices are made of, which orders the notices of one state, one severity and one
 * kind (notice.Journal): the projects as the page lists them and the findings as the report has them.
 */
export interface Sources {
  projects: string[];
  findings: string[];
}

/** The order of the sources, from what the page has of the projects and of the report of the doctor. */
export function sourcesOf(projects: Projects | null, report: DoctorReport | null): Sources {
  return { projects: (projects?.projects ?? []).map((project) => project.path), findings: (report?.findings ?? []).map(findingNoticeId) };
}

/**
 * The notices as the page shows them: what the computer said last, with the marks that it has not answered yet applied, in the
 * order that the computer gives. Null until the computer has said anything.
 */
export function noticesOf(store: NoticeStore): Notice[] | null {
  if (!store.confirmed) return null;
  const sources = sourcesOf(state.projects, state.doctor.report);
  // The computer keeps the notice of a finding that the person ignores as one that was resolved, which would say that it was put
  // right: what the report says is ignored is not listed.
  const ignored = new Set((state.doctor.report?.findings ?? []).filter((finding) => finding.ignored).map(findingNoticeId));
  const listed = ignored.size ? store.confirmed.notices.filter((notice) => notice.kind !== "finding" || !ignored.has(notice.id)) : store.confirmed.notices;
  return store.marks.reduce((notices, mark) => applyMark(notices, mark, sources), listed);
}

// The kinds of notices in the order that the computer reads their sources in: the projects, then the global versions that are
// missing, then the SDKs of the system, then the findings.
const KINDS: Notice["kind"][] = ["project", "missing", "system", "finding"];

// Where a notice stands in the order of the notices (notice.Journal.Snapshot): by state, and in the first two by how bad it is, by kind,
// and by where its source puts it; a notice that its source does not name, and the resolved, which the computer orders by when they
// were resolved, stand after the others of their kind.
function place(notice: Notice, sources: Sources): number[] {
  const resolved = notice.state === "resolved";
  const within = notice.kind === "project" ? sources.projects.indexOf(notice.path ?? "") : notice.kind === "finding" ? sources.findings.indexOf(notice.id) : 0;
  const unknown = notice.kind === "project" ? sources.projects.length : sources.findings.length;
  return [STATES.indexOf(notice.state), resolved ? 0 : severityRank(notice.severity), resolved ? 0 : KINDS.indexOf(notice.kind), resolved || within < 0 ? unknown : within];
}

const before = (a: number[], b: number[]): boolean => {
  for (let i = 0; i < a.length; i++) if (a[i] !== b[i]) return a[i] < b[i];
  return false;
};

/**
 * The notices once a mark is done: those of the mark that are new become read, or those that were read become new, each among the
 * notices of its new state where the computer would put it, and the others where they were. The computer has the last word on all
 * of it: this is what the page shows until its answer comes, and is what its answer says wherever the page knows the order of the
 * sources, so that a notice does not move once the answer comes.
 */
export function applyMark(notices: Notice[], mark: NoticeMark, sources: Sources = { projects: [], findings: [] }): Notice[] {
  const from: NoticeState = mark.read ? "new" : "read";
  const ids = new Set(mark.ids);
  const moved: Notice[] = [];
  const rest: Notice[] = [];
  for (const notice of notices) {
    if (!ids.has(notice.id) || notice.state !== from) {
      rest.push(notice);
    } else if (mark.read) {
      moved.push({ ...notice, state: "read", read: mark.at });
    } else {
      const { read: _read, ...kept } = notice;
      moved.push({ ...kept, state: "new" });
    }
  }
  // Each goes before the first notice that comes after it, and after those that are as far as it is.
  for (const notice of moved) {
    const here = place(notice, sources);
    const at = rest.findIndex((other) => before(here, place(other, sources)));
    rest.splice(at < 0 ? rest.length : at, 0, notice);
  }
  return rest;
}

/** How many of the notices are new. */
export function unreadOf(notices: Notice[] | null): number {
  return (notices ?? []).filter((notice) => notice.state === "new").length;
}

/** The IDs of the notices that are new. */
export function newIds(notices: Notice[]): string[] {
  return notices.filter((notice) => notice.state === "new").map((notice) => notice.id);
}

/** Which of the notices a mark would change: those that are new where it marks them as read, and those that were read where it does not. */
export function changing(notices: Notice[], ids: string[], read: boolean): string[] {
  const from: NoticeState = read ? "new" : "read";
  return ids.filter((id) => notices.some((notice) => notice.id === id && notice.state === from));
}

/** The count that the badge of the overview shows: how many notices are new, up to 99. */
export function badgeCount(unread: number): number {
  return Math.min(Math.max(unread, 0), MAX_BADGE);
}

/** The name of the badge of the navigation, for assistive technology: how many notices are new (noticesBadgeName). */
export function badgeName(count: number): string {
  return tn("noticesBadgeNameOne", "noticesBadgeName", count);
}

/** What the section of the overview lists of the notices (pages.OverviewList). */
export interface OverviewList {
  /** The notices that are new that it lists, the worst first: the first few, or all of them where the person asked for it. */
  shown: Notice[];
  /** How many are new, and how many of those it does not list. */
  unread: number;
  hidden: number;
  /** How many were marked as read and still need attention, and how many do not need it any more. */
  read: number;
  resolved: number;
}

/** What the overview lists of the notices: those that are new, and none of those that were read or are resolved, which have a page. */
export function overviewOf(notices: Notice[], all: boolean): OverviewList {
  const list: OverviewList = { shown: [], unread: 0, hidden: 0, read: 0, resolved: 0 };
  for (const notice of notices) {
    if (notice.state === "new") {
      list.unread++;
      if (all || list.shown.length < OVERVIEW_SHOWN) list.shown.push(notice);
    } else if (notice.state === "read") list.read++;
    else if (notice.state === "resolved") list.resolved++;
  }
  list.hidden = list.unread - list.shown.length;
  return list;
}

/**
 * What the section says where it lists no notice: that nothing needs attention, or that nothing is new while those that were
 * marked as read still need it. Empty where it lists some.
 */
export function emptyText(list: OverviewList): string {
  if (list.shown.length) return "";
  if (list.read > 0) return tn("noticesNothingNewOne", "noticesNothingNew", list.read);
  return t("noticesNothing");
}

/** One of the groups of the page of the notices. */
export interface NoticeGroup {
  state: NoticeState;
  /** What the notices of the group are, with how many; and how a notice gets into the group and out of it, empty for the new ones. */
  title: string;
  note: string;
  /** The notices of the group, in the order that the computer gives. */
  notices: Notice[];
}

/** The groups of the page: the notices that are new, those that were read and those that are resolved, and none for a group without any. */
export function groupsOf(notices: Notice[]): NoticeGroup[] {
  const groups: NoticeGroup[] = [];
  for (const state of STATES) {
    const found = notices.filter((notice) => notice.state === state);
    if (!found.length) continue;
    const n = found.length;
    switch (state) {
      case "new":
        groups.push({ state, title: tf("noticesGroupNew", { n }), note: "", notices: found });
        break;
      case "read":
        groups.push({ state, title: tf("noticesGroupRead", { n }), note: t("noticesNoteRead"), notices: found });
        break;
      default:
        groups.push({ state, title: tf("noticesGroupResolved", { n }), note: tf("noticesNoteResolved", { days: KEEP_RESOLVED_DAYS }), notices: found });
    }
  }
  return groups;
}

/** Every version that a project misses, in full, as the name that assistive technology reads of a row: `nodejs 22, maven 3.9.16, go 1.27`. */
export function missingNames(missing: NoticeMissing[]): string {
  return missing.map((version) => version.sdk + " " + version.required).join(t("listSeparator"));
}

/** The versions that a project misses, as `nodejs 22, maven 3.9.16 +2`: the first of them named, and the rest counted. */
export function missingSummary(missing: NoticeMissing[]): string {
  const { named, more } = summarize(missing.map((version) => version.sdk + " " + version.required));
  return named.join(t("listSeparator")) + (more ? " +" + more : "");
}

/**
 * What a notice is, in a few words: the versions that a project misses, the global versions that are not installed, the SDKs of
 * the system that vfox could manage, or the finding.
 */
export function noticeTitle(notice: Notice): string {
  switch (notice.kind) {
    case "project":
      return tn("missingOne", "missingMany", notice.missing?.length ?? 0, { name: notice.name ?? "" });
    case "missing":
      return tn("noticeMissingOne", "noticeMissingMany", notice.missing?.length ?? 0);
    case "system":
      return tn("systemOverviewOne", "systemOverview", notice.found ?? 0);
    default:
      return notice.finding ? findingTitle(notice.finding) : notice.id;
  }
}

/**
 * The count that the title of a notice says, which rolls as it changes while the row is looked at: how many global versions are not
 * installed, and how many SDKs of the system vfox could manage. None for the other titles, which hold no count, or a name among their
 * words (the project that misses versions), and are shown as they stand.
 */
export function noticeTitleCount(notice: Notice): number | undefined {
  switch (notice.kind) {
    case "missing":
      return notice.missing?.length ?? 0;
    case "system":
      return notice.found ?? 0;
    default:
      return undefined;
  }
}

/** The line under the title of a notice: the versions that are missing, how bad a finding is, and none for the SDKs of the system. */
export function noticeDetail(notice: Notice): string {
  switch (notice.kind) {
    case "project":
    case "missing":
      return missingSummary(notice.missing ?? []);
    case "finding":
      return [severityText(notice.severity), notice.finding?.hints?.[0] ?? ""].filter(Boolean).join(" · ");
    default:
      return "";
  }
}

/** How long before `now` (milliseconds) a time was: just now, in minutes, in hours or in days. A time that is not before it is just now. */
export function ago(now: number, time: string): string {
  const elapsed = now - Date.parse(time);
  if (!(elapsed >= MINUTE)) return t("noticesAgoNow");
  if (elapsed < HOUR) return tn("noticesAgoMinuteOne", "noticesAgoMinutes", Math.floor(elapsed / MINUTE));
  if (elapsed < DAY) return tn("noticesAgoHourOne", "noticesAgoHours", Math.floor(elapsed / HOUR));
  return tn("noticesAgoDayOne", "noticesAgoDays", Math.floor(elapsed / DAY));
}

/** The time that the line of a notice says: since when it is new, when it was read, or when it was resolved. */
export function timeOf(notice: Notice): string {
  if (notice.state === "read" && notice.read) return notice.read;
  if (notice.state === "resolved" && notice.resolved) return notice.resolved;
  return notice.first;
}

/** The line of a notice about its time, on the page: since when it is new, when it was read, or when it was resolved. */
export function when(now: number, notice: Notice): string {
  const how = ago(now, timeOf(notice));
  switch (notice.state) {
    case "read":
      return tf("noticesReadAt", { when: how });
    case "resolved":
      return tf("noticesResolvedAt", { when: how });
    default:
      return tf("noticesSeen", { when: how });
  }
}

/** What the snack bar says after `count` notices were marked as read, or made new again: it comes with Undo, never with a question first. */
export function marked(read: boolean, count: number): string {
  return read ? tn("noticesMarkedReadOne", "noticesMarkedRead", count) : tn("noticesMarkedUnreadOne", "noticesMarkedUnread", count);
}

/** The name of the button that marks a notice as read, or new again, for assistive technology: it says which notice. */
export function markName(read: boolean, notice: Notice): string {
  return tf(read ? "noticesMarkReadNamed" : "noticesMarkUnreadNamed", { name: notice.name || noticeTitle(notice) });
}

/**
 * How long until what a time says of one of the notices changes, in milliseconds: until the next minute of it, the next hour or
 * the next day, whichever the line counts in. Infinity without any notice.
 */
export function untilChange(now: number, notices: Notice[]): number {
  let soonest = Infinity;
  for (const notice of notices) {
    const elapsed = now - Date.parse(timeOf(notice));
    if (Number.isNaN(elapsed)) continue;
    // Counted in minutes up to the hour, then in hours, then in days; "just now", and a time that is not before now, last a minute.
    const unit = elapsed < HOUR ? MINUTE : elapsed < DAY ? HOUR : DAY;
    const next = elapsed < MINUTE ? MINUTE : (Math.floor(elapsed / unit) + 1) * unit;
    soonest = Math.min(soonest, next - elapsed);
  }
  return soonest;
}

/**
 * Whether a press on the row of a notice opens what it is about. A notice whose subject is gone is not pressable: a project that was
 * removed from the page, and what does not need attention any more but the folder of a project that is still listed, and the plugin
 * of a finding or of the only global version that was put right while it is installed, `installed`, whose page is what there is to
 * open.
 */
export function opensNotice(notice: Notice, projects: Projects | null, installed: readonly string[] = []): boolean {
  switch (notice.kind) {
    case "missing":
      return notice.state !== "resolved" || (notice.missing?.length === 1 && installed.includes(notice.missing[0].sdk));
    case "project":
      return !!notice.path && (projects === null || !!findProject(projects, notice.path));
    case "system":
      return notice.state !== "resolved";
    default:
      return !!notice.finding && (notice.state !== "resolved" || (!!notice.finding.sdk && installed.includes(notice.finding.sdk)));
  }
}
