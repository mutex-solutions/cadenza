import { describe, expect, it, jest } from "@jest/globals";
import { BackHandler } from "react-native";
import { act, fireEvent, screen, waitFor } from "@testing-library/react-native";
import { ApiError } from "@cadenza/app-transport";
import type { PeopleSettings } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { screenReaderProblems } from "../../test/a11y";
import { fakeClient, renderInApp } from "../../test/artifact";
import { YourNameScreen } from "./YourNameScreen";

const NEW: PeopleSettings = {
  handle: "",
  name: "Mai Tran",
  email: "mai.tran@gmail.com",
  who_can_send: "approve",
  contacts: [],
  blocked: [],
  sent_to: [],
  people_field: "everybody",
  suggested: "mai.tran",
  suggested_from: "email",
  ask_handle: true,
};
const RULE = /^Use 2–32 lowercase letters/;

/** The screen; save answers a chosen name. */
async function show(save: (handle: string) => unknown = () => ({}), people = NEW, owner = false, now?: () => unknown) {
  const client = fakeClient({
    ...(now && { people: now }),
    "people-set": (o) => {
      const { body } = o as { body: { handle?: string; handle_seen?: boolean } };
      return body.handle_seen ? people : save(body.handle ?? "");
    },
  });
  const onDone = jest.fn();
  const view = await renderInApp(<YourNameScreen people={people} owner={owner} onDone={onDone} />, { client });
  const saved = () =>
    client.call.mock.calls.map(([, o]) => (o as { body?: { handle?: string } } | undefined)?.body?.handle).filter((h) => h !== undefined);
  return { client, onDone, saved, view };
}

const field = () => screen.getByLabelText("@name");
const press = (name: string) => fireEvent.press(screen.getByRole("button", { name }));

