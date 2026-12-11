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

// The dialogs of a plugin: the installation by name, the link of a folder with an
// SDK that is on the computer already (sdk-found.ts offers those that are found),
// the naming of an alias, the choice of what a search lists, and a variable of the
// plugin.

import { html, nothing } from "lit-html";
import { ifDefined } from "lit-html/directives/if-defined.js";
import { live } from "lit-html/directives/live.js";
import { repeat } from "lit-html/directives/repeat.js";
import { api, confirmDlg, copyText, messageOf, showError, snack, type Variable } from "./api";
import { validAddress } from "./checks";
import { loadProjects } from "./data";
import { notSending, sendRequest } from "./dialog-send";
import { txt } from "./dom";
import { getLang, t, tf } from "./i18n";
import { openSheet } from "./overlay";
import { needsConfirmation } from "./plugin-profile";
import { useRequest } from "./project-actions";
import { update } from "./render";
import { navigate } from "./router";
import { installedSdk, readVersions, type DetailState } from "./sdk-data";
import { state } from "./state";
import { queueTask } from "./tasks";
import { chip, icon, spinner, stateBlock, tag } from "./ui";

/**
 * A name that vfox takes as a version, or as the alias of one: no spaces and no @, no dash in front, and no path, which holds a
 * / or a \ or is . or .. (core.IsPath: vfox joins a version into the paths of its folders and removes the folder of a version
 * before it installs it, so that such a name would take a folder of the user with it, and the computer refuses it).
 */
export function validSpec(value: string): boolean {
  return !!value && !value.startsWith("-") && !/[\s@/\\]/.test(value) && value !== "." && value !== "..";
}

// A switch in a sheet, like the ones of the options: its label, and a button that has the role of a switch.
function switchRow(id: string, label: string, on: boolean, toggle: () => void) {
  return html`<div class="row switchrow">
    <span>${label}</span>
    <button type="button" class="switch" role="switch" id=${id} aria-checked=${on} aria-label=${label} @click=${toggle}></button>
  </div>`;
}

const input = (event: Event) => (event.target as HTMLInputElement).value;

export function openInstallByName(detail: DetailState, initial = ""): void {
  let value = initial;
  let problem = "";
  let use = false;
  const sending = notSending();
  openSheet({
    title: () => tf("installNameTitle", { name: detail.name }),
    icon: "terminal",
    onClose: () => (sending.closed = true),
    body: (close) => {
      const profile = detail.profile;
      const guide = profile && (profile.guide.en || profile.guide.zh) ? txt(profile.guide, getLang()) : "";
      const shorthand = profile?.shorthands.find((x) => x.name === value.trim());
      const type = (text: string) => {
        value = text;
        problem = "";
        sending.refusal = "";
        update();
      };
      const submit = (event: Event) => {
        event.preventDefault();
        const name = value.trim();
        problem = !name ? t("nameRequired") : !validSpec(name) ? t("nameInvalid") : "";
        if (problem) {
          update();
          return;
        }
        // The dialog stays until the computer has taken the task, and says why where it did not.
        return sendRequest(sending, () => queueTask({ operation: "install", sdk: detail.name, version: name, use }), () => {
          close();
          navigate({ page: "tasks" });
        });
      };
      const said = problem || sending.refusal;
      return html`<form @submit=${submit} novalidate aria-busy=${sending.busy}>
        <div class="field">
          <label for="nameIn">${t("versionName")}</label>
          <input id="nameIn" class="mono" data-autofocus autocomplete="off" autocapitalize="off" spellcheck="false" .value=${live(value)}
            aria-describedby="nameHelp" @input=${(event: Event) => type(input(event))}>
          <div class=${said ? "t-label bad" : "muted t-label"} id="nameHelp" role=${ifDefined(said ? "alert" : undefined)}>${said || guide}</div>
        </div>
        ${profile?.shorthands.length
          ? html`<div class="muted t-label-l chiplabel">${t("namesToTry")}</div>
              <div class="row chips" id="nameChips">${repeat(
                profile.shorthands,
                (x) => x.name,
                (x) => chip({ label: x.name, pressed: x.name === value.trim(), name: x.name, onClick: () => type(x.name) }),
              )}</div>
              <div class="t-body" id="nameMeaning">${shorthand ? txt(shorthand.meaning, getLang()) : ""}</div>`
          : nothing}
        ${switchRow("nameUse", t("installUseAfter"), use, () => {
          use = !use;
          update();
        })}
        <div class="actions">
          <button type="button" class="btn text" id="nameCancel" @click=${close}>${t("cancel")}</button>
          <button type="submit" class="btn primary" id="nameOk" ?disabled=${sending.busy}>${icon("download", "sm")}<span>${t("install")}</span></button>
        </div>
      </form>`;
    },
  });
}

