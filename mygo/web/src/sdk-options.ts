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

// The options of a plugin that has a profile: its variables, the version files,
// its aliases, and what its profile says about it.

import { html, nothing } from "lit-html";
import { repeat } from "lit-html/directives/repeat.js";
import { apiIn, inEnvironment, messageOf, openExternal, showError, type Profile, type Task, type Variable, type VersionAlias } from "./api";
import { configValue, setConfig, STRATEGIES } from "./config";
import { loadTasks } from "./data";
import { aliasesOf, txt } from "./dom";
import { getLang, t, tf } from "./i18n";
import { needsConfirmation } from "./plugin-profile";
import { update } from "./render";
import { readAliases, type DetailState } from "./sdk-data";
import { confirmValue, openAliasSet, openVariable, setVariable } from "./sdk-dialogs";
import { readOnly, state } from "./state";
import { askedSince, isActive, notUndone, putBack, runUndoable, type UndoTaken } from "./tasks";
import { groupHeader, icon, named, spinner, tag } from "./ui";

// Turns a variable on or off, which the switch shows at once, and takes back where the computer refuses it.
// The variables whose switch is being turned: a switch takes no other press until the computer answers, so that a
// refusal takes back the value that was there before that press, and not a value that another press set.
const turning = new WeakSet<Variable>();

async function toggle(detail: DetailState, variable: Variable): Promise<void> {
  if (turning.has(variable)) return;
  turning.add(variable);
  const environment = state.environment;
  const before = variable.value;
  const next = before === variable.on ? variable.off || "" : variable.on || "";
  try {
    if (needsConfirmation(variable, next) && !(await confirmValue(variable, next))) return;
    variable.value = next;
    update();
    await setVariable(detail, variable, next);
  } catch (error) {
    variable.value = before;
    update();
    showError(inEnvironment(environment, messageOf(error)));
  } finally {
    turning.delete(variable);
  }
}

function variableRow(detail: DetailState, variable: Variable) {
  const preset = (variable.presets || []).find((x) => x.value === variable.value);
  const value = variable.value ? (preset ? txt(preset.name, getLang()) + " · " : "") + variable.value : t("unset");
  const label = txt(variable.label, getLang());
  return html`<div class="item">
    <span class="grow">
      <span class="titleline"><b>${label}</b>${variable.advanced ? tag(t("advanced")) : nothing}</span>
      <code class="muted key">${variable.key}</code>
      <span class="muted t-body">${value}</span>
    </span>
    ${variable.kind === "toggle"
      ? html`<button type="button" class="switch" role="switch" data-toggle=${variable.key} aria-checked=${variable.value === variable.on}
          aria-label=${label} @click=${() => toggle(detail, variable)}></button>`
      : html`<button type="button" class="btn tonal" data-var=${variable.key} aria-label=${named(t("change"), label)} @click=${() => openVariable(detail, variable)}>${t("change")}</button>`}
  </div>`;
}

// The version files: the switch names them, and the choice of the version is there where the plugin has one.
function versionFiles(profile: Profile) {
  if (!profile.legacyFiles.length) return nothing;
  const enabled = configValue("legacyVersionFile.enable") === "true";
  const strategy = configValue("legacyVersionFile.strategy");
  const strategies = STRATEGIES.map(([value, label]) => [value, t(label)] as const);
  return html`${groupHeader(t("legacyTitle"), nothing, "legacyHead")}
    <div class="list">
      <div class="item">
        <span class="grow"><b>${t("legacyEnable")}</b><span class="tags">${profile.legacyFiles.map((file) => tag(file))}</span></span>
        <button type="button" class="switch" role="switch" id="legacySwitch" aria-checked=${enabled} aria-label=${t("legacyEnable")}
          ?disabled=${readOnly()} @click=${() => void setConfig("legacyVersionFile.enable", enabled ? "false" : "true")}></button>
      </div>
      ${profile.legacyStrategy
        ? html`<div class="item">
            <div class="grow stack">
              <b id="legacyStrategyLabel">${t("legacyStrategy")}</b>
              <div class="seg" id="legacyStrategy" role="group" aria-labelledby="legacyStrategyLabel">${strategies.map(
                ([value, label]) => html`<button type="button" data-s=${value} aria-pressed=${strategy === value} ?disabled=${readOnly()}
                  @click=${() => void setConfig("legacyVersionFile.strategy", value)}>${label}</button>`,
              )}</div>
            </div>
          </div>`
        : nothing}
    </div>`;
}

// Removes an alias at once, with Undo that names the same version again; vfox says the target as `plugin@version`. Where a
// task that gives the alias another version waits or runs, that one was chosen last, which the list does not show yet.
function removeAlias(sdk: string, alias: string, target: string): Promise<boolean> {
  const shown = target.slice(target.indexOf("@") + 1);
  const naming = state.tasks
    .filter((task) => isActive(task) && (task.environment || "local") === state.environment && task.operation === "aliasSet" && task.sdk === sdk && task.alias === alias)
    .sort((a, b) => a.id - b.id);
  const waiting = naming[naming.length - 1] as Task | undefined;
  const item = tf("undoItemAlias", { name: sdk, alias });
  return runUndoable({ operation: "aliasUnset", sdk, alias }, tf("aliasRemoved", { alias }), item, (environment, since, taken) => void nameAgain(environment, item, sdk, alias, shown, waiting, since, taken));
}

