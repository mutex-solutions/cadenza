/** Settings' sections and their groups: what the rail lists, which /settings/<key> opens which, and old links. */

export type SectionKey =
  "appearance" | "keyboard" | "sync" | "web-sources" | "clients" | "access" | "sharing" | "people" | "notifications" | "server" | "account";

export interface SettingsSection {
  key: SectionKey;
  label: string;
  hint: string;
}

export interface SettingsGroup {
  title: string;
  sections: SettingsSection[];
}

/** A link to another source, listed under Other sources; it opens in a new tab. */
export interface OtherSource {
  id: string;
  name: string;
  url: string;
}

export interface SettingsContext {
  /** The source's name, the second group's heading. */
  name: string;
  /** The server's mode: "local" or "public". */
  mode: string;
  notifications: boolean;
  /** This browser can show other sources. */
  sources: boolean;
}

const HOSTED_HOST = "cadenza.mutex.solutions";

/** Settings' sections in rail order; what doesn't apply to this server and mode is left out. */
export function settingsGroups(ctx: SettingsContext): SettingsGroup[] {
  const pub = ctx.mode === "public";
  const browser: SettingsSection[] = [
    { key: "appearance", label: "Appearance", hint: "Style, text size, light or dark" },
    { key: "keyboard", label: "Keyboard", hint: "Single-key shortcuts" },
    { key: "sync", label: "Settings sync", hint: "Share these with your other devices" },
  ];
  if (ctx.sources) browser.push({ key: "web-sources", label: "Sources", hint: "The servers this browser shows" });
  const source: SettingsSection[] = [
    { key: "clients", label: "Clients", hint: "Phones, browsers and CLIs" },
    { key: "access", label: "Agents' access", hint: "What agents read without asking" },
    { key: "sharing", label: "Sharing", hint: "Where public copies go" },
  ];
  if (pub) source.push({ key: "people", label: "People", hint: "Who can send to you" });
  if (ctx.notifications) source.push({ key: "notifications", label: "Notifications", hint: "What reaches you, quiet hours" });
  source.push(
    pub
      ? { key: "account", label: "Account", hint: "Sign-in, data, sign out" }
      : { key: "server", label: "Server", hint: "Address, version, data" },
  );
  return [
    { title: "This browser", sections: browser },
    { title: ctx.name, sections: source },
  ];
}

// Section ids from before the rail, still in links: `cadenza login` prints /machines?pair=CODE, the phone app
// opens /settings/data.
const OLD: Record<string, SectionKey> = {
  style: "appearance",
  "text-size": "appearance",
  "settings-sync": "sync",
  machines: "clients",
  devices: "clients",
  requests: "access",
  sources: "sharing",
  "host-keys": "sharing",
  data: "server",
  about: "server",
  signin: "server",
  "sign-in": "server",
  accounts: "server",
  "server-mode": "server",
  admin: "server",
};

/**
 * pickSection says which section /settings/<key> opens: the section itself, the one an old link meant, or null when
 * nothing fits. Server and Account are one section, named for the mode.
 */
export function pickSection(groups: readonly SettingsGroup[], key: string): SettingsSection | null {
  const all = groups.flatMap((g) => g.sections);
  let want = (OLD[key] ?? key) as SectionKey;
  if (want === "server" || want === "account") want = all.some((s) => s.key === "account") ? "account" : "server";
  return all.find((s) => s.key === want) ?? null;
}

/** sourceName is what Settings calls this server: Cadenza Hosted on its own address, else the name this browser gave it. */
export function sourceName(homeName: string, hostname: string): string {
  return hostname === HOSTED_HOST && homeName === "Home" ? "Cadenza Hosted" : homeName;
}

/** chipLine is the header chip: "Home · 192.168.1.5:7380 · Local mode". */
export function chipLine(name: string, host: string, mode: string): string {
  const m = mode === "public" ? "Public mode" : mode === "local" ? "Local mode" : "";
  return [name, host, m].filter(Boolean).join(" · ");
}