// Why a name of a version, or of its alias, is refused; nothing for one that vfox takes.
const nameProblem = (value: string) => (!value ? t("nameRequired") : !validSpec(value) ? t("nameInvalid") : "");

// What says under a field why it is refused: by the page before it asks, or by the computer, which it says in its words.
const refusal = (id: string, problem: string) => (problem ? html`<div class="t-label bad" id=${id} role="alert">${problem}</div>` : nothing);

/** What the dialog that links a directory starts with, why it opened, and whether the page stays once it links. */
export interface LinkStart {
  version?: string;
  path?: string;
  problem?: string;
  stay?: boolean;
}

/** The dialog that links a directory of the computer as a version of the plugin called name. */
export function openLinkManual(name: string, start: LinkStart = {}): void {
  let version = start.version ?? "";
  let folder = start.path ?? "";
  let force = false;
  let versionProblem = start.problem ?? "";
  let folderProblem = "";
  const sending = notSending();
  openSheet({
    title: () => tf("linkPathTitle", { name }),
    icon: "link",
    onClose: () => (sending.closed = true),
    body: (close) => {
      const submit = (event: Event) => {
        event.preventDefault();
        versionProblem = nameProblem(version.trim());
        folderProblem = folder.trim() ? "" : t("nameRequired");
        if (versionProblem || folderProblem) {
          update();
          return;
        }
        // The dialog stays until the computer has taken the link, and says why where it did not: a name that an installed
        // version has, such as, is refused, and the path that was typed is not lost with the dialog.
        const request = { operation: "link", sdk: name, version: version.trim(), path: folder.trim(), force };
        return sendRequest(sending, () => queueTask(request), () => {
          close();
          if (!start.stay) navigate({ page: "tasks" });
        });
      };
      return html`<form @submit=${submit} novalidate aria-busy=${sending.busy}>
        <div class="field">
          <label for="linkVer">${t("linkVersionField")}</label>
          <input id="linkVer" class="mono" data-autofocus autocomplete="off" autocapitalize="off" spellcheck="false" placeholder="system"
            aria-describedby="linkVerProblem" .value=${live(version)} @input=${(event: Event) => {
              version = input(event);
              versionProblem = "";
              sending.refusal = "";
              update();
            }}>
          ${refusal("linkVerProblem", versionProblem || sending.refusal)}
        </div>
        <div class="field">
          <label for="linkPath">${t("linkPathField")}</label>
          <input id="linkPath" class="mono" autocomplete="off" autocapitalize="off" spellcheck="false" aria-describedby="linkPathHelp"
            .value=${live(folder)} @input=${(event: Event) => {
              folder = input(event);
              folderProblem = "";
              update();
            }}>
          <div class=${folderProblem ? "t-label bad" : "muted t-label"} id="linkPathHelp">${folderProblem || t("linkPathHelp")}</div>
        </div>
        ${switchRow("linkForce", t("linkForce"), force, () => {
          force = !force;
          update();
        })}
        <div class="actions">
          <button type="button" class="btn text" id="linkCancel" @click=${close}>${t("cancel")}</button>
          <button type="submit" class="btn primary" id="linkOk" ?disabled=${sending.busy}>${icon("link", "sm")}<span>${t("linkConfirm")}</span></button>
        </div>
      </form>`;
    },
  });
}

