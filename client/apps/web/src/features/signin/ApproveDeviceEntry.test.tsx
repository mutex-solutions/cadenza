import { fireEvent, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { ApproveDeviceEntry } from "./ApproveDeviceEntry.tsx";

describe("Approving a phone or browser from Clients", () => {
  it("takes the code, shows what asked, and says who was signed in", async () => {
    const found = { id: "r1", name: "Fold", code: "KQ7-4XM", kind: "phone", created_at: Date.now(), expires: 0 };
    const { services, f } = makeServices({
      "POST /api/v1/trusted-devices/lookup": () => ({ body: found }),
      "POST /api/v1/trusted-devices/approve": () => ({ body: {} }),
    });
    const say = vi.fn();
    renderWith(<ApproveDeviceEntry say={say} />, services);
    expect(screen.getByRole("link", { name: "Account" }).getAttribute("href")).toBe("/settings/account");
    fireEvent.click(screen.getByRole("button", { name: "Approve a phone or browser" }));
    fireEvent.change(screen.getByLabelText("Code on the new device"), { target: { value: "kq7-4xm" } });
    fireEvent.click(screen.getByRole("button", { name: "Continue" }));
    fireEvent.click(await screen.findByRole("button", { name: "Approve" }));
    await vi.waitFor(() => expect(say).toHaveBeenCalledWith("Fold is signed in to your account"));
    expect(f.of("POST", "/api/v1/trusted-devices/approve")[0]!.body).toEqual({ code: "KQ7-4XM" });
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});
