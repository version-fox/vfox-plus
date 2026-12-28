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

// The notices as the pages draw them (docs/en/dev/ui-spec.md#notices): the row of a notice, which the overview and the page of the
// notices share, the buttons that mark them, and the page itself, with its groups. What the notices are is decided by the computer
// (data.ts reads them, notices-actions.ts marks them) and what they say is notices-model.ts; this draws them.

import { html, nothing } from "lit-html";
import { ifDefined } from "lit-html/directives/if-defined.js";
import { repeat } from "lit-html/directives/repeat.js";
import type { Notice } from "./api";
import { countedText } from "./count-text";
import { adjacent } from "./dom";
import { loadNotices } from "./data";
import { fixing, fixFinding, findingAction, foldIgnored, ignoreFinding, ignoredSection, openFinding, reconcileDoctor } from "./findings";
import { t } from "./i18n";
import { markAllRead, markNotices, onUndone } from "./notices-actions";
import { groupsOf, markName, missingNames, noticeDetail, noticesOf, noticeTitle, noticeTitleCount, opensNotice, unreadOf, untilChange, when, type NoticeGroup } from "./notices-model";
import { installing, installMissing, openProject } from "./project-actions";
import { findProject, installableTools } from "./project-model";
import { renderNow, update } from "./render";
import { goBack, navigate } from "./router";
import { RowMemory, type Drawn } from "./row-memory";
import { folding, rowClock } from "./rows";
import { readOnly, serverHas, state } from "./state";
import { reconcileSystem } from "./system";
import { installingAll, installVersions } from "./tasks";
import { growFrom } from "./transition";
import { afterNotices, beginNoticesVisit, emptyNotices } from "./overview-motion";
import { avatar, groupHeader, icon, named, pageHeader, projectTile, spinner, stateBlock } from "./ui";

export { folding, rowClock };

export { adjacent };

// The heading of the section that a button is in, which takes the focus where no row is left to take it: a heading is no stop of
// the Tab key, and takes it all the same (page-focus.ts).
function headingOf(button: Element): HTMLElement | null {
  return button.closest("#attention") ? document.getElementById("h-attention") : document.querySelector<HTMLElement>("#pages > .page.active .pagetitle");
}

/**
 * Where the focus goes as the notice of a button leaves: the button of the next notice, else of the one before it, and else the
 * title of the section. A row that is marked folds away and its button with it, which would drop the focus to the top of the document.
 */
export function landing(button: HTMLElement): HTMLElement | null {
  const scope = button.closest("#attention, #noticesPage");
  const marks = scope ? [...scope.querySelectorAll<HTMLElement>(".nrow:not(.leaving) [data-mark]")] : [];
  return adjacent(marks, button) ?? headingOf(button);
}

/** Moves the focus to where it lands, which a heading takes for it. */
function land(target: HTMLElement | null): void {
  if (!target) return;
  if (!target.matches("button, a, input, select, textarea")) target.tabIndex = -1;
  target.focus({ preventScroll: true });
}

/**
 * Gives the focus back as an undo is pressed, which took away the button that had it with its snack bar: to the button of the first
 * notice that came back and is there, and else to the title of the page that is shown. `read` says whether the undo marked them as
 * read, which has them leave: their buttons are where the focus is not wanted, and the title is.
 */
export function giveFocusBack(ids: string[], read: boolean): void {
  renderNow();
  // The rows of the pages that are not shown are still there, with buttons of the same names.
  const named = (id: string) => `#pages > .page.active .nrow:not(.leaving) [data-mark="${id.replace(/["\\]/g, "\\$&")}"]`;
  const buttons = ids.map((id) => document.querySelector<HTMLElement>(named(id))).filter((button): button is HTMLElement => !!button);
  const heading = document.querySelector<HTMLElement>("#pages > .page.active #h-attention") ?? document.querySelector<HTMLElement>("#pages > .page.active .pagetitle");
  land(read ? heading : (buttons[0] ?? heading));
}

onUndone(giveFocusBack);

function pressMark(event: Event, notice: Notice, read: boolean): void {
  const button = event.currentTarget as HTMLElement;
  const next = landing(button);
  void markNotices([notice.id], read);
  land(next);
}

