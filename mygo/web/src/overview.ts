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

// The overview: what goes on, what needs attention, the versions in use, the shells
// of the computer, and what was done last.

import { html, nothing } from "lit-html";
import { repeat } from "lit-html/directives/repeat.js";
import type { InstalledSdk, Notice, Project } from "./api";
import { countedText } from "./count-text";
import { loadDoctor, loadNotices, loadScene, loadShells, loadSystem, refreshAll } from "./data";
import { doctorAvailable, ignoredSection, reconcileDoctor } from "./findings";
import { t, tf } from "./i18n";
import { folding, markAllButton, noticeRow, offersButton, rowClock } from "./notices";
import { emptyText, noticesOf, OVERVIEW_SHOWN, overviewOf, type OverviewList } from "./notices-model";
import { isPictured } from "./family";
import { activityCard, chosenView, mapCard, viewChoice } from "./pictures";
import { openProject } from "./project-actions";
import { projectsWithTools, summarize, toolInUse, toolsInOrder } from "./project-model";
import { update } from "./render";
import { navigate } from "./router";
import { RowMemory } from "./row-memory";
import { state } from "./state";
import { pluginsLook } from "./system";
import { atWork, isActive, taskList } from "./tasks";
import { terminalsSection } from "./terminals";
import { growFrom } from "./transition";
import { avatar, icon, pageHeader, projectTile, spinner, sectionHeader } from "./ui";
import { calmMark } from "./calm";
import { afterOverview, beginVisit, inUseViews } from "./overview-motion";

/** How many finished tasks the overview shows. */
const RECENT = 3;

// Whether the overview lists every notice that is new, and not the first few.
let allNew = false;

/** Lists the first few of the new notices again, as the page comes to show another environment, whose notices are others. */
export function foldNew(): void {
  allNew = false;
}

// Whether the section listed the notices of the environment at its last drawing: the first drawing that does has no arrivals.
let listed = false;

/** Asks what the overview shows and has not asked for yet. */
export function reconcileOverview(): void {
  reconcileDoctor();
  if (state.sceneStale) {
    state.sceneStale = false;
    void loadScene();
  }
  if (pluginsLook() && state.system.stale && !state.system.loading) void loadSystem();
  if (state.inventory && state.shells.stale && !state.shells.loading) void loadShells();
}

function checkHealth(): void {
  state.doctor.stale = true;
  void loadDoctor();
}

const allTasksButton = () =>
  html`<button type="button" class="btn text" data-all-tasks @click=${() => navigate({ page: "tasks" })}>${t("allTasks")}</button>`;

// The work that the computer runs, in its picture (that of the family of the task that it shows), and the tasks that run and wait;
// none without either.
function activity() {
  const { listed, more } = atWork(state.tasks);
  const picture = state.picture && isPictured(state.picture) ? state.picture : null;
  if (!picture && !listed.length) return nothing;
  return html`<section class="group">
    ${sectionHeader(t("activity"), allTasksButton(), "h-activity")}
    ${picture ? activityCard(picture) : nothing}
    ${listed.length ? taskList(listed, "activityList", more) : nothing}
  </section>`;
}

const checkButton = () => html`<button type="button" class="btn tonal" id="doctorCheck" ?disabled=${state.doctor.loading} @click=${checkHealth}>${t("doctorCheck")}</button>`;

/**
 * What a row of the section says that is no notice, besides the notices: that vfox is asked for its health for the first time, that
 * asking failed, that the computer has no notices or has not given them yet, and that none needs attention.
 */
type AttentionRow =
  | { kind: "notice"; notice: Notice; filled: boolean }
  | { kind: "checking" }
  | { kind: "failed"; error: string }
  | { kind: "old" }
  | { kind: "loading" }
  | { kind: "unavailable"; error: string }
  // `count` is the number that the text says, where it says one, which rolls as it changes: the notices that were read and still need attention.
  | { kind: "empty"; text: string; count?: number };

