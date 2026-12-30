import { describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen, waitFor } from "@testing-library/react-native";
import * as WebBrowser from "expo-web-browser";
import { arrivals } from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import { modalTurns } from "../../lib/modalTurns";
import { screenReaderProblems } from "../../test/a11y";
import { fakeClient, fakeShell, renderInApp } from "../../test/artifact";
import { DoorScreen } from "./DoorScreen";

jest.mock("expo-web-browser", () => ({ openBrowserAsync: jest.fn(async () => undefined) }));

const from = { id: "o1", handle: "long", name: "Long", server: "cadenza.test" };
const offer = { id: "", what: "original", from, state: "request", kind: "canvas", role: "view", created_at: 0, updated_at: 0 };
const inIt = { ...offer, id: "t_9", state: "accepted", title: "Offer for Lan" };
const people = () => ({ handle: "hoa", people_field: "everybody" });
const door = (onBack = jest.fn()) => <DoorScreen origin="https://cadenza.test" token="tok_1" onBack={onBack} />;

describe("DoorScreen", () => {
  it("says who shares what and what you may do, and lets you in only when you accept", async () => {
    const client = fakeClient({ people, "share-link-look": () => offer, "share-link-accept": () => inIt });
    const shell = fakeShell();
    await renderInApp(door(), { shell, client });
    expect(await screen.findByRole("header", { name: "Long wants to share a note with you" })).toBeTruthy();
    expect(screen.getByText("@long on cadenza.test")).toBeTruthy();
    expect(screen.getByText(/^You can view it, older versions too\. Everyone with access will see your name\./)).toBeTruthy();
    expect(client.call).not.toHaveBeenCalledWith("share-link-accept", expect.anything());
    // The token goes in the body: an address is kept in logs.
    expect(client.call).toHaveBeenCalledWith("share-link-look", { body: { token: "tok_1" } });
    expect(screenReaderProblems()).toEqual([]);
    await fireEvent.press(screen.getByRole("button", { name: "Accept" }));
    await waitFor(() => expect(shell.nav).toHaveBeenCalledWith({ type: "open", source: "src1", id: "t_9" }));
    expect(client.call).toHaveBeenCalledWith("share-link-accept", { body: { token: "tok_1", as: "hoa" } });
  });

  it("makes no news of what you just let yourself in to", async () => {
    const at = Date.now();
    const mine = { ...inIt, created_at: at };
    const client = fakeClient({
      people,
      "share-link-look": () => offer,
      "share-link-accept": () => mine,
      shared: () => ({ items: [mine] }),
    });
    const news = jest.fn();
    await renderInApp(door(), { client });
    await fireEvent.press(await screen.findByRole("button", { name: "Accept" }));
    await waitFor(() => expect(client.call).toHaveBeenCalledWith("share-link-accept", expect.anything()));
    jest.useFakeTimers();
    try {
      arrivals(client, news, () => "")({ seq: 1, kind: "shared.changed", ref: "t_9", at });
      await jest.runOnlyPendingTimersAsync();
      expect(client.call).toHaveBeenCalledWith("shared", expect.anything());
      expect(news).not.toHaveBeenCalled();
    } finally {
      jest.useRealTimers();
    }
  });

  it("says that you can edit, and Decline only leads away", async () => {
    const back = jest.fn();
    const client = fakeClient({ people, "share-link-look": () => ({ ...offer, role: "edit", kind: "document" }) });
    await renderInApp(door(back), { client });
    expect(await screen.findByRole("header", { name: "Long wants to share an artifact with you" })).toBeTruthy();
    expect(screen.getByText(/^You can edit it and view older versions\./)).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Decline" }));
    expect(back).toHaveBeenCalledTimes(1);
    expect(client.call.mock.calls.map(([name]) => name).filter((n) => n.startsWith("share"))).toEqual(["share-link-look"]);
  });

  it("goes on to the artifact at once for who is in already", async () => {
    const shell = fakeShell();
    await renderInApp(door(), { shell, client: fakeClient({ people, "share-link-look": () => inIt }) });
    await waitFor(() => expect(shell.nav).toHaveBeenCalledWith({ type: "open", source: "src1", id: "t_9" }));
    expect(screen.queryByRole("button", { name: "Accept" })).toBeNull();
  });

  it.each(["look", "accept"])("says that your role stays when the link gives more, found at the %s", async (at) => {
    const shell = fakeShell();
    const have = () => ({ ...inIt, link_role: "edit" });
    const client = fakeClient({ people, "share-link-look": at === "look" ? have : () => offer, "share-link-accept": have });
    await renderInApp(door(), { shell, client });
    if (at === "accept") await fireEvent.press(await screen.findByRole("button", { name: "Accept" }));
    expect(await screen.findByRole("header", { name: "You already have this" })).toBeTruthy();
    expect(screen.getByText("You can view it. Ask Long to change it.")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Accept" })).toBeNull();
    expect(shell.nav).not.toHaveBeenCalled();
    expect(screenReaderProblems()).toEqual([]);
    await fireEvent.press(screen.getByRole("button", { name: "Open" }));
    expect(shell.nav).toHaveBeenCalledWith({ type: "open", source: "src1", id: "t_9" });
  });

  it.each([
    ["conflict", 409, "used", "This link was already used"],
    ["not_found", 404, "off", "This link is no longer active"],
    ["forbidden", 403, "other_address", "This invitation is for another email"],
    ["invalid", 400, "too_many", "No more people can join"],
    ["invalid", 400, undefined, "This is your own link"],
    ["not_found", 404, undefined, "Link not found"],
  ])("a link that lets nobody in says why (%s %s %s)", async (kind, status, reason, title) => {
    const refuse = () => {
      throw new ApiError(kind, "no", status, undefined, undefined, { reason });
    };
    await renderInApp(door(), { client: fakeClient({ people, "share-link-look": refuse }) });
    expect(await screen.findByRole("header", { name: title })).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Accept" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Try again" })).toBeNull();
  });

  it("says so when the link was used between the look and Accept", async () => {
    const used = () => {
      throw new ApiError("conflict", "used", 409, undefined, undefined, { reason: "used" });
    };
    const client = fakeClient({ people, "share-link-look": () => offer, "share-link-accept": used });
    const shell = fakeShell();
    await renderInApp(door(), { shell, client });
    await fireEvent.press(await screen.findByRole("button", { name: "Accept" }));
    expect(await screen.findByRole("header", { name: "This link was already used" })).toBeTruthy();
    expect(shell.nav).not.toHaveBeenCalled();
  });

  it("tries again after a look that found no connection", async () => {
    let down = true;
    const look = () => {
      if (down) throw new ApiError("unavailable", "offline", 0);
      return offer;
    };
    await renderInApp(door(), { client: fakeClient({ people, "share-link-look": look }) });
    await screen.findByRole("button", { name: "Try again" });
    expect(screen.getByRole("header", { name: "This link can't be opened right now" })).toBeTruthy();
    down = false;
    await fireEvent.press(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByRole("button", { name: "Accept" })).toBeTruthy();
  });

  it("reports it on the page of the link, which knows how", async () => {
    const turn = jest.spyOn(modalTurns, "system");
    await renderInApp(door(), { client: fakeClient({ people, "share-link-look": () => offer }) });
    await fireEvent.press(await screen.findByRole("button", { name: "Report in browser" }));
    expect(WebBrowser.openBrowserAsync).toHaveBeenCalledWith("https://cadenza.test/l/tok_1");
    // On iOS the browser takes its turn after a sheet.
    expect(turn).toHaveBeenCalledTimes(1);
  });
});

it("leaves navigation alone after leaving during Accept", async () => {
  let finish!: (value: typeof inIt) => void;
  const answer = new Promise<typeof inIt>((resolve) => {
    finish = resolve;
  });
  const client = fakeClient({ people, "share-link-look": () => offer, "share-link-accept": () => answer });
  const shell = fakeShell();
  await renderInApp(door(), { shell, client });
  await fireEvent.press(await screen.findByRole("button", { name: "Accept" }));
  await waitFor(() => expect(client.call).toHaveBeenCalledWith("share-link-accept", expect.anything()));
  await screen.unmount();
  await act(async () => finish(inIt));
  expect(shell.nav).not.toHaveBeenCalled();
});
