import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { PublishRequests } from "./PublishRequests.tsx";

describe("PublishRequests", () => {
  it("allows an agent's request, in the artifact page's words, and says what happened", async () => {
    const req = {
      id: "r1",
      artifact_id: "t_1",
      title: "Plan",
      session_id: "s",
      machine_id: "m",
      agent: "Codex",
      dest: "host",
      host: "Mutex",
      status: "open",
      created_at: 0,
    };
    const { services, f } = makeServices({
      "GET /api/v1/publish-requests": () => ({ body: { requests: [req] } }),
      "POST /api/v1/publish-requests/r1/decide": () => ({ body: { status: "published" } }),
    });
    renderWith(<PublishRequests />, services);
    expect(await screen.findByText("Codex asks to publish “Plan” to Mutex")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Don't allow" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Allow publishing" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/publish-requests/r1/decide")[0]?.body).toEqual({ decision: "allow" }));
    await waitFor(() => expect(services.toaster.getState()?.text ?? "").toBe("Allowed. Published to Mutex"));
  });
});
