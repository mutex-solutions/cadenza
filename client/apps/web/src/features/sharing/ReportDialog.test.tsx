import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { ReportDialog } from "./ReportDialog.tsx";

describe("ReportDialog", () => {
  it("takes 1,000 characters of any kind, and with one more says so and sends nothing", async () => {
    const { services, f } = makeServices({ "POST /api/v1/shared/c1/report": () => ({ body: {} }) });
    const onClose = vi.fn();
    renderWith(<ReportDialog copy={{ id: "c1" }} title="Plan" onClose={onClose} />, services);
    expect(
      screen.getByText(
        /Admins get your name, your reason.*not its files.*unless they're the only admin.*Reporting won't remove it or block the sender/,
      ),
    ).toBeTruthy();
    const why = screen.getByLabelText(/Reason for admins/) as HTMLTextAreaElement;
    const send = screen.getByRole("button", { name: "Report" });
    expect(why.maxLength).toBe(-1); // a browser would cut, and count some characters twice
    fireEvent.change(why, { target: { value: "𠀀".repeat(1001) } });
    expect(screen.getByText(/1,001 of 1,000 characters\./)).toBeTruthy();
    fireEvent.click(send);
    expect(f.of("POST", "/api/v1/shared/c1/report")).toHaveLength(0);
    fireEvent.change(why, { target: { value: "𠀀".repeat(1000) } });
    fireEvent.click(send);
    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(f.of("POST", "/api/v1/shared/c1/report")[0]?.body).toEqual({ reason: "𠀀".repeat(1000) });
  });
});
