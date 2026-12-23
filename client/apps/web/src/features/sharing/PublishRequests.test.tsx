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
    expect(services.toaster.getState()?.undo).toBeUndefined();
    expect(screen.queryByText(/own words/)).toBeNull();
  });

  it("shows the agent's reason as plain text, marked unchecked, and takes back a no", async () => {
    const req = {
      ...{ id: "r1", artifact_id: "t_1", title: "Plan", session_id: "s", machine_id: "m", agent: "Codex" },
      ...{ dest: "person", to: "@mai", status: "open", created_at: 0, reason: "<b>finance</b> asked" },
    };
    let requests = [req];
    const { services } = makeServices({
      "GET /api/v1/publish-requests": () => ({ body: { requests } }),
      "POST /api/v1/publish-requests/r1/decide": () => {
        requests = [];
        return { body: { status: "denied" } };
      },
      "POST /api/v1/publish-requests/r1/undo": () => {
        requests = [req];
        return { body: {} };
      },
    });
    renderWith(<PublishRequests />, services);
    expect(await screen.findByText("<b>finance</b> asked")).toBeTruthy();
    expect(screen.getByText(/own words, not checked/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Don't allow" }));
    await waitFor(() => expect(screen.queryByText("<b>finance</b> asked")).toBeNull());
    expect(services.toaster.getState()?.text).toBe("Not sent. Codex is told no");
    services.toaster.undo();
    expect(await screen.findByText("<b>finance</b> asked")).toBeTruthy();
  });
});
