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

// The plan: a preview of what a set of plugins and versions would do, which runs nothing, and the button that queues it as one run
// that can be cancelled and undone as a whole (docs/en/dev/ui-spec.md#plan-a-preview; the desktop's mygo/ui/plan.go does the same,
// and the computer works the plan out: docs/en/dev/remote-protocol.md, "Plan").

import { html, nothing } from "lit-html";
import { live } from "lit-html/directives/live.js";
import { repeat } from "lit-html/directives/repeat.js";
import { api, apiIn, inEnvironment, messageOf, showError, snack, type Plan, type PlanEntry, type PlanRun, type PlanSkipped, type PlanUndo } from "./api";
import { loadTasks, onTasks } from "./data";
import { notSending, sendRequest } from "./dialog-send";
import { t, tf, tn, type Key } from "./i18n";
import { openSheet } from "./overlay";
import { watchSheet } from "./plan-motion";
import { update } from "./render";
import { navigate } from "./router";
import { state } from "./state";
import { endedIn, queued, type Queued } from "./tasks";
import { groupHeader, icon } from "./ui";

// ---- the plugins that are picked in the registry ----

let picked: string[] = [];

/** The plugins that the registry has picked for the plan. */
export const pickedPlugins = (): readonly string[] => picked;

/** Picks the plugin for the plan, or lets it go. */
export function togglePick(name: string): void {
  picked = picked.includes(name) ? picked.filter((one) => one !== name) : [...picked, name];
  update();
}

/** Forgets what was picked, as the environment that it was picked in is left. */
export function forgetPicked(): void {
  picked = [];
}

// ---- what is asked ----

/**
 * The entries of the field of the plan: a plugin on each line, or several on one, separated by spaces or commas, each `plugin` or
 * `plugin@version`; blank lines and those that start with # are left out.
 */
export function parsePlanLines(text: string): PlanEntry[] {
  const entries: PlanEntry[] = [];
  for (const raw of text.split("\n")) {
    const line = raw.trim();
    if (!line || line.startsWith("#")) continue;
    for (const word of line.split(/[\s,]+/)) {
      if (!word) continue;
      const at = word.indexOf("@");
      const sdk = at < 0 ? word : word.slice(0, at);
      const version = at < 0 ? "" : word.slice(at + 1);
      if (sdk) entries.push(version ? { sdk, version } : { sdk });
    }
  }
  return entries;
}

/** The value of the choice of where the versions of a plan are used: nowhere, globally, or "project:" and the folder. */
export const USE_NOWHERE = "none";
export const USE_GLOBAL = "global";
export const USE_PROJECT = "project:";

/** The entries with where their versions are used, which a plugin without a version has none of. */
export function withScope(entries: PlanEntry[], choice: string): PlanEntry[] {
  return entries.map((entry) => {
    if (!entry.version) return entry;
    if (choice === USE_GLOBAL) return { ...entry, scope: "global" };
    if (choice.startsWith(USE_PROJECT)) return { ...entry, scope: "project", project: choice.slice(USE_PROJECT.length) };
    return entry;
  });
}

const projectName = (path: string): string => state.projects?.projects.find((project) => project.path === path)?.name ?? path.replace(/[/\\]+$/, "").split(/[/\\]/).pop() ?? path;

/** What the computer says applying the entries would do. */
export const previewPlan = (entries: PlanEntry[]) => api("/api/plan", { method: "POST", body: JSON.stringify({ entries }) }) as Promise<Plan>;

// ---- applying it ----

/** A plan that was applied, whose tasks have not all ended. */
interface Pending extends Queued {
  environment: string;
  id: string;
}

const pending: Pending[] = [];

/** Queues the entries as one run, and says so with the button that cancels what has not run; what it did, once it ran, with the button that takes it back. */
export async function applyPlan(entries: PlanEntry[]): Promise<string | null> {
  const environment = state.environment;
  let run: PlanRun;
  try {
    run = (await api("/api/plan/apply", { method: "POST", body: JSON.stringify({ entries }) })) as PlanRun;
  } catch (error) {
    return messageOf(error);
  }
  const tasks = run.tasks ?? [];
  // The change is noted as it stands when the computer answered it, before the page asks for the list that follows.
  const change = queued(tasks.map((task) => task.id));
  void loadTasks();
  pending.push({ environment, id: run.id, ...change });
  // What was picked, and the page, are those of the environment that is shown: another one is left as it is, and told of all the same.
  if (environment === state.environment) {
    picked = [];
    navigate({ page: "tasks" });
  }
  snack(tn("planQueuedOne", "planQueuedMany", tasks.length), t("cancel"), () => void cancelRun(environment, run.id), false, environment);
  return null;
}

