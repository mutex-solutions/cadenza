import { useState } from "react";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import { afterEach, beforeEach, expect, it, jest } from "@jest/globals";
import { Platform, Pressable } from "react-native";
import { LOST_MS, SLIDE_MS } from "../lib/modalTurns";
import { ANIMATION, freshIos, ios } from "../test/iosModal";
import { SafeArea } from "../test/safeArea";
import { MenuSheet } from "./MenuSheet";
import { Sheet } from "./Sheet";
import { Text } from "./Text";

jest.unmock("../lib/modalTurns");

jest.mock("react-native/Libraries/Modal/Modal", () => jest.requireActual("../test/iosModal"));

beforeEach(() => {
  jest.useFakeTimers();
  freshIos();
});
afterEach(async () => {
  await later(SLIDE_MS + LOST_MS);
  jest.useRealTimers();
  jest.restoreAllMocks();
});

/** In steps, as React draws only at the end of each. */
async function later(ms: number) {
  for (let t = 0; t < ms; t += 100) await act(async () => void (await jest.advanceTimersByTimeAsync(100)));
}

/** A row's menu, and Share after it. kept: the sheet stays in the tree while it is closed. */
function Row({ kept }: { kept: boolean }) {
  const [open, setOpen] = useState<"menu" | "share" | "agents">();
  const close = () => setOpen(undefined);
  return (
    <>
      <Pressable testID="row" onLongPress={() => setOpen("menu")} />
      <MenuSheet
        visible={open === "menu"}
        title="Offer"
        testID="menu"
        onClose={close}
        items={[{ icon: "share", label: "Share", testID: "row-share", run: () => setOpen("share") }]}
      />
      {kept || open === "share" ? (
        <Sheet visible={open === "share"} title="Share it" onClose={close}>
          <Pressable testID="agents" onPress={() => setOpen("agents")} />
        </Sheet>
      ) : null}
      <Sheet visible={open === "agents"} title="Agents" onClose={close}>
        <Text>Who reads it</Text>
      </Sheet>
    </>
  );
}

it.each([true, false])("opens Share from a row's menu, and a third sheet from there, five times (sheet kept: %s)", async (kept) => {
  await render(<Row kept={kept} />, { wrapper: SafeArea });
  for (let i = 0; i < 5; i++) {
    await fireEvent(screen.getByTestId("row"), "longPress");
    await later(ANIMATION + 100);
    await fireEvent.press(screen.getByTestId("row-share"));
    // The menu slides away, Share slides up, and each is heard of a step later: nobody presses a sheet that still moves.
    await later(2 * ANIMATION + 200);
    expect(screen.getByText("Share it")).toBeTruthy();
    await fireEvent.press(screen.getByTestId("agents"));
    await later(2 * SLIDE_MS);
    expect(screen.queryByText("Share it")).toBeNull();
    expect(screen.getByText("Agents")).toBeTruthy();
    await fireEvent.press(screen.getByTestId("sheet-close"));
    await later(ANIMATION + 100);
    expect(screen.queryByText("Agents")).toBeNull();
  }
  expect(ios.dropped).toBe(0);
});

it("opens a sheet again that iOS dropped all the same", async () => {
  ios.dropNext = 1;
  await render(
    <Sheet visible title="Share it" onClose={() => undefined}>
      <Text>Body</Text>
    </Sheet>,
    { wrapper: SafeArea },
  );
  await later(2 * LOST_MS + ANIMATION);
  expect(ios.dropped).toBe(1);
  expect(ios.moving).toBe(false);
  expect(screen.getByText("Share it")).toBeTruthy();
});

it("closes a sheet that iOS never shows, so that nothing lies over the app", async () => {
  ios.dropNext = 99;
  const onClose = jest.fn();
  await render(
    <Sheet visible title="Share it" onBack={() => undefined} onClose={onClose}>
      <Text>Body</Text>
    </Sheet>,
    { wrapper: SafeArea },
  );
  await later(4 * LOST_MS);
  expect(onClose).toHaveBeenCalledTimes(1);
  expect(screen.queryByText("Body")).toBeNull();
});

it("does with VoiceOver's escape gesture what Android's Back does: a step back, or it closes", async () => {
  const onBack = jest.fn();
  const onClose = jest.fn();
  const sheet = (step: boolean) => (
    <Sheet visible title="Share it" onBack={step ? onBack : undefined} onClose={onClose}>
      <Text>Body</Text>
    </Sheet>
  );
  await render(sheet(true), { wrapper: SafeArea });
  await later(ANIMATION + 100);
  await fireEvent(screen.getByText("Body"), "accessibilityEscape");
  expect([onBack, onClose].map((f) => f.mock.calls.length)).toEqual([1, 0]);
  await screen.rerender(sheet(false));
  await fireEvent(screen.getByText("Body"), "accessibilityEscape");
  expect([onBack, onClose].map((f) => f.mock.calls.length)).toEqual([1, 1]);
});

it("doesn't wait on Android", async () => {
  jest.replaceProperty(Platform, "OS", "android");
  ios.android = true;
  const { rerender } = await render(<Two first />, { wrapper: SafeArea });
  await rerender(<Two first={false} />);
  expect(screen.getByText("Second")).toBeTruthy();
});

const Two = ({ first }: { first: boolean }) => (
  <>
    <Sheet visible={first} title="First" onClose={() => undefined}>
      {null}
    </Sheet>
    <Sheet visible={!first} title="Second" onClose={() => undefined}>
      {null}
    </Sheet>
  </>
);
