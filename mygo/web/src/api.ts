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

import type { VersionAlias } from "./dom";
import { environmentName, findEnvironment } from "./environment-text";
import { t, tf } from "./i18n";
import { webAddress } from "./links";
import { closeOnScrim, syncModality } from "./modal";
import { refusalText } from "./refusals";
import { scopedPath } from "./scope";
import { state } from "./state";
import { arrive, depart, popIn, popOut, takeOpener } from "./surfaces";

// Typed shapes of the JSON the application serves. Only the fields the page
// reads are listed; the server may send more.
export interface InstalledSdk {
  Name: string;
  Versions: string[];
  HasCurrent: boolean;
  Current: string;
  /** The version that the settings ask for and that is not installed; left out otherwise. */
  Missing?: string;
  /** What vfox says of versions besides their names, by name; left out when there is nothing. */
  Marks?: Record<string, VersionMarks>;
}

/** What `vfox list` says of an installed version besides its name. */
export interface VersionMarks {
  /** The directory that a linked version points to. */
  LinkedTo?: string;
  /** The version that a copy under another name holds. */
  CopyOf?: string;
  /** The aliases that stand for the version. */
  Aliases?: string[];
}

/** A version that a project asks for, and how vfox answers it (see the API of projects). */
export interface ProjectTool {
  sdk: string;
  required: string;
  /** Whether the project use should not create a symlink. */
  unlink?: boolean;
  /** The version that vfox puts in effect in the project, left out when it cannot. */
  current?: string;
  /** The version in effect instead of the required one where that is not installed. */
  fallback?: string;
  /** Whether a version file such as .nvmrc asks for the version, and not the .vfox.toml. */
  legacy?: boolean;
  /** Whether the plugin is added. */
  plugin: boolean;
  /** Installed versions that could stand for a required version that vfox cannot use. */
  candidates?: string[];
  /** Why vfox may not be asked to install the tool: the plugin or the version is a path, or not one that vfox takes. */
  refused?: "path" | "invalid";
}

export interface Project {
  path: string;
  name: string;
  /** "container" for the project of a development container. */
  source: "added" | "container";
  loading: boolean;
  error?: string;
  /** Whether it has a .vfox.toml. */
  file: boolean;
  tools: ProjectTool[];
  /** How many tools vfox cannot put in effect. */
  missing: number;
}

export interface Projects {
  projects: Project[];
  /** Folders that the computer suggests to add. */
  suggestions: string[];
}

/** A project of a group; `problem` says why it cannot take a version of its group: missing for a folder that is gone, readonly for one that cannot be written. */
export interface GroupMember {
  path: string;
  name: string;
  problem?: "missing" | "readonly" | string;
}

/** A group of projects that are kept on the same versions (GET /api/groups). */
export interface Group {
  name: string;
  projects: GroupMember[];
  /** The versions that the group holds, by the name of the plugin. */
  versions: Record<string, string>;
}

/** One thing that a plan is asked for: a plugin, and of it a version to install and to use (POST /api/plan). */
export interface PlanEntry {
  sdk: string;
  /** A plugin URL to add the plugin from, left out for the registry. */
  source?: string;
  version?: string;
  scope?: "global" | "project";
  /** The listed folder of the project, where the scope is the project. */
  project?: string;
}

/** What a plan does, worked out by the computer from what it knows, which runs nothing (POST /api/plan). */
export interface Plan {
  plugins: { name: string; source?: string; official?: boolean; added?: boolean; known?: boolean; command?: string }[];
  versions: { sdk: string; version: string; installed?: boolean; alias?: string; linked?: string; usedBy?: string[]; command?: string }[];
  uses: { sdk: string; version: string; scope: string; project?: string; was?: string; same?: boolean; command: string }[];
  env: { sdk: string; variable: string }[];
  conflicts: { sdk: string; kind: "shadowed" | "system" | "linked" | string; path?: string; version?: string }[];
  problems: { entry: PlanEntry; reason?: string; unknown?: boolean }[];
  commands: { line: string; operation: string }[];
}

/** A plan that was applied (POST /api/plan/apply): its tasks, in their order, which cancel and undo go by its id. */
export interface PlanRun {
  id: string;
  plan: Plan;
  tasks: Task[];
}