// The button of the row of a finding that ignores it. The row goes, and the focus goes where it goes for a mark.
function ignoreButton(notice: Notice) {
  const finding = notice.finding;
  if (notice.kind !== "finding" || notice.state === "resolved" || !finding || !serverHas("ignoreFindings")) return nothing;
  const press = (event: Event) => {
    const button = event.currentTarget as HTMLElement;
    const next = landing(button.closest(".nrow")?.querySelector<HTMLElement>("[data-mark]") ?? button);
    void ignoreFinding(finding);
    land(next);
  };
  return html`<button type="button" class="iconbtn sm" data-ignore=${notice.id} aria-label=${named(t("findingIgnore"), noticeTitle(notice))} title=${t("findingIgnore")}
    @click=${press}>${icon("visibility-off")}</button>`;
}

/** The button of the row of a notice that marks it as read, or as new again: an icon with its tooltip and a name that says which notice. */
export function markButton(notice: Notice, read: boolean) {
  return html`<button type="button" class="iconbtn sm" data-mark=${notice.id} aria-label=${markName(read, notice)}
    title=${t(read ? "noticesMarkRead" : "noticesMarkUnread")} @click=${(event: Event) => pressMark(event, notice, read)}>
    ${read ? icon("mark-email-read") : icon("mark-email-unread")}
  </button>`;
}

/** The button that marks every notice that is new as read. The focus goes to the title of its section, as the button is gone with the notices. */
export function markAllButton(id: string) {
  const mark = (event: Event) => {
    const button = event.currentTarget as HTMLElement;
    const heading = headingOf(button);
    void markAllRead();
    land(heading);
  };
  return html`<button type="button" class="iconbtn sm" id=${id} aria-label=${t("noticesMarkAllRead")} title=${t("noticesMarkAllRead")} @click=${mark}>
    ${icon("done-all")}
  </button>`;
}

/** What a press on the row of a notice does, or none where what it is about is gone. */
function opener(notice: Notice): ((from: EventTarget | null) => void) | null {
  const installed = state.inventory?.installed.value?.map((sdk) => sdk.Name) ?? [];
  if (!opensNotice(notice, state.projects, installed)) return null;
  switch (notice.kind) {
    case "project":
      return (from) => openProject(notice.path!, from);
    case "system":
      return () => navigate({ page: "system" });
    case "missing": {
      // The page of the only plugin that misses a version, and the toolchain where several do.
      const sdk = notice.missing?.length === 1 ? notice.missing[0].sdk : null;
      return (from) => {
        growFrom(from);
        navigate({ page: "toolchain", sdk, download: false });
      };
    }
    default:
      if (notice.state !== "resolved") return () => openFinding(notice.finding!);
      return (from) => {
        growFrom(from);
        navigate({ page: "toolchain", sdk: notice.finding!.sdk, download: false });
      };
  }
}

// How bad what a notice is about is, as the badge of what leads its row says it: the severity of a project or of a finding, or
// that it was put right. The SDKs of the system are no fault, and have none (noticeLookOf of the desktop).
function badgeOf(notice: Notice): { tone: string; icon: string } | null {
  if (notice.state === "resolved") return { tone: "resolved", icon: "task-alt" };
  if (notice.kind === "system") return null;
  switch (notice.severity) {
    case "error":
      return { tone: "error", icon: "error-fill" };
    case "warn":
      return { tone: "warn", icon: "warning-fill" };
    case "info":
      return { tone: "info", icon: "info-fill" };
    default:
      return null;
  }
}

// What leads the row of a notice, with its badge.
function leading(notice: Notice) {
  const mark = markOf(notice);
  const badge = badgeOf(notice);
  return badge ? html`<span class="badged">${mark}<span class="sevbadge ${badge.tone}" aria-hidden="true">${icon(badge.icon)}</span></span>` : mark;
}

// The tile of a project, the avatar of the plugin of a finding, or an icon.
function markOf(notice: Notice) {
  switch (notice.kind) {
    case "project":
      return projectTile(notice.name || notice.path || "");
    case "system":
      return html`<span class="lead">${icon("travel-explore")}</span>`;
    case "missing":
      return html`<span class="lead">${icon("deployed-code-alert")}</span>`;
    default:
      return notice.finding?.sdk ? avatar(notice.finding.sdk) : html`<span class="lead">${icon("health-and-safety")}</span>`;
  }
}

/** Whether the row of a notice on the overview has a button that does something about it. */
export function offersButton(notice: Notice): boolean {
  switch (notice.kind) {
    case "project": {
      const project = findProject(state.projects, notice.path ?? null);
      return !readOnly() && !!project && installableTools(project).length > 0 && !installing(project);
    }
    case "system":
      return true;
    case "missing":
      return !readOnly() && !installingAll(notice.missing ?? []);
    default:
      return !!notice.finding && !!findingAction(notice.finding) && !fixing(notice.finding);
  }
}

