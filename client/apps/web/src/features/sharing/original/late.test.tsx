/** Share while answers are late or lost, others change the same links, and when one person is meant. */
import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ArtifactSharing, FirstShare } from "@cadenza/app-transport/api";
import { shareTabPref } from "../../../app/prefs.ts";
import { ServicesProvider } from "../../../app/services.tsx";
import { makeServices, renderWith, type Routes } from "../../../app/test/helpers.tsx";
import { sent } from "../fixtures.ts";
import { ShareDialog } from "../ShareDialog.tsx";
import { CLEAN, fakeSharing, link, person } from "./test/fakeSharing.ts";

const clipboard = vi.fn(async (_: string) => undefined);
const LINKS = "/api/v1/artifacts/t_1/links";
const PEOPLE = "/api/v1/artifacts/t_1/people";
const SHARING = "GET /api/v1/artifacts/t_1/sharing";
const FIRST = "GET /api/v1/artifacts/t_1/first-share";
const down = { status: 503, body: { error: { kind: "unavailable", message: "Try again later." } } };
const version = (mode: string) => ({ body: { version: "1", api: "1", mode, features: ["several-links", "give", "share"] } });

function open(start: Partial<ArtifactSharing> = {}, routes: Routes = {}) {
  const server = fakeSharing(start);
  const made = makeServices({ ...server.routes, ...routes });
  const heard = vi.spyOn(made.services.sync, "onChange");
  const dialog = (agents: string) => (
    <ShareDialog id="t_1" title="Offer" kind="canvas" agents={agents} onDialog={vi.fn()} link="http://c.test/a/t_1" onClose={vi.fn()} />
  );
  const view = renderWith(dialog(""), made.services);
  /** The server says that who can see it changed, as for a change in another tab. */
  const changed = () => act(async () => heard.mock.calls.forEach(([fn]) => fn({ seq: 9, at: 1, kind: "sharing.changed", thread: "t_1" })));
  const agents = (now: string) => view.rerender(<ServicesProvider value={made.services}>{dialog(now)}</ServicesProvider>);
  return { ...made, ...server, changed, agents };
}

/** An answer that waits until it is let go. */
function held() {
  let go!: () => void;
  const until = new Promise<void>((done) => (go = done));
  return { until, go: () => act(async () => go()) };
}

const button = (name: string | RegExp) => screen.findByRole<HTMLButtonElement>("button", { name });
/** As a person does: once it can be pressed. Copy link can't be while the first look for passwords is on its way. */
const press = async (name: string | RegExp) => {
  await waitFor(async () => expect((await button(name)).disabled).toBe(false));
  fireEvent.click(await button(name));
};
const inDialog = (name: string) => within(screen.getByRole("dialog", { name }));
const CHANGE = "Change what they can do and more";
const toLinks = async () => {
  await press(/^Who can see it/);
  await press(/^Links/);
};
const add = (name: string) => {
  const field = screen.getByRole("combobox");
  fireEvent.change(field, { target: { value: name } });
  fireEvent.keyDown(field, { key: "Enter" });
};
const forOne = async () => {
  await press(CHANGE);
  fireEvent.click(screen.getByRole("switch", { name: "Only for one person" }));
  fireEvent.click(inDialog("Access").getByRole("button", { name: "Done" }));
};
const customer = () => link("sl_1", { name: "Customer" });
const address = () => screen.getByRole<HTMLInputElement>("textbox", { name: "Link" }).value;

beforeEach(() => {
  clipboard.mockClear();
  Object.defineProperty(navigator, "clipboard", { configurable: true, value: { writeText: clipboard } });
});
afterEach(() => shareTabPref.set(""));

