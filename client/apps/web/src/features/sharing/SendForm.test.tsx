import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { host, sent } from "./fixtures.ts";
import { SendForm } from "./SendForm.tsx";

describe("SendForm", () => {
  it("sends to a handle, here or through a host", async () => {
    const { services, f } = makeServices({ "POST /api/v1/artifacts/t_1/send": () => ({ body: sent({ audience: "person" }) }) });
    const done = vi.fn();
    renderWith(<SendForm id="t_1" hosts={[host()]} onDone={done} />, services);
    fireEvent.change(screen.getByLabelText("Email or @handle"), { target: { value: " @bao " } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    await waitFor(() => expect(done).toHaveBeenCalled());
    expect(f.of("POST", "/api/v1/artifacts/t_1/send")[0]?.body).toEqual({ to: "@bao" });
  });
  it("sends the round chosen", async () => {
    const { services, f } = makeServices({ "POST /api/v1/artifacts/t_1/send": () => ({ body: sent({ audience: "person" }) }) });
    renderWith(<SendForm id="t_1" hosts={[host()]} version={2} onDone={() => {}} />, services);
    fireEvent.change(screen.getByLabelText("Email or @handle"), { target: { value: "@bao" } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t_1/send")[0]?.body).toEqual({ to: "@bao", version: 2 }));
  });
});
