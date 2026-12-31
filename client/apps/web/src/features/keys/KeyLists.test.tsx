/** What stands on the screen of a request that was answered, of the lists, the computers and the group in the library. */
import { act, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { heardFeatures } from "@cadenza/app-state";
import { endText } from "@cadenza/app-state/keys/times";
import { gitHub, KeyStub } from "@cadenza/key-card/test/stub";
import { getTrouble } from "../../app/staleChunks.ts";
import { renderWith } from "../../app/test/helpers.tsx";
import { LibraryKeys } from "./LibraryKeys.tsx";
import { KeysRoom } from "./room.tsx";
import { card, compared, enter, freshBrowser, headline, hideTab, isKept, KEY, openKeys, press, servicesFor, settle } from "./test/open.tsx";

const byName = (name: string | RegExp) => screen.queryByRole("button", { name });
const now = () => Math.floor(Date.now() / 1000);
const WORDS = ["split", "planet", "mind", "wheat", "list", "neither", "solution", "vast"];
const words = () => screen.getAllByRole("listitem").map((li) => li.textContent.replace(/^\d/, ""));
let stub: KeyStub;
let machine: string;

beforeEach(async () => {
  freshBrowser();
  stub = new KeyStub();
  ({ machine } = stub.computer());
  await compared();
});
afterEach(() => vi.restoreAllMocks());

/** given: seconds ago. */
const live = (duration = 3600, given = 60) =>
  stub.ask(
    { duration: 3600, argv: ["gh", "pr", "list"] },
    { state: "live", mine: true, given: now() - given, duration, until: now() - given + duration },
  );
const spent = (request = {}, row = {}) =>
  stub.ask(request, { state: "closed", mine: true, given: now() - 600, closed: now() - 300, ...row });

describe("in use", () => {
  it.each([-600, -60, 60, 600])("keeps Stop in the list with the reader off by %i seconds", async (offset) => {
    live(900, 900 + offset);
    await openKeys(stub);
    expect(byName("Stop uses of TOKEN")).toBeTruthy();
    if (offset > 0) expect(screen.getByText(/Ending/)).toBeTruthy();
  });

  it("offers Stop on a Once receipt before the first use", async () => {
    const row = stub.ask({}, { state: "sent", given: now(), mine: true });
    await openKeys(stub, row.id);
    expect(card()).toContain("Not started yet");
    await press("Stop");
    expect(byName("Stop")).toBeNull();
  });

  it("shows the time left, what ran and Stop, which ends it", async () => {
    const row = live();
    stub.run(row, { argv: ["gh", "pr", "view"] });
    await openKeys(stub, row.id);
    expect(card()).toContain("In use by Claude Code on “Studio”");
    expect(card()).toContain(`59 minutes leftfor any command, until ${endText(row.until, now())}`);
    expect(card()).toContain("Running commands end too.");
    expect(card()).toContain("Used once");
    expect(card()).toContain("gh pr view");
    await press("Stop");
    expect(stub.sent.map((s) => s.path)).toEqual([`/api/v1/key-requests/${row.id}/stop`]);
    expect([card()?.includes("Stopped for Claude Code"), byName("Stop")]).toEqual([true, null]);
  });

  it("lists only what is in use, each with its own Stop", async () => {
    const row = live();
    stub.ask();
    spent();
    await openKeys(stub);
    expect(screen.getAllByRole("listitem")).toHaveLength(1);
    await press("Stop uses of TOKEN");
    expect(stub.sent.map((s) => s.path)).toEqual([`/api/v1/key-requests/${row.id}/stop`]);
    expect(screen.getByText("No key is in use.")).toBeTruthy();
  });
});

describe("a receipt", () => {
  const mayKeep = /may have kept|may still be signed in/;
  const unreported = { launched: false, reported: 0, result: "unknown" };
  it.each<[string, () => ReturnType<KeyStub["ask"]>, RegExp, boolean]>([
    ["used and it worked", () => (stub.run(spent(), {}), stub.rows[0]!), /^Used once by Claude Code on “Studio”/, true],
    ["used and it failed", () => (stub.run(spent(), { result: "failed", code: 2 }), stub.rows[0]!), /^Used once by .*Failed, code 2/, true],
    ["no word came back", () => (stub.run(spent(), unreported), stub.rows[0]!), /^May have been used by Claude Code/, true],
    ["it never started", () => (stub.run(spent(), { result: "did_not_run" }), stub.rows[0]!), /^Not used by Claude Code/, false],
    ["refused", () => spent({}, { given: 0, result: "refused" }), /^Refused for Claude Code/, false],
    ["ran out", () => spent({}, { given: 0, result: "expired" }), /^Request from Claude Code on “Studio” ran out/, false],
    [
      "filled",
      () => (stub.run(spent({ ...gitHub, submit: "" })), stub.rows[0]!),
      /^Filled atgithub\.comUsername and passwordFor Claude Code on “Studio”, .*\d:\d\d.*The agent says/,
      true,
    ],
    [
      "filled and submitted",
      () => (stub.run(spent(gitHub), { submitted: true }), stub.rows[0]!),
      /^Filled atgithub\.com.*Username and password · Submitted/,
      true,
    ],
    [
      "filled, but the button couldn't be pressed",
      () => (stub.run(spent(gitHub), { submitted: false }), stub.rows[0]!),
      /^Filled atgithub\.com.*Username and password · Not known if submitted/,
      true,
    ],
    [
      "not filled",
      () => (stub.run(spent(gitHub), { result: "did_not_run", reason: "wrong_site", page: "https://gitnub.com" }), stub.rows[0]!),
      /^Not filled atgithub\.com.*For Claude Code.*The page had another address\.(?!.*gitnub)/,
      false,
    ],
  ])("says what is known when %s", async (_name, row, says, warns) => {
    await openKeys(stub, row().id);
    expect(card()).toMatch(says);
    expect(mayKeep.test(card() ?? "")).toBe(warns);
    expect(document.querySelector("input")).toBeNull();
  });

  it("counts at least what is known, and warns at once while a use has no word", async () => {
    const row = live();
    stub.run(row);
    stub.run(row, unreported);
    await openKeys(stub, row.id);
    expect(card()).toContain("Used at least once");
    expect(card()).toMatch(mayKeep);
    expect(byName("Stop")).toBeTruthy();
  });
});

describe("a browser that has not compared the words", () => {
  beforeEach(() => localStorage.clear());

  it("shows nothing of a request but its computer, and the field after the words were compared", async () => {
    const row = stub.ask({ why: "Hurry", name: "NPM_TOKEN" });
    await openKeys(stub, row.id);
    expect(headline().textContent).toBe("“Studio”");
    expect(card()).toContain("Compare the eight words first.");
    expect(document.body.textContent).not.toMatch(/Hurry|NPM_TOKEN|Claude Code/);
    expect([document.querySelector("input"), byName("Refuse") !== null]).toEqual([null, true]);
    await press("Compare");
    expect(words()).toEqual(WORDS);
    expect(await isKept()).toBe(false);
    await press("They match");
    expect(await isKept()).toBe(true);
    enter("Key", KEY);
    expect(headline().textContent).toBe("NPM_TOKEN");
  });

  it("sees other words when the server stands in for the computer, and gives it nothing", async () => {
    stub.swapComputer(stub.helpers[0]!);
    await openKeys(stub, machine);
    await press("Compare");
    expect(words()).not.toEqual(WORDS);
    expect(words()).toHaveLength(8);
    await press("They don’t match");
    expect([stub.sent.at(-1)?.path.endsWith("/nomatch"), await isKept(), stub.helpers[0]!.state]).toEqual([true, false, "nomatch"]);
    expect(card()).toContain("The words didn’t match.");
  });

  it.each(["allowed", "blocked"])(
    "keeps the words that are being compared, whatever the server says meanwhile, also that it is %s",
    async (state) => {
      const honest = stub.helpers[0]!.helper_id;
      await openKeys(stub, machine);
      await press("Compare");
      stub.swapComputer(stub.helpers[0]!);
      stub.helpers[0]!.state = state;
      await hideTab(true);
      await hideTab(false);
      await settle();
      expect(words()).toEqual(WORDS);
      await press("They match");
      // The words belong to a computer the server no longer has: what is kept is of that one, and the one in its place is not allowed.
      expect(card()).toContain("This computer changed just now.");
      expect([stub.sent.at(-1)?.body, await isKept()]).toEqual([{ helper: honest, round: 1 }, true]);
    },
  );

  it.each(["on its page", "on a request"])(
    "keeps them also while the computer is gone or can't be checked for a moment, %s",
    async (where) => {
      const helper = stub.helpers[0]!;
      if (where === "on its page") helper.state = "new";
      await openKeys(stub, where === "on its page" ? machine : stub.ask().id);
      if (where !== "on its page") await press("Compare");
      const look = async () => {
        await hideTab(true);
        await hideTab(false);
        await settle();
        expect(words()).toEqual(WORDS);
      };
      const { helper_id: honest, sig } = helper;
      helper.sig = "";
      await look();
      helper.sig = sig;
      stub.helpers.length = 0;
      await look();
      stub.helpers.push(helper);
      stub.swapComputer(helper);
      await look();
      await press(/^They match/);
      expect(stub.sent.find(({ path }) => path.endsWith("/approve"))?.body).toMatchObject({ helper: honest });
    },
  );
});

describe("a page that isn't the one for keys", () => {
  it("shows no card, is loaded again once, and then asks the person to reload", async () => {
    history.replaceState(null, "", "/settings/elsewhere");
    const again = vi.spyOn(location, "reload").mockImplementation(() => undefined);
    const row = stub.ask();
    for (const trouble of [null, "reload"]) {
      const view = await openKeys(stub, row.id);
      expect([again.mock.calls.length, document.querySelector("input"), screen.queryByRole("article")]).toEqual([1, null, null]);
      expect(getTrouble()).toBe(trouble);
      view.unmount();
    }
    history.replaceState(null, "", "/settings/agent-keys");
    await openKeys(stub, row.id);
    expect([again.mock.calls.length, document.querySelector("input") !== null, sessionStorage.length]).toEqual([1, true, 0]);
  });
});

describe("a computer whose lock is another one than the one that was compared", () => {
  const says = /^“Studio” isn’t the computer you compared here before\. Nothing can be given to it now\./;

  it("is said aloud, on its request and on itself, each time until it is compared anew", async () => {
    const row = stub.ask({ why: "Hurry" });
    stub.swapComputer(stub.helpers[0]!);
    for (let i = 0; i < 2; i++) {
      const view = await openKeys(stub, machine);
      expect(screen.getByRole("alert").textContent).toMatch(says);
      view.unmount();
    }
    const evil = stub.ask({ why: "Hurry" });
    stub.swapLock(evil, "own signature");
    const view = await openKeys(stub, evil.id);
    expect(screen.getByRole("alert").textContent).toMatch(says);
    expect([document.querySelector("input"), document.body.textContent?.includes("Hurry")]).toEqual([null, false]);
    view.unmount();
    const list = await openKeys(stub, "computers");
    expect(screen.getByRole("listitem").textContent).toContain("Allowed · Its words changed");
    list.unmount();
    await openKeys(stub, machine);
    await press("Compare");
    await press("They match");
    expect(screen.queryByRole("alert")).toBeNull();
    expect(stub.rows).toContain(row);
  });
});

describe("computers", () => {
  it("has a new one first, whose words are shown at once and allow it", async () => {
    localStorage.clear();
    stub.helpers.length = 0;
    stub.computer({ machine: "m_old", name: "Desk" });
    stub.computer({ state: "new" });
    const list = await openKeys(stub, "computers");
    expect(screen.getAllByRole("listitem").map((li) => li.textContent)).toEqual([
      "“Studio”New · Waiting for you",
      expect.stringMatching(/^“Desk”Allowed/),
    ]);
    list.unmount();
    await openKeys(stub, machine);
    expect(words()).toEqual(WORDS);
    await press("They match, allow");
    expect(stub.sent.map((s) => [s.path.split("/").at(-1), s.body])).toEqual([
      ["approve", { helper: stub.helpers[1]!.helper_id, round: 1 }],
    ]);
    expect(card()).toContain("Allowed computer");
  });

  it("is blocked, allowed again without the words, and removed only after a question", async () => {
    await openKeys(stub, machine);
    await press("Block");
    expect(await isKept()).toBe(true);
    await press("Allow again");
    expect(card()).toContain("Its agents can ask you for keys.");
    await press("Remove");
    expect([card()?.includes("Remove this computer?"), stub.sent.length]).toEqual([true, 2]);
    await press("Keep");
    await press("Remove");
    await press("Remove");
    expect([stub.sent.at(-1)?.method, await isKept(), location.pathname]).toEqual(["DELETE", false, "/settings/agent-keys/computers"]);
  });

  it("says how to pair the first one", async () => {
    stub.helpers.length = 0;
    await openKeys(stub, "computers");
    expect(document.querySelector("code")?.textContent).toBe("cadenza key pair");
  });

  it("still says that a removed one used a key, when the server keeps only the count", async () => {
    const row = spent({}, { removed: true, request: "", sig: "", confirmed: 1 });
    await openKeys(stub, row.id);
    expect(card()).toContain("Used once");
    expect(card()).toContain("A program may have kept it.");
  });

  it("leaves of a removed one only its name, the time and the result", async () => {
    const row = spent({ why: "Hurry" }, { removed: true, result: "ended" });
    stub.run(row);
    await openKeys(stub, row.id);
    expect(headline().textContent).toBe("“Studio”");
    expect(card()).toContain("“Studio” was removed after this. Only the time and result stay.");
    expect(document.body.textContent).not.toMatch(/Hurry|TOKEN|Claude Code/);
    expect([byName("Compare"), byName(/Stop/), await isKept()]).toEqual([null, null, false]);
  });
});

it("lists requests, those that wait first, and an older one of another kind only by its computer", async () => {
  spent({ name: "OLD_KEY" });
  const old = spent();
  old.request = old.request.replace('"v":3', '"v":2');
  stub.ask({ name: "NEW_KEY" });
  await openKeys(stub, "requests");
  const rows = screen.getAllByRole("listitem").map((li) => li.textContent);
  expect(rows).toHaveLength(3);
  expect(rows[0]).toMatch(/^NEW_KEY.*Waiting for you$/);
  expect(rows.filter((r) => r.startsWith("“Studio”"))).toHaveLength(1);
});

describe("the library", () => {
  const show = async (features = ["agent-keys-v3"]) => {
    const { services, asked } = servicesFor(stub);
    heardFeatures(services.client, features);
    const view = renderWith(<LibraryKeys />, services);
    await vi.dynamicImportSettled();
    await settle();
    return { asked, view };
  };

  it("has a group with Stop while a key is in use, and nothing otherwise", async () => {
    stub.ask();
    const empty = await show();
    expect([empty.view.container.innerHTML, empty.asked.length > 0]).toEqual(["", true]);
    empty.view.unmount();
    const row = live();
    await show();
    const group = screen.getByRole("region", { name: "Keys in use" });
    expect(within(group).getAllByRole("listitem")).toHaveLength(1);
    fireEvent.click(within(group).getByRole("button", { name: "Stop uses of TOKEN" }));
    await settle();
    expect(stub.sent.map((s) => s.path)).toEqual([`/api/v1/key-requests/${row.id}/stop`]);
    expect(screen.queryByRole("listitem")).toBeNull();
  });

  describe("keeps the rows below where they are", () => {
    const high = (height: number) => vi.spyOn(HTMLElement.prototype, "offsetHeight", "get").mockReturnValue(height);
    const kept = (view: { container: Element }) => (view.container.firstElementChild as HTMLElement | null)?.style;

    it("with the room the group had last time, before anything was asked", async () => {
      live();
      high(180);
      (await show()).view.unmount();
      const { container } = render(<KeysRoom />);
      expect([(container.firstElementChild as HTMLElement).style.height, container.textContent]).toEqual(["180px", ""]);
      const { view } = await show();
      expect(kept(view)?.minHeight).toBe("180px");
    });

    it("while the server didn't say yet whether it offers keys", async () => {
      localStorage.setItem("cadenza.keys-room", "180");
      const { services } = servicesFor(stub);
      vi.spyOn(services.client, "call").mockReturnValue(new Promise(() => undefined));
      const view = renderWith(<LibraryKeys />, services);
      expect(kept(view)?.height).toBe("180px");
      await settle();
      expect(kept(view)?.height).toBe("180px");
    });

    it("when the last key is over: the room stays until the library is left", async () => {
      const row = live();
      high(180);
      const { view } = await show();
      fireEvent.click(screen.getByRole("button", { name: "Stop uses of TOKEN" }));
      await settle();
      expect([row.state, kept(view)?.minHeight]).toEqual(["closed", "180px"]);
      expect(screen.getByRole("region").textContent).toContain("No key is in use.");
      view.unmount();
      expect((await show()).view.container.innerHTML).toBe("");
    });

    it("while the list can't be read, but not where keys are switched off", async () => {
      localStorage.setItem("cadenza.keys-room", "180");
      const { services } = servicesFor(stub);
      vi.spyOn(stub, "answer").mockReturnValue({ status: 503, body: { error: { kind: "unavailable", message: "Busy." } } });
      const view = renderWith(<LibraryKeys />, services);
      await vi.dynamicImportSettled();
      await settle();
      expect(kept(view)?.height).toBe("180px");
      act(() => heardFeatures(services.client, ["share"]));
      expect([view.container.innerHTML, localStorage.getItem("cadenza.keys-room")]).toEqual(["", null]);
    });
  });

  it("shows nothing and asks nothing where keys are switched off", async () => {
    live();
    const { asked, view } = await show(["share"]);
    expect([asked, view.container.innerHTML]).toEqual([[], ""]);
  });
});

it.each([
  "chrome-extension://abc/inpage.js",
  "https://static.cloudflareinsights.com/beacon.min.js",
  "https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit",
])("a tag added on every dedicated page doesn't start it again: %s", async (src) => {
  const again = vi.spyOn(location, "reload").mockImplementation(() => undefined);
  const tag = Object.assign(document.createElement("script"), { type: "text/plain", src });
  document.head.append(tag);
  try {
    await openKeys(stub, stub.ask().id);
    expect([again.mock.calls.length, document.querySelector("input") !== null]).toEqual([0, true]);
  } finally {
    tag.remove();
  }
});
