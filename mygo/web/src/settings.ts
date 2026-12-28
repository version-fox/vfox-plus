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

// The settings: how other devices connect, the application on the computer, and
// the configuration of vfox.

import { html, nothing } from "lit-html";
import { live } from "lit-html/directives/live.js";
import { repeat } from "lit-html/directives/repeat.js";
import { api, confirmDlg, copyText, inEnvironment, messageOf, showError, snack, unsaved, type Pairing, type WebState } from "./api";
import { MAX_PORT, MIN_PORT, portOf } from "./checks";
import { backupSection } from "./backup";
import { configSection, forgetKeys } from "./config";
import { loadStorage, refreshAll } from "./data";
import { devicesSection, loadDevices } from "./devices";
import { formatEnvironmentLines } from "./environment-lines";
import { environmentName } from "./environment-text";
import { chosenEnvironment } from "./environments";
import { LANGUAGE_NAMES, setLang, systemLang, t, tf, type Lang } from "./i18n";
import { openSheet } from "./overlay";
import { rememberLanguage } from "./page-language";
import { loadRelease, releaseRow } from "./release";
import { renderNow, update } from "./render";
import { RowMemory } from "./row-memory";
import { foldingList, rowClock } from "./rows";
import { LOCAL } from "./scope";
import { sessionEnded } from "./session";
import { lifting, pulseRow, rowOf } from "./settings-motion";
import { state } from "./state";
import { chooseMotion, chooseTheme, motionChoice, themeChoice, type MotionChoice, type ThemeChoice } from "./theme";
import { fadeColours } from "./theme-fade";
import { groupHeader, icon, pageHeader, spinner } from "./ui";

/** The settings of the application that the page shows, as the computer has them, and the draft of the port that is typed into. */
interface Fields {
  /**
   * The path of vfox and its variables, of the environment that the page shows, as lines of `KEY=value`: they choose the program
   * that the tasks start and what it runs with, and the computer alone changes them, in its own settings (it refuses another
   * device with `changeOnComputer`, docs/en/dev/remote-protocol.md). The page shows them.
   */
  vfoxExecutable: string;
  environment: string;
  /** Whether the path and the variables of the environment have been read, and why they could not be, where they were not. */
  read: boolean;
  problem: string;
  /** Whether the button of a row that could not read them has them read again: it stays until they are, or are not. */
  rereading: boolean;
  /** The language of the application, once it is read or chosen: none of the choices is pressed before. */
  language: string;
  /** The port as it is typed, until it is set. */
  port: string | null;
  /** Why the port that was typed is not set, until it is edited again: the computer refused it, or it is none. */
  portProblem: string;
}

const fields: Fields = { vfoxExecutable: "", environment: "", read: false, problem: "", rereading: false, language: "", port: null, portProblem: "" };

// Whether the settings are to be read again, for a change of them or of the environment.
let stale = true;

/** Has the page read the settings again, once it shows them. */
export function settingsChanged(): void {
  stale = true;
}

/** Forgets the settings of an environment that is shown no longer. */
export function forgetSettings(): void {
  fields.vfoxExecutable = "";
  fields.environment = "";
  fields.read = false;
  fields.problem = "";
  fields.rereading = false;
  stale = true;
  // The keys of the configuration that another environment shows are others: what they say is no change of these.
  forgetKeys();
}

const byId = (id: string) => (typeof document === "undefined" ? null : document.getElementById(id));