describe("only for one person", () => {
  it("leaves no room for a second one after somebody was sent it, by name or by link, until it is chosen again", async () => {
    const { f } = open();
    await forOne();
    add("@mai");
    await press("Send");
    await screen.findByText(/invite someone else/);
    expect(screen.queryByText("Sent to @mai")).toBeNull();
    expect(screen.getByText("Invited @mai. Press Change to invite someone else.")).toBeTruthy();
    add("@hoa");
    expect((await button("Send")).disabled).toBe(true);
    expect((await button("Copy link")).disabled).toBe(true);
    expect(f.of("POST", PEOPLE)).toHaveLength(1);
    await press(CHANGE);
    fireEvent.click(inDialog("Access").getByRole("button", { name: "Done" }));
    await press("Send");
    await waitFor(() => expect(f.of("POST", PEOPLE)).toHaveLength(2));
  });

  it("copies the same link again, and sends nobody it beside the link", async () => {
    const { f } = open();
    await forOne();
    add("@mai");
    await press("Copy link");
    await button("Copied");
    expect((await button("Send")).disabled).toBe(true);
    await press("Copied");
    await waitFor(() => expect(clipboard).toHaveBeenCalledTimes(2));
    expect(f.of("POST", LINKS)).toHaveLength(1);
  });

  it("makes no second link once the first was used", async () => {
    const { f, now, changed } = open();
    await forOne();
    await press("Copy link");
    await button("Copied");
    now.links[0]!.state = "used";
    await changed();
    await waitFor(async () => expect((await button("Copied")).disabled).toBe(true));
    expect(f.of("POST", LINKS)).toHaveLength(1);
  });

  it("asks only the same person again when the answer got lost", async () => {
    open({}, { [`POST ${PEOPLE}`]: () => down });
    await forOne();
    add("@mai");
    await press("Send");
    await waitFor(async () => expect((await button("Copy link")).disabled).toBe(true));
    expect((await button("Send")).disabled).toBe(false);
    fireEvent.click(screen.getByRole("button", { name: "Remove @mai" }));
    add("@hoa");
    expect((await button("Send")).disabled).toBe(true);
  });

  it("sends nobody it while a link whose answer got lost may be there", async () => {
    const { lose, now } = open();
    lose.create = 1;
    await forOne();
    add("@mai");
    await press("Copy link");
    await screen.findByRole("alert");
    expect((await button("Send")).disabled).toBe(true);
    await press("Copy link");
    await button("Copied");
    expect(now.links).toHaveLength(1);
  });
});

describe("before the first share", () => {
  const found: FirstShare = { ...CLEAN, check: { state: "found", version: 2, number: 2, kind: "api-key", where: "text" } };

  it("nothing goes out until it says whether a password was found", async () => {
    const answer = held();
    open({}, { [FIRST]: async () => (await answer.until, { body: found }) });
    await button("Copy link");
    add("@mai");
    expect((await button("Copy link")).disabled).toBe(true);
    expect((await button("Send")).disabled).toBe(true);
    await answer.go();
    expect(await screen.findByText(/^Version 2 seems to contain an API key/)).toBeTruthy();
    expect((await button("Copy link")).disabled).toBe(false);
    expect((await button("Send")).disabled).toBe(false);
  });

  it("a check that failed says so and holds nobody up", async () => {
    open({}, { [FIRST]: () => down });
    expect(await screen.findByText("Couldn't check every version for passwords and keys.")).toBeTruthy();
    expect((await button("Copy link")).disabled).toBe(false);
  });

  it("New link says it too, where only a public page is out", async () => {
    open(
      {},
      { [FIRST]: () => ({ body: found }), "GET /api/v1/artifacts/t_1/copies": () => ({ body: { copies: [sent({ name: "Page" })] } }) },
    );
    expect((await button(/^Who can see it/)).textContent).toContain("1 public page");
    await toLinks();
    await press("New link");
    expect(await screen.findByText(/^Version 2 seems to contain an API key/)).toBeTruthy();
  });
});