/** A task of a plan that succeeded and that its undo does not take back, as a wrong guess would take away what the person had. */
export interface PlanSkipped {
  /** The id of the task. */
  task: number;
  /** The command that the task ran. */
  line: string;
  /**
   * Why: `unknown` where what was there before the task was not read, `unwritable` where what a use replaced cannot be written back as
   * it was, `ambiguous` for an installation that did not add exactly one version, `changed` where what is there is no longer what the
   * task wrote, `unread` where what is there could not be read, `inUse` for an installation or a plugin that a use that is not taken
   * back may still point at, and `invalid` for a name that vfox does not take. A computer that is newer may say another.
   */
  reason: string;
  /** The reason in words, in English; for `invalid` what vfox said. */
  message?: string;
}

/** What the undo of a plan did (POST /api/plan/undo). */
export interface PlanUndo {
  /** The tasks that take back what the plan did; none where nothing was to be taken back, or all that could be was left. */
  tasks: Task[];
  /** The ids of the tasks of the run that this undo dealt with, which an undo that comes later does not deal with again. */
  undone?: number[];
  /** The tasks that succeeded and are not taken back, with why. */
  skipped?: PlanSkipped[];
}

/** The newest release of vfox+ and its notes (GET /api/update); the notes are lines of someone else's text, never markup. */
export interface Release {
  /** The version that the computer runs, empty where it does not know. */
  current: string;
  version: string;
  newer: boolean;
  page?: string;
  notes: string[];
  truncated?: boolean;
}

/** What a change of a version of a group queued (POST /api/groups/use). */
export interface GroupUse {
  /** The name of the change for its undo (`POST /api/groups/use/undo`), which the computer keeps; absent where the computer is older. */
  id?: string;
  tasks: Task[];
  skipped: GroupMember[];
  /**
   * What each queued project asked for before, by its folder: the version, or "" for a project that asked for nothing. A project that
   * is not here was not read, or asked for a version that cannot be written back as it was (`unwritable`), so that Undo leaves it as it is.
   */
  before: Record<string, string>;
  /** The queued projects whose version before was read and cannot be written back as it was, by their folders; none of them is in `before`. */
  unwritable?: Record<string, true>;
  /** The projects of `before` that had the option not to create a symlink, by their folders. */
  unlink?: Record<string, true>;
  /** The version that the group held for the plugin before, left out where it held none. */
  remembered?: string;
}

/** An SDK on the computer that a plugin found and vfox can link. */
export interface Detected {
  version: string;
  path: string;
  note?: string;
}

export interface Finding {
  id: string;
  severity: string;
  sdk: string;
  version: string;
  message: string;
  /** Facts that the check found: for sdk.drift each fact that changed, as `<was> -> <now>`. */
  detail?: Record<string, string>;
  hints?: string[] | null;
  fix?: string[] | null;
  /** What the application can do: none, reinstall, adopt, unlink, install, addPlugin or unsetAlias. */
  action: string;
  /** The alias that unsetAlias removes. */
  alias?: string;
  /** Whether the person told vfox (diagnostics.ignore) or vfox+ to ignore it. */
  ignored?: boolean;
  /** What ignores it where a person ignored it in vfox+, which restoreFinding takes back. */
  rule?: string;
}

/** What is known of the SDKs of one added plugin besides those that vfox installed (see the API of the system). */
export interface PluginDetection {
  plugin: string;
  /** pending, running, done, unsupported or failed. */
  state: string;
  found: Detected[];
  skipped: Skipped[];
  error?: string;
}

/** An SDK that a plugin found and vfox leaves out, and why: installed, linked, alias or other. */
export interface Skipped {
  version: string;
  reason: string;
  path?: string;
  existing?: string;
  message: string;
}

/** A command on the PATH, and where it is. */
export interface Command {
  name: string;
  path: string;
}

/** A plugin that is not added although commands of its SDK are on the PATH. */
export interface Suggestion {
  plugin: string;
  commands: Command[];
}

/**
 * What installed an SDK, such as nvm. Its name is the same in every language; the page names those without one in its own
 * words: system, manual, installer and vfox (found by the plugin alone).
 */
export interface InstallSource {
  id: string;
  name?: string;
}

/** An install of an SDK besides those of vfox. */
export interface OutsideInstall {
  /** Left out where nothing says it. */
  version?: string;
  /** The version name that linking it proposes, left out for a shared one. */
  name?: string;
  path: string;
  sources: InstallSource[];
  /** What the plugin says of it. */
  note?: string;
  /** Whether its folder holds other programs besides the SDK, such as /usr, so that it is not to be linked. */
  shared?: boolean;
}