// What the row of a notice on the overview offers besides marking it: to install what a project misses, to see the SDKs of the system,
// and what the application can do about a finding. The first of them is the filled button of the page, the others are tonal.
function action(notice: Notice, filled: boolean) {
  const look = filled ? "primary" : "tonal";
  switch (notice.kind) {
    case "project": {
      const project = findProject(state.projects, notice.path ?? null);
      if (!project || readOnly() || installableTools(project).length === 0) return opensNotice(notice, state.projects) ? icon("chevron-right", "sm muted") : nothing;
      if (installing(project)) return spinner(noticeTitle(notice), true);
      return html`<button type="button" class="btn ${look}" data-fill @click=${() => installMissing(project.path)}>${t("fillMissing")}</button>`;
    }
    case "system":
      return html`<button type="button" class="btn ${look}" id="systemView" @click=${() => navigate({ page: "system" })}>${t("systemView")}</button>`;
    case "missing": {
      const missing = notice.missing ?? [];
      if (readOnly()) return icon("chevron-right", "sm muted");
      if (installingAll(missing)) return spinner(noticeTitle(notice), true);
      return html`<button type="button" class="btn ${look}" data-install-missing @click=${() => void installVersions(missing)}>${t("fillMissing")}</button>`;
    }
    default: {
      const finding = notice.finding;
      const what = finding ? findingAction(finding) : null;
      if (!finding || !what) return nothing;
      // While the task that puts it right waits or runs, the row says that it is being done.
      if (fixing(finding)) return spinner(noticeTitle(notice), true);
      return html`<button type="button" class="btn ${look}" data-fix=${finding.sdk} @click=${() => void fixFinding(finding)}>${what.label}</button>`;
    }
  }
}

/** Where a row is drawn: the section of the overview, which lists what is new and what puts it right, or the page of the notices. */
export type Place = "overview" | "page";

// What ends the row: on the overview, what the notice offers and the button that marks it as read; on the page, the button that
// marks a new one as read and a read one as new again. One that is resolved has no button: the badge of what leads it says that it
// was put right.
function trailing(notice: Notice, place: Place, filled: boolean) {
  // They are one trail, which goes under the text as a whole where there is no room beside it, at the end of its line.
  if (place === "overview") return html`<span class="trail">${action(notice, filled)}${ignoreButton(notice)}${markButton(notice, true)}</span>`;
  switch (notice.state) {
    case "new":
      return html`<span class="trail">${ignoreButton(notice)}${markButton(notice, true)}</span>`;
    case "read":
      return html`<span class="trail">${ignoreButton(notice)}${markButton(notice, false)}</span>`;
    default:
      return nothing;
  }
}

/**
 * The title of a row as it is drawn. The global versions that are not installed and the SDKs of the system that vfox could manage are counted
 * in theirs, and the count rolls as they are installed or linked while the row is looked at (count-text.ts); the other titles are sentences of
 * what is missing or wrong, or have a name among their words, which are shown as they stand.
 */
const countedTitle = (notice: Notice, title: string) => {
  const n = noticeTitleCount(notice);
  return n === undefined ? title : countedText(title, n);
};

/**
 * The row of a notice, as the overview and the page draw it: what it is about, its title and under it what it says (on the page, how
 * long ago it appeared, was read or was resolved), and at its end what can be done. A press opens what it is about, where that is
 * still there. A new notice of an error is in the colours of errors, and one that was read or is resolved is quieter than one that
 * is new. `filled` says that its button is the first action of the section.
 */
