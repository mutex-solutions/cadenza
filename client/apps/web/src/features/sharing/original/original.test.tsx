import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ArtifactSharing, FirstShare } from "@cadenza/app-transport/api";
import { shareTabPref } from "../../../app/prefs.ts";
import { makeServices, renderWith, type Routes } from "../../../app/test/helpers.tsx";
import { sent } from "../fixtures.ts";
import { ShareDialog } from "../ShareDialog.tsx";
import { CLEAN, fakeSharing, link, person } from "./test/fakeSharing.ts";

const clipboard = vi.fn(async (_: string): Promise<void> => undefined);
const LINKS = "/api/v1/artifacts/t_1/links";

function open(start: Partial<ArtifactSharing> = {}, { first = CLEAN as FirstShare, routes = {} as Routes, kind = "canvas" } = {}) {
  const server = fakeSharing(start, first);
  const made = makeServices({ ...server.routes, ...routes });
  const onClose = vi.fn();
  const onDialog = vi.fn();
  renderWith(
    <ShareDialog id="t_1" title="Offer" kind={kind} agents="Only you" onDialog={onDialog} link="http://c.test/a/t_1" onClose={onClose} />,
    made.services,
  );
  return { ...made, ...server, onClose, onDialog };
}

const button = (name: string | RegExp) => screen.findByRole("button", { name });
/** Presses it once it can be pressed: while an answer is on its way, a press does nothing. */
const press = async (name: string | RegExp) => {
  await waitFor(async () => expect(((await button(name)) as HTMLButtonElement).disabled).toBe(false));
  fireEvent.click(await button(name));
};
const inDialog = (name: string) => within(screen.getByRole("dialog", { name }));
const toWho = () => press(/^Who can see it/);
const toLinks = async () => {
  await toWho();
  await press(/^Links/);
};

beforeEach(() => {
  clipboard.mockReset();
  Object.defineProperty(navigator, "clipboard", { configurable: true, value: { writeText: clipboard } });
});
afterEach(() => shareTabPref.set(""));

