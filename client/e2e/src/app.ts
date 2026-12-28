import { expect, type Locator, type Page } from "@playwright/test";
import type { CliResult, Machine } from "./agent.ts";
import type { Cadenza } from "./fixtures.ts";
import { sessionCookie } from "./owner.ts";
import { sessions, type MachineName, type OwnKey, type SessionKey } from "./scenario.ts";
import { fileFromSomeoneElse, whileAgentsAsk } from "./seed-share.ts";

/** A menu item's accessible name can include a hint that mentions another action. */
function menuName(item: string | RegExp): RegExp {
  return typeof item === "string" ? new RegExp(`^${item.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}`, "i") : item;
}

/** Addresses of the web app's screens. Thread URLs are /t/<id> (the server and notifications use them). */
const paths = {
  library: () => "/",
  artifact: (id: string) => `/t/${encodeURIComponent(id)}`,
  settings: (section?: string) => (section ? `/settings/${section}` : "/settings"),
};

/**
 * The web app as the test guide describes it. Every locator lives here, so a changed screen is fixed in one place.
 */
export class App {
  constructor(
    readonly page: Page,
    private readonly cadenza: Cadenza,
  ) {}

  /** The real id of a seeded artifact by its scenario key (a1, u1, …). */
  id(key: string): string {
    const id = this.cadenza.seed.ids[key] ?? this.cadenza.seed.own[key as OwnKey];
    if (!id) throw new Error(`nothing was seeded as ${key}`);
    return id;
  }

  async gotoLibrary(): Promise<void> {
    await this.page.goto(paths.library());
  }

  /** Opens a seeded artifact and waits until it shows, so keys pressed next reach it. */
  async open(key: string): Promise<void> {
    await this.page.goto(paths.artifact(this.id(key)));
    await this.page.getByRole("heading", { level: 1 }).first().waitFor();
  }

  /** Opens an artifact on Mutex, the second source, once signed in there. */
  async openOnMutex(id: string): Promise<void> {
    await this.page.goto(this.mutexPath(id));
    await this.page.getByRole("heading", { level: 1 }).first().waitFor();
  }

  /** The address here of an artifact on Mutex. */
  mutexPath(id: string): string {
    return `/sources/${encodeURIComponent(this.cadenza.mutex!.id)}/a/${encodeURIComponent(id)}`;
  }

  /** Signs in to Mutex from its band in the library: its own page asks first, then comes back here. */
  async signInToMutex(): Promise<void> {
    await this.gotoLibrary();
    await this.band("Mutex").getByRole("button", { name: "Sign in" }).click();
    await this.confirmMutex();
  }

  /** Mutex's question before it lets this web app in, and the way back to the library. */
  async confirmMutex(): Promise<void> {
    await this.page.getByRole("button", { name: "Sign in the app" }).click();
    await expect(this.band("Mutex")).toContainText("Online");
  }

  /** Saves a copy of an artifact on Mutex to Home, which opens the copy. */
  async saveCopyFromMutex(id: string): Promise<void> {
    await this.openOnMutex(id);
    await this.moreMenu("Save a copy");
    await this.dialog("Save a copy").getByRole("button", { name: "Save" }).click();
    await expect(this.toast("Saved a copy to Home")).toBeVisible();
  }

  /** One source's part of the library: its band and rows. */
  band(name: string): Locator {
    return this.page.getByRole("region", { name, exact: true });
  }

  /** Uses the app as someone else: the browser gets their session. */
  async become(token: string): Promise<void> {
    await this.page.context().addCookies([{ name: sessionCookie, value: token, url: this.cadenza.server.url }]);
  }

  /** An older server, missing only the named features. */
  async serverWithout(...features: string[]): Promise<void> {
    await this.page.route("**/api/v1/version", async (route) => {
      const response = await route.fetch();
      const version = (await response.json()) as { features?: string[] };
      await route.fulfill({ response, json: { ...version, features: version.features?.filter((f) => !features.includes(f)) } });
    });
  }

