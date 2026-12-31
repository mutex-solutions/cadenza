import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { SentCopy } from "@cadenza/app-transport/api";
import { storesPicture } from "../../app/drawnPictures.ts";
import { shareDestPref, shareTabPref, syncNewCopiesPref } from "../../app/prefs.ts";
import { makeServices, renderWith, type Routes } from "../../app/test/helpers.tsx";
import { host, mai, sent } from "./fixtures.ts";
import { ShareDialog } from "./ShareDialog.tsx";

const DAY = 86_400_000;
const mutex = host({ id: "h1", name: "Mutex", url: "https://mutex.test" });
const can = (x = {}) => ({ body: { set_pages: true, tell: true, match_email: true, ...x } });
const clipboard = vi.fn(async (_: string) => undefined);

/** Share on a server with pages of its own kind; `copies` is what its list has, and may change. */
function open(routes: Routes = {}, { copies = [] as SentCopy[], features = ["several-links", "give"], mode = "local" } = {}) {
  const list = { copies };
  const made = makeServices({
    "GET /api/v1/share-hosts": () => ({ body: { hosts: [mutex] } }),
    "GET /api/v1/share-hosts/h1/can": () => can(),
    "GET /api/v1/artifacts/t_1/copies": () => ({ body: { copies: list.copies } }),
    "GET /api/v1/version": () => ({ body: { version: "1", api: "1", mode, features } }),
    "GET /api/v1/people": () => ({
      body: { handle: "long", name: "", who_can_send: "approve", contacts: [], blocked: [], sent_to: [mai] },
    }),
    ...routes,
  });
  const onClose = vi.fn();
  const { unmount } = renderWith(
    <ShareDialog id="t_1" title="Plan" link="http://c.test/a/t_1" version={4} latest={4} onClose={onClose} />,
    made.services,
  );
  return { ...made, list, unmount };
}

const click = (name: string | RegExp) => fireEvent.click(screen.getByRole("button", { name }));
const publishTab = async () => fireEvent.click(await screen.findByRole("radio", { name: "Publish" }));

beforeEach(() => {
  clipboard.mockClear();
  Object.defineProperty(navigator, "clipboard", { configurable: true, value: { writeText: clipboard } });
});
afterEach(() => {
  shareTabPref.set("copy");
  shareDestPref.set("");
  syncNewCopiesPref.set(false);
});