describe("the tab Share", () => {
  it("is the first of three and starts open, and the last used one is kept", async () => {
    open();
    const tabs = await screen.findAllByRole("radio");
    expect(tabs.map((r) => [r.textContent, r.getAttribute("aria-checked")])).toEqual([
      ["Share", "true"],
      ["Send a copy", "false"],
      ["Publish", "false"],
    ]);
    fireEvent.click(tabs[1]!);
    expect(shareTabPref.get()).toBe("copy");
  });

  it.each(["share", "copy"] as const)("says before sending that a new person needs an account first: %s", async (tab) => {
    shareTabPref.set(tab);
    const version = { version: "1", api: "1", mode: "public", signup: "invite", features: ["several-links", "give", "share"] };
    open({}, { routes: { "GET /api/v1/version": () => ({ body: version }) } });
    const field = await screen.findByRole("combobox");
    fireEvent.change(field, { target: { value: "@mai" } });
    expect(screen.queryByText(/^New people need an account here first/)).toBeNull();
    fireEvent.change(field, { target: { value: "lan@acme.dev" } });
    const said = await screen.findByText(/^New people need an account here first/);
    // Quiet, as the other hints there: it stands in the way of nothing.
    expect(said.tagName).toBe("SMALL");
  });

  it("is not there on a server that doesn't name it, which is never asked who can see it", async () => {
    shareTabPref.set("share");
    const { f } = open(
      {},
      {
        routes: {
          "GET /api/v1/version": () => ({ body: { version: "1", api: "1", mode: "public", features: ["several-links", "give"] } }),
        },
      },
    );
    expect((await screen.findAllByRole("radio")).map((r) => r.textContent)).toEqual(["Send a copy", "Publish"]);
    expect(f.of("GET", "/api/v1/artifacts/t_1/sharing")).toEqual([]);
  });

  it("says on a server at home that nobody else can come, and starts on Send a copy", async () => {
    open(
      {},
      {
        routes: {
          "GET /api/v1/version": () => ({ body: { version: "1", api: "1", mode: "local", features: ["several-links", "share"] } }),
        },
      },
    );
    fireEvent.click(await screen.findByRole("radio", { name: "Share", checked: false }));
    expect(await screen.findByText(/^Home is for one person: you\./)).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Copy link" })).toBeNull();
  });

  it("says before the first share how much they see and that no password was found, and lets you look first", async () => {
    const { onClose } = open();
    expect(await screen.findByText(/all 3 versions and 2 comments, your answers to agents, and later changes/)).toBeTruthy();
    expect(screen.getByText("No passwords or keys found.")).toBeTruthy();
    await press("Review it first");
    expect(onClose).toHaveBeenCalled();
  });

  it("names the version a key was found in, and still lets you share", async () => {
    open({}, { first: { ...CLEAN, check: { state: "found", version: 2, number: 2, kind: "api-key", where: "text" } } });
    expect(await screen.findByText(/^Version 2 seems to contain an API key, and there may be more\./)).toBeTruthy();
    expect(((await button("Copy link")) as HTMLButtonElement).disabled).toBe(false);
  });

  it("asks for no check once somebody is in", async () => {
    const { f } = open({ people: [person("mai", "Mai")] });
    await button(/^Who can see it/);
    expect(f.of("GET", "/api/v1/artifacts/t_1/first-share")).toEqual([]);
  });

  it("gives it with the role that was chosen, and shows who has it", async () => {
    const { f } = open();
    await press("Change what they can do and more");
    fireEvent.click(inDialog("Access").getByRole("radio", { name: "Can edit" }));
    fireEvent.click(inDialog("Access").getByRole("button", { name: "Done" }));
    expect(screen.getByText("Can edit")).toBeTruthy();
    await press("Add @mai");
    await press("Send");
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t_1/people")[0]?.body).toMatchObject({ to: "@mai", role: "edit" }));
    expect(await screen.findByText("Sent to @mai")).toBeTruthy();
    expect(await screen.findByText("1 invited")).toBeTruthy();
  });

  it("takes only one when it is for one person", async () => {
    open();
    await press("Change what they can do and more");
    fireEvent.click(screen.getByRole("switch", { name: "Only for one person" }));
    fireEvent.click(inDialog("Access").getByRole("button", { name: "Done" }));
    const field = screen.getByRole("combobox");
    for (const to of ["@mai", "@hoa"]) {
      fireEvent.change(field, { target: { value: to } });
      fireEvent.keyDown(field, { key: "Enter" });
    }
    expect(await screen.findByText(/^This is for one person\. Remove one/)).toBeTruthy();
    expect(field.getAttribute("aria-invalid")).toBe("true");
    await press("Remove @hoa");
    expect(field.getAttribute("aria-invalid")).toBeNull();
    fireEvent.change(field, { target: { value: "@hoa" } });
    fireEvent.keyDown(field, { key: "Enter" });
    expect(((await button("Send to 2")) as HTMLButtonElement).disabled).toBe(true);
  });

  it("copies one link however often it is pressed, also when it is for one person", async () => {
    const { f } = open();
    await press("Change what they can do and more");
    fireEvent.click(screen.getByRole("switch", { name: "Only for one person" }));
    fireEvent.click(inDialog("Access").getByRole("button", { name: "Done" }));
    await press("Copy link");
    await press("Copied");
    await waitFor(() => expect(clipboard).toHaveBeenCalledTimes(2));
    expect(new Set(clipboard.mock.calls.map(([a]) => a))).toEqual(new Set(["https://c.test/l/sl_1"]));
    expect(f.of("POST", LINKS)).toHaveLength(1);
    expect(f.of("POST", LINKS)[0]?.body).toMatchObject({ role: "view", one_person: true });
  });

  it("makes one link when the first answer got lost", async () => {
    const { lose, now } = open();
    lose.create = 1;
    await press("Copy link");
    await screen.findByRole("alert");
    await press("Copy link");
    await button("Copied");
    expect(now.links).toHaveLength(1);
  });
});