describe("the way to who can see it", () => {
  it("is there with sent copies alone", async () => {
    const copy = sent({ audience: "person", to: "@bao", link: "" });
    open({}, { "GET /api/v1/artifacts/t_1/copies": () => ({ body: { copies: [copy] } }) });
    expect((await button(/^Who can see it/)).textContent).toContain("1 copy sent");
  });

  it("shows which agents read it as soon as that is known, and as it changes", async () => {
    const { agents } = open({ people: [person("mai", "Mai")] });
    await press(/^Who can see it/);
    expect(screen.queryByRole("button", { name: /^Agent access/ })).toBeNull();
    agents("Every agent");
    expect((await button(/^Agent access/)).textContent).toContain("Every agent");
    agents("Only Codex");
    expect((await button(/^Agent access/)).textContent).toContain("Only Codex");
  });
});

describe("the links, while they change", () => {
  const renewElsewhere = (services: ReturnType<typeof open>["services"]) =>
    services.client.call("share-link-renew", { params: { id: "sl_1" }, body: { address: "https://c.test/l/sl_1" } });

  it("what they may do can't change while a link with the old choice is made", async () => {
    const answer = held();
    const made = link("sl_1", { role: "edit" });
    open({}, { [`POST ${LINKS}`]: async () => (await answer.until, { body: { ...made, address: "https://c.test/l/edit" } }) });
    await press(CHANGE);
    fireEvent.click(inDialog("Access").getByRole("radio", { name: "Can edit" }));
    fireEvent.click(inDialog("Access").getByRole("button", { name: "Done" }));
    await press("Copy link");
    expect((await button(CHANGE)).disabled).toBe(true);
    await answer.go();
    await button("Copied");
    expect((await button(CHANGE)).disabled).toBe(false);
  });

  it("a late switch reply does not undo a newer change from another tab", async () => {
    const answer = held();
    const off = { ...customer(), state: "off" };
    const { now, changed } = open(
      { links: [customer()] },
      {
        "POST /api/v1/share-links/sl_1": async () => {
          now.links = [off];
          await answer.until;
          return { body: off };
        },
      },
    );
    await toLinks();
    await press(/^Customer/);
    const toggle = () => screen.getByRole<HTMLButtonElement>("switch", { name: "Allow new people to join" });
    fireEvent.click(toggle());
    await waitFor(() => expect(now.links[0]).toBe(off));
    await changed();
    await screen.findByText("The same link works again when you turn it on.");
    now.links = [customer()];
    await changed();
    await screen.findByText("Active");
    await answer.go();
    await waitFor(() => expect(toggle().disabled).toBe(false));
    expect(toggle().getAttribute("aria-checked")).toBe("true");
  });

  it("stops offering the old link for manual copying after the link is deleted elsewhere", async () => {
    clipboard.mockRejectedValueOnce(new Error("No clipboard"));
    const { now, changed } = open();
    await press("Copy link");
    await waitFor(() => expect(address()).toBe("https://c.test/l/sl_1"));
    await button(/^Who can see it/);
    now.links = [];
    await changed();
    await waitFor(() => expect(screen.queryByRole("button", { name: /^Who can see it/ })).toBeNull());
    expect(screen.queryByRole("textbox", { name: "Link" })).toBeNull();
  });

  it("finishing New link after Back does not replace a later copy or reopen its details", async () => {
    const answer = held();
    const made = link("sl_2", { name: "Later", address: "https://c.test/l/sl_2" });
    const { f } = open({ links: [customer()] }, { [`POST ${LINKS}`]: async () => (await answer.until, { body: made }) });
    await toLinks();
    await press("New link");
    fireEvent.change(screen.getByRole("textbox"), { target: { value: "Later" } });
    await press("Create and copy link");
    await waitFor(() => expect(f.of("POST", LINKS)).toHaveLength(1));
    await press("Back");
    await press("Copy Customer");
    await waitFor(() => expect(clipboard).toHaveBeenCalledWith("https://c.test/l/sl_1"));
    await answer.go();
    expect.soft(clipboard).toHaveBeenLastCalledWith("https://c.test/l/sl_1");
    expect(screen.queryByRole("dialog", { name: "Links" })).not.toBeNull();
    await button(/^Later/);
  });

  it("keeps the newer copy when two link rows answer out of order", async () => {
    const answer = held();
    open(
      { links: [customer(), link("sl_2", { name: "Team" })] },
      { "POST /api/v1/share-links/sl_1/address": async () => (await answer.until, { body: { ...customer(), address: "older" } }) },
    );
    await toLinks();
    await press("Copy Customer");
    await press("Copy Team");
    await waitFor(() => expect(clipboard).toHaveBeenCalledWith("https://c.test/l/sl_2"));
    await answer.go();
    expect(clipboard).toHaveBeenCalledTimes(1);
  });

  it.each(["list", "details"])("does not copy after leaving the link %s", async (place) => {
    const answer = held();
    let reads = 0;
    const { f } = open(
      { links: [customer()] },
      {
        "POST /api/v1/share-links/sl_1/address": async () => {
          if (++reads === (place === "list" ? 1 : 2)) await answer.until;
          return { body: { ...customer(), address: "https://c.test/l/sl_1" } };
        },
      },
    );
    await toLinks();
    if (place === "details") {
      await press(/^Customer/);
      await waitFor(() => expect(address()).toBe("https://c.test/l/sl_1"));
    }
    await press(place === "list" ? "Copy Customer" : "Copy");
    await waitFor(() => expect(f.of("POST", "/api/v1/share-links/sl_1/address")).toHaveLength(place === "list" ? 1 : 2));
    await press("Back");
    await answer.go();
    expect(clipboard).not.toHaveBeenCalled();
  });

  it("keeps a one-person link without copying after leaving the Share tab", async () => {
    const answer = held();
    const made = link("sl_1", { one_person: true, address: "https://c.test/l/sl_1" });
    const { f } = open(
      {},
      {
        [`POST ${LINKS}`]: async () => (await answer.until, { body: made }),
        "POST /api/v1/share-links/sl_1/address": () => ({ body: made }),
      },
    );
    await forOne();
    await press("Copy link");
    await waitFor(() => expect(f.of("POST", LINKS)).toHaveLength(1));
    fireEvent.click(screen.getByRole("radio", { name: "Send a copy" }));
    await answer.go();
    expect(clipboard).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("radio", { name: "Share" }));
    expect(screen.queryByRole("textbox", { name: "Link" })).toBeNull();
    await press("Copy link");
    await button("Copied");
    expect(f.of("POST", LINKS)).toHaveLength(1);
  });

  it("Copied copies the current link", async () => {
    const { services } = open();
    await press("Copy link");
    await button("Copied");
    await renewElsewhere(services);
    await press("Copied");
    await waitFor(() => expect(clipboard).toHaveBeenLastCalledWith("https://c.test/l/sl_1-new"));
  });

  it("shows the new link after a reset elsewhere", async () => {
    const { services, changed } = open({ links: [customer()] });
    await toLinks();
    await press(/^Customer/);
    await waitFor(() => expect(address()).toBe("https://c.test/l/sl_1"));
    await renewElsewhere(services);
    await changed();
    await waitFor(() => expect(address()).toBe("https://c.test/l/sl_1-new"));
    await press("Copy");
    await waitFor(() => expect(clipboard).toHaveBeenLastCalledWith("https://c.test/l/sl_1-new"));
  });

  it("a link that could not be read is asked for again", async () => {
    let asked = 0;
    open(
      { links: [customer()] },
      { "POST /api/v1/share-links/sl_1/address": () => (asked++ ? { body: { ...customer(), address: "https://c.test/l/sl_1" } } : down) },
    );
    await toLinks();
    await press(/^Customer/);
    await press("Try again");
    await waitFor(() => expect(address()).toBe("https://c.test/l/sl_1"));
  });

  it("a link still loading can't be copied", async () => {
    const answer = held();
    open(
      { links: [customer()] },
      {
        "POST /api/v1/share-links/sl_1/address": async () => (
          await answer.until,
          { body: { ...customer(), address: "https://c.test/l/sl_1" } }
        ),
      },
    );
    await toLinks();
    await press(/^Customer/);
    fireEvent.click(await button("Copy"));
    expect(clipboard).not.toHaveBeenCalled();
    await answer.go();
    await press("Copy");
    await waitFor(() => expect(clipboard).toHaveBeenCalledWith("https://c.test/l/sl_1"));
  });

  it("one whose end comes leaves Active by itself", async () => {
    vi.useFakeTimers({ toFake: ["Date", "setTimeout", "clearTimeout"] });
    try {
      open({ links: [{ ...customer(), ends_at: Date.now() + 10_000 }] });
      await act(() => vi.advanceTimersByTimeAsync(1));
      fireEvent.click(screen.getByRole("button", { name: /^Who can see it/ }));
      fireEvent.click(screen.getByRole("button", { name: /^Links/ }));
      expect(screen.getByRole("button", { name: "Copy Customer" })).toBeTruthy();
      await act(() => vi.advanceTimersByTimeAsync(10_010));
      expect(screen.getByText("Expired")).toBeTruthy();
      expect(screen.queryByRole("button", { name: "Copy Customer" })).toBeNull();
    } finally {
      vi.useRealTimers();
    }
  });
});

