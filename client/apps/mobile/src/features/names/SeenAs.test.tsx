import { describe, expect, it, jest } from "@jest/globals";
import { useState } from "react";
import { StyleSheet } from "react-native";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { ApiError } from "@cadenza/app-transport";
import { screenReaderProblems } from "../../test/a11y";
import { fakeClient } from "../../test/artifact";
import { Button } from "../../ui/Button";
import { SeenAs } from "./SeenAs";
import { sendAs, useNameLine } from "./useNameLine";
import { textAt } from "../../test/textSize";

const KEPT = { handle: "", people_field: "everybody", suggested: "long.dinh", suggested_from: "email" };
const notFree = (...free: string[]) => new ApiError("conflict", "not free", 409, undefined, undefined, { reason: "handle_not_free", free });

const changed = (now: string) =>
  new ApiError("conflict", "not yours any more", 409, undefined, undefined, { reason: "handle_changed", free: [now] });

type Handlers = Parameters<typeof fakeClient>[0];

/** A card with the line over its one button. send gets the name that goes out. */
function Card({ client, host, send }: { client: ReturnType<typeof fakeClient>; host?: string; send: (as?: string) => unknown }) {
  const line = useNameLine(client, host);
  const [said, setSaid] = useState("");
  const go = () =>
    sendAs(line, async ({ as }) => send(as)).then(
      (went) => setSaid(went ? "sent" : "not sent"),
      () => setSaid("failed"),
    );
  return (
    <>
      <SeenAs line={line} where="send" />
      <Button title="Send" onPress={() => void go()} />
      <Button title={`It says: ${said}`} onPress={() => undefined} />
    </>
  );
}

async function show(handlers: Handlers, send = jest.fn((_as?: string): unknown => undefined), host?: string) {
  const client = fakeClient(handlers);
  await render(<Card client={client} host={host} send={send} />);
  return { client, send };
}

const press = (name: string) => fireEvent.press(screen.getByRole("button", { name }));
const says = (what: string) => waitFor(() => expect(screen.getByRole("button", { name: `It says: ${what}` })).toBeTruthy());

