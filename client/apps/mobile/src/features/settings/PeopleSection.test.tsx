import { describe, expect, it } from "@jest/globals";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { shellOf } from "../../test/shellSources";
import { fakeClient, InSource } from "../../test/source";
import { ApiError } from "@cadenza/app-transport";
import { fakeSync, renderInApp } from "../../test/artifact";
import { PeopleSection } from "./PeopleSection";
import { screenReaderProblems } from "../../test/a11y";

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

async function show(people: object = PEOPLE, level?: string) {
  const { client, call } = fakeClient({
    people,
    "settings-mentions": level ? { level } : new Error("Not found"),
    "people-set": {},
    "person-unblock": undefined,
    person: { person: MAI, sent: [copy("c1", "Plan"), copy("c2", "Notes")], received: [], always: true, blocked: false },
    "copy-remove": undefined,
    "person-take-back": undefined,
    "person-always-remove": undefined,
    "person-block": undefined,
  });
  const { Wrapper, shell } = shellOf([]);
  await render(
    <Wrapper>
      <InSource client={client}>
        <PeopleSection title="People" />
      </InSource>
    </Wrapper>,
  );
  return { call, shell };
}

describe("PeopleSection", () => {
  it("changes who can send to you and unblocks", async () => {
    const s = await show();
    expect(await screen.findByText("To send an artifact to someone, open it and choose Share → Send a copy.")).toBeTruthy();
    await fireEvent.press(await screen.findByRole("radio", { name: /^Nobody/ }));
    expect(s.call).toHaveBeenCalledWith("people-set", { body: { who_can_send: "nobody" } });
    await fireEvent.press(screen.getByRole("button", { name: "Unblock Alex Le" }));
    await waitFor(() => expect(s.call).toHaveBeenCalledWith("person-unblock", { params: { id: "p2" } }));
    expect(screenReaderProblems()).toEqual([]);
  });

  it("opens a person: takes back one or all, stops always accepting, blocks", async () => {
    const s = await show();
    await fireEvent.press(await screen.findByText("Mai Tran"));
    await fireEvent.press(await screen.findByRole("button", { name: "Take back Plan" }));
    await waitFor(() => expect(s.call).toHaveBeenCalledWith("copy-remove", { params: { id: "c1" } }));
    expect(s.shell.toast).toHaveBeenCalledWith("This copy was taken back.");
    await fireEvent.press(screen.getByText("Take back all 2"));
    await waitFor(() => expect(s.call).toHaveBeenCalledWith("person-take-back", { params: { id: "p1" } }));
    await fireEvent.press(screen.getByRole("switch", { name: /^Always accept/ }));
    await waitFor(() => expect(s.call).toHaveBeenCalledWith("person-always-remove", { params: { id: "p1" } }));
    await fireEvent.press(screen.getByText("Block Mai"));
    await waitFor(() => expect(s.call).toHaveBeenCalledWith("person-block", { params: { id: "p1" } }));
  });

  it("lists who you sent to, each opening their page", async () => {
    const s = await show();
    expect(await screen.findByText("You sent to")).toBeTruthy();
    expect(screen.getByText("@bao")).toBeTruthy();
    await fireEvent.press(screen.getByText("Bao Vu"));
    await waitFor(() => expect(s.call).toHaveBeenCalledWith("person", { params: { id: "p3" } }));
  });

  it("shows people of a server that doesn't say who you sent to", async () => {
    await show({ handle: "me", name: "Me", who_can_send: "approve", contacts: [MAI], blocked: [] });
    expect(await screen.findByText("Mai Tran")).toBeTruthy();
    expect(screen.queryByText(/^You sent to/)).toBeNull();
  });

  it("saves a new @name and shows it, and says what people you know were called", async () => {
    const day = Date.now() + 86_400_000;
    const s = await show({ ...PEOPLE, people_field: "known", contacts: [{ ...MAI, was: "maip", was_until: day }] });
    expect(await screen.findByText("@me on cz.local")).toBeTruthy();
    expect(screen.getByText(/^@mai · was @maip until /)).toBeTruthy();
    s.call.mockImplementationOnce(async () => ({ ...PEOPLE, people_field: "known", handle: "long" }));
    await fireEvent.press(screen.getByRole("button", { name: "Change your @name" }));
    await fireEvent.changeText(screen.getByLabelText("New @name"), "long");
    await fireEvent.press(screen.getByRole("button", { name: "Change name" }));
    expect(await screen.findByText("@long on cz.local")).toBeTruthy();
    expect(s.shell.toast).toHaveBeenCalledWith("You are @long now");
  });

  it("takes an old @name back", async () => {
    const old_handles = [{ handle: "long.dinh", until: Date.now() + 86_400_000 }];
    const s = await show({ ...PEOPLE, people_field: "known", old_handles });
    await fireEvent.press(await screen.findByRole("button", { name: "Take it back: @long.dinh" }));
    await waitFor(() => expect(s.shell.toast).toHaveBeenCalledWith("You are @long.dinh again"));
    expect(s.call).toHaveBeenCalledWith("people-set", { body: { handle: "long.dinh" } });
  });
});

