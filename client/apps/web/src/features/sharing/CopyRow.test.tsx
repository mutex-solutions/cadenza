import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { CopyRow } from "./CopyRow.tsx";
import { sent } from "./fixtures.ts";

describe("CopyRow", () => {
  it("updates a copy that is behind, keeps it in sync, and removes it", async () => {
    const { services, f } = makeServices({
      "POST /api/v1/copies/sc1/update": () => ({ body: sent() }),
      "POST /api/v1/copies/sc1/sync": () => ({ body: sent() }),
      "DELETE /api/v1/copies/sc1": () => ({ body: {} }),
    });
    const changed = vi.fn();
    renderWith(<CopyRow copy={sent({ behind: 2 })} onChanged={changed} />, services);
    expect(screen.getByText(/2 versions behind/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Update copy" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/copies/sc1/update")).toHaveLength(1));
    fireEvent.click(screen.getByRole("switch", { name: "Keep the copy on Mutex in sync" }));
    expect(screen.getByText("Keep in sync will update this copy to version 3.")).toBeTruthy();
    expect(f.of("POST", "/api/v1/copies/sc1/sync")).toHaveLength(0);
    fireEvent.click(screen.getByRole("button", { name: "Turn on" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/copies/sc1/sync")[0]?.body).toEqual({ sync: true }));
    fireEvent.click(screen.getByRole("button", { name: "Remove copy" }));
    await waitFor(() => expect(changed).toHaveBeenCalledTimes(3));
  });
  it("cancels turning sync on for a behind copy without calling the server", () => {
    const { services, f } = makeServices({});
    renderWith(<CopyRow copy={sent({ behind: 1 })} onChanged={() => {}} />, services);
    fireEvent.click(screen.getByRole("switch", { name: "Keep the copy on Mutex in sync" }));
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.queryByText(/Keep in sync will update/)).toBeNull();
    expect(f.of("POST", "/api/v1/copies/sc1/sync")).toHaveLength(0);
  });
  it("turns sync on immediately when the copy is up to date", async () => {
    const { services, f } = makeServices({ "POST /api/v1/copies/sc1/sync": () => ({ body: sent({ sync: "auto" }) }) });
    renderWith(<CopyRow copy={sent()} onChanged={() => {}} />, services);
    fireEvent.click(screen.getByRole("switch", { name: "Keep the copy on Mutex in sync" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/copies/sc1/sync")[0]?.body).toEqual({ sync: true }));
  });
  it("says a current copy is up to date, and links to it", () => {
    const { services } = makeServices({});
    renderWith(<CopyRow copy={sent()} onChanged={() => {}} />, services);
    expect(screen.getByText(/up to date/)).toBeTruthy();
    expect((screen.getByRole("textbox", { name: "Link on Mutex" }) as HTMLInputElement).value).toBe("https://mutex.test/p/x");
  });
  it("shows a person's copy as Sent, never declined", () => {
    const { services } = makeServices({});
    renderWith(
      <CopyRow copy={sent({ audience: "person", to: "@bao", state: "declined", link: undefined })} onChanged={() => {}} />,
      services,
    );
    expect(screen.getByText(/^Sent/)).toBeTruthy();
    expect(screen.queryByText(/declined/i)).toBeNull();
  });
  it("says a copy to someone new went as a request, never that they still have to accept (F-15, R72)", () => {
    const { services } = makeServices({});
    renderWith(
      <CopyRow copy={sent({ audience: "person", to: "bob@acme.dev", state: "pending", link: undefined })} onChanged={() => {}} />,
      services,
    );
    expect(screen.getByText(/^Sent to bob@acme.dev as a request · v1/)).toBeTruthy();
    expect(screen.queryByText(/to accept/)).toBeNull();
  });
});