describe("SeenAs", () => {
  it.each([
    ["at the right of the words, however long the name is", 1, "row"],
    ["under them with large text", 2, "column"],
  ])("has Change %s", async (_, fontScale, direction) => {
    textAt(fontScale);
    await show({ people: () => ({ ...KEPT, suggested: "nguyen.thi.minh.khai.phuong.2026" }) });
    const row = (await screen.findByTestId("seen-as-change")).parent;
    const style = StyleSheet.flatten(row?.props.style as object) as { flexDirection?: string; flexWrap?: string } | undefined;
    expect(style?.flexDirection ?? "column").toBe(direction);
    expect(style?.flexWrap).toBeUndefined();
    // At the right in both, where the cells of Share have theirs.
    if (direction === "column") expect(row).toHaveStyle({ alignItems: "flex-end" });
  });

  it("shows the kept name above the button, which sends it along, and is gone once the name is live", async () => {
    const s = await show({ people: () => KEPT });
    expect(await screen.findByText("They will see you as @long.dinh")).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
    await press("Send");
    await says("sent");
    expect(s.send).toHaveBeenCalledWith("long.dinh");
    expect(screen.queryByTestId("seen-as")).toBeNull();
  });

  it("Change opens the field, and what is typed goes out", async () => {
    const s = await show({ people: () => KEPT });
    await fireEvent.press(await screen.findByRole("button", { name: "Change @long.dinh" }));
    await fireEvent.changeText(screen.getByLabelText("They will see you as"), "long");
    await press("Send");
    await says("sent");
    expect(s.send).toHaveBeenCalledWith("long");
  });

  it("sends nothing with letters a name can't have", async () => {
    const s = await show({ people: () => KEPT });
    await fireEvent.press(await screen.findByRole("button", { name: "Change @long.dinh" }));
    await fireEvent.changeText(screen.getByLabelText("They will see you as"), "Đinh Long");
    await press("Send");
    await says("not sent");
    expect(s.send).not.toHaveBeenCalled();
    await press("@dinh.long");
    await press("Send");
    await says("sent");
    expect(s.send).toHaveBeenCalledWith("dinh.long");
  });

  it("offers free names when the one typed is not, and the next press sends", async () => {
    const send = jest.fn((as?: string): unknown => {
      if (as === "long") throw notFree("long.47", "long.82");
      return undefined;
    });
    await show({ people: () => KEPT }, send);
    await fireEvent.press(await screen.findByRole("button", { name: "Change @long.dinh" }));
    await fireEvent.changeText(screen.getByLabelText("They will see you as"), "long");
    await press("Send");
    await says("not sent");
    expect(screen.getByText("@long isn't available.")).toBeTruthy();
    await press("@long.82");
    await press("Send");
    await says("sent");
    expect(send.mock.calls).toEqual([["long"], ["long.82"]]);
  });

  it("sends nothing before the person could see the name: a press before the answer only shows it", async () => {
    let answer = (_: unknown) => {};
    const s = await show({ people: () => new Promise((r) => (answer = r)) });
    await press("Send");
    await act(async () => answer(KEPT));
    await says("not sent");
    expect(s.send).not.toHaveBeenCalled();
    expect(screen.getByText("They will see you as @long.dinh")).toBeTruthy();
    expect(screen.getByText("Check the name others will see, then press again.")).toBeTruthy();
    await press("Send");
    await says("sent");
  });

  it("shows the next name when an admin took the live one away", async () => {
    let people: object = { handle: "bad.word", people_field: "known" };
    const send = jest.fn((as?: string): unknown => {
      if (as !== "bad.word") return undefined;
      people = { ...KEPT, suggested: "reader.4821", handle_taken: "bad.word" };
      throw changed("reader.4821");
    });
    const s = await show({ people: () => people }, send);
    await waitFor(() => expect(s.client.call).toHaveBeenCalled());
    expect(screen.queryByTestId("seen-as")).toBeNull();
    await press("Send");
    await says("not sent");
    expect(screen.getByText("They will see you as @reader.4821")).toBeTruthy();
    await press("Send");
    await says("sent");
    expect(send).toHaveBeenLastCalledWith("reader.4821");
  });

  it("waits for another press when the live name was changed on another device", async () => {
    let people: object = { handle: "mai", people_field: "known" };
    const send = jest.fn((as?: string): unknown => {
      if (as !== "mai") return undefined;
      people = { handle: "mai.tran", people_field: "known" };
      throw changed("mai.tran");
    });
    const s = await show({ people: () => people }, send);
    await waitFor(() => expect(s.client.call).toHaveBeenCalled());
    await press("Send");
    await says("not sent");
    expect(screen.getByText("You're @mai.tran here now. Press again.")).toBeTruthy();
    await press("Send");
    await says("sent");
    expect(send.mock.calls).toEqual([["mai"], ["mai.tran"]]);
  });

  it("sends nothing while the name can't be read, for nobody saw which one goes out", async () => {
    const s = await show({
      people: () => {
        throw new ApiError("offline", "no answer", 0);
      },
    });
    await press("Send");
    await says("failed");
    expect(s.send).not.toHaveBeenCalled();
  });

  it("has no line with a server before v0.3.8, or Local, and the send goes as before", async () => {
    const s = await show({ people: () => ({ handle: "", name: "Long" }) });
    await press("Send");
    await says("sent");
    expect(s.send).toHaveBeenCalledWith(undefined);
    expect(screen.queryByTestId("seen-as")).toBeNull();
  });

  it("names the source a send goes through, and has no line for one that is older", async () => {
    const answers: Record<string, object> = {
      new: { suggested: "long", suggested_from: "email", server: "work.test" },
      old: { server: "old.test" },
    };
    const handle = (o: unknown) => answers[(o as { params: { id: string } }).params.id];
    await show({ "share-host-handle": handle }, undefined, "new");
    expect(await screen.findByText("They will see you as @long on work.test")).toBeTruthy();
    await screen.unmount();
    const s = await show({ "share-host-handle": handle }, undefined, "old");
    await press("Send");
    await says("sent");
    expect(s.send).toHaveBeenCalledWith(undefined);
  });

  it("asks for a name when the one kept was made up, and sends nothing until there is one", async () => {
    const s = await show({ people: () => ({ ...KEPT, suggested: "reader.8339", suggested_from: "nothing" }) });
    expect((await screen.findByTestId("name-field")).props.value).toBe("");
    expect(screen.getByText(/^Choose the @name people here see/)).toBeTruthy();
    expect(screen.queryByText(/reader/)).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
    await press("Send");
    await says("not sent");
    expect(screen.getByText("Choose your @name, then press again.")).toBeTruthy();
    // Said once.
    expect(screen.queryByText(/^Choose the @name people here see/)).toBeNull();
    expect(s.send).not.toHaveBeenCalled();
    await fireEvent.changeText(screen.getByTestId("name-field"), "mai");
    await press("Send");
    await says("sent");
    expect(s.send).toHaveBeenCalledWith("mai");
  });

  it("says which server a made-up name is for when it goes through another one, also while you type yours", async () => {
    await show(
      { "share-host-handle": () => ({ suggested: "reader.8339", suggested_from: "nothing", server: "work.test" }) },
      undefined,
      "new",
    );
    const field = await screen.findByTestId("name-field");
    expect(screen.getByText(/^Choose the @name people on work\.test see/)).toBeTruthy();
    await fireEvent.changeText(field, "mai");
    expect(screen.getByText("@mai on work.test")).toBeTruthy();
  });

  it("leaves other failures to the card", async () => {
    await show(
      { people: () => KEPT },
      jest.fn((): unknown => {
        throw new ApiError("not_found", "nobody is @mai", 404);
      }),
    );
    await screen.findByText("They will see you as @long.dinh");
    await press("Send");
    await says("failed");
    expect(screen.getByText("They will see you as @long.dinh")).toBeTruthy();
  });
});