/** An SDK of which the computer has installs besides those of vfox, or commands on its PATH. */
export interface OutsideSDK {
  /** The name of the added plugin, or the one that the task addAndLink adds. */
  plugin: string;
  added: boolean;
  installs: OutsideInstall[];
  /** The commands of the SDK on the PATH, of a plugin that is not added. */
  commands: Command[];
}

/** The SDKs of the system that vfox does not manage yet: GET /api/system. */
export interface SystemSDKs {
  vfox: VfoxStatus;
  scanning: boolean;
  error?: string;
  plugins: PluginDetection[];
  suggestions: Suggestion[];
  /** By SDK, what the plugins and the places of the profiles find, and the commands; a computer with an older vfox+ leaves it out. */
  outside?: OutsideSDK[];
}

/** Something about a shell that a person should know. */
export interface ShellNote {
  kind: string;
  file?: string;
  command?: string;
  value?: string;
}

/** A shell of the computer, or on Windows a distribution of WSL (mygo/core/shells). */
export interface Shell {
  id: string;
  family: string;
  name: string;
  path?: string;
  version?: string;
  default?: boolean;
  vfoxShell?: string;
  /** What command is for, as in Activation; empty for a distribution of WSL. */
  kind?: "startup" | "once" | "script";
  file?: string;
  command?: string;
  url?: string;
  /** active, inactive, notNeeded, unknown or notRunning. */
  state: string;
  activatedIn?: string;
  notes?: ShellNote[];
  /** The ID of the environment of a distribution of WSL. */
  environment?: string;
}

/** A shell that vfox works with and that the environment lacks, with where to get it (mygo/core/shells, Offer). */
export interface ShellOffer {
  /** bash, zsh, fish, pwsh, nushell, gitBash or clink. */
  id: string;
  name: string;
  /** Its official page, to download it from. */
  url: string;
  /** What installs it with a package manager of the system. */
  commands?: string[];
  notes?: ShellNote[];
}

/** The shells of an environment: GET /api/shells. */
export interface Shells {
  vfox: VfoxStatus;
  loading: boolean;
  loaded: boolean;
  error?: string;
  shells: Shell[];
  /** The shells that the environment lacks; an older application says nothing of them. */
  available?: ShellOffer[];
}

export interface DoctorReport {
  ok: boolean;
  findings: Finding[];
}

/**
 * What a notice is about: a project that misses versions, global versions that are not installed, the SDKs of the system that
 * vfox could link, or a finding of the doctor.
 */
export type NoticeKind = "project" | "missing" | "system" | "finding";

/** Where a notice stands: new (needs attention, nobody marked it), read (needs attention, marked as read) or resolved (does not need it any more). */
export type NoticeState = "new" | "read" | "resolved";

/** A version that a project asks for and vfox cannot put in effect, as a notice names it. */
export interface NoticeMissing {
  sdk: string;
  required: string;
}

/**
 * Something that needs the person, or did, as the computer that runs vfox decides it once and every interface draws it
 * (GET /api/notices, docs/en/dev/remote-protocol.md#notices): in no language, with what each interface needs to say it in its own
 * and to offer what puts it right. Its times are RFC 3339; those that do not apply are left out.
 */
export interface Notice {
  /** `project:<folder>`, `system` or `finding:<check>:<plugin>@<version>`, with `:<alias>` or `:<folder>` where there is one: the same for as long as the same thing needs attention. */
  id: string;
  kind: NoticeKind;
  /** error, warn or info: how bad it is. */
  severity: string;
  /** The folder of a project and the name that its folder has (kind project), and the versions that are missing (kinds project and missing). */
  path?: string;
  name?: string;
  missing?: NoticeMissing[];
  /** How many SDKs of the system vfox could link (kind system). */
  found?: number;
  /** What the health check found, in the shape of the answer of the doctor (kind finding). */
  finding?: Finding;
  state: NoticeState;
  /** When it appeared, when it was marked as read, and since when it does not need attention. */
  first: string;
  read?: string;
  resolved?: string;
}

/** The notices of an environment as the computer orders them (new, read, resolved), and how many are new. */
export interface Notices {
  notices: Notice[];
  unread: number;
  /** The IDs that a request that marked notices really changed, which the request that undoes it names; empty for a read. */
  changed: string[];
}

export interface RegistryEntry {
  Name: string;
  Homepage: string;
  Official: boolean;
}

export interface ConfigEntry {
  Key: string;
  Value: string;
  /** A list or a table, which `vfox config` cannot set: it can only be reset. */
  List?: boolean;
}

export interface Section<T> {
  value: T[] | null;
  loading?: boolean;
  error?: string;
}

