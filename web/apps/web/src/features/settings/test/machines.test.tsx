import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import SettingsPage from "../SettingsPage.tsx";
import { machine, session, settingsRoutes } from "./fixtures.ts";

afterEach(() => history.replaceState(null, "", "/"));

describe("Settings → Machines", () => {
  it("pairs a machine with a typed code and name", async () => {
    let machines = [machine("m_1", "vm-01")];
    const { services, f } = makeServices(
      settingsRoutes({
        "GET /v1/machines": () => ({ body: { machines } }),
        "POST /v1/pair/approve": (c) => {
          machines = [...machines, machine("m_2", (c.body as { name: string }).name)];
          return { body: { machine_id: "m_2", name: "vm-03" } };
        },
      }),
    );
    renderWith(<SettingsPage params={{}} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "+ Pair a machine" }));
    const dialog = screen.getByRole("dialog", { name: "Pair a machine" });
    const approve = within(dialog).getByRole("button", { name: "Approve" }) as HTMLButtonElement;
    expect(document.activeElement).toBe(within(dialog).getByLabelText("Code"));
    fireEvent.change(within(dialog).getByLabelText("Code"), { target: { value: "kq7 4xm" } });
    expect(approve.disabled).toBe(true);
    fireEvent.change(within(dialog).getByLabelText("Name"), { target: { value: " vm-03 " } });
    fireEvent.click(approve);
    expect(await screen.findByText(/vm-03 is paired/)).toBeTruthy();
    expect(f.of("POST", "/v1/pair/approve")[0]!.body).toEqual({ code: "KQ7-4XM", name: "vm-03" });
    expect(await screen.findByText("vm-03")).toBeTruthy();
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("opens Pair a machine filled in from the link cadenza login prints, then clears the link", async () => {
    history.replaceState(null, "", "/machines?pair=9a9-qfp&name=dev-laptop");
    const { services, f } = makeServices(
      settingsRoutes({ "POST /v1/pair/approve": () => ({ body: { machine_id: "m_2", name: "dev-laptop" } }) }),
    );
    renderWith(<SettingsPage params={{ "*": "machines" }} />, services);
    const dialog = await screen.findByRole("dialog", { name: "Pair a machine" });
    expect((within(dialog).getByLabelText("Code") as HTMLInputElement).value).toBe("9A9-QFP");
    expect(within(dialog).getByText(/ran/)).toBeTruthy();
    const details = within(dialog).getByLabelText("Machine details");
    expect(details.textContent).toContain("dev-laptop");
    expect(document.activeElement).not.toBe(within(dialog).getByRole("button", { name: "Approve" }));
    fireEvent.click(within(dialog).getByRole("button", { name: "Approve" }));
    expect(await screen.findByText(/dev-laptop is paired/)).toBeTruthy();
    expect(f.of("POST", "/v1/pair/approve")[0]!.body).toEqual({ code: "9A9-QFP", name: "dev-laptop" });
    expect(window.location.search).toBe("");
  });

  it("shows the server's error for a wrong code", async () => {
    const { services } = makeServices(
      settingsRoutes({
        "POST /v1/pair/approve": () => ({
          status: 404,
          body: { error: { kind: "not_found", message: "No pairing with that code.", fix: "Run cadenza login again for a new code." } },
        }),
      }),
    );
    renderWith(<SettingsPage params={{}} />, services);
    expect(await screen.findByText("None paired yet.")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "+ Pair a machine" }));
    fireEvent.change(screen.getByLabelText("Code"), { target: { value: "AAA-BBB" } });
    fireEvent.change(screen.getByLabelText("Name"), { target: { value: "x" } });
    fireEvent.click(screen.getByRole("button", { name: "Approve" }));
    expect(await screen.findByText("No pairing with that code.")).toBeTruthy();
  });

  it("opens a machine: revokes a session, renames, mutes and removes it", async () => {
    let sessions = [session("s_1", "m_1", { repo: "github.com/acme/shop" })];
    let mutes: unknown[] = [];
    const { services, f } = makeServices(
      settingsRoutes({
        "GET /v1/machines": () => ({ body: { machines: [machine("m_1", "vm-01")] } }),
        "GET /v1/sessions": () => ({ body: { sessions } }),
        "GET /v1/mutes": () => ({ body: { mutes } }),
        "DELETE /v1/sessions/s_1": () => {
          sessions = [];
          return {};
        },
        "POST /v1/machines/m_1/rename": () => ({}),
        "POST /v1/mutes": () => {
          mutes = [{ id: "mu_1", scope: "machine", subject_id: "m_1", created_at: 1 }];
          return { body: mutes[0] };
        },
        "DELETE /v1/machines/m_1": () => ({}),
      }),
    );
    renderWith(<SettingsPage params={{}} />, services);
    fireEvent.click(await screen.findByRole("button", { name: /vm-01 1 session/ }));
    const dialog = screen.getByRole("dialog", { name: "vm-01" });
    fireEvent.click(within(dialog).getByRole("button", { name: "Revoke Claude Code in github.com/acme/shop" }));
    const confirm = screen.getByRole("dialog", { name: "Revoke Claude Code in github.com/acme/shop?" });
    expect(f.of("DELETE", "/v1/sessions/s_1")).toHaveLength(0);
    fireEvent.click(within(confirm).getByRole("button", { name: "Revoke" }));
    await waitFor(() => expect(f.of("DELETE", "/v1/sessions/s_1")).toHaveLength(1));
    expect(await within(dialog).findByText("No live sessions.")).toBeTruthy();

    fireEvent.click(within(dialog).getByRole("button", { name: "Rename" }));
    fireEvent.change(within(dialog).getByLabelText("New name for vm-01"), { target: { value: "build-box" } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
    await waitFor(() => expect(f.of("POST", "/v1/machines/m_1/rename")[0]?.body).toEqual({ name: "build-box" }));

    const mute = within(dialog).getByRole("switch", { name: "Mute requests from vm-01" });
    expect(mute.getAttribute("aria-checked")).toBe("false");
    fireEvent.click(mute);
    await waitFor(() => expect(mute.getAttribute("aria-checked")).toBe("true"));
    expect(f.of("POST", "/v1/mutes")[0]!.body).toEqual({ scope: "machine", subject_id: "m_1" });

    fireEvent.click(within(dialog).getByRole("button", { name: "Remove vm-01" }));
    expect(f.of("DELETE", "/v1/machines/m_1")).toHaveLength(0);
    fireEvent.click(within(screen.getByRole("group", { name: "Remove vm-01" })).getByRole("button", { name: "Remove" }));
    await waitFor(() => expect(f.of("DELETE", "/v1/machines/m_1")).toHaveLength(1));
    expect(await screen.findByText(/Removed vm-01/)).toBeTruthy();
  });

  it("loads again when a machine changes on the server", async () => {
    const { services, f } = makeServices(settingsRoutes());
    renderWith(<SettingsPage params={{}} />, services);
    await screen.findByText("None paired yet.");
    await act(async () => {
      (services.sync as unknown as { o: { onEvent: (e: unknown) => void } }).o.onEvent({ seq: 1, kind: "machine.changed", at: 1 });
    });
    await waitFor(() => expect(f.of("GET", "/v1/machines").length).toBe(2));
  });
});