describe("YourNameScreen", () => {
  it("shows the kept name with where it is from, tells the server it was shown, and Continue takes it", async () => {
    const s = await show();
    expect(screen.getByRole("header", { name: "Your @name" })).toBeTruthy();
    expect(screen.getByText("cadenza.test")).toBeTruthy();
    expect(screen.getByText(S.names.intro)).toBeTruthy();
    expect(field().props.value).toBe("mai.tran");
    expect(screen.getByText("Made from your email. You can change it now or later.")).toBeTruthy();
    expect(s.client.call.mock.calls).toEqual([["people-set", { body: { handle_seen: true } }]]);
    expect(screenReaderProblems()).toEqual([]);
    await press("Continue");
    await waitFor(() => expect(s.onDone).toHaveBeenCalledTimes(1));
    expect(s.saved()).toEqual(["mai.tran"]);
  });

  it("goes on with Not now, with Back and with the phone's own Back, and chooses nothing", async () => {
    let phoneBack: (() => boolean | null | undefined) | undefined;
    const spy = jest.spyOn(BackHandler, "addEventListener").mockImplementation((_, f) => {
      phoneBack = f as typeof phoneBack;
      return { remove: () => undefined };
    });
    const s = await show();
    await press("Not now");
    await press("Back");
    await act(async () => void expect(phoneBack?.()).toBe(true));
    expect(s.onDone).toHaveBeenCalledTimes(3);
    expect(s.saved()).toEqual([]);
    spy.mockRestore();
  });

  it("says that a name is not free, and a press on a free one fills the field", async () => {
    const s = await show((h) => {
      if (h !== "mai") return {};
      throw new ApiError("conflict", "@mai is not free here", 409, "pick another one", undefined, {
        reason: "handle_not_free",
        free: ["mai.47", "mai.82"],
      });
    });
    await fireEvent.changeText(field(), "mai");
    expect(s.saved()).toEqual([]);
    await press("Continue");
    expect((await screen.findByText("@mai isn't available.")).props.accessibilityLiveRegion).toBe("polite");
    expect(screen.getByRole("button", { name: "@mai.82" })).toBeTruthy();
    expect(s.onDone).not.toHaveBeenCalled();
    await press("@mai.47");
    expect(field().props.value).toBe("mai.47");
    expect(screen.queryByText("@mai isn't available.")).toBeNull();
    await press("Continue");
    await waitFor(() => expect(s.onDone).toHaveBeenCalledTimes(1));
    expect(s.saved()).toEqual(["mai", "mai.47"]);
  });

  it("explains letters a name can't have, offers what it can, and asks the server nothing", async () => {
    const s = await show();
    await fireEvent.changeText(field(), "Mai Trần");
    await press("Continue");
    expect(screen.getByText(RULE)).toBeTruthy();
    await press("@mai.tran");
    expect(field().props.value).toBe("mai.tran");
    expect(s.saved()).toEqual([]);
  });

  it("takes a name typed with its @, and no longer says where the kept one is from", async () => {
    const s = await show();
    await fireEvent.changeText(field(), "@mai");
    expect(field().props.value).toBe("mai");
    expect(screen.queryByText(/^Made from your email/)).toBeNull();
    await fireEvent(field(), "submitEditing");
    await waitFor(() => expect(s.saved()).toEqual(["mai"]));
  });

  it.each([
    ["without a connection", new ApiError("offline", "Can't reach the Cadenza server", 0)],
    ["when the server is in trouble", new ApiError("internal", "database is locked", 500)],
  ])("says that it can't save %s, tries again, and lets the person go on", async (_, error) => {
    const s = await show(
      () => {
        throw error;
      },
      NEW,
      false,
      () => NEW,
    );
    await press("Continue");
    await screen.findByLabelText(/^Couldn't save\. You can continue\. @mai\.tran stays reserved for you/);
    await press("Try again");
    await waitFor(() => expect(s.saved()).toEqual(["mai.tran", "mai.tran"]));
    expect(s.onDone).not.toHaveBeenCalled();
    await press("Continue");
    expect(s.onDone).toHaveBeenCalledTimes(1);
  });

  it("doesn't say that nothing was saved when nobody can know", async () => {
    const client = fakeClient({
      "people-set": (o) => {
        if ((o as { body: { handle_seen?: boolean } }).body.handle_seen) return NEW;
        throw new ApiError("offline", "no answer", 0);
      },
      people: () => {
        throw new ApiError("offline", "no answer", 0);
      },
    });
    await renderInApp(<YourNameScreen people={NEW} owner={false} onDone={jest.fn()} />, { client });
    await press("Continue");
    expect(await screen.findByLabelText(/^The server didn't respond, so your @name may not be saved\./)).toBeTruthy();
    expect(screen.queryByText(S.names.couldntSave)).toBeNull();
  });

  it("can be left while it saves, and an answer after that moves nothing", async () => {
    let answer = (_: unknown) => {};
    const s = await show(() => new Promise((r) => (answer = r)));
    await press("Continue");
    await press("Not now");
    expect(s.onDone).toHaveBeenCalledTimes(1);
    await s.view.unmount();
    await act(async () => answer({}));
    expect(s.onDone).toHaveBeenCalledTimes(1);
  });

  it("goes on when another device chose the name meanwhile", async () => {
    // Asked for a first choice, the server leaves the one made elsewhere and answers with it.
    const s = await show(() => ({ ...NEW, handle: "mai.47" }));
    await press("Continue");
    await waitFor(() => expect(s.onDone).toHaveBeenCalledTimes(1));
  });

  it("starts empty for an owner with a password only, and Continue with nothing typed is Not now", async () => {
    const people = { ...NEW, email: undefined, suggested: "reader.4821", suggested_from: "nothing" };
    const s = await show(undefined, people, true);
    expect(screen.getByText(S.names.introOwner)).toBeTruthy();
    expect(field().props.value).toBe("");
    expect(screen.getByText(/^For example your first name\./)).toBeTruthy();
    await press("Continue");
    await waitFor(() => expect(s.onDone).toHaveBeenCalledTimes(1));
    expect(s.saved()).toEqual([]);
  });

  it("works when the server doesn't hear that it was shown", async () => {
    const client = fakeClient({
      "people-set": () => {
        throw new ApiError("offline", "no answer", 0);
      },
    });
    const onDone = jest.fn();
    await renderInApp(<YourNameScreen people={NEW} owner={false} onDone={onDone} />, { client });
    await press("Not now");
    expect(onDone).toHaveBeenCalledTimes(1);
  });
});
