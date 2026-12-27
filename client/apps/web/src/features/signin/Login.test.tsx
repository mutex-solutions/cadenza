import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { Login } from "./Login.tsx";
import { onServerComputer } from "./where.ts";

describe("password sign-in page", () => {
  it("says Sign in on the heading and button", () => {
    const { services } = makeServices({});
    renderWith(<Login setup={false} onDone={() => {}} />, services);
    expect(screen.getByRole("heading", { name: "Sign in" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Sign in" })).toBeTruthy();
  });
});

describe("first-run setup page", () => {
  it("says the length up front and where the setup token is", () => {
    const { services } = makeServices({});
    renderWith(<Login setup onDone={() => {}} />, services);
    expect(screen.getByText("At least 10 characters.")).toBeTruthy();
    expect(screen.getByText(/Not needed here/)).toBeTruthy();
  });

  it("asks for the setup token when the server says it needs it, whatever the page's address", async () => {
    // Tests run at localhost, as a browser in front of a container's published port does.
    const setup = vi.fn(() => ({ body: { token: "t", expires_at: "" } }));
    const { services } = makeServices({ "POST /api/v1/auth/setup": setup });
    const done = vi.fn();
    renderWith(<Login setup tokenNeeded onDone={done} />, services);
    expect(screen.getByText(/Needed here/)).toBeTruthy();
    expect(screen.queryByText(/Not needed here/)).toBeNull();
    fireEvent.change(screen.getByLabelText("Password"), { target: { value: "correct horse battery" } });
    fireEvent.change(screen.getByLabelText("Type it again"), { target: { value: "correct horse battery" } });
    fireEvent.click(screen.getByRole("button", { name: "Save password" }));
    expect(screen.getByRole("alert").textContent).toBe("Enter the setup token.");
    expect(setup).not.toHaveBeenCalled();
    fireEvent.change(screen.getByLabelText("Setup token"), { target: { value: " cz_setup_abc " } });
    fireEvent.click(screen.getByRole("button", { name: "Save password" }));
    await waitFor(() => expect(done).toHaveBeenCalled());
    expect(setup).toHaveBeenCalledTimes(1);
  });

  it("knows the server's own computer by its loopback address", () => {
    expect(onServerComputer("localhost")).toBe(true);
    expect(onServerComputer("127.0.0.1")).toBe(true);
    expect(onServerComputer("192.168.1.20")).toBe(false);
    expect(onServerComputer("studio.local")).toBe(false);
  });
});

describe("where the password will work", () => {
  it("is said with the form, not after it, with Docker or from another computer", () => {
    const { services, f } = makeServices({});
    renderWith(<Login setup local tokenNeeded onDone={() => {}} />, services);
    const note = screen.getByText(/only on the server's own computer.*With Docker it usually works nowhere.*stay signed in/i);
    expect(note.textContent).toMatch(/Approve by code: Settings → Clients.*Home network: Settings → Server → Security$/);
    expect(screen.getByText(/Needed here/).textContent).toContain("docker compose logs cadenza");
    expect(f.calls).toHaveLength(0);
  });

  it("is said on the server's own computer", () => {
    renderWith(<Login setup local onDone={() => {}} />, makeServices({}).services);
    expect(screen.getByText(/only on this computer/)).toBeTruthy();
    expect(screen.getByText("Settings → Clients")).toBeTruthy();
    expect(screen.getByText("Settings → Server → Security")).toBeTruthy();
  });

  it("is everywhere on a Public server, so nothing is said", () => {
    renderWith(<Login setup tokenNeeded onDone={() => {}} />, makeServices({}).services);
    expect(screen.queryByText(/only on the server|only on this computer|Settings → Clients/)).toBeNull();
  });
});

describe("choosing the first password", () => {
  it("shows one problem at a time: the current one", async () => {
    const { services } = makeServices({
      "POST /api/v1/auth/setup": () => ({ status: 400, body: { error: { kind: "invalid", message: "the password is too short" } } }),
    });
    renderWith(<Login setup onDone={() => {}} />, services);
    const type = (label: string, value: string) => fireEvent.change(screen.getByLabelText(label), { target: { value } });
    type("Password", "short");
    type("Type it again", "short");
    fireEvent.click(screen.getByRole("button", { name: "Save password" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/too short/));
    type("Type it again", "other");
    fireEvent.click(screen.getByRole("button", { name: "Save password" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toMatch(/different/));
    expect(screen.queryByText(/too short/)).toBeNull();
  });
});
