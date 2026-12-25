import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { ReportDialog } from "./ReportDialog.tsx";

describe("ReportDialog", () => {
  it("takes 1,000 characters of any kind, and with one more says so and sends nothing", async () => {
    const { services, f } = makeServices({ "POST /api/v1/shared/c1/report": () => ({ body: {} }) });
    const onClose = vi.fn();
    renderWith(<ReportDialog copy={{ id: "c1" }} title="Plan" onClose={onClose} />, services);
    const why = screen.getByLabelText(/Why\?/) as HTMLTextAreaElement;
    const send = screen.getByRole("button", { name: "Report" });
    expect(why.maxLength).toBe(-1); // a browser would cut, and count some characters twice
    fireEvent.change(why, { target: { value: "𠀀".repeat(1001) } });
    expect(screen.getByText(/At most 1,000 characters fit here, and this is 1,001\./)).toBeTruthy();
    fireEvent.click(send);
    expect(f.of("POST", "/api/v1/shared/c1/report")).toHaveLength(0);
    fireEvent.change(why, { target: { value: "𠀀".repeat(1000) } });
    fireEvent.click(send);
    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(f.of("POST", "/api/v1/shared/c1/report")[0]?.body).toEqual({ reason: "𠀀".repeat(1000) });
  });
});
