import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { mai } from "./fixtures.ts";
import { PeopleSection } from "./PeopleSection.tsx";

describe("PeopleSection", () => {
  it("explains an invalid handle and confirms a save with Enter", async () => {
    const people = { handle: "long", who_can_send: "approve", contacts: [], blocked: [], sent_to: [] };
    const { services, f } = makeServices({
      "GET /api/v1/people": () => ({ body: people }),
      "POST /api/v1/people": () => ({ body: { ...people, handle: "new.name" } }),
    });
    renderWith(<PeopleSection />, services);
    const input = await screen.findByLabelText(/Your handle/);
    expect(screen.queryByText("Mentions by agents")).toBeNull();
    input.focus();
    fireEvent.change(input, { target: { value: "Bad Handle!" } });
    fireEvent.keyDown(input, { key: "Enter" });
    expect(screen.getByRole("alert").textContent).toMatch(/lowercase/);
    expect(f.of("POST", "/api/v1/people")).toHaveLength(0);
    input.focus();
    fireEvent.change(input, { target: { value: "new.name" } });
    fireEvent.keyDown(input, { key: "Enter" });
    expect(await screen.findByText("Handle saved")).toBeTruthy();
    expect(f.of("POST", "/api/v1/people")).toHaveLength(1);
  });

  it("says where to share when an email address is typed as the handle", async () => {
    const people = { handle: "", who_can_send: "approve", contacts: [], blocked: [], sent_to: [] };
    const { services, f } = makeServices({ "GET /api/v1/people": () => ({ body: people }) });
    renderWith(<PeopleSection />, services);
    const input = await screen.findByLabelText(/Your name here\. People send to you as @handle\./);
    expect(screen.getByText("To send an artifact to someone, open it and choose Share → Send a copy.")).toBeTruthy();
    input.focus();
    fireEvent.change(input, { target: { value: "mai@example.com" } });
    fireEvent.keyDown(input, { key: "Enter" });
    expect(screen.getByRole("alert").textContent).toBe(
      "This is your own name here, not someone to add. To send an artifact to someone, open it and choose Share → Send a copy.",
    );
    expect(f.of("POST", "/api/v1/people")).toHaveLength(0);
  });

  it("changes who can send and unblocks someone", async () => {
    const people = { handle: "long", name: "Long", who_can_send: "approve", contacts: [], blocked: [mai], sent_to: [] };
    const { services, f } = makeServices({
      "GET /api/v1/people": () => ({ body: people }),
      "POST /api/v1/people": () => ({ body: { ...people, who_can_send: "nobody" } }),
      "DELETE /api/v1/people/o_mai/block": () => ({ body: {} }),
    });
    renderWith(<PeopleSection />, services);
    fireEvent.change(await screen.findByRole("combobox", { name: "Who can send to you" }), { target: { value: "nobody" } });
    await waitFor(() => expect(f.of("POST", "/api/v1/people")[0]?.body).toEqual({ who_can_send: "nobody" }));
    expect(screen.getByText(/No one yet/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Unblock" }));
    await waitFor(() => expect(f.of("DELETE", "/api/v1/people/o_mai/block")).toHaveLength(1));
  });

  it("lists who you sent to, each opening what you sent them", async () => {
    const people = { handle: "long", who_can_send: "approve", contacts: [], blocked: [], sent_to: [mai] };
    const { services, f } = makeServices({
      "GET /api/v1/people": () => ({ body: people }),
      "GET /api/v1/people/o_mai": () => ({ body: { person: mai, sent: [], received: [], always: false, blocked: false } }),
    });
    renderWith(<PeopleSection />, services);
    expect(await screen.findByRole("heading", { name: "You sent to" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: /See what you sent/ }));
    await waitFor(() => expect(f.of("GET", "/api/v1/people/o_mai")).toHaveLength(1));
  });

  it("shows people of a server that doesn't say who you sent to", async () => {
    const people = { handle: "long", who_can_send: "approve", contacts: [mai], blocked: [] };
    const { services } = makeServices({ "GET /api/v1/people": () => ({ body: people }) });
    renderWith(<PeopleSection />, services);
    expect(await screen.findByRole("heading", { name: "Always accept" })).toBeTruthy();
    expect(screen.queryByRole("heading", { name: "You sent to" })).toBeNull();
  });
});

it("saves the agent mention level and explains who counts as known", async () => {
  const { services, f } = makeServices({
    "GET /api/v1/people": () => ({ body: { handle: "long", contacts: [], sent_to: [], blocked: [], who_can_send: "approve" } }),
    "GET /api/v1/settings/mentions": () => ({ body: { level: "view" } }),
    "POST /api/v1/settings/mentions": () => ({ body: {} }),
  });
  renderWith(<PeopleSection />, services);
  const level = await screen.findByRole("combobox", { name: "Mentions by agents" });
  expect((level as HTMLSelectElement).value).toBe("view");
  expect(screen.getByText(/accepted something from you/)).toBeTruthy();
  expect(screen.queryByText(/people you allow or/)).toBeNull();
  expect(screen.getByText("When an agent mentions someone")).toBeTruthy();
  fireEvent.change(level, { target: { value: "edit" } });
  await waitFor(() => expect(f.of("POST", "/api/v1/settings/mentions")[0]?.body).toEqual({ level: "edit" }));
});

it("asks every time when mentions are off", async () => {
  const { services } = makeServices({
    "GET /api/v1/people": () => ({ body: { handle: "long", who_can_send: "approve", contacts: [], blocked: [] } }),
    "GET /api/v1/settings/mentions": () => ({ body: { level: "off" } }),
  });
  renderWith(<PeopleSection />, services);
  await screen.findByRole("combobox", { name: "Mentions by agents" });
  expect(screen.queryByText(/You’re asked once/)).toBeNull();
  expect(screen.getByText("Ask me every time, even for people I know.")).toBeTruthy();
});

it("recovers the agent mention level on resync after a temporary failure", async () => {
  let tries = 0;
  const { services } = makeServices({
    "GET /api/v1/people": () => ({ body: { handle: "long", contacts: [], sent_to: [], blocked: [], who_can_send: "approve" } }),
    "GET /api/v1/settings/mentions": () => (++tries === 1 ? { status: 503 } : { body: { level: "edit" } }),
  });
  const listeners = new Set<() => void>();
  services.onChange = (fn) => {
    listeners.add(fn);
    return () => listeners.delete(fn);
  };
  await act(async () => {
    renderWith(<PeopleSection />, services);
  });
  expect(tries).toBe(1);
  await act(async () => {
    for (const fn of [...listeners]) fn();
  });
  expect(tries).toBe(2);
  expect((screen.getByRole("combobox", { name: "Mentions by agents" }) as HTMLSelectElement).value).toBe("edit");
});

it("asks again for an allowed mention", async () => {
  const { services, f } = makeServices({
    "GET /api/v1/people": () => ({ body: { handle: "long", contacts: [], blocked: [], who_can_send: "approve" } }),
    "GET /api/v1/settings/mentions": () => ({ body: { level: "view", allowed: [{ id: "p1", handle: "mai" }] } }),
    "POST /api/v1/settings/mentions": () => ({ body: {} }),
  });
  renderWith(<PeopleSection />, services);
  await screen.findByRole("combobox", { name: "Mentions by agents" });
  fireEvent.click(screen.getByRole("button", { name: "Ask again for @mai" }));
  await waitFor(() => expect(screen.queryByRole("button", { name: "Ask again for @mai" })).toBeNull());
  expect(f.of("POST", "/api/v1/settings/mentions")[0]?.body).toEqual({ forget: "p1" });
});

it("names the people you allowed, and says an error apart from the list", async () => {
  const { services } = makeServices({
    "GET /api/v1/people": () => ({ body: { handle: "long", contacts: [], blocked: [], who_can_send: "approve" } }),
    "GET /api/v1/settings/mentions": () => ({
      body: {
        level: "view",
        allowed: [
          { id: "p1", handle: "mai", name: "Mai Tran" },
          { id: "p2", handle: "bao" },
        ],
      },
    }),
    "POST /api/v1/settings/mentions": () => ({ status: 503, body: { error: { kind: "unavailable", message: "Not now" } } }),
  });
  renderWith(<PeopleSection />, services);
  const row = (await screen.findByRole("button", { name: "Ask again for @mai" })).closest("li")!;
  expect(row.querySelector(".set-tx")?.textContent).toBe("Mai Tran@mai");
  expect(row.nextElementSibling?.querySelector(".set-tx")?.textContent).toBe("@bao");
  fireEvent.click(screen.getByRole("button", { name: "Ask again for @mai" }));
  expect((await screen.findByRole("alert")).parentElement?.className).toBe("set-mention-error");
});

it("says when the mention setting could not be read, and reads it again", async () => {
  let status = 503;
  const { services } = makeServices({
    "GET /api/v1/people": () => ({ body: { handle: "long", contacts: [], blocked: [], who_can_send: "approve" } }),
    "GET /api/v1/settings/mentions": () => (status === 200 ? { body: { level: "view" } } : { status }),
  });
  renderWith(<PeopleSection />, services);
  expect(await screen.findByText(/Couldn't load mentions/)).toBeTruthy();
  status = 200;
  fireEvent.click(screen.getByRole("button", { name: "Try again" }));
  expect(await screen.findByRole("combobox", { name: "Mentions by agents" })).toBeTruthy();
  expect(screen.queryByText(/Couldn't load mentions/)).toBeNull();
});