// The rows of the section as they were drawn last: a notice that leaves it, as it is marked as read, folds away.
const attentionRows = new RowMemory<AttentionRow>(rowClock);

const rowKey = (row: AttentionRow): string => (row.kind === "notice" ? "notice:" + row.notice.id : row.kind);

// What the doctor adds to the list that is no notice: that it is read for the first time, or that reading it failed. What it finds
// is a notice, which the computer makes of its report.
function doctorRow(): AttentionRow | null {
  if (!doctorAvailable()) return null;
  const doctor = state.doctor;
  if (doctor.error) return { kind: "failed", error: doctor.error };
  return doctor.report ? null : { kind: "checking" };
}

// The rows of the section: the notices that are new, the first few or all of them, and what else there is to say.
function rowsOf(notices: Notice[] | null, list: OverviewList): AttentionRow[] {
  const store = state.notices;
  // A computer without notices lists none: the page does not work them out itself.
  if (store.old) return [{ kind: "old" }];
  // The first action of the section is the filled button of the page, and the others are tonal.
  const first = list.shown.find(offersButton);
  const rows: AttentionRow[] = list.shown.map((notice) => ({ kind: "notice", notice, filled: notice === first }));
  const doctor = doctorRow();
  if (doctor) rows.push(doctor);
  else if (!notices) rows.push(store.error ? { kind: "unavailable", error: store.error } : { kind: "loading" });
  else if (!rows.length) rows.push({ kind: "empty", text: emptyText(list), count: list.read || undefined });
  return rows;
}

function attentionRow(row: AttentionRow) {
  switch (row.kind) {
    case "notice":
      return noticeRow(row.notice, "overview", 0, row.filled);
    case "checking":
      return html`<div class="item" data-doctor="checking"><span class="lead">${icon("health-and-safety")}</span><span class="grow">${t("doctorCheck")}</span>${spinner(t("loading"), true)}</div>`;
    case "failed":
      return html`<div class="item" data-doctor="failed"><span class="lead">${icon("error", "bad")}</span><span class="grow bad">${row.error}</span>${checkButton()}</div>`;
    case "old":
      return html`<div class="item" data-notices="old"><span class="lead">${icon("computer")}</span><span class="grow">${t("noticesOld")}</span></div>`;
    case "loading":
      return html`<div class="item" data-notices="loading"><span class="grow muted">${t("loading")}</span>${spinner(t("loading"), true)}</div>`;
    case "unavailable":
      return html`<div class="item" data-notices="failed"><span class="lead">${icon("error", "bad")}</span>
        <span class="grow"><b>${t("noticesLoadError")}</b><span class="muted t-body">${row.error}</span></span>
        <button type="button" class="btn tonal" id="noticesRetry" ?disabled=${state.notices.loading} @click=${() => void loadNotices()}>${t("retry")}</button></div>`;
    default:
      return html`<div class="item" data-notices="empty"><span class="lead">${icon("verified")}</span><span class="grow">${row.count === undefined ? row.text : countedText(row.text, row.count)}</span>${doctorAvailable() ? checkButton() : nothing}</div>`;
  }
}

// The button that has vfox check its health again, where it can be asked, and that it is being checked.
function healthButton() {
  if (!doctorAvailable()) return nothing;
  if (state.doctor.loading) return spinner(t("doctorCheck"), true);
  return html`<button type="button" class="iconbtn sm" id="healthCheck" aria-label=${t("doctorCheck")} title=${t("doctorCheck")}
    @click=${checkHealth}>${icon("health-and-safety")}</button>`;
}

