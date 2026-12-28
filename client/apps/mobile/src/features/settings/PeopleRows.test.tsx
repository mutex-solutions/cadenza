import { describe, expect, it } from "@jest/globals";
import { act, fireEvent, screen, waitFor } from "@testing-library/react-native";
import { ApiError, PlainError } from "@cadenza/app-transport";
import { fakeClient } from "../../test/source";
import { fakeSync, renderInApp } from "../../test/artifact";
import { screenReaderProblems } from "../../test/a11y";
import { showPage } from "../../test/settingsPage";
import { PeopleRows } from "./PeopleRows";
import { SettingsErrors } from "./settingsErrors";

const MAI = { id: "p1", handle: "mai", name: "Mai Tran", server: "cz.test" };
const ALEX = { id: "p2", handle: "alex", name: "Alex Le", server: "cz.test" };
const BAO = { id: "p3", handle: "bao", name: "Bao Vu", server: "cz.test" };
const copy = (id: string, title: string) => ({
  id,
  artifact_id: "a",
  title,
  audience: "person",
  to: "@mai",
  version: 1,
  behind: 0,
  sync: "manual",
  state: "live",
  created_at: 0,
  updated_at: 0,
});
const PEOPLE = { handle: "me", name: "Me", who_can_send: "approve", contacts: [MAI], blocked: [ALEX], sent_to: [BAO] };
const KNOWN = { ...PEOPLE, people_field: "known" };

const show = (people: unknown = PEOPLE, level?: string) =>
  showPage(
    <SettingsErrors>
      <PeopleRows />
    </SettingsErrors>,
    {
      people,
      ...(level && { "settings-mentions": { level }, "settings-mentions-set": {} }),
      "people-set": {},
      "person-unblock": undefined,
      person: { person: MAI, sent: [copy("c1", "Plan"), copy("c2", "Notes")], received: [], always: true, blocked: false },
      "copy-remove": undefined,
      "person-take-back": undefined,
      "person-always-remove": undefined,
      "person-block": undefined,
    },
  );
const press = async (id: string) => fireEvent.press(await screen.findByTestId(id));