  async settings(section?: string): Promise<void> {
    await this.page.goto(paths.settings(section));
  }

  /** Runs the real CLI as one of the scenario's agent sessions. */
  agent(key: SessionKey): { run(args: string[]): Promise<CliResult>; json<T>(args: string[]): Promise<T> } {
    const s = sessions[key];
    const m = this.cadenza.seed.machines[s.machine];
    return { run: (args) => m.run(s, args), json: (args) => m.json(s, args) };
  }

  /** The machine a scenario session runs on, for posts with files. */
  agentMachine(key: SessionKey): Machine {
    return this.cadenza.seed.machines[sessions[key].machine];
  }

  /** Lets every agent on a machine read an artifact (a permission beyond the level); returns a function that takes it back. */
  async grant(key: string, machine: MachineName): Promise<() => Promise<void>> {
    const { client } = this.cadenza.owner;
    const m = (await client.call("machines")).machines.find((x) => x.name === machine);
    if (!m) throw new Error(`no machine ${machine}`);
    await client.call("grant-add", { body: { artifact_id: this.id(key), scope: "machine", subject_id: m.id } });
    return async () => {
      // An Undo in the UI restores the grant with a new id, so clear every
      // grant this artifact still has for the machine, not just the first.
      const { grants } = await client.call("grants");
      const ours = grants.filter((x) => x.artifact_id === this.id(key) && x.scope === "machine" && x.subject_id === m.id);
      for (const x of ours) await client.call("grant-remove", { params: { id: x.id } });
    };
  }

  /**
   * An agent asks to publish or send one of your artifacts, through the real
   * CLI. It may only ask about what it can read, so it can for that moment.
   */
  async asksToShare(key: string, session: SessionKey, to: string[], reason: string): Promise<void> {
    const revoke = await this.grant(key, sessions[session].machine);
    const host = this.cadenza.seed.host;
    const ask = () => this.agent(session).run(["share", this.id(key), ...to, "--reason", reason]);
    const r = host ? await whileAgentsAsk(this.cadenza.owner, host, ask) : await ask();
    await revoke();
    if (r.code !== 2) throw new Error(`cadenza share ${key} should wait for the owner (exit 2), got ${r.code}: ${r.stderr}`);
  }

  /** A .cadenza file from someone else (the share host's owner), to open here. */
  fileFromSomeoneElse(title: string, sender: string): Promise<{ name: string; buffer: Buffer }> {
    const host = this.cadenza.seed.host;
    if (!host) throw new Error("no share host was seeded");
    return fileFromSomeoneElse(host, title, sender);
  }

  /** Posts one more artifact as an agent, e.g. one that arrives while the app is open. */
  arrive(key: string, seed: Parameters<Cadenza["seed"]["post"]>[1]): Promise<string> {
    return this.cadenza.seed.post(key, seed);
  }

  get sidebar(): Locator {
    return this.page.getByRole("complementary", { name: "Sidebar" });
  }
  get library(): Locator {
    return this.page.getByRole("main");
  }
  get search(): Locator {
    return this.page.getByRole("searchbox", { name: "Find an artifact" });
  }
  get filter(): Locator {
    return this.page.getByRole("button", { name: /^Filter/ });
  }
  get groupBy(): Locator {
    return this.page.getByRole("button", { name: /^Group by/ });
  }
  /** Opens the pages of this test with this grouping, as somebody who chose it. */
  async groupedBy(by: "date" | "client" | "author"): Promise<void> {
    await this.page.addInitScript((g) => localStorage.setItem("cadenza.groupBy", g), by);
  }
  /** The line above the list: "2 of 12 · Needs you · vm0 Clear". */
  get resultLine(): Locator {
    return this.page.getByRole("status").filter({ hasText: / of \d+/ });
  }
  chip(name: string | RegExp): Locator {
    return this.page.getByRole("button", { name, exact: typeof name === "string" ? false : undefined });
  }
  row(title: string | RegExp, within: Page | Locator = this.page): Locator {
    return within.getByRole("link", { name: title });
  }
  /** The button new artifacts wait behind, so the rows stay where they are. */
  get newArtifacts(): Locator {
    return this.page.getByRole("button", { name: /(new artifacts?|updates?)\. Show/ });
  }
  async showNew(): Promise<void> {
    await expect(this.newArtifacts).toBeVisible({ timeout: 15_000 });
    await this.newArtifacts.click();
  }
  heading(name: string | RegExp): Locator {
    return this.page.getByRole("heading", { name });
  }