// What the header of the section has, as that of the desktop: the button that opens the page of all the notices, once the computer
// has said them, the one that marks every notice that is new as read, while there are two or more, and the one that checks the
// health.
function attentionActions(list: OverviewList, answered: boolean) {
  const markAll = list.unread >= 2 ? markAllButton("noticesMarkAll") : nothing;
  const all = answered
    ? html`<button type="button" class="btn text" id="noticesAll" data-all-notices @click=${() => navigate({ page: "notices" })}>${t("noticesAll")}</button>`
    : nothing;
  const health = healthButton();
  return markAll === nothing && all === nothing && health === nothing ? nothing : html`<span class="groupactions">${all}${markAll}${health}</span>`;
}

// The button under the notices that lists all of those that are new, or the first ones only; none where those are all there are.
function newToggle(list: OverviewList) {
  if (list.unread <= OVERVIEW_SHOWN) return nothing;
  const toggle = () => {
    allNew = !allNew;
    update();
  };
  return html`<button type="button" class="btn text" id="findingsAll" aria-expanded=${allNew} aria-controls="attentionList" @click=${toggle}>
    ${allNew ? icon("keyboard-arrow-up", "sm") : icon("keyboard-arrow-down", "sm")}${allNew ? t("findingsShowFewer") : countedText(tf("noticesShowAll", { n: list.unread }), list.unread)}
  </button>`;
}

// The title of the section, with the check of the desktop beside it where nothing needs attention: a small sun that breathes while it is
// touched (calm.ts), which says in its tooltip what the row under it says. The header is the same for both, so that its nodes are kept.
function attentionHeader(actions: unknown, calm: string | null) {
  return html`<div class="grouphead"><span class="titlemark"><h2 class="sectiontitle" id="h-attention">${t("needsAttention")}</h2>${calm === null ? nothing : calmMark("attention-calm", "check-circle", calm)}</span>${actions ?? nothing}</div>`;
}

function attention() {
  const store = state.notices;
  const notices = noticesOf(store);
  // What is new is listed in full only for as long as there is more than the first few of it.
  const list = overviewOf(notices ?? [], allNew);
  if (list.unread <= OVERVIEW_SHOWN) allNew = false;
  const rows = rowsOf(notices, list);
  // Nothing new, nothing that was read and still needs it, and the health is not being asked for: the section is calm.
  const calm = rows.length === 1 && rows[0].kind === "empty" && list.read === 0 && !state.doctor.loading ? emptyText(list) : null;
  // Without a vfox that can be asked, nothing is known to need attention, and the section does not say that nothing does: it is there
  // while something is known to, new or read, which is where the page of the notices is reached from.
  if (!doctorAvailable() && !list.shown.length && !list.read && !store.old) {
    attentionRows.forget();
    return nothing;
  }
  // What is drawn before the computer has said the notices is no list that they come after: they are its first rows, not arrivals.
  if (!listed || !notices) attentionRows.forget();
  listed = !!notices;
  const drawn = attentionRows.draw(rows.map((row) => ({ key: rowKey(row), value: row })));
  return html`<section class="group" id="attention">
    ${attentionHeader(attentionActions(list, notices !== null), calm)}
    <div class="list grouped nlist" id="attentionList">${repeat(drawn, (row) => row.key, (row) => folding(row, attentionRow(row.value)))}</div>
    ${newToggle(list)} ${ignoredSection()}
  </section>`;
}

function openSdk(name: string, from: EventTarget | null): void {
  growFrom(from);
  navigate({ page: "toolchain", sdk: name, download: false });
}

function globalRow(sdk: InstalledSdk) {
  return html`<button type="button" class="item" data-container data-sdk=${sdk.Name} @click=${(event: Event) => openSdk(sdk.Name, event.currentTarget)}>
    ${avatar(sdk.Name)}
    <span class="grow"><b>${sdk.Name}</b><span class="muted t-body">${sdk.Current}</span></span>
    ${icon("chevron-right", "sm muted")}
  </button>`;
}