describe("when who can see it can't be read", () => {
  it("Share is there, says so and tries again", async () => {
    let broken = true;
    const { routes } = fakeSharing();
    open({}, { [SHARING]: (call) => (broken ? down : routes[SHARING]!(call)) });
    expect((await screen.findByRole("alert")).textContent).toContain("Try again later.");
    expect(screen.getByRole("radio", { name: "Share" }).getAttribute("aria-checked")).toBe("true");
    broken = false;
    await press("Try again");
    expect(await button("Copy link")).toBeTruthy();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("a server that can't be asked whether it shares is asked again, not taken for an older one", async () => {
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
    try {
      let asked = 0;
      const { f } = open({}, { "GET /api/v1/version": () => (++asked === 1 ? down : version("public")) });
      await act(() => vi.advanceTimersByTimeAsync(1));
      expect(asked).toBe(1);
      expect(screen.getByRole("alert").textContent).toContain("Try again later.");
      await act(() => vi.advanceTimersByTimeAsync(2000));
      expect(asked).toBe(2);
      expect(screen.getByRole("radio", { name: "Share" })).toBeTruthy();
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: "Try again" }));
      });
      expect(screen.getByRole("button", { name: "Copy link" })).toBeTruthy();
      expect(f.of("GET", "/api/v1/artifacts/t_1/sharing")).toHaveLength(1);
    } finally {
      vi.useRealTimers();
    }
  });

  it("without an answer it is said once, also after a press that failed, and gone when it is back", async () => {
    let broken = false;
    const { routes } = fakeSharing();
    const COPIES = "GET /api/v1/artifacts/t_1/copies";
    const maybe = (name: string): Routes => ({ [name]: (call) => (broken ? down : routes[name]!(call)) });
    const { changed } = open({}, { ...maybe(SHARING), ...maybe(COPIES), ...maybe(`POST ${LINKS}`) });
    await waitFor(async () => expect((await button("Copy link")).disabled).toBe(false));
    broken = true;
    await press("Copy link");
    await screen.findByRole("alert");
    await changed();
    expect((await button("Try again")).closest("[role=alert]")).toBeTruthy();
    expect(screen.getAllByRole("alert")).toHaveLength(1);
    broken = false;
    await press("Try again");
    await waitFor(() => expect(screen.queryByRole("alert")).toBeNull());
  });

  /** Who can see it is read once, and never again. */
  const readOnce = (start: Partial<ArtifactSharing>): Routes => {
    let reads = 0;
    const { routes } = fakeSharing(start);
    return { [SHARING]: (call) => (reads++ ? down : routes[SHARING]!(call)) };
  };

  it("a deleted link is gone all the same, and the list says it is not fresh", async () => {
    const start = { links: [customer(), link("sl_2", { name: "Partners" })] };
    open(start, readOnce(start));
    await toLinks();
    await press(/^Customer/);
    await press(/^Delete link/);
    fireEvent.click(inDialog("Delete this link?").getByRole("button", { name: "Delete link" }));
    await screen.findByRole("dialog", { name: "Links" });
    expect((await screen.findByRole("alert")).textContent).toContain("Try again later.");
    expect(screen.queryByRole("button", { name: /^Customer/ })).toBeNull();
    expect(await button(/^Partners/)).toBeTruthy();
  });

  it("somebody removed is gone, and a new role stays", async () => {
    const start = { people: [person("mai", "Mai"), person("hoa", "Hoa")] };
    open(start, readOnce(start));
    await press(/^Who can see it/);
    await press(/^Mai/);
    fireEvent.click(screen.getByRole("radio", { name: "Can edit" }));
    await screen.findByRole("alert");
    await press("Back");
    expect((await button(/^Mai/)).textContent).toContain("Can edit");
    await press(/^Hoa/);
    await press(/^Remove/);
    fireEvent.click(inDialog("Remove Hoa?").getByRole("button", { name: "Remove" }));
    await screen.findByRole("dialog", { name: "Who can see it" });
    expect(screen.queryByRole("button", { name: /^Hoa/ })).toBeNull();
  });
});