export function noticeRow(notice: Notice, place: Place, now: number, filled = false) {
  const title = noticeTitle(notice);
  const detail = noticeDetail(notice);
  // What it says, and on the page since when: one line, in two texts, as a line of times is no sentence for the census to count.
  // The versions that are missing say what that means in a text of their own.
  const meaning = notice.kind === "missing" ? t("noticeMissingBody") : "";
  // What vfox suggests first about a finding is its words, of which a row shows the start on one line, as the desktop does: the
  // details of the finding have it in full, and how bad it is stands on the badge of the row and is said with its name.
  const advice = notice.kind === "finding" ? (notice.finding?.hints?.[0] ?? "") : "";
  const line = [advice ? "" : detail, meaning, place === "page" ? when(now, notice) : ""].filter(Boolean);
  const open = opener(notice);
  // The name that assistive technology reads of the row says every version that is missing, where the line above shortens them, and
  // a finding says how bad it is with its words, as the desktop does.
  const spoken = notice.kind === "project" || notice.kind === "missing" ? missingNames(notice.missing ?? []) : detail;
  // The title of a row is emphasized while it is new, as on the desktop (noticeLookOf), but not where it says no fault: a finding
  // that is a notice, and the SDKs of the system.
  const strong = notice.state === "new" && notice.severity !== "info" && notice.kind !== "system";
  const wrong = notice.state === "new" && notice.severity === "error" && notice.kind !== "system";
  const kind = "item linkrow notice" + (notice.kind === "finding" ? " finding" : "") + (notice.state === "new" ? "" : " quiet");
  return html`<div class=${kind} data-notice=${notice.id} data-project=${ifDefined(notice.kind === "project" ? notice.path : undefined)}
    data-finding=${ifDefined(notice.kind === "finding" ? notice.finding?.id : undefined)} ?data-system=${notice.kind === "system"}
    ?data-container=${notice.kind === "project"} ?data-strong=${strong} ?data-wrong=${wrong}>
    ${open
      ? html`<button type="button" class="rowopen" aria-label=${[title, spoken, meaning].filter(Boolean).join(", ")} @click=${(event: Event) => open(event.currentTarget)}></button>`
      : nothing}
    ${leading(notice)}
    <span class="grow"><b>${countedTitle(notice, title)}</b>${advice ? html`<span class="muted t-body excerpt" data-vfox>${advice}</span>` : nothing}${line.length
      ? html`<span class="muted t-body">${line.map((part, at) => html`${at ? " · " : nothing}<span>${part}</span>`)}</span>`
      : nothing}</span>
    ${trailing(notice, place, filled)}
  </div>`;
}

// ---------- the page of the notices ----------

// The rows of each group, and the groups themselves, as they were drawn last: those that go fold away, and those that come grow.
const groupRows: Record<NoticeGroup["state"], RowMemory<Notice>> = {
  new: new RowMemory(rowClock),
  read: new RowMemory(rowClock),
  resolved: new RowMemory(rowClock),
};
const groups = new RowMemory<{ group: NoticeGroup; rows: Drawn<Notice>[] }>(rowClock);

// Whether the person opened the resolved notices, which are folded under their title while there are others. They stay open as the
// page is left, as on the desktop: who goes to what one is about comes back to it. Another environment folds them again.
let resolvedOpen = false;

/** Folds the resolved notices and the ignored findings again, as the page comes to show another environment, whose notices are others. */
export function foldResolved(): void {
  resolvedOpen = false;
  foldIgnored();
}

function toggleResolved(): void {
  resolvedOpen = !resolvedOpen;
  update();
}

// The title of a group, and for the resolved ones that are folded, the button that opens them. It says how many notices the group holds,
// a number that rolls as they come into the group and leave it (count-text.ts), and the heading and the button are named by it whole.
function groupTitle(group: NoticeGroup, foldable: boolean, folded: boolean) {
  const id = "h-notices-" + group.state;
  const title = countedText(group.title, group.notices.length);
  if (!foldable) return groupHeader(title, undefined, id);
  return html`<div class="grouphead">
    <h2 class="sectionlabel" id=${id}>
      <button type="button" class="btn text foldbtn" id="noticesResolvedToggle" aria-expanded=${!folded} aria-controls="noticesResolvedList" @click=${toggleResolved}>
        <span>${title}</span>${icon(folded ? "keyboard-arrow-down" : "keyboard-arrow-up", "sm")}
      </button>
    </h2>
  </div>`;
}

// What the group says of how a notice gets into it and out of it, under its title; the notes of the folded ones are folded with them.
const note = (group: NoticeGroup) => (group.note ? html`<p class="muted t-body note">${group.note}</p>` : nothing);

function groupSection(drawn: Drawn<{ group: NoticeGroup; rows: Drawn<Notice>[] }>, now: number, others: boolean) {
  const { group, rows } = drawn.value;
  const foldable = group.state === "resolved" && others;
  const folded = foldable && !resolvedOpen;
  const list = html`<div class="list grouped nlist" id=${"notices-" + group.state} aria-labelledby=${"h-notices-" + group.state}>
    ${repeat(rows, (row) => row.key, (row) => folding(row, noticeRow(row.value, "page", now)))}
  </div>`;
  return folding(
    drawn,
    html`<section class="group noticegroup" data-group=${group.state}>
      ${groupTitle(group, foldable, folded)}
      ${foldable
        ? html`<div class=${folded ? "fold" : "fold open"} id="noticesResolvedList"><div>${note(group)}${list}</div></div>`
        : html`${note(group)}${list}`}
    </section>`,
    "ngroup",
  );
}