// Names the version again, as Undo of removing the alias with the task `since` does, unless anything was asked for since that
// changes the alias or removes the version, or the alias was given to another one elsewhere meanwhile, or waits to be. The
// computer is asked first, as it is of every alias that the page lists. Every request is about `environment`, that of the
// change, whatever the page shows by then; `item` names what is left as it is.
async function nameAgain(environment: string, item: string, sdk: string, alias: string, shown: string, waiting: Task | undefined, since: number | undefined, taken: UndoTaken): Promise<void> {
  let named: VersionAlias[];
  let tasks: Task[] | null;
  try {
    [named, tasks] = await Promise.all([apiIn(environment, "/api/sdks/" + encodeURIComponent(sdk) + "/aliases") as Promise<VersionAlias[]>, loadTasks()]);
  } catch (error) {
    showError(inEnvironment(environment, messageOf(error)));
    notUndone(environment, item, t("undoUnchecked"));
    return;
  }
  if (!tasks) {
    notUndone(environment, item, t("undoUnchecked"));
    return;
  }
  // What was waiting chose nothing where it failed or was cancelled.
  const chosen = waiting && !["failed", "cancelled"].includes(tasks.find((task) => task.id === waiting.id)?.status ?? "");
  // What the computer read as the task ran wins over what the page showed, which a terminal may have changed before it.
  const version = taken.kind === "known" ? taken.version : chosen ? (waiting.version ?? shown) : shown;
  // While the removal waits, the alias stands for this version still.
  const elsewhere =
    (named.some((one) => one.sdk === sdk && one.alias === alias) && !aliasesOf(named, sdk, version).includes(alias)) ||
    state.tasks.some(
      (task) => isActive(task) && (task.environment || "local") === environment && task.operation === "aliasSet" && task.sdk === sdk && task.alias === alias && task.version !== version,
    );
  const changed = askedSince(
    since,
    (task) =>
      task.sdk === sdk &&
      (task.operation === "removePlugin" ||
        (task.operation === "uninstall" && task.version === version) ||
        (task.alias === alias && (task.operation === "aliasUnset" || (task.operation === "aliasSet" && task.version !== version)))),
    environment,
  );
  if (changed || elsewhere) notUndone(environment, item, t("undoChangedSince"));
  else await putBack(environment, item, { operation: "aliasSet", sdk, alias, version });
}

// Asks vfox for the aliases again: what it said before stays meanwhile, unless nothing came.
function askAgain(detail: DetailState): void {
  if (detail.aliasesError) {
    detail.aliasesRead = false;
    update();
  }
  void readAliases(detail);
}

function aliases(detail: DetailState) {
  // Where vfox is only read, the aliases that the computer listed show, and nothing where it listed none: it refuses to list
  // those of a vfox that is too old.
  if (readOnly() && !detail.aliases.length) return nothing;
  const refresh = html`<button type="button" class="iconbtn sm" id="aliasRefresh" aria-label=${t("refresh")} title=${t("refresh")}
    ?disabled=${!detail.aliasesRead} @click=${() => askAgain(detail)}>${icon("refresh", "sm")}</button>`;
  const add = readOnly()
    ? nothing
    : html`<div class="item"><span class="grow"></span>
        <button type="button" class="btn tonal" id="aliasAdd" @click=${() => openAliasSet(detail)}>${icon("add", "sm")}<span>${t("aliasSet")}</span></button>
      </div>`;
  return html`${groupHeader(t("aliasTitle"), refresh, "aliasHead")}
    <div class="list" id="aliasList">
      ${!detail.aliasesRead
        ? html`<div class="item">${spinner(t("loading"), true)}</div>`
        : detail.aliasesError
          ? html`<div class="item"><span class="grow bad" role="alert">${detail.aliasesError}</span>
              <button type="button" class="btn tonal" id="aliasRetry" @click=${() => askAgain(detail)}>${t("retry")}</button></div>
            ${add}`
          : html`${repeat(
              detail.aliases,
              (a) => a.alias,
              (a) => html`<div class="item">
                <span class="grow"><code>${a.alias}</code><span class="muted t-body">${a.target}</span></span>
                ${readOnly()
                  ? nothing
                  : html`<button type="button" class="btn text" data-unalias=${a.alias} aria-label=${named(t("aliasUnset"), a.alias)}
                      @click=${() => void removeAlias(detail.name, a.alias, a.target)}>${t("aliasUnset")}</button>`}
              </div>`,
            )}
            ${add}`}
    </div>`;
}

export function optionsTab(detail: DetailState) {
  const profile = detail.profile;
  if (!profile) return nothing;
  return html`${profile.variables.length
      ? html`${groupHeader(t("pluginVariables"))}
          <div class="list">${repeat(profile.variables, (v) => v.key, (v) => variableRow(detail, v))}</div>`
      : nothing}
    ${versionFiles(profile)} ${aliases(detail)}
    ${profile.tips.length
      ? html`${groupHeader(t("tips"))}
          <div class="list">${profile.tips.map((tip) => html`<div class="item"><span class="grow">${txt(tip, getLang())}</span></div>`)}</div>`
      : nothing}
    ${profile.docs.length
      ? html`${groupHeader(t("docs"))}
          <div class="list">${profile.docs.map((doc) => {
            const url = txt(doc.url, getLang());
            return html`<button type="button" class="item" data-doc=${url} @click=${() => openExternal(url)}>
              <span class="grow">${txt(doc.title, getLang())}</span>${icon("open-in-new", "sm muted")}
            </button>`;
          })}</div>`
      : nothing}`;
}