describe("Who can see it", () => {
  const customer = link("sl_c", { name: "Customer" });
  const binh = link("sl_b", { name: "Binh", one_person: true, role: "edit", state: "used" });
  const people = () => [
    person("mai", "Mai", { role: "edit" }),
    person("khoa", "Khoa", { role: "edit", came_by: "link", link_id: "sl_b" }),
    person("hoa", "Hoa", { came_by: "link", link_id: "sl_c" }),
    { to: "thu@example.com", role: "view", state: "invited", came_by: "email", link_id: "sl_m", at: Date.now() },
  ];
  const start = () => ({ people: people(), links: [{ ...customer }, { ...binh }] });

  it("lists you, everybody with the way they came, and a row for each other way it is out", async () => {
    const { onDialog } = open({ ...start(), copies: [sent({ name: "Lan" })] });
    await toWho();
    const rows = inDialog("Who can see it").getAllByRole("listitem");
    expect(rows.map((r) => r.textContent?.replaceAll("\u00a0", " "))).toEqual([
      "You@longOwner",
      expect.stringMatching(/^Mai@mai · invited by you · today.*Can edit$/),
      expect.stringMatching(/^Khoa@khoa · joined via “Binh” · today.*Can edit$/),
      expect.stringMatching(/^Hoa@hoa · joined via “Customer” · today.*Can view$/),
      expect.stringMatching(/^thu@example\.comInvited.*Can view$/),
    ]);
    expect((await button(/^Links/)).textContent?.replaceAll("\u00a0", " ")).toContain("1 active · 1 inactive");
    await press(/^Public pages/);
    await press("Back");
    await press(/^Agent access/);
    expect(onDialog).toHaveBeenLastCalledWith("who");
    await press(/^Trace/);
    expect(onDialog).toHaveBeenLastCalledWith("trace");
  });

  it("changes what somebody may do on their page", async () => {
    const { f } = open(start());
    await toWho();
    await press(/^Hoa/);
    fireEvent.click(inDialog("Hoa").getByRole("radio", { name: "Can edit" }));
    expect(screen.getByText(/Your public pages and sent copies stop updating/)).toBeTruthy();
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t_1/people/o_hoa")[0]?.body).toEqual({ role: "edit" }));
    await press("Back");
    await waitFor(async () => expect((await button(/^Hoa/)).textContent).toContain("Can edit"));
  });

  it("shows the old role again when the change was refused, also when who can see it can't be read again", async () => {
    const broken = { status: 500, body: { error: { kind: "internal", message: "Broken." } } };
    let reads = 0;
    const { routes } = fakeSharing(start());
    open(start(), {
      routes: {
        "POST /api/v1/artifacts/t_1/people/o_hoa": () => broken,
        "GET /api/v1/artifacts/t_1/sharing": (call) => (reads++ ? broken : routes["GET /api/v1/artifacts/t_1/sharing"]!(call)),
      },
    });
    await toWho();
    await press(/^Hoa/);
    fireEvent.click(screen.getByRole("radio", { name: "Can edit" }));
    // The refusal, and that who can see it is not fresh, with a way to read it again.
    await waitFor(() => expect(screen.getAllByRole("alert").map((a) => a.textContent)).toEqual(["Broken.", "Broken.Try again"]));
    expect(screen.getByRole("radio", { name: "Can view" }).getAttribute("aria-checked")).toBe("true");
  });

  it("removes who took a link for one person and frees the link in the same step", async () => {
    const { f, services } = open(start());
    await toWho();
    await press(/^Khoa/);
    await press(/^Remove/);
    const ask = inDialog("Remove Khoa?");
    expect(ask.getByText("They may have kept what they saw.")).toBeTruthy();
    expect(ask.getByRole("switch", { name: "Also reset “Binh”" }).getAttribute("aria-checked")).toBe("true");
    fireEvent.click(ask.getByRole("button", { name: "Remove" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t_1/people/o_khoa")[0]?.body).toEqual({ removed: true, renew_link: true }));
    await screen.findByRole("dialog", { name: "Who can see it" });
    await waitFor(() => expect(screen.queryByRole("button", { name: /^Khoa/ })).toBeNull());
    // The new address is copied, and it says so.
    expect(clipboard.mock.calls).toEqual([["https://c.test/l/sl_b-new"]]);
    expect(services.toaster.getState()?.text).toBe("Removed Khoa. New link copied");
  });

  it("shows the new address of a link when the browser doesn't copy it", async () => {
    clipboard.mockRejectedValue(new Error("blocked"));
    const { services } = open(start());
    await toWho();
    await press(/^Khoa/);
    await press(/^Remove/);
    fireEvent.click(inDialog("Remove Khoa?").getByRole("button", { name: "Remove" }));
    const address = async () => ((await screen.findByRole("textbox", { name: "Link" })) as HTMLInputElement).value;
    await waitFor(async () => expect(await address()).toBe("https://c.test/l/sl_b-new"));
    expect(inDialog("Binh")).toBeTruthy();
    expect(services.toaster.getState()?.text).toBe("Removed Khoa");
  });

  it("leaves a link for several people as it is unless it is chosen", async () => {
    const { f, services } = open(start());
    await toWho();
    await press(/^Hoa/);
    await press(/^Remove/);
    fireEvent.click(inDialog("Remove Hoa?").getByRole("button", { name: "Remove" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t_1/people/o_hoa")[0]?.body).toEqual({ removed: true }));
    await waitFor(() => expect(services.toaster.getState()?.text).toBe("Removed Hoa"));
    expect(clipboard).not.toHaveBeenCalled();
  });

  it("takes an invitation by email back", async () => {
    const { f } = open(start());
    await toWho();
    await press(/^thu@example\.com/);
    // The heading may have no room for a long address: the first row says it, once.
    expect(inDialog("Invite").getByText("thu@example.com").nextSibling?.textContent?.replaceAll("\u00a0", " ")).toMatch(/^Invited today/);
    await press("Revoke invitation");
    expect(inDialog("Revoke invitation?").getByText("thu@example.com won't be able to accept it.")).toBeTruthy();
    fireEvent.click(inDialog("Revoke invitation?").getByRole("button", { name: "Revoke" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t_1/people/sl_m")[0]?.body).toEqual({ removed: true }));
  });

  it("says once that somebody known is invited, and that no agent reads it", async () => {
    open({ people: [person("mai", "Mai", { state: "invited" })] });
    await toWho();
    expect((await button(/^Agent access/)).textContent).toBe("Agent accessNo agent access");
    await press(/^Mai/);
    expect(inDialog("Mai").getByText("Invited").nextSibling?.textContent?.replaceAll("\u00a0", " ")).toMatch(/^@mai · today/);
  });

  it("shows the people alone to somebody it is shared with", async () => {
    open(
      { role: "view", people: [{ person: { id: "", handle: "mai", name: "Mai", server: "c.test" }, role: "edit", state: "in" }] },
      {
        routes: { "GET /api/v1/artifacts/t_1/copies": () => ({ status: 404, body: { error: { kind: "not_found", message: "no" } } }) },
      },
    );
    const who = within(await screen.findByRole("dialog", { name: "Who can see it" }));
    expect(who.getAllByRole("listitem").map((r) => r.textContent)).toEqual(["Long@longOwner", "Mai@maiCan edit"]);
    expect(who.getAllByRole("button").map((b) => b.getAttribute("aria-label"))).toEqual(["Close"]);
    expect(screen.queryByRole("alert")).toBeNull();
  });
});

describe("the links", () => {
  const start = () => ({
    people: [person("hoa", "Hoa", { came_by: "link", link_id: "sl_c" })],
    links: [
      link("sl_c", { name: "Customer" }),
      link("sl_b", { name: "Binh", one_person: true, state: "used" }),
      link("sl_o", { name: "Partners", state: "off" }),
      link("sl_e", { name: "Sales", state: "open", ends_at: Date.now() - 1000 }),
    ],
  });

  it("have one line and one word of state each, and Copy on those that let people in", async () => {
    const { f } = open(start());
    await toLinks();
    expect(screen.getAllByRole("listitem").map((r) => r.textContent?.replaceAll("\u00a0", " "))).toEqual([
      expect.stringMatching(/^Customercan\sview · Hoa joined · expires\sin\s7\sdays.*Copy$/),
      expect.stringMatching(/^Binh.*Used$/),
      expect.stringMatching(/^Partners.*Off$/),
      expect.stringMatching(/^Sales.*Expired$/),
    ]);
    expect(f.of("POST", "/api/v1/share-links/sl_c/address")).toEqual([]);
    await press("Copy Customer");
    await waitFor(() => expect(clipboard).toHaveBeenCalledWith("https://c.test/l/sl_c"));
  });

  it("are made with their own choices, copied, and shown", async () => {
    const { f } = open(start());
    await toLinks();
    await press("New link");
    fireEvent.change(screen.getByRole("textbox"), { target: { value: "Lan" } });
    fireEvent.click(screen.getByRole("radio", { name: "Never" }));
    await press("Create and copy link");
    expect(await screen.findByRole("dialog", { name: "Lan" })).toBeTruthy();
    expect(f.of("POST", LINKS)[0]?.body).toMatchObject({ name: "Lan", role: "view", ends_at: 0 });
    expect(clipboard).toHaveBeenCalledWith("https://c.test/l/sl_1");
  });

  it("switch off and on, expire later, reset and delete without removing anyone", async () => {
    const { f, now } = open(start());
    await toLinks();
    await press(/^Customer/);
    const one = inDialog("Customer");
    await waitFor(() => expect((one.getByRole("textbox", { name: "Link" }) as HTMLInputElement).value).toBe("https://c.test/l/sl_c"));
    fireEvent.click(one.getByRole("switch", { name: "Allow new people to join" }));
    expect(await one.findByText("The same link works again when you turn it on.")).toBeTruthy();
    fireEvent.click(one.getByRole("switch"));
    expect(await one.findByText("Active")).toBeTruthy();

    fireEvent.click(one.getByRole("button", { name: "Change" }));
    fireEvent.click(inDialog("Access").getByRole("radio", { name: "Never" }));
    fireEvent.click(inDialog("Access").getByRole("button", { name: "Done" }));
    expect(await one.findByText(/never expires/)).toBeTruthy();
    expect(f.of("POST", "/api/v1/share-links/sl_c").at(-1)?.body).toEqual({ ends_at: 0, ends_in_days: 0 });

    expect(one.queryByText(/won't be removed/)).toBeNull();
    fireEvent.click(one.getByRole("button", { name: /^Reset link/ }));
    const ask = inDialog("Reset this link?");
    expect(ask.getByText(/Hoa won't be removed\./)).toBeTruthy();
    fireEvent.click(ask.getByRole("button", { name: "Reset link" }));
    await waitFor(() => expect((one.getByRole("textbox", { name: "Link" }) as HTMLInputElement).value).toBe("https://c.test/l/sl_c-new"));

    fireEvent.click(one.getByRole("button", { name: /^Delete link/ }));
    expect(inDialog("Delete this link?").getByText(/Hoa won't be removed\./)).toBeTruthy();
    fireEvent.click(inDialog("Delete this link?").getByRole("button", { name: "Delete link" }));
    expect(await screen.findByRole("dialog", { name: "Links" })).toBeTruthy();
    await waitFor(() => expect(screen.queryByRole("button", { name: /^Customer/ })).toBeNull());
    expect(now.people).toHaveLength(1);
  });

  it("make Copy quiet while they let nobody in", async () => {
    open(start());
    await toLinks();
    for (const [name, quiet] of [
      ["Customer", false],
      ["Binh", true],
      ["Partners", true],
    ] as const) {
      await press(new RegExp(`^${name}`));
      expect((await button("Copy")).hasAttribute("data-quiet")).toBe(quiet);
      await press("Back");
    }
  });

  it("lead to who came by them, and back", async () => {
    open(start());
    await toLinks();
    await press(/^Customer/);
    // On the link's own page nobody needs to hear which link it was.
    expect((await button(/^Hoa/)).textContent?.replaceAll("\u00a0", " ")).toMatch(/^Hoa@hoa · today/);
    await press(/^Hoa/);
    await press("Back");
    expect(screen.getByRole("dialog", { name: "Customer" })).toBeTruthy();
    await press("Back");
    await press("Back");
    await press("Back");
    expect(screen.getByRole("dialog", { name: "Offer" })).toBeTruthy();
  });

  it("offer a reset when the server can't read the old one any more", async () => {
    open(start(), {
      routes: {
        "POST /api/v1/share-links/sl_c/address": () => ({
          status: 409,
          body: { error: { kind: "conflict", message: "this server can't show this link any more; it still works" } },
        }),
      },
    });
    await toLinks();
    await press(/^Customer/);
    expect((await screen.findByRole("alert")).textContent).toMatch(/can't show this link/i);
    expect(screen.queryByRole("textbox", { name: "Link" })).toBeNull();
    expect(await button(/^Reset link/)).toBeTruthy();
  });
});
