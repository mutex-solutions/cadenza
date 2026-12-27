import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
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
    expect(screen.getByText(/Mai wants to share an artifact/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Show title" }));
    expect(await screen.findByText(/“Roadmap”/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Always accept" }));
    await waitFor(() => expect(answered).toHaveBeenCalledWith(expect.objectContaining({ title: "Roadmap" }), "always"));
    expect(f.of("POST", "/api/v1/shared/c1/decide")[0]?.body).toEqual({ decision: "always" });
  });
  it("says what an invitation to an artifact itself gives, and what a block closes", () => {
    const { services } = makeServices({});
    renderWith(<RequestRow item={shared({ what: "original", kind: "canvas", role: "edit" })} onAnswered={() => {}} />, services);
    expect(screen.getByText(/Mai wants to share a note/)).toBeTruthy();
    expect(screen.getByText("You can edit it and view older versions. Everyone with access will see your name.")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Show title" })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Block and report" }));
    expect(screen.getByRole("dialog").textContent).toContain("You'll lose access to everything they shared");
  });
  it("says when each came, so two with the same words can be told apart", () => {
    const at = (min: number) => shared({ what: "original", kind: "canvas", role: "view", created_at: Date.now() - min * 60_000 });
    const { services } = makeServices({});
    renderWith(
      [5, 50].map((min) => <RequestRow key={min} item={at(min)} onAnswered={() => {}} />),
      services,
    );
    expect(screen.getAllByText(/min ago$/).map((when) => when.textContent)).toEqual(["5 min ago", "50 min ago"]);
  });
  it("fills the answer that promises nothing for later", () => {
    renderWith(<RequestRow item={shared()} onAnswered={() => {}} />, makeServices({}).services);
    const filled = screen.getAllByRole("button").filter((b) => b.classList.contains("pri"));
    expect(filled.map((b) => b.textContent)).toEqual(["Accept once"]);
  });
  it("warns when the sender looks like a contact", () => {
    const { services } = makeServices({});
    renderWith(<RequestRow item={shared({ from: { ...mai, looks_like: "mai.tran" } })} onAnswered={() => {}} />, services);
    expect(screen.getByRole("note").textContent).toContain("@mai.tran");
  });

  it("warns of somebody with a name a person you know had, says a former name, and never shows a bare @", () => {
    const { services } = makeServices({});
    const until = Date.now() + 40 * 86_400_000;
    const show = (from: object) => renderWith(<RequestRow item={shared({ from: { ...mai, ...from } })} onAnswered={() => {}} />, services);
    const first = show({ used_before: "Long Dinh", used_before_until: until });
    expect(screen.getByRole("note").textContent).toMatch(/^Long Dinh used this name until \w+( \d+)?\. This is somebody else\.$/);
    first.unmount();
    const second = show({ was: "maip", was_until: until });
    expect(screen.getByText(/^@mai on c\.test · was @maip until/)).toBeTruthy();
    second.unmount();
    show({ handle: "", name: "" });
    expect(screen.getByText(/^Someone on c\.test wants to share/)).toBeTruthy();
    expect(screen.getByRole("note").textContent).toMatch(/^No @name\./);
    fireEvent.click(screen.getByRole("button", { name: "Block and report" }));
    expect(screen.getByRole("dialog", { name: "Block and report Someone on c.test?" })).toBeTruthy();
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
    expect(dialog.textContent).toContain("You can undo the block, but not the report.");
    fireEvent.change(within(dialog).getByLabelText(/Reason for admins/), { target: { value: "  spam  " } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Block and report" }));
    await waitFor(() => expect(answered).toHaveBeenCalledWith(expect.objectContaining({ id: "c1" }), "block"));
    expect(f.of("POST", "/api/v1/shared/c1/decide")[0]?.body).toEqual({ decision: "block", reason: "spam" });
  });
  it("takes 1,000 characters of any kind, and with one more says so and blocks nobody", async () => {
    const { services, f } = makeServices({
      "POST /api/v1/shared/c1/decide": () => ({ body: shared({ state: "blocked" }) }),
    });
    renderWith(<RequestRow item={shared()} onAnswered={() => {}} />, services);
    fireEvent.click(screen.getByRole("button", { name: "Block and report" }));
    const dialog = screen.getByRole("dialog");
    const why = within(dialog).getByLabelText(/Reason for admins/) as HTMLTextAreaElement;
    const send = within(dialog).getByRole("button", { name: "Block and report" });
    expect(why.maxLength).toBe(-1); // a browser would cut, and count some characters twice
    fireEvent.change(why, { target: { value: "𠀀".repeat(1001) } });
    expect(within(dialog).getByRole("status").textContent).toContain("1,001 of 1,000 characters.");
    expect(why.getAttribute("aria-invalid")).toBe("true");
    fireEvent.click(send);
    expect(f.of("POST", "/api/v1/shared/c1/decide")).toHaveLength(0);
    fireEvent.change(why, { target: { value: "𠀀".repeat(1000) } });
    expect(within(dialog).queryByRole("status")).toBeNull();
    fireEvent.click(send);
    await waitFor(() => expect(f.of("POST", "/api/v1/shared/c1/decide")).toHaveLength(1));
    expect(f.of("POST", "/api/v1/shared/c1/decide")[0]?.body).toEqual({ decision: "block", reason: "𠀀".repeat(1000) });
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