async function loadSettings(): Promise<void> {
  // The executable and the variables of another environment than the computer are its own.
  const environment = state.environment;
  try {
    const settings = (await api("/api/settings")) as { vfoxExecutable?: string; language?: string; extraEnvironment?: Record<string, string> };
    if (environment !== state.environment) return;
    const was = { ...fields };
    fields.vfoxExecutable = settings.vfoxExecutable || "";
    fields.language = settings.language || "system";
    fields.environment = formatEnvironmentLines(settings.extraEnvironment || {});
    fields.read = true;
    fields.problem = "";
    // What the computer changed since the page read it pulses its row; what is read for the first time is no change.
    if (was.read) {
      if (was.vfoxExecutable !== fields.vfoxExecutable) pulseRow(byId("vfoxRow"));
      if (was.environment !== fields.environment) pulseRow(byId("envRow"));
      if (was.language !== fields.language) pulseRow(rowOf(byId("langSeg")));
    }
    // The button that reads them again goes as they are read: where it has the focus, its row takes it.
    const focused = document.activeElement as HTMLElement | null;
    const row = focused?.matches("[data-reread]") ? focused.closest<HTMLElement>(".item") : null;
    if (!row) {
      update();
      return;
    }
    renderNow();
    row.tabIndex = -1;
    row.focus({ preventScroll: true });
  } catch (error) {
    if (environment !== state.environment) return;
    // What was read before stays; where nothing was, the page says why, and not that there is none.
    fields.problem = messageOf(error);
    showError(fields.problem);
    update();
  }
}

export function loadWeb(): void {
  api("/api/web")
    .then((web: WebState) => {
      const before = state.web;
      state.web = web;
      // What the computer or another device changed since the page last read it pulses its row; what is read for the first time is no change.
      if (before) pulseWeb(before, web);
      update();
    })
    .catch(() => {
      /* the card keeps what it had */
    });
  // The devices that are paired change with the connections, and the computer says so by the same event.
  void loadDevices();
  void loadRelease();
}

/**
 * Pulses the rows of how other devices connect that the read changed: the switch of the other devices, the port and the lightweight mode, which are
 * the rows that hold a setting (the pairing and the quit are actions). The port comes and goes with the other devices, as the rows that it brings
 * with it do: it is made with its value, and is no change of its own then.
 */
function pulseWeb(before: WebState, after: WebState): void {
  if (before.remote !== after.remote) pulseRow(rowOf(byId("webRemote")));
  if (before.remote && after.remote && before.port !== after.port) pulseRow(rowOf(byId("webPort")));
  if (before.lightweight !== after.lightweight) pulseRow(rowOf(byId("webLight")));
}

/** Reads what the page of the settings shows and is out of date. */
export function reconcileSettings(): void {
  // Where the versions are installed is what vfox says, which a vfox that cannot run does not.
  if (state.inventory?.vfox.availability === "ready" && state.storage.stale && !state.storage.loading) void loadStorage();
  if (!stale) return;
  stale = false;
  void loadSettings();
  loadWeb();
}

// ---- connections ----

interface WebRow {
  icon: string;
  title: string;
  control: unknown;
  help?: string;
  /** Why what the control holds is not set, which takes the place of the help. */
  problem?: string;
}

// A row of a segmented list of the settings: an icon of its own, its title, what the control cannot say, and the control,
// which goes under them where there is no room beside them.
function webRow(row: WebRow) {
  return html`<div class="item setting">
    <span class="icon-tile">${icon(row.icon)}</span>
    <span class="grow"><b>${row.title}</b>${row.problem
      ? html`<span class="bad t-body" role="alert">${row.problem}</span>`
      : row.help
        ? html`<span class="muted t-body">${row.help}</span>`
        : nothing}</span>
    ${row.control}
  </div>`;
}

// The control that was pressed gives its row, which pulses once the change is taken (settings-motion.ts).
const webSwitch = (id: string, on: boolean, title: string, toggle: (row: HTMLElement | null) => void) =>
  html`<button type="button" class="switch" role="switch" id=${id} aria-checked=${on} aria-label=${title}
    @click=${(event?: Event) => toggle(rowOf(event?.currentTarget as Element | null | undefined))}></button>`;

/** Changes how other devices connect; the error that the computer refused with, which says why in its words and by its code, or null where it took the change. */
async function sendWeb(change: Record<string, unknown>): Promise<Error | null> {
  try {
    state.web = (await api("/api/web", { method: "PUT", body: JSON.stringify(change) })) as WebState;
  } catch (error) {
    return error instanceof Error ? error : new Error(messageOf(error));
  }
  update();
  return null;
}