it("a server at home starts on Send a copy, also when Share was the last tab, and Share can still be opened", async () => {
  shareTabPref.set("share");
  open({}, { "GET /api/v1/version": () => version("local") });
  expect((await screen.findByRole("radio", { name: "Send a copy" })).getAttribute("aria-checked")).toBe("true");
  fireEvent.click(screen.getByRole("radio", { name: "Share" }));
  expect(await screen.findByText(/^Home is for one person: you\./)).toBeTruthy();
});

it("checks again when the last link closes while Share is open", async () => {
  const { now, changed } = open({ links: [customer()] });
  await button("Copy link");
  now.links[0]!.state = "off";
  await changed();
  expect(await screen.findByText(/No passwords or keys found/)).toBeTruthy();
});

it("keeps the one person limit across tabs after a lost reply", async () => {
  const { lose, now } = open();
  lose.create = 1;
  await forOne();
  await press("Copy link");
  await screen.findByRole("alert");
  fireEvent.click(screen.getByRole("radio", { name: "Publish" }));
  fireEvent.click(screen.getByRole("radio", { name: "Share" }));
  await press(CHANGE);
  const one = screen.getByRole("switch", { name: "Only for one person" });
  if (one.getAttribute("aria-checked") !== "true") fireEvent.click(one);
  fireEvent.click(inDialog("Access").getByRole("button", { name: "Done" }));
  await press("Copy link");
  await button("Copied");
  expect(now.links).toHaveLength(1);
});

