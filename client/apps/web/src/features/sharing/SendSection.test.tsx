import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { storesPicture } from "../../app/drawnPictures.ts";
import { ServicesProvider } from "../../app/services.tsx";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { host, sent } from "./fixtures.ts";
import { SendSection } from "./SendSection.tsx";

const here = { name: "Home", url: "http://c.test" };
const route = { "POST /api/v1/artifacts/t_1/send": () => ({ body: sent({ audience: "person" }) }) };

const SEND = "/api/v1/artifacts/t_1/send";
const refuse = () => ({ status: 404, body: { error: { kind: "not_found", message: "nobody is called @bao" } } });
const refusing = { ["POST " + SEND]: refuse };
const show = (services: Parameters<typeof renderWith>[1], data = {}, onDone = vi.fn()) =>
  renderWith(<SendSection id="t_1" here={here} data={{ hosts: [], copies: [], ...data }} onDone={onDone} />, services);
const type = (value: string) => fireEvent.change(screen.getByLabelText("Email or @name"), { target: { value } });
const press = (name: string) => fireEvent.click(screen.getByRole("button", { name }));

describe("SendSection", () => {
  it("on a home server with nowhere to send says so instead of asking for an address", () => {
    const { services } = makeServices(route);
    renderWith(<SendSection id="t_1" here={{ ...here, mode: "local" }} data={{ hosts: [], copies: [] }} onDone={vi.fn()} />, services);
    expect(screen.getByText(/^Home is for one person: you\./)).toBeTruthy();
    expect(screen.queryByLabelText("Email or @name")).toBeNull();
  });

  it.each(["hello world", "a@", "@bad!"])("marks %s with the reason, without sending", async (value) => {
    const { services, f } = makeServices(route);
    show(services);
    type(value);
    press("Send");
    expect((await screen.findByRole("listitem")).textContent).toMatch(/@name/);
    expect(f.of("POST", SEND)).toHaveLength(0);
    expect((screen.getByRole("button", { name: "Send" }) as HTMLButtonElement).disabled).toBe(true);
  });

  it("brings what was not sent into view at every press, with the server's reason beside the name", async () => {
    const scroll = vi.spyOn(HTMLElement.prototype, "scrollIntoView").mockImplementation(() => {});
    try {
      const { services } = makeServices(refusing);
      renderWith(
        <div role="dialog" aria-label="Share">
          <SendSection id="t_1" here={here} data={{ hosts: [], copies: [] }} onDone={vi.fn()} />
        </div>,
        services,
      );
      type("@bao");
      press("Send");
      expect((await screen.findByRole("alert")).textContent).toBe("Not sent to @bao.");
      expect(screen.getByRole("listitem").textContent).toContain("Nobody is called @bao.");
      const errors = () => scroll.mock.contexts.filter((e) => (e as Element).matches(".error"));
      await waitFor(() => expect(errors()).toHaveLength(1));
      type("@chi");
      expect(screen.queryByRole("alert")).toBeNull();
      type("");
      press("Send");
      await waitFor(() => expect(errors()).toHaveLength(2));
    } finally {
      scroll.mockRestore();
    }
  });

  it("waits for a drawing's picture that is on its way", async () => {
    const { services, f } = makeServices(route);
    const picture = Promise.withResolvers<void>();
    storesPicture(picture.promise);
    show(services);
    type("@bao");
    press("Send");
    await act(async () => void (await new Promise((done) => setTimeout(done))));
    expect(f.of("POST", SEND)).toHaveLength(0);
    picture.resolve();
    await waitFor(() => expect(f.of("POST", SEND)).toHaveLength(1));
  });

  it("sends to several with one press, says how many, and keeps only who was refused", async () => {
    const { services, f } = makeServices({
      ["POST " + SEND]: ({ body }: { body: unknown }) => ((body as { to: string }).to === "@bao" ? refuse() : { body: sent() }),
    });
    const done = vi.fn();
    show(services, {}, done);
    type("mai@example.com, @bao, ");
    type("@chi");
    press("Send to 3");
    expect((await screen.findByRole("alert")).textContent).toBe("Not sent to @bao.");
    expect(screen.getAllByRole("status").map((s) => s.textContent)).toContain("Sent to 2 people");
    expect(done).toHaveBeenCalledTimes(1);
    expect(screen.getAllByRole("listitem")).toHaveLength(1);
    press("Send");
    await waitFor(() => expect(f.of("POST", SEND)).toHaveLength(4));
    expect(f.of("POST", SEND).map((c) => (c.body as { to: string }).to)).toEqual(["mai@example.com", "@bao", "@chi", "@bao"]);
  });

  it("says who got it and who didn't, also when the next person is typed while it sends", async () => {
    let answer = () => {};
    const waits = new Promise<void>((r) => (answer = r));
    const { services } = makeServices({
      ["POST " + SEND]: (({ body }: { body: { to: string } }) =>
        waits.then(() => (body.to === "@bao" ? refuse() : { body: sent() }))) as never,
    });
    show(services);
    type("@mai, @bao,");
    press("Send to 2");
    type("chi");
    answer();
    expect((await screen.findByRole("alert")).textContent).toBe("Not sent to @bao.");
    type("chin");
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("says before sending when the list is over what is left", () => {
    const { services } = makeServices({});
    show(services, { left: { copies: 1, invites: 20 } });
    type("@mai");
    expect(screen.queryByText(/can go out this hour/)).toBeNull();
    type("@mai, @bao,");
    expect(screen.getByText("You can send 1 more this hour. The rest stay here.")).toBeTruthy();
  });

  it("goes on when Share is closed, and then says who didn't get it", async () => {
    let answer = (_: unknown) => {};
    const waits = new Promise((r) => (answer = r));
    const { services, f } = makeServices({ ["POST " + SEND]: () => waits.then(() => refuse()) as never });
    const { unmount } = show(services);
    type("@mai, @bao,");
    press("Send to 2");
    expect(await screen.findByRole("button", { name: "Sending…" })).toBeTruthy();
    unmount();
    answer(undefined);
    await waitFor(() => expect(services.toaster.getState()?.text).toBe("Not sent to @mai, @bao. Open Share to try again."));
    expect(f.of("POST", SEND)).toHaveLength(2);
  });

  it("says that a copy may have arrived when its answer was lost", async () => {
    const { services } = makeServices({
      ["POST " + SEND]: () => Promise.reject(new TypeError("Failed to fetch")) as never,
      "GET /api/v1/version": () => ({ body: { features: ["send-once"] } }),
    });
    show(services);
    type("@mai");
    press("Send");
    expect((await screen.findByRole("alert")).textContent).toBe("It may have reached @mai. Press Send again: no one gets it twice.");
  });

  it("sends to a handle from this source, with no Via when there is one place", async () => {
    const { services, f } = makeServices(route);
    const done = vi.fn();
    renderWith(<SendSection id="t_1" here={here} data={{ hosts: [], copies: [] }} onDone={done} />, services);
    expect(screen.getByRole("heading", { name: "Send a copy" })).toBeTruthy();
    expect(screen.queryByLabelText("Via")).toBeNull();
    fireEvent.change(screen.getByLabelText("Email or @name"), { target: { value: " @bao " } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    await waitFor(() => expect(done).toHaveBeenCalled());
    expect(f.of("POST", "/api/v1/artifacts/t_1/send")[0]?.body).toEqual({ to: "@bao", send_id: expect.any(String) });
  });
  it("names each place to send through when there is more than one, and sends the version chosen", async () => {
    const { services, f } = makeServices(route);
    const hosts = [host({ name: "This server", url: "https://cadenza.mutex.solutions" })];
    renderWith(<SendSection id="t_1" here={here} data={{ hosts, copies: [] }} version={2} onDone={() => {}} />, services);
    const via = screen.getByLabelText("Via") as HTMLSelectElement;
    expect([...via.options].map((o) => o.text)).toEqual(["Home", "Cadenza Hosted"]);
    fireEvent.change(via, { target: { value: "h1" } });
    fireEvent.change(screen.getByLabelText("Email or @name"), { target: { value: "@bao" } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    // The name on the line is that source's until it went out.
    expect(via.disabled).toBe(true);
    await waitFor(() =>
      expect(f.of("POST", "/api/v1/artifacts/t_1/send")[0]?.body).toEqual({
        to: "@bao",
        host_id: "h1",
        version: 2,
        send_id: expect.any(String),
      }),
    );
  });
  it("starts on the connected source when this one is Local", async () => {
    const { services, f } = makeServices(route);
    const hosts = [host({ name: "Team", url: "https://team.test" })];
    renderWith(<SendSection id="t_1" here={{ ...here, mode: "local" }} data={{ hosts, copies: [] }} onDone={() => {}} />, services);
    expect([...(screen.getByLabelText("Via") as HTMLSelectElement).options].map((o) => o.text)).toEqual(["Team"]);
    fireEvent.change(screen.getByLabelText("Email or @name"), { target: { value: "@bao" } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    await waitFor(() =>
      expect(f.of("POST", "/api/v1/artifacts/t_1/send")[0]?.body).toEqual({ to: "@bao", host_id: "h1", send_id: expect.any(String) }),
    );
  });
  it("lists the copies people have, a request never shown as declined", () => {
    const { services } = makeServices({});
    const copies = [
      sent(),
      sent({ id: "sc2", audience: "person", to: "@bao", state: "declined", link: undefined, host_id: undefined, host: undefined }),
      sent({ id: "sc3", audience: "person", to: "bob@acme.dev", state: "pending", link: undefined, host_id: undefined, host: undefined }),
    ];
    renderWith(<SendSection id="t_1" here={here} data={{ hosts: [], copies }} onDone={() => {}} />, services);
    expect(screen.getByText("@bao")).toBeTruthy();
    expect(screen.getByText("Sent · version 1")).toBeTruthy();
    expect(screen.getByText("Invited · version 1")).toBeTruthy();
    expect(screen.queryByText(/declined/i)).toBeNull();
    expect(screen.getAllByRole("switch")).toHaveLength(2);
    expect(screen.getByRole("switch", { name: "Keep the copy sent to @bao up to date" })).toBeTruthy();
  });
});

it.each(["h1", "h2"])("asks which server a copy goes through when %s, begun on or chosen, is gone", (at) => {
  const { services, f } = makeServices(route);
  const club = host({ id: "h2", name: "Club", url: "https://club.test" });
  const ui = (hosts: ReturnType<typeof host>[]) => (
    <SendSection id="t_1" here={{ ...here, mode: "local" }} data={{ hosts, copies: [] }} onDone={vi.fn()} />
  );
  const { rerender } = renderWith(ui([host(), club]), services);
  if (at === "h2") fireEvent.change(screen.getByLabelText("Via"), { target: { value: at } });
  type("mai@example.com");
  rerender(<ServicesProvider value={services}>{ui([host(), club].filter((h) => h.id !== at))}</ServicesProvider>);
  expect(screen.getByText("The server you chose is not connected any more. Choose another one.")).toBeTruthy();
  expect((screen.getByRole("button", { name: "Send" }) as HTMLButtonElement).disabled).toBe(true);
  fireEvent.submit(screen.getByLabelText("Email or @name"));
  expect(f.of("POST", SEND)).toHaveLength(0);
});