/** Changes how other devices connect; what the computer refused with, in its words, or null where it took the change. */
export async function changeWeb(change: Record<string, unknown>): Promise<string | null> {
  const failure = await sendWeb(change);
  if (failure === null) return null;
  if (!unsaved(failure)) return failure.message;
  // The computer put the change in force and could not write the settings that say so (pair/webapi.go changeWeb answers it, and applies a change
  // that ends the connections all the same): it is said, and the page goes on as for a change that it took. The answer holds no state of the
  // connections, so that what was asked for is put in force here. The state is not asked for, as that call would be answered with the page of the
  // pairing where the change ends the sessions; the computer tells of the rest (the event "web").
  showError(failure.message);
  if (state.web) state.web = { ...state.web, ...change } as WebState;
  update();
  return null;
}

/** Changes how other devices connect, and says in a message what the computer refused with. */
export async function putWeb(change: Record<string, unknown>): Promise<void> {
  const refusal = await changeWeb(change);
  if (refusal === null) return;
  showError(refusal);
  update();
}

// Switches the lightweight mode, which the page shows at once, and takes back where the computer refuses it.
async function toggleLight(web: WebState, row: HTMLElement | null): Promise<void> {
  const lightweight = !web.lightweight;
  state.web = { ...web, lightweight };
  update();
  pulseRow(row);
  const failure = await sendWeb({ lightweight });
  if (failure === null) return;
  if (unsaved(failure)) {
    // The computer changed the mode and could not write the settings that say so (pair/webapi.go changeWeb answers it, with the change in force
    // until vfox+ ends): the switch stays where the computer has it, as the desktop shows it, and the message says that the settings were not kept.
    showError(failure.message);
    return;
  }
  // Only the switch goes back: what another change set meanwhile (the remote access, the port) stays.
  state.web = { ...state.web, lightweight: web.lightweight };
  showError(failure.message);
  update();
}

// Turning other devices off, and moving them to another port, end every session of the computer, this browser's too: the
// computer answers first and ends them a moment later. Both ask first, and say that this browser and every paired device pair
// again; once the computer has changed, the page says that it lost its connection, where it pairs again, instead of reconnecting.
async function toggleRemote(web: WebState, row: HTMLElement | null): Promise<void> {
  if (web.remote) {
    if (!(await confirmDlg(t("webRemoteOffTitle"), t("webRepairBody"), t("webRemoteOffOk"), true))) return;
    const refusal = await changeWeb({ remote: false });
    if (refusal !== null) {
      showError(refusal);
      return;
    }
    state.pairing = null;
    sessionEnded(t("webRemoteOffDone"));
    return;
  }
  if (!(await confirmDlg(t("webRemoteTitle"), t("webRemoteBody"), t("webRemoteOk"), false))) return;
  state.pairing = null;
  const refusal = await changeWeb({ remote: true });
  if (refusal !== null) {
    showError(refusal);
    update();
    return;
  }
  pulseRow(row);
}

/** Moves other devices to another port, once that is confirmed. A port that the computer cannot listen on is refused and saved nowhere: the settings say why. */
async function changePort(port: number): Promise<void> {
  if (!(await confirmDlg(tf("webPortTitle", { port }), t("webRepairBody"), t("webPortOk"), true))) {
    update();
    return;
  }
  const refusal = await changeWeb({ port });
  if (refusal !== null) {
    fields.portProblem = refusal;
    update();
    return;
  }
  sessionEnded(tf("webPortChanged", { port }));
}

async function quit(): Promise<void> {
  if (!(await confirmDlg(t("webQuitTitle"), t("webQuitBody"), t("webQuitBtn"), true))) return;
  try {
    await api("/api/quit", { method: "POST" });
    snack(t("webQuitting"));
  } catch (error) {
    showError(messageOf(error));
  }
}