/** Asks `environment`, that of a run, to cancel or to undo it, whatever the page shows. */
function askOfRun(environment: string, action: "cancel" | "undo", id: string): Promise<unknown> {
  const path = "/api/plan/" + action;
  const send = { method: "POST", body: JSON.stringify({ id }) };
  return environment === state.environment ? api(path, send) : apiIn(environment, path, send);
}

async function cancelRun(environment: string, id: string): Promise<void> {
  try {
    await askOfRun(environment, "cancel", id);
  } catch (error) {
    showError(inEnvironment(environment, messageOf(error)));
  }
  void loadTasks();
}

// Why the undo of a plan leaves a task as it is: in the words of the page for what the computer could not tell, and in vfox's own for a
// name that it does not take. A reason that this page does not know, from a computer that is newer, is said as the computer says it;
// where it says none, what fits any is that what was there before is not known. The words of vfox come on one line, as they stand in a
// list, and the snack bar keeps the line breaks of what it shows (white-space: pre-line), which would cut the list of the tasks in
// pieces; where nothing is left of them but blanks, they are none (the phone does the same).
function skippedReason(one: PlanSkipped): string {
  if (one.reason === "unknown") return t("planUndoSkipUnknown");
  if (one.reason === "unwritable") return t("planUndoSkipUnwritable");
  if (one.reason === "ambiguous") return t("planUndoSkipAmbiguous");
  if (one.reason === "changed") return t("planUndoSkipChanged");
  if (one.reason === "unread") return t("planUndoSkipUnread");
  if (one.reason === "inUse") return t("planUndoSkipInUse");
  const message = (one.message ?? "").split(/\s+/).filter(Boolean).join(" ");
  return message || t("planUndoSkipUnknown");
}

/**
 * How many of the commands that an Undo left as they are its message lists: the first four, and then how many more there are. The
 * message stays until it is dismissed, so that a list of every command would grow taller than a window (the phone measured 892 dp for
 * eight, at the narrowest window and the largest text). The desktop and the phone list the same four.
 */
const MAX_SKIPPED_LISTED = 4;

async function undoRun(environment: string, id: string): Promise<void> {
  try {
    const undone = (await askOfRun(environment, "undo", id)) as PlanUndo;
    const skipped = undone.skipped ?? [];
    if (skipped.length) {
      // What the computer cannot tell it leaves as it is, as a wrong guess would take away what the person had; the person has to see
      // which, so that the message stays until it is dismissed (the desktop keeps it, too), also where the others are taken back. Past
      // the first MAX_SKIPPED_LISTED, one more item says how many there are, in the list as the others are (with the same separator).
      const listed = skipped.slice(0, MAX_SKIPPED_LISTED).map((one) => tf("planUndoSkip", { line: one.line, reason: skippedReason(one) }));
      if (skipped.length > MAX_SKIPPED_LISTED) listed.push(tf("planUndoSkipMore", { count: skipped.length - MAX_SKIPPED_LISTED }));
      const list = listed.join(t("listSeparator"));
      snack(tf("planUndoSkipped", { list }), undefined, undefined, true, environment);
    } else if (!undone.tasks?.length) {
      // The person has to see that nothing was taken back, so that it stays until it is dismissed, as on the desktop and the phone.
      snack(t("planUndoneNothing"), undefined, undefined, true, environment);
    }
  } catch (error) {
    showError(inEnvironment(environment, messageOf(error)));
  }
  void loadTasks();
}

// What the tasks of a plan say once they all ended: the Undo of what was done.
onTasks((tasks, read) => {
  for (let at = pending.length - 1; at >= 0; at--) {
    const one = pending[at];
    const mine = endedIn(one, tasks, read);
    if (!mine) continue;
    pending.splice(at, 1);
    const done = mine.filter((task) => task.status === "succeeded").length;
    if (!done) continue;
    snack(tn("planDoneOne", "planDoneMany", done), t("actionUndo"), () => void undoRun(one.environment, one.id), false, one.environment);
  }
});