export function openAliasSet(detail: DetailState, initialVersion = ""): void {
  const sdk = installedSdk(detail.name);
  let alias = "";
  let version = initialVersion || (sdk?.HasCurrent ? sdk.Current : (sdk?.Versions?.[0] ?? ""));
  let aliasProblem = "";
  let versionProblem = "";
  const sending = notSending();
  openSheet({
    title: () => t("aliasSet"),
    icon: "tag",
    onClose: () => (sending.closed = true),
    body: (close) => {
      const submit = (event: Event) => {
        event.preventDefault();
        aliasProblem = nameProblem(alias.trim());
        versionProblem = nameProblem(version.trim());
        if (aliasProblem || versionProblem) {
          update();
          return;
        }
        const request = { operation: "aliasSet", sdk: detail.name, alias: alias.trim(), version: version.trim() };
        return sendRequest(sending, () => queueTask(request), close);
      };
      return html`<form @submit=${submit} novalidate aria-busy=${sending.busy}>
        <div class="field">
          <label for="aliasIn">${t("aliasField")}</label>
          <input id="aliasIn" class="mono" data-autofocus autocomplete="off" autocapitalize="off" spellcheck="false" placeholder="lts"
            aria-describedby="aliasInProblem" .value=${live(alias)} @input=${(event: Event) => {
              alias = input(event);
              aliasProblem = "";
              sending.refusal = "";
              update();
            }}>
          ${refusal("aliasInProblem", aliasProblem || sending.refusal)}
        </div>
        <div class="field">
          <label for="aliasVer">${t("linkVersionField")}</label>
          <input id="aliasVer" class="mono" autocomplete="off" autocapitalize="off" spellcheck="false" placeholder="system"
            aria-describedby="aliasVerProblem" .value=${live(version)} @input=${(event: Event) => {
              version = input(event);
              versionProblem = "";
              sending.refusal = "";
              update();
            }}>
          ${refusal("aliasVerProblem", versionProblem)}
        </div>
        <div class="actions">
          <button type="button" class="btn text" id="aliasCancel" @click=${close}>${t("cancel")}</button>
          <button type="submit" class="btn primary" id="aliasOk" ?disabled=${sending.busy}>${icon("add", "sm")}<span>${t("aliasSet")}</span></button>
        </div>
      </form>`;
    },
  });
}

/**
 * The dialog that has a project use a version, as the desktop's does: vfox writes it to the .vfox.toml of the folder. A browser
 * cannot name a folder of the computer, so it picks one of the projects that are listed. It stays until the computer has
 * accepted the task, and says why where it did not.
 */