type WebItem = "remote" | "port" | "error" | "pair" | "light" | "quit";
const webItemRows = new RowMemory<WebItem>(rowClock);

function webRows(web: WebState) {
  const port = html`<input id="webPort" type="number" min="1024" max="65535" .value=${live(fields.port ?? String(web.port))} aria-label=${t("webPort")}
    @input=${(event: Event) => {
      fields.port = (event.target as HTMLInputElement).value;
      fields.portProblem = "";
      update();
    }}
    @change=${(event: Event) => {
      // The field shows the port that is set again, whatever comes of this, until it is edited.
      fields.port = null;
      fields.portProblem = "";
      const chosen = portOf((event.target as HTMLInputElement).value);
      if (chosen === null) {
        // What the computer would answer, said before it is asked.
        fields.portProblem = tf("refusalInvalidPort", { min: MIN_PORT, max: MAX_PORT });
        update();
        return;
      }
      if (chosen === web.port) {
        update();
        return;
      }
      return changePort(chosen);
    }}>`;
  const pair = html`<button type="button" class="btn tonal" id="webPair" @click=${() => showPairing()}>${t("pairShowCode")}</button>`;
  const rowOf = (item: WebItem) => {
    switch (item) {
      case "remote":
        return webRow({ icon: "devices", title: t("webRemote"), control: webSwitch("webRemote", web.remote, t("webRemote"), (row) => toggleRemote(web, row)) });
      case "port":
        return webRow({ icon: "tune", title: t("webPort"), control: port, help: t("webPortHelp"), problem: fields.portProblem });
      case "error":
        return html`<div class="item"><span class="grow bad t-body">${webError(web.error ?? "")}</span></div>`;
      case "pair":
        return webRow({ icon: "hub", title: t("webPairBtn"), control: pair });
      case "light":
        return webRow({ icon: "eco", title: t("webLight"), control: webSwitch("webLight", web.lightweight, t("webLight"), (row) => void toggleLight(web, row)) });
      case "quit":
        // A tonal button, as on the desktop and the phone: the confirmation that it asks is the one in the colour of errors.
        return webRow({
          icon: "power-settings-new",
          title: t("webQuit"),
          control: html`<button type="button" class="btn tonal" id="webQuit" @click=${quit}>${t("webQuitBtn")}</button>`,
        });
    }
  };
  // The rows that the remote access brings fold in and away with it, as the rows of any list do.
  const items: WebItem[] = ["remote"];
  if (web.remote) items.push("port", ...(web.error ? (["error"] as const) : web.listening ? (["pair"] as const) : []));
  // Quitting is offered while the lightweight mode keeps the application without its window, whether or not other devices may connect.
  items.push("light");
  if (web.lightweight) items.push("quit");
  return foldingList(webItemRows, items, (item) => item, rowOf);
}

// Why other devices cannot connect.
const webError = (error: string) => t("webError").replace("{error}", () => error);

// Makes a link that pairs a device, with its code, for an address of the computer, the likeliest one for "". Whether the
// computer made one.
async function newPairing(host: string): Promise<boolean> {
  try {
    const web = state.web;
    const pairing = (await api("/api/web/pairing", { method: "POST", body: JSON.stringify({ host }) })) as Pairing;
    pairing.host = host || (web && (web.publicAddress || web.addresses[0])) || "";
    state.pairing = pairing;
  } catch (error) {
    showError(messageOf(error));
    return false;
  }
  update();
  return true;
}

/** Shows the code that pairs a phone in a sheet, with its link and the fingerprint of the certificate. */
export async function showPairing(): Promise<void> {
  state.pairing = null;
  const page = state.route.page;
  if (!(await newPairing(""))) return;
  // The page that asked was left meanwhile, where the sheet would come over another one.
  if (state.route.page !== page) {
    state.pairing = null;
    return;
  }
  openSheet({
    title: () => t("webPairBtn"),
    icon: "devices",
    onClose: () => {
      state.pairing = null;
    },
    body: pairingView,
  });
}