/** How a shell comes to use the versions that vfox selects (vfox.Activation). */
export interface Activation {
  shell: string;
  name: string;
  /** A line for `file`, a command to run once, or the command that shows where the script at `url` goes. */
  kind: "startup" | "once" | "script";
  file?: string;
  command: string;
  url?: string;
}

/** The vfox of an environment: its availability is unknown, checking, ready, outdated, notFound, broken or stopped. */
export interface VfoxStatus {
  version: string;
  availability: string;
  error?: string;
  activations?: Activation[];
}

/** A place that vfox runs in: the computer, a distribution of WSL or a development container. */
export interface Environment {
  id: string;
  kind: string;
  name: string;
  detail?: string;
  project?: string;
  running: boolean;
  starting?: boolean;
  vfox?: VfoxStatus;
  /** Why the computer cannot reach an SSH host. */
  failure?: SshFailure;
}

/** Why the computer cannot reach an SSH host. */
export interface SshFailure {
  /** authentication, unknownHostKey, changedHostKey, unreachable, unsupported, noClient or failed. */
  reason: string;
  /** Connects to the host in a terminal of the computer. */
  command?: string;
  /** What ssh said. */
  message?: string;
}

export interface Environments {
  environments: Environment[];
  discovering: boolean;
}

/** Where installing vfox in an environment stands: idle, planning, planned, downloading, writing, done or failed. */
export type InstallPhase = "idle" | "planning" | "planned" | "downloading" | "writing" | "done" | "failed";

/**
 * A way to install vfox in a terminal: the install script of vfox, or a package manager. `id` names it (script, homebrew, scoop,
 * winget, apt, dnf, yum or aur) where the computer says so, an older vfox+ does not; `administrator` says that it needs an
 * administrator, `unsigned` that the repository that it adds signs nothing, `mirrored` that the script and its download come
 * through the update mirror of the settings, and `mirrorLeftOut` that the script comes from GitHub, as the update mirror of the
 * settings is not an https address.
 */
export interface PackageCommand {
  id?: string;
  manager: string;
  script: string;
  administrator?: boolean;
  unsigned?: boolean;
  mirrored?: boolean;
  mirrorLeftOut?: boolean;
}

/** The release of vfox that an install would put into an environment. */
export interface InstallPlan {
  version: string;
  /** Its page on GitHub. */
  page: string;
  /** Where vfox goes, and whether a file is there already. */
  path: string;
  replaces?: boolean;
  commands: PackageCommand[];
}

/** Installing vfox in an environment: GET /api/vfox/installer. */
export interface Installer {
  vfox: VfoxStatus;
  phase: InstallPhase;
  /** What would be installed, once known. */
  plan?: InstallPlan;
  /** The part of the release downloaded, from 0 to 1, left out where it is not known. */
  progress?: number;
  /** Why looking for the release or installing it failed, in English. */
  error?: string;
}

/** Where the versions of an environment are installed: GET /api/storage. */
export interface StorageFolder {
  /** The folder that vfox installs into. */
  path: string;
  /** The folder that a move that was interrupted was going to, left out where none was; moving there again finishes it. */
  pending?: string;
}

export interface Inventory {
  vfox: VfoxStatus;
  installed: Section<InstalledSdk>;
  registry: Section<RegistryEntry>;
  config: Section<ConfigEntry>;
  /** What the computer does that the page cannot tell by trying it; a computer with an older vfox+ leaves it out. */
  features?: string[];
}

export type TaskStatus = "queued" | "running" | "succeeded" | "failed" | "cancelled";

/**
 * What tasks do, as the computer names it, which is not in every case what the request for one says: `remove` queues
 * removePlugin, `add` addPlugin, and `update` one of the two updates.
 */
export const TASK_OPERATIONS = [
  "install",
  "installUse",
  "uninstall",
  "use",
  "unuse",
  "addPlugin",
  "removePlugin",
  "updatePlugin",
  "updateAllPlugins",
  "link",
  "linkDetect",
  "aliasSet",
  "aliasUnset",
  "doctorAdopt",
  "migrate",
] as const;
export type TaskOperation = (typeof TASK_OPERATIONS)[number];