export function openUseInProject(sdk: string, version: string): void {
  let chosen = "";
  const sending = notSending();
  openSheet({
    title: () => tf("useProjectTitle", { name: sdk, version }),
    icon: "folder-code",
    onClose: () => (sending.closed = true),
    body: (close) => {
      const projects = state.projects?.projects;
      // A project that went from the list is no longer chosen, and the only one that there is, is.
      if (projects && !projects.some((project) => project.path === chosen)) chosen = projects.length === 1 ? projects[0].path : "";
      const submit = (event: Event) => {
        event.preventDefault();
        if (!chosen) return;
        return sendRequest(sending, () => queueTask(useRequest(chosen, sdk, version)), close);
      };
      const pick = (path: string) => {
        chosen = path;
        sending.refusal = "";
        update();
      };
      return html`<form @submit=${submit} novalidate aria-busy=${sending.busy}>
        <p class="muted t-body">${t("useProjectBody")}</p>
        ${!projects
          ? spinner()
          : projects.length
            ? html`<div class="list choices" id="useProjectList" role="radiogroup" aria-label=${t("useProjectList")}>${repeat(
                projects,
                (project) => project.path,
                (project) => html`<button type="button" class="item" role="radio" data-project=${project.path} aria-checked=${project.path === chosen}
                  aria-current=${project.path === chosen} @click=${() => pick(project.path)}>
                  <span class="lead">${project.path === chosen ? icon("check") : nothing}</span>
                  <span class="grow"><b>${project.name}</b><code class="path muted">${project.path}</code></span>
                </button>`,
              )}</div>`
            : html`<p class="t-body muted">${t("useProjectNone")}</p>`}
        ${refusal("useProjectProblem", sending.refusal)}
        <div class="actions">
          <button type="button" class="btn text" id="useProjectCancel" data-autofocus @click=${close}>${t("cancel")}</button>
          <button type="submit" class="btn primary" id="useProjectOk" ?disabled=${!chosen || sending.busy}>${icon("folder-code", "sm")}<span>${t("useProjectConfirm")}</span></button>
        </div>
      </form>`;
    },
  });
  // The projects are read when the dialog opens: it may be the first page that needs them.
  void loadProjects();
}

/** Puts the directory that a version is installed in on the clipboard; the computer asks vfox for it. */
export async function copyInstallPath(sdk: string, version: string): Promise<void> {
  try {
    const answer = (await api("/api/sdks/" + encodeURIComponent(sdk) + "/path?version=" + encodeURIComponent(version))) as { path: string };
    await copyText(answer.path);
  } catch (error) {
    showError(messageOf(error));
  }
}

/** The dialog of the choices of what a search lists, such as the distributions of Java. */
export function openChooser(detail: DetailState): void {
  const search = detail.profile?.search;
  if (!search) return;
  let query = "";
  const sending = notSending();
  openSheet({
    title: () => txt(search.label, getLang()),
    icon: "hub",
    onClose: () => (sending.closed = true),
    body: (close) => {
      const current = detail.search || search.default;
      const q = query.trim().toLowerCase();
      const matches = search.choices.filter(
        (c) => !q || [c.value, ...(c.aliases || []), c.name.en, c.name.zh, c.maker.en, c.maker.zh].some((x) => (x || "").toLowerCase().includes(q)),
      );
      // The dialog closes once the computer has taken the choice, and says why where it did not.
      const choose = (value: string) =>
        sendRequest(
          sending,
          async () => {
            try {
              const answer = (await api("/api/sdks/" + encodeURIComponent(detail.name) + "/search", {
                method: "PUT",
                body: JSON.stringify({ value }),
              })) as { value: string };
              search.current = answer.value;
            } catch (error) {
              return messageOf(error);
            }
            return null;
          },
          () => {
            close();
            if (state.detail !== detail) return;
            detail.search = search.current === search.default ? "" : search.current;
            void readVersions(detail);
          },
        );
      return html`<div class="search">
          ${icon("search", "sm muted")}
          <input id="chQuery" data-autofocus aria-label=${t("chooseHint")} placeholder=${t("chooseHint")} .value=${live(query)}
            @input=${(event: Event) => {
              query = input(event);
              sending.refusal = "";
              update();
            }}>
        </div>
        ${refusal("chProblem", sending.refusal)}
        ${matches.length
          ? html`<div class="list choices" id="chList">${repeat(
              matches,
              (c) => c.value,
              (c) => html`<button type="button" class="item" data-v=${c.value} aria-current=${c.value === current} ?disabled=${sending.busy} @click=${() => choose(c.value)}>
                <span class="lead">${c.value === current ? icon("check") : nothing}</span>
                <span class="grow"><b>${txt(c.name, getLang())}</b><span class="muted t-body">${[txt(c.maker, getLang()), c.value].filter(Boolean).join(" · ")}</span></span>
                ${c.value === search.default ? tag(t("default")) : nothing}
              </button>`,
            )}</div>`
          : stateBlock({ icon: "search-off", title: t("chooseEmpty") })}
        <div class="actions"><button type="button" class="btn text" id="chClose" @click=${close}>${t("close")}</button></div>`;
    },
  });
}