describe("the Share sheet", () => {
  it.each(["local", "public"])("takes the first copies from sharing unless the %s server can limit sends", async (mode) => {
    const { f } = open(
      {
        "GET /api/v1/artifacts/t_1/sharing": () => ({ body: { role: "owner", owner: mai, links: [], copies: [sent()], people: [] } }),
      },
      { mode, features: ["several-links", "give", "share"] },
    );
    await publishTab();
    expect(f.of("GET", "/api/v1/artifacts/t_1/copies")).toHaveLength(mode === "local" ? 0 : 1);
    if (mode === "local") expect(screen.getByRole("button", { name: /^Public pages/ })).toBeTruthy();
  });

  it("on a home server with nowhere to send says so before anybody is typed, with what to do", async () => {
    const connected = { hosts: [] as unknown[] };
    open({ "GET /api/v1/share-hosts": () => ({ body: connected }) }, { features: ["several-links", "give", "share"] });
    expect(await screen.findByText(/^Home is for one person: you\. To share with others, connect a server they can reach/)).toBeTruthy();
    expect(screen.getByText(/or switch this one to Public under Server admin\.$/)).toBeTruthy();
    expect(screen.queryByLabelText("Email or @name")).toBeNull();
    expect(screen.getByRole("button", { name: "Connect Cadenza Hosted" })).toBeTruthy();
  });

  it("never opens on Publish by itself, also after you published last", async () => {
    const chosen = async () => (await screen.findByRole("radio", { checked: true })).textContent;
    const publishes = () => screen.queryByRole("button", { name: "Publish and copy link" });
    for (const [mode, first] of [
      ["public", "Share"],
      ["local", "Send a copy"],
    ] as const) {
      shareTabPref.set("");
      const page = open({}, { mode, features: ["several-links", "give", "share"] });
      expect(await chosen()).toBe(first);
      await publishTab();
      expect(await screen.findByRole("button", { name: "Publish and copy link" })).toBeTruthy();
      page.unmount();
      open({}, { mode, features: ["several-links", "give", "share"] });
      expect(await chosen()).toBe(first);
      expect(publishes()).toBeNull();
      cleanup();
    }
  });

  it("forgets that an older page kept Publish", async () => {
    localStorage.setItem("cadenza.share.tab", "publish");
    vi.resetModules();
    const prefs = await import("../../app/prefs.ts");
    expect(prefs.shareTabPref.get()).toBe("");
  });

  it("has Send a copy and Publish, no tab Share", async () => {
    open();
    expect((await screen.findAllByRole("radio")).map((r) => r.textContent)).toEqual(["Send a copy", "Publish"]);
    expect(screen.getByRole("dialog", { name: "Plan" })).toBeTruthy();
    expect(screen.getByText(/^They get a read-only copy of version 4\./)).toBeTruthy();
    expect(screen.queryByText("Link for people with access")).toBeNull();
    await publishTab();
    expect(screen.getByText(/^Anyone with the link can view version 4 without signing in\./)).toBeTruthy();
    // A private link has no place where things are made public.
    expect(screen.queryByText("Link for people with access")).toBeNull();
  });

  it("is today's dialog with the new words on an older server", async () => {
    open({}, { features: [] });
    expect(await screen.findByRole("dialog", { name: "Share “Plan”" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Publish on Mutex" })).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Send a copy" })).toBeTruthy();
    expect(screen.queryByRole("radio")).toBeNull();
    expect(screen.queryByRole("button", { name: /Change/ })).toBeNull();
  });

  it("offers those you sent to before, and sends a copy to them", async () => {
    const { f } = open(
      {
        "GET /api/v1/share-hosts": () => ({ body: { hosts: [] } }),
        "POST /api/v1/artifacts/t_1/send": () => ({ body: sent({ audience: "person" }) }),
      },
      { mode: "public" },
    );
    expect(await screen.findByText("Recent:")).toBeTruthy();
    fireEvent.click(await screen.findByRole("button", { name: "Add @mai" }));
    expect(screen.queryByRole("button", { name: "Add @mai" })).toBeNull();
    click("Send");
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t_1/send")[0]?.body).toMatchObject({ to: "@mai", version: 4 }));
    expect(await screen.findByText("Sent to @mai")).toBeTruthy();
  });

  it("lists a copy link without claiming it was sent or offering automatic updates", async () => {
    open({}, { copies: [sent({ audience: "link", behind: 1 })] });
    fireEvent.click(await screen.findByRole("button", { name: /^Cop(ies|y links)/ }));
    expect(screen.getByRole("dialog", { name: "Copy links" })).toBeTruthy();
    expect(screen.getByText("Copy link")).toBeTruthy();
    expect(screen.queryByRole("switch")).toBeNull();
    expect(screen.getByRole("button", { name: "Update to version 2" })).toBeTruthy();
  });

  it("shows the copies people have in a view of its own, and goes back", async () => {
    open({}, { copies: [sent({ id: "p1", audience: "person", to: "@thu", version: 3, state: "opened" })] });
    fireEvent.click(await screen.findByRole("button", { name: /^Copies sent/ }));
    expect(screen.getByRole("dialog", { name: "Copies sent" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Take back" })).toBeTruthy();
    click("Back");
    expect(screen.getByRole("dialog", { name: "Plan" })).toBeTruthy();
  });
});

describe("publishing", () => {
  it("publishes with the choices in force, copies the link once, and makes no second page", async () => {
    const made = sent({ link: "https://mutex.test/p/new", version: 4, name: "Customer", ends_at: Date.now() + 7 * DAY, created_at: 9 });
    const s = open({
      "POST /api/v1/artifacts/t_1/copies": () => {
        s.list.copies = [made];
        return { body: made };
      },
    });
    await publishTab();
    expect(screen.getByText("Never expires")).toBeTruthy();
    click("Change the end and more");
    const change = screen.getByRole("dialog", { name: "Change" });
    await waitFor(() => expect((within(change).getByRole("radio", { name: "7 days" }) as HTMLButtonElement).disabled).toBe(false));
    expect(within(change).queryByRole("button", { name: /Connect/ })).toBeNull();
    expect(within(change).getByText("Open until you turn it off.")).toBeTruthy();
    fireEvent.click(within(change).getByRole("radio", { name: "7 days" }));
    fireEvent.change(within(change).getByRole("textbox", { name: "Name, only you see it" }), { target: { value: "Customer" } });
    fireEvent.click(within(change).getByRole("button", { name: "Done" }));
    expect(await screen.findByText("Expires in 7 days")).toBeTruthy();
    click("Publish and copy link");
    expect(await screen.findByRole("button", { name: "Copied" })).toBeTruthy();
    const body = s.f.of("POST", "/api/v1/artifacts/t_1/copies")[0]?.body as { ends_at: number };
    expect(body).toMatchObject({ host_id: "h1", version: 4, name: "Customer", sync: false, send_id: expect.any(String) });
    expect(Math.abs(body.ends_at - Date.now() - 7 * DAY)).toBeLessThan(60_000);
    expect(screen.getByText("Version 4 is public")).toBeTruthy();
    expect(screen.getByText("“Customer”")).toBeTruthy();
    click("Copied");
    await waitFor(() => expect(clipboard).toHaveBeenCalledTimes(2));
    expect(clipboard).toHaveBeenLastCalledWith("https://mutex.test/p/new");
    expect(s.f.of("POST", "/api/v1/artifacts/t_1/copies")).toHaveLength(1);
  });

  it("copies the newest open page, not one that is off or ended", async () => {
    open(
      {},
      {
        copies: [
          sent({ id: "off", link: "https://mutex.test/p/off", off: true, created_at: 9 }),
          sent({ id: "ended", link: "https://mutex.test/p/ended", ended: true, ends_at: 1, created_at: 8 }),
          sent({ id: "new", link: "https://mutex.test/p/b", created_at: 7 }),
          sent({ id: "old", link: "https://mutex.test/p/a", created_at: 6 }),
        ],
      },
    );
    await publishTab();
    click("Copy link");
    await waitFor(() => expect(clipboard).toHaveBeenCalledWith("https://mutex.test/p/b"));
    expect(screen.getByRole("button", { name: /^Public pages/ }).textContent?.replaceAll("\u00a0", " ")).toContain("2 active · 2 inactive");
  });

  it("shows the link, selected, when the browser can't copy it", async () => {
    clipboard.mockRejectedValue(new Error("not allowed"));
    open({}, { copies: [sent()] });
    await publishTab();
    click("Copy link");
    expect(((await screen.findByRole("textbox", { name: "Link" })) as HTMLInputElement).value).toBe("https://mutex.test/p/x");
    clipboard.mockResolvedValue(undefined);
  });

  it("changes the page in force instead of making another", async () => {
    const page = sent({ ends_at: Date.now() + 6 * DAY });
    const { f } = open(
      { "POST /api/v1/copies/sc1": () => ({ body: page }), "POST /api/v1/copies/sc1/sync": () => ({ body: page }) },
      { copies: [page] },
    );
    await publishTab();
    expect(screen.getByText("Expires in 6 days")).toBeTruthy();
    click("Change the end and more");
    const change = screen.getByRole("dialog", { name: "Change" });
    // The end it has is none of the four, and stays unless one is chosen.
    expect(within(change).queryByRole("radio", { checked: true })).toBeNull();
    await waitFor(() => expect((within(change).getByRole("radio", { name: "Never" }) as HTMLButtonElement).disabled).toBe(false));
    fireEvent.click(within(change).getByRole("radio", { name: "Never" }));
    fireEvent.click(within(change).getByRole("switch", { name: "Keep up to date" }));
    fireEvent.click(within(change).getByRole("button", { name: "Done" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/copies/sc1/sync")[0]?.body).toEqual({ sync: true }));
    expect(f.of("POST", "/api/v1/copies/sc1")[0]?.body).toEqual({ ends_at: 0, ends_in_days: 0 });
    expect(f.of("POST", "/api/v1/artifacts/t_1/copies")).toHaveLength(0);
  });

  it("offers no end on a host that can't end a page, and says what works there", async () => {
    const { f } = open({
      "GET /api/v1/share-hosts/h1/can": () => can({ set_pages: false, tell: false }),
      "POST /api/v1/artifacts/t_1/copies": () => ({ body: sent() }),
    });
    await publishTab();
    click("Change the end and more");
    expect(await screen.findByText("This server can't expire or turn off a page. You can still unpublish.")).toBeTruthy();
    expect(screen.queryByRole("radio", { name: "7 days" })).toBeNull();
    click("Done");
    await waitFor(() => expect(screen.queryByRole("dialog", { name: "Change" })).toBeNull());
    click("Publish and copy link");
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t_1/copies")[0]?.body).not.toHaveProperty("ends_at"));
    expect(screen.queryByRole("combobox", { name: /Tell people/ })).toBeNull();
  });

  it("publishes first, then tells people, and says when no email goes out", async () => {
    const { f } = open({
      "POST /api/v1/artifacts/t_1/copies": () => ({ body: sent({ id: "sc9" }) }),
      "POST /api/v1/copies/sc9/tell": () => ({ body: { to: "mai@x.com", state: "told", no_mail: true } }),
    });
    await publishTab();
    fireEvent.change(await screen.findByRole("combobox", { name: "Tell people: email or @name" }), { target: { value: "mai@x.com" } });
    click("Publish and send");
    expect(await screen.findByText("Sent to mai@x.com. No email sent: this server doesn't send email")).toBeTruthy();
    expect(f.of("POST", "/api/v1/copies/sc9/tell")[0]?.body).toEqual({ to: "mai@x.com" });
    expect(f.of("POST", "/api/v1/artifacts/t_1/copies")).toHaveLength(1);
  });

  it("has no field for people while the server can't tell them", async () => {
    open({}, { features: ["several-links"] });
    await publishTab();
    expect(screen.getByRole("button", { name: "Publish and copy link" })).toBeTruthy();
    await act(async () => undefined);
    expect(screen.queryByRole("combobox", { name: /Tell people/ })).toBeNull();
  });

  it("offers to connect a server when there is nowhere to publish", async () => {
    open({ "GET /api/v1/share-hosts": () => ({ body: { hosts: [] } }) });
    await publishTab();
    expect(screen.getByRole("button", { name: "Publish: Connect Cadenza Hosted" })).toBeTruthy();
    expect(screen.queryByRole("button", { name: /copy link/ })).toBeNull();
  });
});

describe("the public pages", () => {
  const pages = () => [
    sent({ id: "partners", name: "Partners", off: true, created_at: 3 }),
    sent({ id: "customer", name: "Customer", ends_at: Date.now() + 6 * DAY, created_at: 2 }),
    sent({ id: "sales", name: "Sales", ends_at: 1, ended: true, created_at: 1 }),
  ];
  const list = async (routes: Routes = {}) => {
    const s = open(routes, { copies: pages() });
    await publishTab();
    click(/^Public pages/);
    return s;
  };

  it("lists the active ones first, one line each, with Copy only on those", async () => {
    await list();
    expect(screen.getAllByRole("listitem").map((li) => li.textContent)).toEqual([
      "Customerversion 1\u00a0· expires in 6 daysCopy",
      "Partnersversion 1Off",
      "Salesversion 1Expired",
    ]);
    click("Copy the link of Customer");
    await waitFor(() => expect(clipboard).toHaveBeenCalledWith("https://mutex.test/p/x"));
  });

  it("makes another page only through New page", async () => {
    const { f } = await list({ "POST /api/v1/artifacts/t_1/copies": () => ({ body: sent({ id: "sc9", created_at: 9 }) }) });
    click("New page");
    expect(screen.getByRole("dialog", { name: "New page" })).toBeTruthy();
    click("Publish and copy link");
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t_1/copies")).toHaveLength(1));
  });

  it("switches one page off and on", async () => {
    const { f, list: l } = await list({ "POST /api/v1/copies/customer": () => ({ body: sent() }) });
    click(/^Customer/);
    expect(screen.getByRole("dialog", { name: "Customer" })).toBeTruthy();
    expect(screen.getByText("version 1 · Doesn't update")).toBeTruthy();
    const on = await screen.findByRole("switch", { name: "Anyone with the link" });
    l.copies = pages().map((c) => (c.id === "customer" ? { ...c, off: true } : c));
    fireEvent.click(on);
    await waitFor(() => expect(f.of("POST", "/api/v1/copies/customer")[0]?.body).toEqual({ on: false }));
    expect(await screen.findByText("The same link works again when you turn it on.")).toBeTruthy();
    expect(screen.getByRole("switch", { name: "Anyone with the link" }).getAttribute("aria-checked")).toBe("false");
    await waitFor(() => expect((screen.getByRole("switch") as HTMLButtonElement).disabled).toBe(false));
    fireEvent.click(screen.getByRole("switch"));
    await waitFor(() => expect(f.of("POST", "/api/v1/copies/customer")[1]?.body).toEqual({ on: true }));
  });

  it("asks before resetting a link, and sends the old one", async () => {
    const { f } = await list({ "POST /api/v1/copies/customer/renew": () => ({ body: sent() }) });
    click(/^Customer/);
    fireEvent.click(await screen.findByRole("button", { name: /^Reset link/ }));
    const ask = within(screen.getByRole("dialog", { name: "Reset this link?" }));
    expect(ask.getByText("Customer")).toBeTruthy();
    expect(ask.getByText("The old link stops working for everyone. Send readers the new link.")).toBeTruthy();
    expect(ask.queryByText(/be removed/)).toBeNull();
    expect(f.of("POST", "/api/v1/copies/customer/renew")).toHaveLength(0);
    fireEvent.click(ask.getByRole("button", { name: "Reset link" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/copies/customer/renew")[0]?.body).toEqual({ link: "https://mutex.test/p/x" }));
  });

  it("asks before Unpublish, then goes back to the list", async () => {
    const { f, list: l } = await list({
      "DELETE /api/v1/copies/customer": () => {
        l.copies = pages().filter((c) => c.id !== "customer");
        return { body: null };
      },
    });
    click(/^Customer/);
    click(/^Unpublish/);
    fireEvent.click(within(screen.getByRole("dialog", { name: "Unpublish this page?" })).getByRole("button", { name: "Unpublish" }));
    expect(await screen.findByRole("dialog", { name: "Public pages" })).toBeTruthy();
    expect(f.of("DELETE", "/api/v1/copies/customer")).toHaveLength(1);
    await waitFor(() => expect(screen.queryByText("Customer")).toBeNull());
  });

  it("gives an ended page a later end, not a switch that opens nothing", async () => {
    await list();
    click(/^Sales/);
    expect(await screen.findByRole("button", { name: /^Reset link/ })).toBeTruthy();
    expect(screen.queryByRole("switch")).toBeNull();
    expect(screen.getByRole("button", { name: "Change" })).toBeTruthy();
  });

  it("has only Unpublish on a host from before pages had a switch", async () => {
    await list({ "GET /api/v1/share-hosts/h1/can": () => can({ set_pages: false }) });
    click(/^Customer/);
    expect(await screen.findByText("This server can't expire or turn off a page. You can still unpublish.")).toBeTruthy();
    expect(screen.queryByRole("switch")).toBeNull();
    expect(screen.queryByRole("button", { name: /^Reset link/ })).toBeNull();
    expect(screen.getByRole("button", { name: /^Unpublish/ })).toBeTruthy();
  });

  it("moves the keyboard to each view, and back", async () => {
    await list();
    await waitFor(() => expect(document.activeElement?.className).toBe("share-view"));
    click("Back");
    expect(document.activeElement?.className).toBe("share-view");
  });
});

it.each([
  ["Publish and copy link", "/api/v1/artifacts/t_1/copies"],
  ["Copy link", "/api/v1/artifacts/t_1/copy-links"],
])("%s waits for a drawing's picture that is on its way", async (button, path) => {
  const made = sent({ link: "https://mutex.test/p/new", version: 4 });
  const routes = {
    ["POST " + path]: () => {
      s.list.copies = [made];
      return { body: made };
    },
  };
  const links = {
    "GET /api/v1/artifacts/t_1/sharing": () => ({ body: { role: "owner", owner: mai, links: [], copies: [], people: [] } }),
    "GET /api/v1/share-hosts/h1/can": () => can({ copy_links: true }),
  };
  const s = button === "Copy link" ? open({ ...routes, ...links }, { features: ["several-links", "give", "share"] }) : open(routes);
  const { f } = s;
  if (button !== "Copy link") {
    await publishTab();
    // The place to publish is known once what it can do has come.
    click("Change the end and more");
    const change = within(screen.getByRole("dialog", { name: "Change" }));
    await waitFor(() => expect((change.getByRole("radio", { name: "7 days" }) as HTMLButtonElement).disabled).toBe(false));
    fireEvent.click(change.getByRole("button", { name: "Done" }));
  }
  const picture = Promise.withResolvers<void>();
  storesPicture(picture.promise);
  fireEvent.click(await screen.findByRole("button", { name: button }));
  await act(async () => void (await new Promise((done) => setTimeout(done))));
  expect(f.of("POST", path)).toHaveLength(0);
  picture.resolve();
  await waitFor(() => expect(f.of("POST", path)).toHaveLength(1));
});

it("Send waits for a drawing's picture that is on its way", async () => {
  const path = "/api/v1/artifacts/t_1/send";
  const { f } = open({ ["POST " + path]: () => ({ body: sent({ audience: "person" }) }) });
  fireEvent.change(await screen.findByLabelText("Email or @name"), { target: { value: "@mai" } });
  const picture = Promise.withResolvers<void>();
  storesPicture(picture.promise);
  click("Send");
  await act(async () => void (await new Promise((done) => setTimeout(done))));
  expect(f.of("POST", path)).toHaveLength(0);
  picture.resolve();
  await waitFor(() => expect(f.of("POST", path)).toHaveLength(1));
});

it("explains whose words will go public when resuming a paused page", async () => {
  open({}, { copies: [sent({ sync: "manual", sync_paused: true })] });
  await publishTab();
  click("Change the end and more");
  const change = within(screen.getByRole("dialog", { name: "Change" }));
  fireEvent.click(change.getByRole("switch", { name: "Keep up to date" }));
  expect(change.queryByText(/their edits go there too/i)).not.toBeNull();
});

it("copies a frozen version with a one-person link and an end on a capable host", async () => {
  shareTabPref.set("copy");
  const { f } = open(
    {
      "GET /api/v1/artifacts/t_1/sharing": () => ({ body: { role: "owner", owner: mai, links: [], copies: [], people: [] } }),
      "GET /api/v1/share-hosts/h1/can": () => can({ copy_links: true }),
      "POST /api/v1/artifacts/t_1/copy-links": () => ({ body: sent({ link: "https://mutex.test/s/one" }) }),
    },
    { features: ["several-links", "give", "share"] },
  );
  await screen.findByText(/^They get a read-only copy/);
  expect(await screen.findByText("Stops working once the first person accepts.")).toBeTruthy();
  const expiry = within(await screen.findByRole("radiogroup", { name: "Expires" }));
  expect(expiry.getByRole("radio", { name: "7 days", checked: true })).toBeTruthy();
  fireEvent.click(expiry.getByRole("radio", { name: "30 days" }));
  expect(expiry.getByRole("radio", { name: "30 days", checked: true })).toBeTruthy();
  fireEvent.click(await screen.findByRole("switch", { name: "Only for one person" }));
  click("Copy link");
  await waitFor(() => expect(clipboard).toHaveBeenCalledWith("https://mutex.test/s/one"));
  expect(f.of("POST", "/api/v1/artifacts/t_1/copy-links")[0]?.body).toMatchObject({
    host_id: "h1",
    version: 4,
    one_person: true,
    ends_at: expect.any(Number),
    ends_in_days: 30,
    send_id: expect.any(String),
  });
  click("Copied");
  await waitFor(() => expect(clipboard).toHaveBeenCalledTimes(2));
  expect(f.of("POST", "/api/v1/artifacts/t_1/copy-links")).toHaveLength(1);
});