describe("People", () => {
  it("is a row each: the name, who can share, and how many you trust, sent to and blocked", async () => {
    await show(PEOPLE, "view");
    for (const name of ["@name, @me", "Who can share, Anyone I approve", "People agents mention, Can view"]) {
      expect(await screen.findByRole("button", { name })).toBeTruthy();
    }
    for (const name of ["Trusted people, 1", "Sent to, 1", "Blocked, 1"]) expect(screen.getByRole("button", { name })).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("says None where there is nobody, with nothing to press, and leaves Blocked out", async () => {
    await show({ ...PEOPLE, contacts: [], blocked: [], sent_to: [] });
    expect(await screen.findByLabelText("Trusted people, None")).toBeTruthy();
    expect(screen.getByLabelText("Sent to, None")).toBeTruthy();
    expect(screen.queryByRole("button", { name: /None/ })).toBeNull();
    expect(screen.queryByTestId("row-blocked")).toBeNull();
  });

  it("changes who can share with you, and unblocks", async () => {
    const { call, shell } = await show();
    await press("row-who");
    await press("pick-nobody");
    expect(call).toHaveBeenCalledWith("people-set", { body: { who_can_send: "nobody" } });
    await press("sheet-done");
    await press("row-blocked");
    await fireEvent.press(screen.getByRole("button", { name: "Unblock Alex Le" }));
    expect(call).toHaveBeenCalledWith("person-unblock", { params: { id: "p2" } });
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Unblocked Alex Le"));
  });

  it("opens a person: takes back one or all, stops always accepting, blocks", async () => {
    const { call, shell } = await show();
    await press("row-trusted");
    await fireEvent.press(screen.getByText("Mai Tran"));
    await fireEvent.press(await screen.findByRole("button", { name: "Take back Plan" }));
    await waitFor(() => expect(call).toHaveBeenCalledWith("copy-remove", { params: { id: "c1" } }));
    expect(shell.toast).toHaveBeenCalledWith("This copy was taken back.");
    await fireEvent.press(screen.getByText("Take back all 2"));
    await waitFor(() => expect(call).toHaveBeenCalledWith("person-take-back", { params: { id: "p1" } }));
    await fireEvent.press(screen.getByRole("switch", { name: /^Always accept/ }));
    await waitFor(() => expect(call).toHaveBeenCalledWith("person-always-remove", { params: { id: "p1" } }));
    await fireEvent.press(screen.getByText("Block Mai"));
    await waitFor(() => expect(call).toHaveBeenCalledWith("person-block", { params: { id: "p1" } }));
  });

  it("says what a person did with what they sent, and under what you sent that they may have seen it", async () => {
    const page = (sent: unknown[]) => ({ person: MAI, sent, received: [{ id: "r1", title: "Budget", state: "accepted" }] });
    const seen = "They may already have seen it.";
    const open = async (sent: unknown[]) => {
      const { client } = fakeClient({ people: PEOPLE, person: page(sent) });
      const view = await renderInApp(<PeopleRows />, { client, sync: fakeSync() });
      await press("row-trusted");
      await fireEvent.press(screen.getByText("Mai Tran"));
      await screen.findByText("Accepted");
      return view;
    };
    const view = await open([copy("c1", "Plan")]);
    const all = screen.getAllByText(/^(Plan|They may already have seen it\.|Budget|Block Mai)$/).map((t) => t.props.children as string);
    expect(all).toEqual(["Plan", seen, "Budget", "Block Mai"]);
    await view.unmount();
    await open([]);
    expect(screen.queryByText(seen)).toBeNull();
  });

  it("lists who you sent to, each opening their page", async () => {
    const { call } = await show();
    await press("row-sent");
    expect(screen.getByText("@bao")).toBeTruthy();
    await fireEvent.press(screen.getByText("Bao Vu"));
    await waitFor(() => expect(call).toHaveBeenCalledWith("person", { params: { id: "p3" } }));
  });

  it("shows people of a server that doesn't say who you sent to, or mentions anybody", async () => {
    await show({ handle: "me", name: "Me", who_can_send: "approve", contacts: [MAI], blocked: [] });
    expect(await screen.findByLabelText("Sent to, None")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Trusted people, 1" })).toBeTruthy();
    expect(screen.queryByTestId("row-mention")).toBeNull();
    expect(screen.queryByText(/no such API call/i)).toBeNull();
  });

  it("saves a new @name and shows it, and says what people you know were called", async () => {
    const day = Date.now() + 86_400_000;
    const { call, shell } = await show({ ...KNOWN, contacts: [{ ...MAI, was: "maip", was_until: day }] });
    await press("row-trusted");
    expect(screen.getByText(/^@mai · was @maip until /)).toBeTruthy();
    await press("sheet-done");
    await press("row-name");
    call.mockImplementationOnce(async () => ({ ...KNOWN, handle: "long" }));
    await fireEvent.changeText(screen.getByLabelText("New @name"), "long");
    await fireEvent.press(screen.getByRole("button", { name: "Change name" }));
    expect(await screen.findByRole("button", { name: "@name, @long" })).toBeTruthy();
    expect(shell.toast).toHaveBeenCalledWith("You're @long now");
  });

  it("takes an old @name back", async () => {
    const { call, shell } = await show({ ...KNOWN, old_handles: [{ handle: "long.dinh", until: Date.now() + 86_400_000 }] });
    await press("row-name");
    await fireEvent.press(screen.getByRole("button", { name: "Take it back: @long.dinh" }));
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("You're @long.dinh again"));
    expect(call).toHaveBeenCalledWith("people-set", { body: { handle: "long.dinh" } });
  });

  it("says why when the people can't be read", async () => {
    await show(new PlainError("the server is busy"));
    expect(await screen.findByText("The server is busy.")).toBeTruthy();
  });
});

describe("People agents mention", () => {
  it.each(["edit", "off"])("is set to %s", async (level) => {
    const { call } = await show(PEOPLE, "view");
    await press("row-mention");
    await press(`pick-${level}`);
    expect(call).toHaveBeenCalledWith("settings-mentions-set", { body: { level } });
    expect(screen.getByTestId(`pick-${level}`)).toBeChecked();
  });

  it("names those you allowed, and asks again for one", async () => {
    const { client, call } = fakeClient({
      people: PEOPLE,
      "settings-mentions": { level: "view", allowed: [MAI, { id: "p9", handle: "chi" }] },
      "settings-mentions-set": {},
    });
    await renderInApp(<PeopleRows />, { client, sync: fakeSync() });
    await press("row-mention");
    expect(screen.getByRole("header", { name: "People you allowed" })).toBeTruthy();
    expect(screen.getByText("@chi")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Ask again for @mai" }));
    expect(call).toHaveBeenCalledWith("settings-mentions-set", { body: { forget: "p1" } });
    expect(screen.queryByRole("button", { name: "Ask again for @mai" })).toBeNull();
  });

  it("says when the setting could not be read, and reads it again by itself or when asked", async () => {
    let offline = true;
    const sync = fakeSync();
    const { client, call } = fakeClient({
      people: PEOPLE,
      "settings-mentions": () => {
        if (offline) throw new ApiError("offline", "Offline", 0);
        return { level: "edit" };
      },
    });
    const view = await renderInApp(<PeopleRows />, { client, sync });
    expect(await screen.findByText("Couldn't load mentions.")).toBeTruthy();
    offline = false;
    await act(async () => sync.onChange.mock.calls.forEach(([hear]) => hear()));
    expect(screen.getByRole("button", { name: "People agents mention, Can edit" })).toBeTruthy();
    expect(call.mock.calls.some(([name]) => name === "settings-mentions-set")).toBe(false);
    await view.unmount();
    offline = true;
    await renderInApp(<PeopleRows />, { client, sync: fakeSync() });
    await screen.findByText("Couldn't load mentions.");
    offline = false;
    await fireEvent.press(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByTestId("row-mention")).toBeTruthy();
    expect(screen.queryByText("Couldn't load mentions.")).toBeNull();
  });
});