// The groups of the notices that the computer gave, which a group that has none leaves.
function groupList(notices: Notice[]) {
  const now = Date.now();
  const held = groupsOf(notices);
  const views = held.map((group) => ({
    key: group.state,
    value: { group, rows: groupRows[group.state].draw(group.notices.map((notice) => ({ key: notice.id, value: notice }))) },
  }));
  // A group that is gone forgets its rows: it comes back as a whole.
  for (const which of ["new", "read", "resolved"] as const) if (!held.some((group) => group.state === which)) groupRows[which].forget();
  const others = held.some((group) => group.state !== "resolved");
  return repeat(groups.draw(views), (drawn) => drawn.key, (drawn) => groupSection(drawn, now, others));
}

/** What the page says in place of its groups: that the computer has no notices, they are being read, they could not be, or there is none. */
function pageBody() {
  const store = state.notices;
  if (store.old) return stateBlock({ icon: "computer", title: t("noticesOld") });
  const notices = noticesOf(store);
  if (!notices) {
    if (!store.error) return spinner();
    return stateBlock({
      error: true,
      icon: "error",
      title: t("noticesLoadError"),
      body: store.error,
      actions: html`<button type="button" class="btn" id="noticesRetry" ?disabled=${store.loading} @click=${() => void loadNotices()}>${t("retry")}</button>`,
    });
  }
  // The badge of a page with none is a sun that breathes while it is touched (calm.ts), and rests exactly as it is drawn.
  if (!notices.length) return emptyNotices(t("noticesEmptyTitle"));
  return groupList(notices);
}

/** The page of all the notices: what needed attention and what became of it, in groups, which a back button leaves to where it was opened from. */
export function noticesPage() {
  const unread = unreadOf(noticesOf(state.notices));
  // Once the page is drawn, the badge of a page with no notices follows what touches it (overview-motion.ts).
  const first = beginNoticesVisit();
  queueMicrotask(() => afterNotices(undefined, first));
  return html`${pageHeader({
    title: t("noticesTitle"),
    subtitle: t("noticesSubtitle"),
    back: () => goBack({ page: "overview" }),
    backId: "noticesBack",
    actions: unread > 0 ? markAllButton("noticesPageMarkAll") : undefined,
  })}
  <div id="noticesPage">${pageBody()}${ignoredSection()}</div>`;
}

// ---------- the clock of the page ----------

// The timer that has the page drawn again when what a time of it says changes: one for the page, not one for each row.
let tick: number | undefined;
// When the timer that tick names is due.
let tickDue = 0;

// The longest that the page goes without being drawn again while it is open, and the shortest between two drawings.
const LONGEST = 60_000;
const SHORTEST = 1_000;

/**
 * Keeps the page of the notices true while it is open. The times of its rows say how long ago, which stops being true as the
 * minutes pass: the page is drawn again when the next of them would say something else, at least every minute, and no timer is
 * left running where the page is not shown.
 */
export function reconcileNotices(): void {
  if (state.route.page !== "notices") {
    if (tick !== undefined) window.clearTimeout(tick);
    tick = undefined;
    return;
  }
  // The computer makes the notices of what the pages load, and this page loads nothing of its own: the health check and the SDKs of
  // the system, which the overview asks for, are asked for here too, as a page that is opened at it, or another environment, has not.
  reconcileDoctor();
  reconcileSystem();
  const now = Date.now();
  const next = untilChange(now, noticesOf(state.notices) ?? []);
  // Nothing to say how long ago of, and nothing to keep true: the next notice that comes draws the page, and arms it.
  if (next === Infinity) return;
  const due = now + Math.min(Math.max(next, SHORTEST), LONGEST);
  // A timer that is armed for a later change gives way to an earlier one, such as that of a notice that came meanwhile.
  if (tick !== undefined) {
    if (due >= tickDue) return;
    window.clearTimeout(tick);
  }
  tickDue = due;
  tick = window.setTimeout(() => {
    tick = undefined;
    update();
  }, due - now);
}