/** Sets a variable of the plugin, or takes it away with an empty value, and shows the options with it. */
export async function setVariable(detail: DetailState, variable: Variable, value: string): Promise<void> {
  const answer = (await api("/api/sdks/" + encodeURIComponent(detail.name) + "/variables", {
    method: "PUT",
    body: JSON.stringify({ key: variable.key, value: value.trim() }),
  })) as { value: string };
  variable.value = answer.value || "";
  snack(t("saved"));
  update();
}

/** Asks before a value from a profile that the application did not ship is set. */
export function confirmValue(variable: Variable, value: string): Promise<boolean> {
  const body = tf("variableConfirmBody", { key: variable.key, value: value.trim() });
  return confirmDlg(t("variableConfirmTitle"), body, t("variableConfirmAction"), false);
}

export function openVariable(detail: DetailState, variable: Variable): void {
  const typed = variable.kind === "url" || variable.kind === "text";
  let value = variable.value || "";
  let problem = "";
  const sending = notSending();
  openSheet({
    title: () => txt(variable.label, getLang()),
    icon: "tune",
    onClose: () => (sending.closed = true),
    body: (close) => {
      const choose = (next: string) => {
        value = next;
        problem = "";
        sending.refusal = "";
        update();
      };
      const submit = async (event: Event) => {
        event.preventDefault();
        if (sending.busy) return;
        const chosen = value.trim();
        // What the computer would refuse, said before it is asked.
        if (variable.kind === "url" && chosen && !validAddress(chosen)) {
          problem = tf("refusalVariableNotAddress", { key: variable.key });
          update();
          return;
        }
        // A value that the application did not ship is asked about over the sheet, which stays with what was typed whatever the
        // answer is, and until the computer has accepted the value.
        if (needsConfirmation(variable, chosen) && !(await confirmValue(variable, chosen))) return;
        return sendRequest(
          sending,
          async () => {
            try {
              await setVariable(detail, variable, chosen);
            } catch (error) {
              return messageOf(error);
            }
            return null;
          },
          close,
        );
      };
      return html`<form @submit=${submit} novalidate aria-busy=${sending.busy}>
        <p class="muted t-body">${txt(variable.help, getLang())}</p>
        <p class="muted t-label"><code>${variable.key}</code></p>
        ${typed
          ? html`<div class="field">
              <label for="varIn">${t(variable.kind === "url" ? "address" : "variableValue")}</label>
              <input id="varIn" class="mono" data-autofocus autocomplete="off" autocapitalize="off" spellcheck="false"
                placeholder=${variable.example || ""} aria-describedby="varHelp" .value=${live(value)}
                @input=${(event: Event) => choose(input(event))}>
            </div>`
          : nothing}
        <div class="t-label bad" id="varHelp" role="status">${problem || sending.refusal}</div>
        <div class="muted t-label-l chiplabel">${t("quickPicks")}</div>
        <div class="row chips" id="varChips">
          ${chip({ label: t("defaultOption"), pressed: value.trim() === "", data: "", onClick: () => choose("") })}
          ${repeat(
            variable.presets,
            (x) => x.value,
            (x) => chip({ label: txt(x.name, getLang()), pressed: value.trim() === x.value, data: x.value, onClick: () => choose(x.value) }),
          )}
        </div>
        <div class="actions">
          <button type="button" class="btn text" id="varCancel" @click=${close}>${t("cancel")}</button>
          <button type="submit" class="btn primary" id="varOk" ?disabled=${sending.busy}>${t("save")}</button>
        </div>
      </form>`;
    },
  });
}