// ---- the sheet ----

interface Sheeted {
  view: "edit" | "preview";
  text: string;
  scope: string;
  plan: Plan | null;
  entries: PlanEntry[];
  sending: ReturnType<typeof notSending>;
}

/** Opens the sheet of the plan, with the plugins that are picked in it. */
export function openPlan(): void {
  const sheet: Sheeted = { view: "edit", text: picked.join("\n"), scope: USE_NOWHERE, plan: null, entries: [], sending: notSending() };
  // What the sheet does as its step changes (plan-motion.ts): its height goes to the step's on a spring, and its buttons cross-fade.
  let stopWatching = () => {};
  openSheet({
    title: () => t("planTitle"),
    icon: "checklist",
    onClose: () => {
      sheet.sending.closed = true;
      stopWatching();
    },
    // The preview comes from the end, and the field again from the start (overlay.ts).
    step: () => (sheet.view === "edit" ? 0 : 1),
    body: (close) => (sheet.view === "edit" ? editView(sheet, close) : previewView(sheet, close)),
  });
  const dialog = document.querySelector<HTMLElement>("#sheet .dialog");
  const body = document.getElementById("sheetBody");
  if (dialog && body) stopWatching = watchSheet(dialog, body);
}

function editView(sheet: Sheeted, close: () => void) {
  const projects = state.projects?.projects ?? [];
  const entries = parsePlanLines(sheet.text);
  const submit = (event: Event) => {
    event.preventDefault();
    if (!entries.length) return;
    const asked = withScope(entries, sheet.scope);
    return sendRequest(
      sheet.sending,
      async () => {
        try {
          sheet.plan = await previewPlan(asked);
        } catch (error) {
          return messageOf(error);
        }
        sheet.entries = asked;
        return null;
      },
      () => {
        sheet.view = "preview";
        update();
      },
    );
  };
  return html`<form @submit=${submit} aria-busy=${sheet.sending.busy}>
    <div class="field"><label for="planText">${t("planEntries")}</label>
      <textarea id="planText" rows="4" class="mono" data-autofocus autocomplete="off" spellcheck="false" placeholder=${t("planHint")} .value=${live(sheet.text)}
        @input=${(event: Event) => {
          sheet.text = (event.target as HTMLTextAreaElement).value;
          sheet.sending.refusal = "";
          update();
        }}></textarea></div>
    <div class="field"><label for="planScope">${t("planUses")}</label>
      <select id="planScope" @change=${(event: Event) => ((sheet.scope = (event.target as HTMLSelectElement).value), update())}>
        <option value=${USE_NOWHERE} .selected=${sheet.scope === USE_NOWHERE}>${t("planUseNowhere")}</option>
        <option value=${USE_GLOBAL} .selected=${sheet.scope === USE_GLOBAL}>${t("planUseGlobal")}</option>
        ${repeat(projects, (project) => project.path, (project) => html`<option value=${USE_PROJECT + project.path} .selected=${sheet.scope === USE_PROJECT + project.path}>${tf("planUseProject", { name: project.name })}</option>`)}
      </select></div>
    ${sheet.sending.refusal ? html`<p class="t-label bad" id="planProblem" role="alert">${sheet.sending.refusal}</p>` : nothing}
    <div class="actions">
      <button type="button" class="btn text" id="planCancel" @click=${close}>${t("cancel")}</button>
      <button type="submit" class="btn primary" id="planPreview" ?disabled=${sheet.sending.busy || !entries.length}>${icon("checklist", "sm")}<span>${t("planPreview")}</span></button>
    </div>
  </form>`;
}

const line = (id: string, text: string, cls = "") => html`<p class=${"t-body plan-line " + cls} data-plan=${id}>${text}</p>`;