export interface Task {
  id: number;
  /** The ID of the environment of the task. */
  environment?: string;
  status: TaskStatus;
  operation: TaskOperation;
  sdk: string;
  version: string;
  /** The version that an install copies under the name in version. */
  copyOf?: string;
  /** Whether this use asks vfox not to create a project symlink. */
  unlink?: boolean;
  /** What the command actually took away, as read under the locks as it started: an Undo writes this back. */
  taken?: string;
  /** Whether the computer has read what this command takes away. Absent on older servers. */
  takenReady?: boolean;
  /** Whether that read succeeded. An empty taken value is known to mean there was nothing to restore. */
  takenKnown?: boolean;
  /** Whether the project use that was removed had unlink = true. */
  takenUnlink?: boolean;
  alias?: string;
  /** The folder of the project that the task works in. */
  path?: string;
  /** What the file of the project asked for once a use in it succeeded: what vfox wrote for the name of the command. Absent where not read. */
  wrote?: string;
  progress: number | null;
  errorMessage: string;
  /** The code of the reason of a failure that has one, such as planUndoRunInUse: its words are said in the language of the page, and errorMessage otherwise. */
  errorCode?: string;
  commandLine: string;
  droppedLines: number;
  hasFullLog: boolean;
  log: string[];
  createdAt?: string;
  /** When the task ended, which a task that was cancelled while it ran says only once its process has. */
  finishedAt?: string;
}

export interface WebState {
  remote: boolean;
  port: number;
  error: string;
  listening: boolean;
  addresses: string[];
  publicAddress: string;
  fingerprint: string;
  lightweight: boolean;
}

/** A device that is paired with the computer (GET /api/devices). */
export interface Device {
  id: string;
  /** browser, gateway, phone or other. */
  kind: string;
  /** What the device says of itself, such as `Firefox · Windows`, in every language the same; left out where it says nothing. */
  name?: string;
  /** Where it paired from. */
  address?: string;
  /** Times in UTC. */
  pairedAt: string;
  lastSeenAt: string;
  /** The ID of the device whose link paired this one, left out for a link that the computer made. */
  invitedBy?: string;
  /** Whether it is the device that asks: the one that this page is connected through. */
  current: boolean;
}

export interface Pairing {
  url: string;
  svg: string;
  host: string;
}

export interface Localizable {
  en: string;
  zh: string;
}

export interface SearchChoiceOption {
  value: string;
  name: Localizable;
  maker: Localizable;
  aliases?: string[];
  everything?: boolean;
}

export interface SearchChoice {
  label: Localizable;
  value: string;
  current: string;
  default: string;
  choices: SearchChoiceOption[];
  everything?: boolean;
}

export interface Facet {
  id: string;
  label: { en: string; zh: string };
  values: string[];
}

export interface VersionEntry {
  Version: string;
  Note: string;
  HasNote: boolean;
  Additions: { Name: string; Version: string }[];
  facets: Record<string, string[]>;
  parts?: { source?: { name: { en: string; zh: string } } };
}

// An environment variable that a plugin reads: an address ("url"), one of the
// presets ("choice"), a switch ("toggle", on and off, an empty off taking it
// away) or any line of text ("text"). The unvetted values come from a profile
// that the application did not ship: they are asked about before they are set.
export interface Variable {
  key: string;
  label: { en: string; zh: string };
  help: { en: string; zh: string };
  value: string;
  kind: string;
  on?: string;
  off?: string;
  example?: string;
  advanced?: boolean;
  presets: { value: string; name: { en: string; zh: string } }[];
  unvetted?: string[];
}

export interface Profile {
  search: SearchChoice | null;
  facets: { id: string; label: Localizable; values: string[] }[];
  variables: Variable[];
  legacyFiles: string[];
  legacyStrategy: boolean;
  shorthands: { name: string; meaning: { en: string; zh: string } }[];
  guide: { en: string; zh: string };
  tips: { en: string; zh: string }[];
  docs: { url: string; title: { en: string; zh: string } }[];
  installed: Record<string, { source?: { name: { en: string; zh: string } }; flavors?: string[] } | undefined> | null;
  // What the plugin can do; an older application does not say.
  capabilities?: { detect: boolean; paths?: boolean };
}

export interface PluginInfo {
  /** The version of the plugin itself. */
  Version?: string;
  Description: string;
  Homepage: string;
  InstallPath: string;
}

/** A folder to link as a version, which the computer names otherwise where vfox cannot take the name. */
export interface LinkedInstall {
  version: string;
  path: string;
}

export type RunRequest = Record<string, string | boolean | LinkedInstall[]>;

/** The include and lib directories of a version, each empty where the plugin reports none. */
export interface Directories {
  include: string;
  lib: string;
}

export type { VersionAlias };

/**
 * A call that the application refused, with the status of the answer. Its message is in the language of the page where the
 * answer has a code that the page has words for (see refusals.ts); code and params are what the application said of why.
 */
