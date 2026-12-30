import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it, onTestFinished, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { words } from "../../app/unsentStore.ts";
import { AccountData } from "./AccountSettings.tsx";
import { DeleteAccount } from "./DeleteAccount.tsx";
import { meOwner } from "./fixtures.ts";
import { EXPORT_POLL_MS } from "./useExportDownload.ts";

const member = { owner_id: "o_2", role: "member", email: "Sam@acme.dev", name: "Sam", mode: "public" };
const stale = {
  status: 403,
  body: { error: { kind: "forbidden", message: "this needs a sign-in from the last 10 minutes" } },
};

function open() {
  fireEvent.click(screen.getByRole("button", { name: "Delete account" }));
  return screen.getByRole("dialog", { name: "Delete account?" });
}

describe("Settings → Data → Delete account", () => {
  it("is in Settings → Data for a member, never for the owner", () => {
    const { services } = makeServices({});
    const { unmount } = renderWith(<AccountData me={member} onDeleted={() => {}} />, services);
    expect(screen.getByRole("button", { name: "Delete account" })).toBeTruthy();
    unmount();
    renderWith(<AccountData me={meOwner} onDeleted={() => {}} />, services);
    expect(screen.queryByRole("button", { name: "Delete account" })).toBeNull();
  });

  it("deletes only once the email is typed, then signs out here", async () => {
    const onDeleted = vi.fn();
    const { services, f } = makeServices({ "POST /api/v1/account/delete": () => ({ body: {} }) });
    renderWith(<DeleteAccount me={member} onDeleted={onDeleted} />, services);
    const dlg = open();
    expect(within(dlg).getByRole("link", { name: "Export everything first" }).getAttribute("href")).toMatch(
      /^\/api\/v1\/account\/export\?id=/,
    );
    const go = within(dlg).getByRole("button", { name: "Delete account" }) as HTMLButtonElement;
    expect(go.disabled).toBe(true);
    fireEvent.change(within(dlg).getByLabelText("Type Sam@acme.dev to confirm"), { target: { value: "sam@acme.dev " } });
    expect(go.disabled).toBe(false);
    fireEvent.click(go);
    await waitFor(() => expect(onDeleted).toHaveBeenCalledTimes(1));
    expect(f.of("POST", "/api/v1/account/delete")).toHaveLength(1);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("asks again for a drawing saved after the dialog opened", async () => {
    const { services, f } = makeServices({ "POST /api/v1/account/delete": () => ({ body: {} }) });
    renderWith(<DeleteAccount me={member} onDeleted={vi.fn()} />, services);
    const dlg = open();
    fireEvent.change(within(dlg).getByRole("textbox"), { target: { value: member.email } });
    words.keep("home", "drawing", "late", "{}");
    onTestFinished(() => words.drop("home", "drawing", "late"));
    const remove = within(dlg).getByRole("button", { name: "Delete account" });
    await act(async () => {
      fireEvent.click(remove);
    });
    expect(f.of("POST", "/api/v1/account/delete")).toHaveLength(0);
    expect(dlg.textContent).toContain("Not sent yet: 1 drawing.");
    fireEvent.click(remove);
    await waitFor(() => expect(f.of("POST", "/api/v1/account/delete")).toHaveLength(1));
  });

  it("names what was not sent yet, which no export has", () => {
    words.keep("home", "drawing", "new", "{}");
    onTestFinished(() => words.drop("home", "drawing", "new"));
    renderWith(<DeleteAccount me={member} onDeleted={() => {}} />, makeServices({}).services);
    expect(open().textContent).toContain("Not sent yet: 1 drawing. Deleting your account deletes it from this browser.");
  });

  it("says when the export it offers first lacks files", async () => {
    vi.useFakeTimers();
    try {
      const { services } = makeServices({
        "GET /api/v1/account/export/status": () => ({ body: { state: "done", files: 1, missing_files: 1 } }),
      });
      renderWith(<DeleteAccount me={member} onDeleted={() => {}} />, services);
      const link = within(open()).getByRole("link", { name: "Export everything first" });
      link.addEventListener("click", (e) => e.preventDefault()); // jsdom can't download
      fireEvent.click(link);
      await act(() => vi.advanceTimersByTimeAsync(EXPORT_POLL_MS));
      expect(screen.getByRole("status").textContent).toContain("1 file is missing or damaged");
      expect(screen.getByRole("status").textContent).toContain("Before you delete this account, import the export or open it");
    } finally {
      vi.useRealTimers();
    }
  });

  it("waits with deleting until the export it started has ended", async () => {
    vi.useFakeTimers();
    try {
      let state = "running";
      const { services } = makeServices({
        "GET /api/v1/account/export/status": () => ({ body: { state, files: 1, missing_files: 0 } }),
      });
      renderWith(<DeleteAccount me={member} onDeleted={() => {}} />, services);
      const dlg = open();
      const go = within(dlg).getByRole("button", { name: "Delete account" }) as HTMLButtonElement;
      fireEvent.change(within(dlg).getByLabelText(/to confirm/), { target: { value: "Sam@acme.dev" } });
      expect(go.disabled).toBe(false);
      const link = within(dlg).getByRole("link", { name: "Export everything first" });
      link.addEventListener("click", (e) => e.preventDefault()); // jsdom can't download
      fireEvent.click(link);
      expect(go.disabled).toBe(true);
      expect(screen.getByRole("status").textContent).toContain("You can delete the account when the export has ended.");
      await act(() => vi.advanceTimersByTimeAsync(EXPORT_POLL_MS));
      expect(go.disabled).toBe(true);
      state = "done";
      await act(() => vi.advanceTimersByTimeAsync(EXPORT_POLL_MS));
      expect(go.disabled).toBe(false);
      expect(screen.getByRole("status").textContent).not.toContain("You can delete the account when");
    } finally {
      vi.useRealTimers();
    }
  });

  it("offers Sign in again when the sign-in is older than 10 minutes, and comes back to Settings → Data", async () => {
    const go = vi.fn();
    const onDeleted = vi.fn();
    const { services } = makeServices({ "POST /api/v1/account/delete": () => stale, "POST /api/v1/auth/logout": () => ({ body: {} }) });
    renderWith(<DeleteAccount me={member} onDeleted={onDeleted} go={go} />, services);
    const dlg = open();
    fireEvent.change(within(dlg).getByLabelText(/to confirm/), { target: { value: "Sam@acme.dev" } });
    fireEvent.click(within(dlg).getByRole("button", { name: "Delete account" }));
    fireEvent.click(await within(dlg).findByRole("button", { name: "Sign in again" }));
    await waitFor(() => expect(go).toHaveBeenCalledWith("/signin?return=%2Fsettings%2Fdata"));
    expect(onDeleted).not.toHaveBeenCalled();
  });

  it("shows other refusals without Sign in again", async () => {
    const { services } = makeServices({
      "POST /api/v1/account/delete": () => ({
        status: 400,
        body: { error: { kind: "invalid", message: "type your email address to confirm" } },
      }),
    });
    renderWith(<DeleteAccount me={member} onDeleted={() => {}} />, services);
    const dlg = open();
    fireEvent.change(within(dlg).getByLabelText(/to confirm/), { target: { value: "Sam@acme.dev" } });
    fireEvent.click(within(dlg).getByRole("button", { name: "Delete account" }));
    expect(await within(dlg).findByText(/type your email/i)).toBeTruthy();
    expect(within(dlg).queryByRole("button", { name: "Sign in again" })).toBeNull();
  });
});