/** The code that pairs a phone, as an image: an SVG in a data address, which runs nothing. */
export function codeAddress(svg: string): string {
  return "data:image/svg+xml;charset=utf-8," + encodeURIComponent(svg);
}

// A fingerprint as a certificate has it, which breaks after its colons where it does not fit a line.
const fingerprintText = (fingerprint: string) =>
  fingerprint.split(":").map((byte, index, all) => (index < all.length - 1 ? html`${byte}:<wbr>` : byte));

function pairingView(close: () => void) {
  const pairing = state.pairing;
  const web = state.web;
  const closeButton = html`<button type="button" class="btn text" id="pairClose" data-autofocus @click=${close}>${t("close")}</button>`;
  if (!pairing || !web?.listening) {
    // Such as when another device turns the other devices off while the sheet is open.
    return html`<p class="t-body bad">${web?.error ? webError(web.error) : t("failed")}</p>
      <div class="actions">${closeButton}</div>`;
  }
  // The addresses a phone may reach, the public one first: the same link with
  // another address, and the same code.
  const choices: { value: string; label: string }[] = [];
  if (web.publicAddress) choices.push({ value: web.publicAddress, label: web.publicAddress.replace(/^https?:\/\//, "") });
  web.addresses.forEach((a) => choices.push({ value: a, label: a }));
  return html`<div class="pairing" id="pairBox">
    <div class="qr"><img src=${codeAddress(pairing.svg)} alt=${t("pairScan")}></div>
    <p class="muted t-body">${t("pairScan")}</p>
    ${choices.length > 1
      ? html`<div class="seg" id="pairHosts" role="group" aria-label=${t("address")}>${repeat(
          choices,
          (c) => c.value,
          (c) => html`<button type="button" data-host=${c.value} aria-pressed=${c.value === pairing.host} @click=${() => newPairing(c.value)}>${c.label}</button>`,
        )}</div>`
      : nothing}
    <div class="pairtext"><code id="pairLink">${pairing.url}</code></div>
    <div class="pairtext">
      <span class="muted t-body">${t("webFingerprint")}</span>
      <code id="pairFingerprint">${fingerprintText(web.fingerprint)}</code>
    </div>
    <div class="actions">
      <button type="button" class="btn text" id="pairNew" @click=${() => newPairing(pairing.host)}>${t("pairNewCode")}</button>
      <button type="button" class="btn text" id="pairCopy" @click=${() => copyText(pairing.url)}>${t("webCopyLink")}</button>
      ${closeButton}
    </div>
  </div>`;
}

// ---- the application ----

/** Shows the page in the language that the person chose, which the pages of the gateway are in from now on, too. */
export function setPageLang(mode: string): void {
  state.langMode = mode;
  setLang(mode === "system" ? systemLang() : (mode as Lang));
  rememberLanguage(mode);
}

function applicationLanguage(language: string, row: HTMLElement | null): void {
  const environment = state.environment;
  fields.language = language;
  update();
  pulseRow(row);
  void api("/api/settings", { method: "PUT", body: JSON.stringify({ language }) })
    .catch((error: unknown) => showError(inEnvironment(environment, messageOf(error))))
    .finally(() => {
      stale = true;
      update();
    });
}

interface Choice {
  value: string;
  label: string;
  /** The icon that goes before the label, where the choice has one. */
  icon?: string;
}

// The choice is told the row that it is in, for the row to pulse (settings-motion.ts): none where the choice that was pressed is the one made.
function segment(id: string, label: string, choices: Choice[], chosen: string, choose: (value: string, row: HTMLElement | null) => void) {
  return html`<div class="seg" id=${id} role="group" aria-labelledby=${label}>${choices.map(
    (one) =>
      html`<button type="button" data-l=${one.value} aria-pressed=${chosen === one.value}
        @click=${(event?: Event) => choose(one.value, chosen === one.value ? null : rowOf(event?.currentTarget as Element | null | undefined))}>${one.icon ? icon(one.icon, "sm") : nothing}${one.label}</button>`,
  )}</div>`;
}

// The look of this browser: the light or the dark, and how the page moves, which the browser keeps. The computer's own choices
// are in the settings of the application on it.
function appearanceSection() {
  const theme: { value: ThemeChoice; label: string; icon: string }[] = [
    { value: "system", label: t("themeSystem"), icon: "brightness-auto" },
    { value: "light", label: t("themeLight"), icon: "light-mode" },
    { value: "dark", label: t("themeDark"), icon: "dark-mode" },
  ];
  const motion: { value: MotionChoice; label: string }[] = [
    { value: "system", label: t("motionSystem") },
    { value: "full", label: t("motionFull") },
    { value: "reduced", label: t("motionReduced") },
  ];
  return html`<section class="group" id="appearanceCard">
    ${groupHeader(t("settingsAppearance"), undefined, "h-appearance")}
    <div class="list" id="appearanceList">
      <div class="item setting">
        <span class="icon-tile">${icon("dark-mode")}</span>
        <div class="grow stack">
          <b id="l-theme">${t("settingsTheme")}</b>
          ${segment("themeSeg", "l-theme", theme, themeChoice(), (value, row) => {
            // The colours of the page fade into the new ones (theme-fade.ts); what draws on a canvas reads them again once they have.
            fadeColours(
              () => chooseTheme(value as ThemeChoice),
              () => chooseTheme(value as ThemeChoice),
            );
            update();
            pulseRow(row);
          })}
        </div>
      </div>
      <div class="item setting">
        <span class="icon-tile">${icon("animation")}</span>
        <div class="grow stack">
          <b id="l-motion">${t("settingsMotion")}</b>
          ${segment("motionSeg", "l-motion", motion, motionChoice(), (value, row) => {
            chooseMotion(value as MotionChoice);
            update();
            // A page that is asked to move less does not pulse; one that is asked to move more shows that it does.
            pulseRow(row);
          })}
        </div>
      </div>
    </div>
  </section>`;
}

const REPOSITORY = "https://github.com/version-fox/vfox-plus";
const DOCS = "https://vfox.dev/";

// What vfox+ is, and where to read more: the links open in a tab of their own, as on the desktop.
function aboutSection() {
  // Each link lifts while the pointer is over it or the keyboard has it (motion.ts: lift), as the buttons of the group do on the desktop.
  const link = (id: string, glyph: { icon: string }, title: string, address: string) =>
    html`<a class="item setting" id=${id} href=${address} target="_blank" rel="noopener noreferrer" ${lifting()}>
      <span class="icon-tile">${icon(glyph.icon)}</span>
      <span class="grow"><b>${title}</b><span class="muted t-body">${address}</span></span>
      ${icon("open-in-new", "muted")}
    </a>`;
  return html`<section class="group" id="aboutCard">
    ${groupHeader(t("settingsAbout"), undefined, "h-about")}
    <div class="list nlist" id="aboutList">
      <div class="item setting" id="aboutApp">
        <span class="icon-tile">${icon("deployed-code")}</span>
        <span class="grow"><b>vfox+</b><span class="muted t-body">${t("aboutLicense")}</span></span>
      </div>
      ${releaseRow()}
      ${link("aboutSource", { icon: "code" }, t("aboutSource"), REPOSITORY)}
      ${link("aboutDocs", { icon: "menu-book" }, t("aboutDocs"), DOCS)}
      ${link("aboutLicenses", { icon: "gavel" }, t("aboutLicenses"), REPOSITORY + "/blob/main/LICENSE")}
    </div>
  </section>`;
}

// A setting that the computer changes and the page shows: its title, what the computer has, a line each, and where it is
// changed. The note is in the size of the text of the page, where the help of a setting is smaller: it says no more of the
// setting than its title does, which the note does.
function computerRow(id: string, tile: unknown, title: string, value: unknown) {
  return html`<div class="item setting tall" id=${id}>
    <span class="icon-tile">${tile}</span>
    <span class="grow">
      <b>${title}</b>
      ${value}
      <span class="muted t-body">${t("changeOnComputer")}</span>
    </span>
  </div>`;
}

// Reads the settings again, after they could not be read; a press while they are read does nothing.
async function readAgain(): Promise<void> {
  if (fields.rereading) return;
  const environment = state.environment;
  fields.rereading = true;
  update();
  await loadSettings();
  // Another environment is shown by now, whose rows this press is none of.
  if (environment !== state.environment) return;
  fields.rereading = false;
  update();
}

// What a setting that the computer changes holds, once the settings are read: until then, that they are being read, or why they
// could not be, with the button that reads them again. What is not read yet is not said to be none.
function onceRead(value: () => unknown) {
  if (fields.read) return value();
  if (!fields.problem) return spinner(t("loading"), true);
  // The button stays while they are read again, and with it the focus of who pressed it.
  return html`${fields.rereading ? spinner(t("loading"), true) : html`<span class="bad t-body">${fields.problem}</span>`}
    <button type="button" class="btn tonal" data-reread aria-disabled=${fields.rereading} @click=${readAgain}>${t("retry")}</button>`;
}

// The path of vfox, or that the computer looks for vfox itself where none is chosen.
const executableValue = () => (fields.vfoxExecutable ? html`<code>${fields.vfoxExecutable}</code>` : html`<span>${t("vfoxExecutableDetected")}</span>`);

// The variables, a line of `KEY=value` each, as the computer writes them, or that there are none.
function environmentValue() {
  if (!fields.environment) return html`<span>${t("extraEnvNone")}</span>`;
  return repeat(fields.environment.split("\n"), (line) => line, (line) => html`<code>${line}</code>`);
}

export function settingsPage() {
  // The labels of the settings that are of the environment name it, when it is not the computer.
  const of = state.environment === LOCAL ? "" : " · " + environmentName(chosenEnvironment());
  return html`${pageHeader({ title: t("settings") })}
    <section class="group" id="webCard">
      ${groupHeader(t("webH"), undefined, "h-web")}
      <div class="list nlist" id="webList">${state.web ? webRows(state.web) : spinner()}</div>
    </section>
    ${devicesSection()}
    ${appearanceSection()}
    <section class="group">
      ${groupHeader(t("app"), undefined, "h-gui")}
      <div class="list" id="appList">
        ${computerRow("vfoxRow", icon("terminal"), t("vfoxExecutable") + of, onceRead(executableValue))}
        <div class="item setting">
          <span class="icon-tile">${icon("translate")}</span>
          <div class="grow stack">
            <b id="l-lang">${t("applicationLanguage")}</b>
            ${segment("langSeg", "l-lang", [{ value: "system", label: t("langSystem") }, { value: "english", label: LANGUAGE_NAMES.english }, { value: "simplifiedChinese", label: LANGUAGE_NAMES.simplifiedChinese }], fields.language, applicationLanguage)}
          </div>
        </div>
        <div class="item setting">
          <span class="icon-tile">${icon("language")}</span>
          <div class="grow stack">
            <b id="l-pageLang">${t("pageLang")}</b>
            ${segment("pageLangSeg", "l-pageLang", [{ value: "system", label: t("langSystem") }, { value: "en", label: LANGUAGE_NAMES.english }, { value: "zh", label: LANGUAGE_NAMES.simplifiedChinese }], state.langMode, (value, row) => {
              setPageLang(value);
              update();
              void refreshAll();
              pulseRow(row);
            })}
          </div>
        </div>
        ${computerRow("envRow", icon("data-object"), t("extraEnv") + of, onceRead(environmentValue))}
      </div>
    </section>
    ${configSection()}
    ${backupSection(() => {
      settingsChanged();
      void refreshAll();
      update();
    })}
    ${aboutSection()}`;
}