export class ApiError extends Error {
  constructor(
    message: string,
    readonly status: number,
    readonly code?: string,
    readonly params?: Record<string, string>,
  ) {
    super(message);
  }
}

/**
 * Whether the computer put a change of the settings in force and could not write the settings that say so (500 settingsNotSaved): it is used until
 * vfox+ ends. The change is made, so that the page goes on as for one that was taken, with the Undo where it offers one, and says what failed.
 */
export const unsaved = (error: unknown): boolean => error instanceof ApiError && error.code === "settingsNotSaved";

/** What the body of an answer that is an error says: the message in English, and the code and the values that say why, where it has them. */
export interface Refusal {
  message: string;
  code?: string;
  params?: Record<string, string>;
}

/**
 * What the body of an answer says where it is the JSON of the application: its fields "error", "code" and "params", as it writes
 * them. Null where it is anything else, which is no refusal of the application and must not be taken for its words.
 */
export function refusalOf(body: string): Refusal | null {
  try {
    const answer = JSON.parse(body) as { error?: unknown; code?: unknown; params?: unknown } | null;
    if (typeof answer?.error === "string") {
      const refusal: Refusal = { message: answer.error };
      if (typeof answer.code === "string" && answer.code) refusal.code = answer.code;
      if (answer.params && typeof answer.params === "object") {
        refusal.params = Object.fromEntries(Object.entries(answer.params).filter((entry): entry is [string, string] => typeof entry[1] === "string"));
      }
      return refusal;
    }
  } catch {
    /* not JSON */
  }
  return null;
}

// The longest line of plain text that is said as it is: what a person reads in a toast at a glance.
const SHORT_TEXT = 200;

/**
 * What an answer says of itself where it is no refusal of the application and is a short line of text/plain: a reverse proxy, a
 * tunnel or an older application writes such a line for a person to read ("Too Many Requests", "404 page not found"), and it is
 * said as it is. The empty string where it is anything else, which is no words for a toast: the page of HTML of a proxy, JSON of
 * another shape, a text of several lines or a long one, nothing, or what has another type. The status says what there is then.
 */
export function plainTextOf(body: string, type: string): string {
  const text = body.trim();
  if (!/^text\/plain\s*(;|$)/i.test(type.trim()) || text === "" || text.length > SHORT_TEXT || /[\r\n]/.test(text) || text.startsWith("<")) return "";
  try {
    // JSON, which no person is meant to read, whatever it is labelled.
    JSON.parse(text);
    return "";
  } catch {
    return text;
  }
}

/** The message of the body of an answer that is an error, in English, as the application or a proxy wrote it; empty where it said none. */
export function errorText(body: string, type = "text/plain"): string {
  return refusalOf(body)?.message ?? plainTextOf(body, type);
}

/**
 * The error of an answer that refused: its message in the language of the page where there are words for its code. An answer that
 * is not the JSON of the application is said by its own words only where it has a short line of them (see plainTextOf), and else by
 * its status, in the language of the page: what a proxy in front of the application answers is its own page.
 */
export async function refused(response: Response): Promise<ApiError> {
  // A body that the connection cut short says nothing, and the status says what there is.
  const body = await response.text().catch(() => "");
  const refusal = refusalOf(body);
  const said = refusal ? refusalText(refusal) : plainTextOf(body, response.headers.get("Content-Type") ?? "");
  return new ApiError(said || tf("failedStatus", { status: response.status }), response.status, refusal?.code, refusal?.params);
}