it("sets the agent mention level without treating new people as known", async () => {
  const { call } = await show(PEOPLE, "view");
  expect(await screen.findByText("Mentions by agents")).toBeTruthy();
  expect(screen.getByText(/accepted something from you/)).toBeTruthy();
  expect(screen.queryByText(/people you allow or/)).toBeNull();
  for (const level of ["edit", "off", "view"]) {
    const name = level === "off" ? /^Off/ : level === "edit" ? /^Can edit/ : /^Can view/;
    await fireEvent.press(screen.getByRole("radio", { name }));
    expect(call).toHaveBeenCalledWith("settings-mentions-set", { body: { level } });
    if (level === "off") {
      expect(screen.queryByText(/accepted something from you/)).toBeNull();
      expect(screen.getByText("Ask me every time, even for people I know.")).toBeTruthy();
    }
    expect(screen.getByRole("radio", { name, checked: true })).toBeTruthy();
  }
});
it("leaves mentions out on older servers", async () => {
  await show();
  expect(await screen.findByText("Mai Tran")).toBeTruthy();
  expect(screen.queryByText("Mentions by agents")).toBeNull();
});

it("recovers the mention setting on resync without replaying a change", async () => {
  let offline = true;
  const sync = fakeSync();
  const { client, call } = fakeClient({
    people: PEOPLE,
    "settings-mentions": () => {
      if (offline) throw new ApiError("offline", "Offline", 0);
      return { level: "edit" };
    },
  });
  await renderInApp(<PeopleSection title="People" />, { client, sync });
  expect(call).toHaveBeenCalledWith("settings-mentions");
  expect(screen.queryByText("Mentions by agents")).toBeNull();
  offline = false;
  await act(async () => sync.onChange.mock.calls.forEach(([hear]) => hear()));
  expect(screen.getByRole("radio", { name: /^Can edit/, checked: true })).toBeTruthy();
  expect(call.mock.calls.some(([name]) => name === "settings-mentions-set")).toBe(false);
});

it("asks again for an allowed mention", async () => {
  const { client, call } = fakeClient({
    people: PEOPLE,
    "settings-mentions": { level: "view", allowed: [MAI] },
    "settings-mentions-set": {},
  });
  await renderInApp(<PeopleSection title="People" />, { client, sync: fakeSync() });
  await screen.findByText("Mentions by agents");
  await fireEvent.press(screen.getByRole("button", { name: "Ask again for @mai" }));
  expect(call).toHaveBeenCalledWith("settings-mentions-set", { body: { forget: "p1" } });
  expect(screen.queryByRole("button", { name: "Ask again for @mai" })).toBeNull();
});

it("labels each list of people, and names those you allowed", async () => {
  const { client } = fakeClient({ people: PEOPLE, "settings-mentions": { level: "view", allowed: [MAI, { id: "p9", handle: "chi" }] } });
  await renderInApp(<PeopleSection title="People" />, { client, sync: fakeSync() });
  await screen.findByText("People you allowed");
  const labels = screen.getAllByRole("header").map((h) => h.props.children as string);
  expect(labels.slice(-4)).toEqual(["People you allowed", "Always accept", "You sent to", "Blocked"]);
  expect(screen.getAllByText("Mai Tran")).toHaveLength(2);
  expect(screen.getByText("@chi")).toBeTruthy();
});

it("says when the mention setting could not be read, and reads it again", async () => {
  let offline = true;
  const { client } = fakeClient({
    people: PEOPLE,
    "settings-mentions": () => {
      if (offline) throw new ApiError("offline", "Offline", 0);
      return { level: "view" };
    },
  });
  await renderInApp(<PeopleSection title="People" />, { client, sync: fakeSync() });
  expect(await screen.findByText("Couldn't load mentions.")).toBeTruthy();
  offline = false;
  await fireEvent.press(screen.getByRole("button", { name: "Try again" }));
  expect(await screen.findByText("Mentions by agents")).toBeTruthy();
  expect(screen.queryByText("Couldn't load mentions.")).toBeNull();
});
