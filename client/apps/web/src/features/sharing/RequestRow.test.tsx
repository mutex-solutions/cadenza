import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { mai, shared } from "./fixtures.ts";
import { RequestRow } from "./RequestRow.tsx";

describe("RequestRow", () => {
  it("hides the title until asked, then answers", async () => {
    const { services, f } = makeServices({
      "GET /v1/shared/c1/title": () => ({ body: { title: "Roadmap" } }),
      "POST /v1/shared/c1/decide": () => ({ body: shared({ state: "accepted" }) }),
    });
    const answered = vi.fn();
    renderWith(<RequestRow item={shared()} onAnswered={answered} />, services);
    expect(screen.getByText(/Mai wants to share a post/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Show title" }));
    expect(await screen.findByText(/“Roadmap”/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Always accept" }));
    await waitFor(() => expect(answered).toHaveBeenCalledWith(expect.objectContaining({ title: "Roadmap" }), "always"));
    expect(f.of("POST", "/v1/shared/c1/decide")[0]?.body).toEqual({ decision: "always" });
  });
  it("warns when the sender looks like a contact", () => {
    const { services } = makeServices({});
    renderWith(<RequestRow item={shared({ from: { ...mai, looks_like: "mai.tran" } })} onAnswered={() => {}} />, services);
    expect(screen.getByRole("note").textContent).toContain("@mai.tran");
  });
});