/** What went wrong, as the page says it. */
export function messageOf(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

/**
 * Sends a request and answers the response of the application where it took it. Where it did not, the error says why in the
 * language of the page: there is no answer, as the browser says in words of its own that differ from one to the next ("Failed to
 * fetch", "Load failed"), with the status 0; or the answer refused, with what `failureOf` reads from it.
 */
export async function fetchOk(url: string, init: RequestInit): Promise<Response> {
  let response: Response;
  try {
    response = await fetch(url, init);
  } catch {
    throw new ApiError(t("connectionLost"), 0);
  }
  if (!response.ok) throw await failureOf(response);
  return response;
}

export function api(path: string, opts?: RequestInit): Promise<any> {
  return apiIn(state.environment, path, opts);
}

/** Sends a request about an environment, whatever the page shows by then, for what goes on there after the page shows another one. */
export async function apiIn(environment: string, path: string, opts?: RequestInit): Promise<any> {
  const init: RequestInit = {
    ...(opts || {}),
    headers: { "Content-Type": "application/json", ...((opts && opts.headers) || {}) },
    credentials: "same-origin",
  };
  const r = await fetchOk(scopedPath(path, (init.method || "GET").toUpperCase(), environment), init);
  if (r.status === 204) return null;
  try {
    return await r.json();
  } catch (error) {
    // A page that is no JSON, as that of a sign-in that a proxy shows in place of the answer, or a connection that broke while
    // the answer arrived: the SyntaxError or the TypeError of the browser is nothing for a person to read.
    const page = error instanceof SyntaxError;
    throw new ApiError(t(page ? "answerUnreadable" : "connectionLost"), page ? r.status : 0);
  }
}

/**
 * What is said of `environment`, as the page says it: with the name of the environment before it where the page shows another one, of
 * which it would else be read. The computer's own is named too where the computer lists only its own, as the page may show one that it
 * lists no longer, or not yet.
 */
export function inEnvironment(environment: string, said: string): string {
  return environment === state.environment ? said : environmentName(findEnvironment(state.environments, environment)) + ": " + said;
}

/** Says the snack bars of an environment (`snack` with `environment`) again, with its name or without it, as another environment is shown. */
export function renameEnvironmentSnacks(): void {
  for (const bar of document.getElementById("snacks")?.querySelectorAll<HTMLElement>(".snack[data-environment]:not(.leaving)") ?? []) {
    const text = bar.querySelector("span");
    const said = inEnvironment(bar.dataset.environment!, bar.dataset.said!);
    // A bar is a live region, which a screen reader reads again as it is written: it is left as it is where the words are the same.
    if (text && text.textContent !== said) text.textContent = said;
  }
}

/**
 * What an answer that is an error says, for a person, in the language of the page where there are words for its code; one
 * without a session leads to the page that pairs the browser.
 */
export async function failureOf(answer: Response): Promise<ApiError> {
  if (answer.status === 401) {
    location.href = "/";
    return new ApiError(t("needSession"), answer.status);
  }
  return refused(answer);
}

// The message of an error of the page, one of the stack of the messages at its foot.
export function showError(msg: string): void {
  const e = document.getElementById("error");
  if (!e) return;
  // The newest message is the lowest of the stack.
  e.parentElement?.appendChild(e);
  e.textContent = msg;
  e.style.display = "block";
  window.clearTimeout((showError as unknown as { t?: number }).t);
  (showError as unknown as { t?: number }).t = window.setTimeout(() => {
    e.style.display = "none";
  }, 4000);
}

// Opens an address of another site in a new tab. It is opened as a link that
// is clicked, with noopener and noreferrer, so that the other site gets no
// handle on this page.
export function openExternal(url: string): void {
  const address = webAddress(url);
  if (address === null) {
    snack(t("linkRefused"));
    return;
  }
  const a = document.createElement("a");
  a.href = address;
  a.target = "_blank";
  a.rel = "noopener noreferrer";
  document.body.appendChild(a);
  a.click();
  a.remove();
}

export async function copyText(s: string): Promise<void> {
  try {
    await navigator.clipboard.writeText(s);
    snack(t("copied"));
  } catch {
    showError(t("failed"));
  }
}

// The most snack bars that offer something or stay until they are dismissed. Where there would be more, the oldest of those that go by
// themselves goes, and the oldest of those that stay only where all the others stay, as what stays is what nobody has closed yet; never
// the newest. The desktop keeps the same.
const KEPT_SNACKS = 3;

// The snackbar of the page. One that stays does so until the person dismisses it, with a button of its own, or takes its
// action; the others go by themselves, and one that says what one of them that is shown says takes its place, so that the
// many tasks of one action, such as links, do not fill the window. No newer one takes the place of one that offers something
// or stays, but one of more than three of them goes (KEPT_SNACKS). One about a change of an environment (`environment`), whose action
// undoes or cancels what was done there and asks that environment, is not taken away so: two that read the same undo two things.
// It stays as the page goes to another environment, which names it after its own (`inEnvironment`, `renameEnvironmentSnacks`).
// What it answers takes the snack bar away, for a page that has a newer one to say in its place (the last mark of the notices
// of an environment is the one that can be undone).
export function snack(msg: string, action?: string, onclick?: () => void, stays = false, environment?: string): () => void {
  const box = document.getElementById("snacks");
  if (!box) return () => {};
  if (!stays) {
    for (const shown of box.querySelectorAll(".snack:not([data-stays]):not([data-environment]):not(.leaving)")) {
      if (shown.querySelector("span")?.textContent === msg) shown.remove();
    }
  }
  const d = document.createElement("div");
  d.className = "snack";
  d.setAttribute("role", "status");
  const text = document.createElement("span");
  text.textContent = environment === undefined ? msg : inEnvironment(environment, msg);
  d.appendChild(text);
  if (action || stays) d.dataset.kept = "";
  let button: HTMLButtonElement | null = null;
  if (action) {
    const b = document.createElement("button");
    b.type = "button";
    b.textContent = action;
    b.onclick = () => {
      dismiss();
      if (onclick) onclick();
    };
    d.appendChild(b);
    button = b;
  }
  let gone = false;
  const dismiss = () => {
    if (!gone) {
      gone = true;
      // It sinks away on a copy of itself (surfaces.ts), as it is gone at once.
      depart(d);
      d.remove();
    }
  };
  if (environment !== undefined) {
    d.dataset.environment = environment;
    d.dataset.said = msg;
  }
  if (stays) {
    d.dataset.stays = "";
    const close = document.createElement("button");
    close.type = "button";
    close.className = "snackclose";
    close.setAttribute("aria-label", t("dismiss"));
    close.textContent = "\u2715";
    close.onclick = dismiss;
    d.appendChild(close);
  }
  box.appendChild(d);
  // It rises into its place, and its action, if it has one, pulses once (surfaces.ts).
  arrive(d, button);
  if (action || stays) {
    // Not the copy that plays the leaving of one that was closed (depart), which is none of those that are shown.
    const older = Array.from(box.querySelectorAll<HTMLElement>(".snack[data-kept]:not(.leaving)")).filter((bar) => bar !== d);
    while (older.length >= KEPT_SNACKS) {
      const goes = older.findIndex((bar) => bar.dataset.stays === undefined);
      older.splice(Math.max(goes, 0), 1)[0].remove();
    }
  }
  if (!stays) window.setTimeout(dismiss, action ? 8000 : 4000);
  return dismiss;
}

// Dismisses the confirm dialog that is open.
let dismissDialog: (() => void) | null = null;

/** Closes the confirm dialog, if one is open, as if it was dismissed. */
export function dismissConfirm(): void {
  dismissDialog?.();
}

// A confirm dialog; resolves false when it is dismissed. It takes the focus, on the button that changes nothing, and gives
// it back when it closes.
export function confirmDlg(title: string, body: string, okLabel: string, danger: boolean): Promise<boolean> {
  return new Promise((resolve) => {
    const scrim = document.getElementById("scrim");
    if (!scrim) return resolve(false);
    dismissConfirm();
    // The control that was pressed to ask, which the dialog grows from and goes back into (surfaces.ts).
    const opener = takeOpener();
    const before = document.activeElement as HTMLElement | null;
    (document.getElementById("dlgTitle") as HTMLElement).textContent = title;
    (document.getElementById("dlgBody") as HTMLElement).textContent = body;
    const ok = document.getElementById("dlgOk") as HTMLButtonElement;
    ok.textContent = okLabel;
    ok.className = "btn " + (danger ? "danger" : "primary");
    scrim.classList.add("open");
    syncModality();
    popIn(scrim, opener);
    const dialog = scrim.querySelector<HTMLElement>(".dialog");
    // The focus is in the dialog from the start, and on the button that changes nothing once the dialog is shown.
    dialog?.focus({ preventScroll: true });
    const cancel = document.getElementById("dlgCancel") as HTMLButtonElement;
    const keys = (event: KeyboardEvent) => {
      if (event.key !== "Escape") return;
      event.preventDefault();
      done(false);
    };
    const done = (v: boolean) => {
      dismissDialog = null;
      document.removeEventListener("keydown", keys);
      popOut(scrim);
      scrim.classList.remove("open");
      syncModality();
      ok.onclick = null;
      cancel.onclick = null;
      closeOnScrim(scrim, null);
      if (before?.isConnected) before.focus({ preventScroll: true });
      resolve(v);
    };
    dismissDialog = () => done(false);
    document.addEventListener("keydown", keys);
    ok.onclick = () => done(true);
    cancel.textContent = t("cancel");
    cancel.onclick = () => done(false);
    closeOnScrim(scrim, () => done(false));
    // Once the dialog is shown, which takes a moment.
    window.setTimeout(() => {
      if (dismissDialog && scrim.classList.contains("open")) cancel.focus({ preventScroll: true });
    }, 50);
  });
}
