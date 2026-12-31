import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { S } from "@cadenza/strings";
import { afterEach, describe, expect, it, onTestFinished, vi } from "vitest";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import SettingsPage from "../SettingsPage.tsx";
import { machine, session, settingsRoutes } from "./fixtures.ts";

afterEach(() => history.replaceState(null, "", "/"));

const meAs =
  (role = "owner", mode = "local") =>
  () => ({
    body: { owner_id: "o_1", role, email: "", name: "", mode },
  });

describe("Settings → Machines", () => {
  it.each([
    ["local", S.settings.removesOnlyOwn],
    ["public", S.settings.signsOutOnlyOwn],
  ])("shows a computer this browser can't change without the buttons, and says why, in %s mode", async (mode, why) => {
    const { services } = makeServices(
      settingsRoutes({
        "GET /api/v1/version": () => ({ body: { server: "1", api: 1, min_cli_version: "1", setup_needed: false, mode } }),
        "GET /api/v1/machines": () => ({
          body: { machines: [{ ...machine("m_1", "vm-01"), end_refused: true }, machine("m_2", "vm-02")] },
        }),
        "GET /api/v1/sessions": () => ({ body: { sessions: [session("s_1", "m_1", { end_refused: true }), session("s_2", "m_2")] } }),
      }),
    );
    renderWith(<SettingsPage params={{ "*": "clients" }} />, services);
    fireEvent.click(await screen.findByRole("button", { name: /vm-01/ }));
    const refused = await screen.findByRole("dialog", { name: "vm-01" });
    expect(within(refused).getByText(/Claude Code/)).toBeTruthy();
    expect(await within(refused).findByText(why)).toBeTruthy();
    expect(within(refused).queryByRole("button", { name: /Rename|Remove|Revoke/ })).toBeNull();
    fireEvent.click(within(refused).getByRole("button", { name: "Close" }));
    fireEvent.click(screen.getByRole("button", { name: /vm-02/ }));
    const own = await screen.findByRole("dialog", { name: "vm-02" });
    for (const name of [/^Rename/, /^Remove/, /^Revoke/]) expect(within(own).getByRole("button", { name })).toBeTruthy();
    expect(within(own).queryByText(why)).toBeNull();
  });

  it("pairs a machine with a typed code and name", async () => {
    let machines = [machine("m_1", "vm-01")];
    const { services, f } = makeServices(
      settingsRoutes({
        "GET /api/v1/machines": () => ({ body: { machines } }),
        "POST /api/v1/pair/approve": (c) => {
          machines = [...machines, machine("m_2", (c.body as { name: string }).name)];
          return { body: { machine_id: "m_2", name: "vm-03" } };
        },
      }),
    );
    renderWith(<SettingsPage params={{ "*": "clients" }} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Pair a CLI" }));
    const dialog = screen.getByRole("dialog", { name: "Pair a CLI" });
    const approve = within(dialog).getByRole("button", { name: "Approve" }) as HTMLButtonElement;
    expect(document.activeElement).toBe(within(dialog).getByLabelText("Code"));
    fireEvent.change(within(dialog).getByLabelText("Code"), { target: { value: "kq7 4xm" } });
    expect(approve.disabled).toBe(true);
    fireEvent.change(within(dialog).getByLabelText("Computer name"), { target: { value: " vm-03 " } });
    fireEvent.click(approve);
    expect(await screen.findByText(/vm-03 is paired/)).toBeTruthy();
    expect(f.of("POST", "/api/v1/pair/approve")[0]!.body).toEqual({ code: "KQ7-4XM", name: "vm-03" });
    expect(await screen.findByText("vm-03")).toBeTruthy();
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("opened by hand, shows the install line and the login command for this server, each with Copy", async () => {
    const { services } = makeServices(
      settingsRoutes({
        "GET /api/v1/version": () => ({
          body: {
            server: "1",
            api: 1,
            min_cli_version: "1",
            setup_needed: false,
            mode: "local",
            addresses: [{ kind: "lan", url: "http://192.168.1.20:24817" }],
          },
        }),
      }),
    );
    renderWith(<SettingsPage params={{ "*": "clients" }} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Pair a CLI" }));
    const dialog = screen.getByRole("dialog", { name: "Pair a CLI" });
    expect(within(dialog).getByText(/install\.sh \| sh$/)).toBeTruthy();
    expect(within(dialog).getByText(`cadenza login ${location.origin}`)).toBeTruthy();
    expect(await within(dialog).findByText("cadenza login http://192.168.1.20:24817")).toBeTruthy();
    expect(within(dialog).getByRole("button", { name: "Copy cadenza login http://192.168.1.20:24817" })).toBeTruthy();
    expect(within(dialog).getByText("Enter the code and the computer name the CLI shows.")).toBeTruthy();
  });

  it("gives a screen reader the code of a pairing link character by character", async () => {
    history.replaceState(null, "", "/settings/clients?pair=9a9-qfp&name=dev-laptop");
    const { services } = makeServices(settingsRoutes({}));
    renderWith(<SettingsPage params={{ "*": "clients" }} />, services);
    const details = within(await screen.findByRole("dialog", { name: "Pair a CLI" })).getByLabelText("CLI details");
    expect(within(details).getByText("9A9-QFP").getAttribute("aria-hidden")).toBe("true");
    expect(within(details).getByText("9 A 9, Q F P")).toBeTruthy();
  });

  it("opens Pair a CLI filled in from the link cadenza login prints, then clears the link", async () => {
    history.replaceState(null, "", "/settings/clients?pair=9a9-qfp&name=dev-laptop");
    const { services, f } = makeServices(
      settingsRoutes({ "POST /api/v1/pair/approve": () => ({ body: { machine_id: "m_2", name: "dev-laptop" } }) }),
    );
    renderWith(<SettingsPage params={{ "*": "clients" }} />, services);
    const dialog = await screen.findByRole("dialog", { name: "Pair a CLI" });
    expect((within(dialog).getByLabelText("Code") as HTMLInputElement).value).toBe("9A9-QFP");
    expect(within(dialog).getByText(/ran/)).toBeTruthy();
    const details = within(dialog).getByLabelText("CLI details");
    expect(details.textContent).toContain("Computer name in the link");
    expect(details.textContent).toContain("dev-laptop");
    expect(within(details).getByText("9 A 9, Q F P")).toBeTruthy();
    expect(dialog.textContent).not.toMatch(/machine/i);
    expect(document.activeElement).not.toBe(within(dialog).getByRole("button", { name: "Approve" }));
    fireEvent.click(within(dialog).getByRole("button", { name: "Approve" }));
    expect(await screen.findByText(/dev-laptop is paired/)).toBeTruthy();
    expect(f.of("POST", "/api/v1/pair/approve")[0]!.body).toEqual({ code: "9A9-QFP", name: "dev-laptop" });
    expect(window.location.search).toBe("");
  });

  it("approves a pairing link only by its button: Enter in a field sends nothing", async () => {
    history.replaceState(null, "", "/settings/clients?pair=9a9-qfp&name=dev-laptop");
    const { services, f } = makeServices(
      settingsRoutes({ "POST /api/v1/pair/approve": () => ({ body: { machine_id: "m_2", name: "dev-laptop" } }) }),
    );
    renderWith(<SettingsPage params={{ "*": "clients" }} />, services);
    const dialog = await screen.findByRole("dialog", { name: "Pair a CLI" });
    const form = within(dialog).getByLabelText<HTMLInputElement>("Code").form!;
    expect(form.contains(document.activeElement)).toBe(false);
    // What a browser does on Enter in a field: it presses the form's submit button, and without one submits nothing here.
    form.querySelector<HTMLButtonElement>("button:not([type=button])")?.click();
    fireEvent.submit(form);
    await act(async () => undefined);
    expect(f.of("POST", "/api/v1/pair/approve")).toHaveLength(0);
    fireEvent.click(within(dialog).getByRole("button", { name: "Approve" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/pair/approve")).toHaveLength(1));
  });

  it("opens Pair a CLI empty from a bare ?pair link", async () => {
    history.replaceState(null, "", "/settings/clients?pair");
    const { services } = makeServices(settingsRoutes());
    renderWith(<SettingsPage params={{ "*": "clients" }} />, services);
    const dialog = await screen.findByRole("dialog", { name: "Pair a CLI" });
    expect((within(dialog).getByLabelText("Code") as HTMLInputElement).value).toBe("");
    expect(within(dialog).getByText(/Enter the code and the computer name the CLI shows/)).toBeTruthy();
    history.replaceState(null, "", "/");
  });

  it("lists a machine waiting on this network and approves it after a click", async () => {
    const waiting = { id: "pr_1", code: "KQ7-4XM", name: "Build box", hostname: "build-01.lan", expires_at: 9e12 };
    const { services, f } = makeServices(
      settingsRoutes({
        "GET /api/v1/me": meAs(),
        "GET /api/v1/discover/pending": () => ({ body: { pending: [waiting] } }),
        "POST /api/v1/pair/approve": () => ({ body: { machine_id: "m_2", name: "Build box" } }),
      }),
    );
    renderWith(<SettingsPage params={{ "*": "clients" }} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Pair a CLI" }));
    const dialog = await screen.findByRole("dialog", { name: "Pair a CLI" });
    expect(await within(dialog).findByRole("heading", { name: "Waiting on this network" })).toBeTruthy();
    const list = await within(dialog).findByRole("list", { name: "Waiting on this network" });
    expect(await within(list).findByText("Build box")).toBeTruthy();
    expect(within(list).getByText(/build-01\.lan/)).toBeTruthy();
    expect(within(list).getByText("KQ7-4XM").className).toContain("mono");
    expect(within(list).getByText("K Q 7, 4 X M")).toBeTruthy();
    expect(document.activeElement).toBe(within(dialog).getByLabelText("Code"));
    fireEvent.click(within(list).getByRole("button", { name: "Approve Build box" }));
    expect(await screen.findByText(/Build box is paired/)).toBeTruthy();
    expect(f.of("POST", "/api/v1/pair/approve")[0]!.body).toEqual({ code: "KQ7-4XM", name: "Build box" });
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("refreshes the waiting list while the dialog is open", async () => {
    vi.useFakeTimers();
    let pending: unknown[] = [];
    const { services, f } = makeServices(
      settingsRoutes({
        "GET /api/v1/me": meAs(),
        "GET /api/v1/discover/pending": () => ({ body: { pending } }),
      }),
    );
    const view = renderWith(<SettingsPage params={{ "*": "clients" }} />, services);
    try {
      await act(async () => {
        await vi.advanceTimersByTimeAsync(0);
      });
      fireEvent.click(screen.getByRole("button", { name: "Pair a CLI" }));
      await act(async () => {
        await vi.advanceTimersByTimeAsync(0);
      });
      expect(f.of("GET", "/api/v1/discover/pending")).toHaveLength(1);
      pending = [{ id: "pr_2", code: "AAA-BBB", name: "vm-04", hostname: "vm-04", expires_at: 9e12 }];
      await act(async () => {
        await vi.advanceTimersByTimeAsync(2000);
      });
      expect(screen.getByText("AAA-BBB")).toBeTruthy();
      expect(f.of("GET", "/api/v1/discover/pending").length).toBeGreaterThanOrEqual(2);
    } finally {
      view.unmount();
      vi.clearAllTimers();
      vi.useRealTimers();
    }
  });

  it("warns when two waiting machines share a name", async () => {
    const first = { id: "pr_1", code: "AAA-BBB", name: "dinh-laptop", hostname: "dinh-laptop", expires_at: 9e12 };
    const second = { id: "pr_2", code: "CCC-DDD", name: "dinh-laptop", hostname: "dinh-laptop", expires_at: 9e12 };
    const { services } = makeServices(
      settingsRoutes({
        "GET /api/v1/me": meAs(),
        "GET /api/v1/discover/pending": () => ({ body: { pending: [first, second] } }),
      }),
    );
    renderWith(<SettingsPage params={{ "*": "clients" }} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Pair a CLI" }));
    const dialog = await screen.findByRole("dialog", { name: "Pair a CLI" });
    const alert = await within(dialog).findByRole("alert");
    expect(alert.textContent).toMatch(/More than one CLI is waiting as "dinh-laptop"/);
    expect(within(dialog).getAllByRole("button", { name: "Approve dinh-laptop" })).toHaveLength(2);
  });

  it("says when the waiting list is full", async () => {
    const pending = Array.from({ length: 50 }, (_, i) => ({
      id: `pr_${i}`,
      code: `AAA-${String(i).padStart(3, "0")}`,
      name: `box-${i}`,
      hostname: `box-${i}`,
      expires_at: 9e12,
    }));
    const { services } = makeServices(
      settingsRoutes({
        "GET /api/v1/me": meAs(),
        "GET /api/v1/discover/pending": () => ({ body: { pending } }),
      }),
    );
    renderWith(<SettingsPage params={{ "*": "clients" }} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Pair a CLI" }));
    const dialog = await screen.findByRole("dialog", { name: "Pair a CLI" });
    const note = await within(dialog).findByRole("note");
    expect(note.textContent).toMatch(/More CLIs are waiting than fit here/);
  });

  it("hides the waiting list in Public mode without polling", async () => {
    const waiting = { id: "pr_1", code: "KQ7-4XM", name: "vm-03", hostname: "vm-03", expires_at: 9e12 };
    const { services, f } = makeServices(
      settingsRoutes({
        "GET /api/v1/me": meAs("owner", "public"),
        "GET /api/v1/discover/pending": () => ({ body: { pending: [waiting] } }),
      }),
    );
    renderWith(<SettingsPage params={{ "*": "clients" }} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Pair a CLI" }));
    const dialog = await screen.findByRole("dialog", { name: "Pair a CLI" });
    await waitFor(() => expect(f.of("GET", "/api/v1/me").length).toBeGreaterThanOrEqual(1));
    expect(within(dialog).queryByRole("heading", { name: "Waiting on this network" })).toBeNull();
    expect(f.of("GET", "/api/v1/discover/pending")).toHaveLength(0);
  });

  it("hides the waiting list for members without polling", async () => {
    const waiting = { id: "pr_1", code: "KQ7-4XM", name: "vm-03", hostname: "vm-03", expires_at: 9e12 };
    const { services, f } = makeServices(
      settingsRoutes({
        "GET /api/v1/me": meAs("member", "local"),
        "GET /api/v1/discover/pending": () => ({ body: { pending: [waiting] } }),
      }),
    );
    renderWith(<SettingsPage params={{ "*": "clients" }} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Pair a CLI" }));
    const dialog = await screen.findByRole("dialog", { name: "Pair a CLI" });
    await waitFor(() => expect(f.of("GET", "/api/v1/me").length).toBeGreaterThanOrEqual(1));
    expect(within(dialog).queryByRole("heading", { name: "Waiting on this network" })).toBeNull();
    expect(f.of("GET", "/api/v1/discover/pending")).toHaveLength(0);
  });

  it("stops polling when discover-pending is forbidden", async () => {
    vi.useFakeTimers();
    const { services, f } = makeServices(
      settingsRoutes({
        "GET /api/v1/me": meAs(),
        "GET /api/v1/discover/pending": () => ({
          status: 403,
          body: { error: { kind: "forbidden", message: "only admins can do this", fix: "" } },
        }),
      }),
    );
    const view = renderWith(<SettingsPage params={{ "*": "clients" }} />, services);
    try {
      await act(async () => {
        await vi.advanceTimersByTimeAsync(0);
      });
      fireEvent.click(screen.getByRole("button", { name: "Pair a CLI" }));
      await act(async () => {
        await vi.advanceTimersByTimeAsync(0);
      });
      await act(async () => {
        await vi.advanceTimersByTimeAsync(0);
      });
      expect(f.of("GET", "/api/v1/discover/pending")).toHaveLength(1);
      await act(async () => {
        await vi.advanceTimersByTimeAsync(4000);
      });
      expect(f.of("GET", "/api/v1/discover/pending")).toHaveLength(1);
      expect(screen.queryByRole("heading", { name: "Waiting on this network" })).toBeNull();
    } finally {
      view.unmount();
      vi.clearAllTimers();
      vi.useRealTimers();
    }
  });

  it("shows the server's error for a wrong code", async () => {
    const { services } = makeServices(
      settingsRoutes({
        "POST /api/v1/pair/approve": () => ({
          status: 404,
          body: { error: { kind: "not_found", message: "No pairing with that code.", fix: "Run cadenza login again for a new code." } },
        }),
      }),
    );
    renderWith(<SettingsPage params={{ "*": "clients" }} />, services);
    expect(await screen.findByText("None paired yet.")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Pair a CLI" }));
    fireEvent.change(screen.getByLabelText("Code"), { target: { value: "AAA-BBB" } });
    fireEvent.change(screen.getByLabelText("Computer name"), { target: { value: "x" } });
    fireEvent.click(screen.getByRole("button", { name: "Approve" }));
    expect(await screen.findByText("No pairing with that code.")).toBeTruthy();
  });

  it("opens a machine: revokes a session, renames, mutes and removes it", async () => {
    let sessions = [session("s_1", "m_1", { repo: "github.com/acme/shop" })];
    let mutes: unknown[] = [];
    const { services, f } = makeServices(
      settingsRoutes({
        "GET /api/v1/machines": () => ({ body: { machines: [machine("m_1", "vm-01")] } }),
        "GET /api/v1/sessions": () => ({ body: { sessions } }),
        "GET /api/v1/mutes": () => ({ body: { mutes } }),
        "DELETE /api/v1/sessions/s_1": () => {
          sessions = [];
          return {};
        },
        "POST /api/v1/machines/m_1/rename": () => ({}),
        "POST /api/v1/mutes": () => {
          mutes = [{ id: "mu_1", scope: "machine", subject_id: "m_1", created_at: 1 }];
          return { body: mutes[0] };
        },
        "DELETE /api/v1/machines/m_1": () => ({}),
      }),
    );
    renderWith(<SettingsPage params={{ "*": "clients" }} />, services);
    fireEvent.click(await screen.findByRole("button", { name: /vm-01 1 session/ }));
    const dialog = screen.getByRole("dialog", { name: "vm-01" });
    fireEvent.click(within(dialog).getByRole("button", { name: "Revoke Claude Code · 1" }));
    const confirm = screen.getByRole("dialog", { name: "Revoke Claude Code · 1?" });
    // The second click of a double click on "Revoke" is no answer.
    const revoke = within(confirm).getByRole<HTMLButtonElement>("button", { name: "Revoke" });
    fireEvent.click(revoke, { detail: 2 });
    expect(revoke.disabled).toBe(false); // it would be while it runs
    fireEvent.click(revoke);
    await waitFor(() => expect(f.of("DELETE", "/api/v1/sessions/s_1")).toHaveLength(1));
    expect(await within(dialog).findByText("No live sessions.")).toBeTruthy();

    fireEvent.click(within(dialog).getByRole("button", { name: "Rename" }));
    fireEvent.change(within(dialog).getByLabelText("New name for vm-01"), { target: { value: "build-box" } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/machines/m_1/rename")[0]?.body).toEqual({ name: "build-box" }));

    const mute = within(dialog).getByRole("switch", { name: "Mute requests from vm-01" });
    expect(mute.getAttribute("aria-checked")).toBe("false");
    fireEvent.click(mute);
    await waitFor(() => expect(mute.getAttribute("aria-checked")).toBe("true"));
    expect(f.of("POST", "/api/v1/mutes")[0]!.body).toEqual({ scope: "machine", subject_id: "m_1" });

    const ask = within(dialog).getByRole("button", { name: "Remove vm-01" });
    fireEvent.mouseDown(ask, { detail: 1 });
    fireEvent.click(ask, { detail: 1 });
    expect(f.of("DELETE", "/api/v1/machines/m_1")).toHaveLength(0);
    expect(within(dialog).getByText(/its open requests close/)).toBeTruthy();
    const sure = within(screen.getByRole("group", { name: "Remove vm-01" })).getByRole<HTMLButtonElement>("button", { name: "Remove" });
    fireEvent.click(sure, { detail: 2 });
    expect(sure.disabled).toBe(false);
    fireEvent.click(sure);
    await waitFor(() => expect(f.of("DELETE", "/api/v1/machines/m_1")).toHaveLength(1));
    expect(await screen.findByText(/Removed vm-01/)).toBeTruthy();
  });

  it("says why a rename did not happen: no name, or a name another computer has", async () => {
    const { services, f } = makeServices(
      settingsRoutes({
        "GET /api/v1/machines": () => ({ body: { machines: [machine("m_1", "vm-01"), machine("m_2", "vm-03")] } }),
        "POST /api/v1/machines/m_1/rename": () => ({
          status: 409,
          body: { error: { kind: "conflict", message: "another computer is already called vm-03" } },
        }),
      }),
    );
    renderWith(<SettingsPage params={{ "*": "clients" }} />, services);
    fireEvent.click(await screen.findByRole("button", { name: /^vm-01 / }));
    const dialog = screen.getByRole("dialog", { name: "vm-01" });
    fireEvent.click(within(dialog).getByRole("button", { name: "Rename" }));
    const field = within(dialog).getByLabelText("New name for vm-01");
    fireEvent.change(field, { target: { value: "  " } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
    expect(await within(dialog).findByText("Type a name first.")).toBeTruthy();
    expect(f.of("POST", "/api/v1/machines/m_1/rename")).toHaveLength(0);
    fireEvent.change(field, { target: { value: "vm-03" } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
    expect(await within(dialog).findByText("Another computer is already called vm-03.")).toBeTruthy();
  });

  it("doesn't say no CLI is paired when the list can't be loaded", async () => {
    const { services } = makeServices(
      settingsRoutes({ "GET /api/v1/machines": () => ({ status: 500, body: { error: { kind: "internal", message: "It broke." } } }) }),
    );
    renderWith(<SettingsPage params={{ "*": "clients" }} />, services);
    expect(await screen.findByText("It broke.")).toBeTruthy();
    expect(screen.queryByText("None paired yet.")).toBeNull();
    expect(screen.getByRole("button", { name: "Pair a CLI" })).toBeTruthy();
  });

  it("loads again when a machine changes on the server", async () => {
    let events: object[] = [];
    const { services, f } = makeServices({
      ...settingsRoutes(),
      "GET /api/v1/events": () => ({ body: { events, last: 1 + events.length } }),
    });
    onTestFinished(() => services.sync.stop());
    renderWith(<SettingsPage params={{ "*": "clients" }} />, services);
    await screen.findByText("None paired yet.");
    await act(() => services.sync.start());
    await waitFor(() => expect(services.sync.getState().connection).toBe("polling"));
    const before = f.of("GET", "/api/v1/machines").length;
    events = [{ seq: 2, kind: "machine.changed", ref: "m_1", at: 1 }];
    act(() => services.sync.reconnect());
    await waitFor(() => expect(f.of("GET", "/api/v1/machines").length).toBe(before + 1));
  });
});