  /** Picks one option in the Filter dropdown (sections Who / Where / Also / From). */
  async pickFilter(option: string | RegExp): Promise<void> {
    if (!(await this.menu.isVisible())) await this.filter.click();
    await this.menu
      .getByRole("menuitemcheckbox", { name: option })
      .or(this.menu.getByRole("menuitemradio", { name: option }))
      .click();
  }

  get menu(): Locator {
    return this.page.getByRole("menu");
  }
  /** The ⋯ button of the artifact (in its header, inside main) or of the library (the page's banner). */
  get more(): Locator {
    return this.page.getByRole("banner").or(this.page.getByRole("main")).getByRole("button", { name: "More", exact: true });
  }
  async menuItem(item: string | RegExp): Promise<void> {
    await this.menu.getByRole("menuitem", { name: menuName(item) }).click();
  }
  async moreMenu(item: string | RegExp): Promise<void> {
    await this.more.click();
    await this.menuItem(item);
  }
  async rowMenu(title: string | RegExp, item: string | RegExp): Promise<void> {
    const row = this.row(title).first();
    await row.hover();
    await row.locator("..").getByRole("button", { name: "More" }).click();
    await this.menuItem(item);
  }
  async add(item: string | RegExp): Promise<void> {
    await this.page.getByRole("button", { name: "Add a note or files" }).click();
    const name = menuName(item);
    await this.page.getByRole("button", { name }).or(this.page.getByRole("menuitem", { name })).first().click();
  }
  dialog(name?: string | RegExp): Locator {
    return name ? this.page.getByRole("dialog", { name }) : this.page.getByRole("dialog");
  }
  /** Share, in any of its views: its title is the artifact's, then the view's. */
  get share(): Locator {
    return this.page.getByRole("dialog").and(this.page.locator(".share-sheet"));
  }
  toast(text: string | RegExp): Locator {
    return this.page.getByRole("status").filter({ hasText: text });
  }
  async undo(): Promise<void> {
    await this.page.getByRole("button", { name: "Undo" }).filter({ visible: true }).last().click();
  }
  button(name: string | RegExp): Locator {
    return this.page.getByRole("button", { name });
  }

  /**
   * Picks a choice that saves at once (a radio, a checkbox): it shows as
   * checked when the server has it, so Playwright's check() would see no change.
   */
  async choose(control: Locator): Promise<void> {
    await control.click();
    await expect(control).toBeChecked();
  }
  async setSwitch(control: Locator, on: boolean): Promise<void> {
    if ((await control.getAttribute("aria-checked")) !== String(on)) await control.click();
    await expect(control).toHaveAttribute("aria-checked", String(on));
  }

  get crumbs(): Locator {
    return this.page.getByRole("navigation", { name: "Where this is" });
  }
  get artifact(): Locator {
    return this.page.getByRole("main");
  }
  /** The card where an agent asks: a question, a review, or an access request. */
  card(text: string | RegExp): Locator {
    // Not the artifact's own sections ("Attachment 1 of 1") or the sidebar's groups, which may quote the same words.
    return this.page
      .getByRole("main")
      .getByRole("region", { name: /^(?!Attachment )/ })
      .filter({ hasText: text })
      .last();
  }

  /** Presses a single-key shortcut with focus on the page body (not in a field). */
  async key(k: string): Promise<void> {
    await this.page.keyboard.press(k);
  }
}