it("keeps a pending one-person send across tabs", async () => {
  const answer = held();
  const { f } = open({}, { [`POST ${PEOPLE}`]: async () => (await answer.until, down) });
  await forOne();
  add("@mai");
  await press("Send");
  await waitFor(() => expect(f.of("POST", PEOPLE)).toHaveLength(1));
  fireEvent.click(screen.getByRole("radio", { name: "Publish" }));
  fireEvent.click(screen.getByRole("radio", { name: "Share" }));
  await button("Copy link");
  await answer.go();
  expect(screen.queryByRole("button", { name: "Remove @mai" })).not.toBeNull();
  expect((await button("Copy link")).disabled).toBe(true);
});

it("offers no new link for a closed artifact", async () => {
  open({ taken_down: true, links: [customer()] });
  await button(/^Who can see it/);
  expect(screen.queryByRole("button", { name: "Copy link" })).toBeNull();
  await toLinks();
  expect(screen.queryByRole("button", { name: "New link" })).toBeNull();
  expect(screen.getByText(/An admin took this down after a report/)).toBeTruthy();
});

it("checks the open link again at Copy in its details", async () => {
  const { now } = open({ links: [customer()] });
  await toLinks();
  await press(/^Customer/);
  await waitFor(() => expect(address()).toBe("https://c.test/l/sl_1"));
  now.links = [{ ...customer(), state: "off" }];
  await press("Copy");
  await screen.findByRole("alert");
  expect(clipboard).not.toHaveBeenCalled();
});
