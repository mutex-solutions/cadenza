import { describe, expect, it } from "@jest/globals";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { shellOf } from "../../test/shellSources";
import { fakeClient, InSource } from "../../test/source";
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

async function show(people: object = PEOPLE) {
  const { client, call } = fakeClient({
    people,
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
    await fireEvent.press(screen.getByText("Remove from all 2"));
    await waitFor(() => expect(s.call).toHaveBeenCalledWith("person-take-back", { params: { id: "p1" } }));
    await fireEvent.press(screen.getByRole("switch", { name: /^Always accept/ }));
    await waitFor(() => expect(s.call).toHaveBeenCalledWith("person-always-remove", { params: { id: "p1" } }));
    await fireEvent.press(screen.getByText("Block Mai"));
    await waitFor(() => expect(s.call).toHaveBeenCalledWith("person-block", { params: { id: "p1" } }));
  });

  it("lists who you sent to, each opening their page", async () => {
    const s = await show();
    expect(await screen.findByText("You sent to · @bao")).toBeTruthy();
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
    expect(screen.getByText(/^Always accept · @mai · was @maip until /)).toBeTruthy();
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
