import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { MAX_REPORT_REASON } from "@cadenza/app-state";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { mai, shared } from "./fixtures.ts";
import { RequestRow } from "./RequestRow.tsx";

describe("RequestRow", () => {
  it("hides the title until asked, then answers", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/shared/c1/title": () => ({ body: { title: "Roadmap" } }),
      "POST /api/v1/shared/c1/decide": () => ({ body: shared({ state: "accepted" }) }),
    });
    const answered = vi.fn();
    renderWith(<RequestRow item={shared()} onAnswered={answered} />, services);
    expect(screen.getByText(/Mai wants to share a post/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Show title" }));
    expect(await screen.findByText(/“Roadmap”/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Always accept" }));
    await waitFor(() => expect(answered).toHaveBeenCalledWith(expect.objectContaining({ title: "Roadmap" }), "always"));
    expect(f.of("POST", "/api/v1/shared/c1/decide")[0]?.body).toEqual({ decision: "always" });
  });
  it("warns when the sender looks like a contact", () => {
    const { services } = makeServices({});
    renderWith(<RequestRow item={shared({ from: { ...mai, looks_like: "mai.tran" } })} onAnswered={() => {}} />, services);
    expect(screen.getByRole("note").textContent).toContain("@mai.tran");
  });

  it("asks before Block and report, and sends the reason", async () => {
    const { services, f } = makeServices({
      "POST /api/v1/shared/c1/decide": () => ({ body: shared({ state: "blocked" }) }),
    });
    const answered = vi.fn();
    renderWith(<RequestRow item={shared()} onAnswered={answered} />, services);
    fireEvent.click(screen.getByRole("button", { name: "Block and report" }));
    const dialog = screen.getByRole("dialog", { name: /^Block and report @/ });
    expect(f.of("POST", "/api/v1/shared/c1/decide")).toHaveLength(0);
    expect((within(dialog).getByLabelText(/Why\?/) as HTMLTextAreaElement).maxLength).toBe(MAX_REPORT_REASON);
    fireEvent.change(within(dialog).getByLabelText(/Why\?/), { target: { value: "  spam  " } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Block and report" }));
    await waitFor(() => expect(answered).toHaveBeenCalledWith(expect.objectContaining({ id: "c1" }), "block"));
    expect(f.of("POST", "/api/v1/shared/c1/decide")[0]?.body).toEqual({ decision: "block", reason: "spam" });
  });
  it("blocks nobody on Cancel", () => {
    const { services, f } = makeServices({});
    renderWith(<RequestRow item={shared()} onAnswered={() => {}} />, services);
    fireEvent.click(screen.getByRole("button", { name: "Block and report" }));
    fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(f.of("POST", "/api/v1/shared/c1/decide")).toHaveLength(0);
  });
});