/** What the plan would do, in the order that it does it: the plugins, the versions, what is put in effect, the variables that change, what may stand in the way, what cannot be done, and the commands. */
export function planBody(plan: Plan) {
  const section = (title: Key, body: unknown) => html`${groupHeader(t(title))}<div class="plan-section">${body}</div>`;
  const where = (use: Plan["uses"][number]) => (use.scope === "project" ? tf("planScopeProject", { name: projectName(use.project ?? "") }) : t("planScopeGlobal"));
  const conflictKey: Record<string, Key> = { shadowed: "planConflictShadowed", system: "planConflictSystem", linked: "planConflictLinked" };
  const envBySdk = new Map<string, string[]>();
  for (const one of plan.env) envBySdk.set(one.sdk, [...(envBySdk.get(one.sdk) ?? []), one.variable]);
  return html`
    ${plan.plugins.length
      ? section(
          "planPlugins",
          plan.plugins.map((one) =>
            line("plugin:" + one.name, one.added ? tf("planPluginHave", { name: one.name }) : tf("planPluginAdd", { name: one.name, source: shortSource(one.source ?? "") || t("planRegistry") })),
          ),
        )
      : nothing}
    ${plan.versions.length
      ? section(
          "planVersions",
          plan.versions.map((one) => {
            const name = one.sdk + "@" + one.version;
            const text = one.alias ? tf("planVersionAlias", { name, version: one.alias }) : one.installed ? tf("planVersionHave", { name }) : tf("planVersionInstall", { name });
            const by = one.usedBy?.length ? " " + tf("planUsedBy", { projects: one.usedBy.map(projectName).join(t("listSeparator")) }) : "";
            return line("version:" + name, text + by);
          }),
        )
      : nothing}
    ${plan.uses.length
      ? section(
          "planUses",
          plan.uses.map((one, i) =>
            one.same
              ? line("use" + i, tf("planUseSame", { sdk: one.sdk, where: where(one), version: one.version }), "muted")
              : // A version that is named already and not in effect, such as one that is not installed, is used, and does not change into itself.
                one.was === one.version
                ? line("use" + i, tf("planUseWrite", { sdk: one.sdk, where: where(one), version: one.version }))
                : line("use" + i, tf("planUseChange", { sdk: one.sdk, where: where(one), was: one.was || "–", now: one.version })),
          ),
        )
      : nothing}
    ${envBySdk.size ? section("planEnvironment", [...envBySdk].map(([sdk, variables]) => line("env:" + sdk, tf("planEnv", { sdk, variables: variables.join(", ") })))) : nothing}
    ${plan.conflicts.length
      ? section(
          "planConflicts",
          plan.conflicts.map((one, i) => line("conflict" + i, tf(conflictKey[one.kind] ?? "planConflictSystem", { sdk: one.sdk, path: one.path ?? "", version: one.version ?? "" }), "bad")),
        )
      : nothing}
    ${plan.problems.length
      ? section(
          "planProblems",
          plan.problems.map((one, i) => line("problem" + i, one.entry.sdk + ": " + (one.unknown ? t("planUnknownPlugin") : (one.reason ?? "")), "bad")),
        )
      : nothing}
    ${section(
      "planCommands",
      plan.commands.length ? plan.commands.map((command, i) => html`<code class="plan-command" data-plan=${"command" + i}>${command.line}</code>`) : line("none", t("planNothing"), "muted"),
    )}`;
}

/** The repository as its owner names it, as the registry shows it. */
const shortSource = (url: string): string => {
  const m = /^https?:\/\/github\.com\/([^/?#]+)\/([^/?#]+)/i.exec(url);
  return m ? m[1] + "/" + m[2].replace(/\.git$/i, "") : url.replace(/^https?:\/\//i, "").replace(/\/$/, "");
};

function previewView(sheet: Sheeted, close: () => void) {
  const plan = sheet.plan!;
  const apply = () =>
    sendRequest(
      sheet.sending,
      () => applyPlan(sheet.entries),
      close,
    );
  return html`<div id="planBody" aria-busy=${sheet.sending.busy}>${planBody(plan)}</div>
    ${sheet.sending.refusal ? html`<p class="t-label bad" id="planProblem" role="alert">${sheet.sending.refusal}</p>` : nothing}
    <div class="actions">
      <button type="button" class="btn text" id="planCancel" @click=${close}>${t("cancel")}</button>
      <button type="button" class="btn text" id="planBack" @click=${() => ((sheet.view = "edit"), (sheet.sending.refusal = ""), update())}>${icon("arrow-back", "sm")}<span>${t("back")}</span></button>
      <button type="button" class="btn primary" id="planApply" ?disabled=${sheet.sending.busy || !plan.commands.length} @click=${apply}>${icon("check", "sm")}<span>${t("planApply")}</span></button>
    </div>`;
}