function projectRow(project: Project) {
  const { named, more } = summarize(toolsInOrder(project.tools));
  return html`<button type="button" class="item" data-container data-project=${project.path} @click=${(event: Event) => openProject(project.path, event.currentTarget)}>
    ${projectTile(project.name)}
    <span class="grow">
      <b>${project.name}</b>
      <span class="muted t-body toolsline">${named.map((tool, i) => {
        const used = toolInUse(tool);
        return html`${i ? " · " : ""}<span class=${used.missing ? "missingtool" : ""}>${used.text}${used.missing
          ? html` <span role="img" aria-label=${t("missingMark")}>✕</span>`
          : nothing}</span>`;
      })}${more ? " +" + more : nothing}</span>
    </span>
    ${icon("chevron-right", "sm muted")}
  </button>`;
}

function inUseList() {
  const inventory = state.inventory;
  const installed = inventory?.installed.value ?? [];
  const globals = installed.filter((sdk) => sdk.HasCurrent);
  const projects = projectsWithTools(state.projects);
  return html`<div class="list grouped" id="inUseList">
    ${!inventory
      ? spinner()
      : globals.length
        ? repeat(globals, (sdk) => sdk.Name, (sdk) => globalRow(sdk))
        : html`<div class="item"><span class="grow muted">${t("activeEmpty")}</span></div>`}
    ${repeat(projects, (p) => p.path, (p) => projectRow(p))}
  </div>`;
}

// What is in use, drawn as a map or listed. A map of nothing says less than the list, which says that nothing is in use.
function inUse() {
  const scene = state.scene;
  const drawable = !!scene && scene.map.links.length > 0;
  const view = drawable ? chosenView() : "list";
  // The map that the person chose comes with the scene, which is read first: no list shows in its place meanwhile.
  const waiting = !scene && !state.sceneFailed && chosenView() === "map";
  return html`<section class="group">
    ${sectionHeader(t("inUse"), drawable ? viewChoice(view, "h-active") : nothing, "h-active")}
    ${waiting ? html`<div class="mapwait">${spinner()}</div>` : inUseViews(view, (which) => (which === "map" && scene ? mapCard(scene.map) : inUseList()))}
  </section>`;
}

function recent() {
  if (state.tasks.some(isActive)) return nothing;
  const finished = state.tasks.slice(0, RECENT);
  if (!finished.length) return nothing;
  return html`<section class="group">
    ${sectionHeader(t("recentTasks"), allTasksButton(), "h-recent")}
    ${taskList(finished, "recentList")}
  </section>`;
}

// Whether the refresh button spins, until everything is read again.
let spinning = false;

function refresh(): void {
  spinning = true;
  update();
  void Promise.resolve(refreshAll(true)).finally(() => {
    spinning = false;
    update();
  });
  // An older vfox+ looks again for a vfox that the computer lacks, or one that does not work, only when it is asked for
  // its health, which a press does once.
  const availability = state.inventory?.vfox.availability;
  if (availability === "notFound" || availability === "broken") void loadDoctor();
}

export function overviewPage() {
  const inventory = state.inventory;
  const version = inventory?.vfox.version;
  const subtitle = !inventory ? t("loading") : version ? "vfox " + version : t("vfoxMissing");
  // The page comes alive once it is drawn: its parts come in, the refresh icon turns while the work runs and comes to rest, the views
  // fade, and the calm mark breathes while it is touched (overview-motion.ts). It is the first drawing of the page that is shown.
  const first = beginVisit();
  const working = spinning;
  queueMicrotask(() => afterOverview({ first, spinning: working }));
  // The icon turns by the animation of the script and not by a class, which a person who asks for less motion does not get.
  return html`${pageHeader({
    title: t("overview"),
    subtitle,
    actions: html`<button type="button" class="iconbtn" id="overviewRefresh" aria-label=${t("refresh")} title=${t("refresh")} @click=${refresh}>
      ${icon("refresh")}
    </button>`,
  })}
  ${activity()} ${attention()} ${inUse()} ${terminalsSection()} ${recent()}`;
}
