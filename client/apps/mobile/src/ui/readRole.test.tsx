import { afterEach, describe, expect, it, jest } from "@jest/globals";
import { render, screen } from "@testing-library/react-native";
import { Platform } from "react-native";
import { SafeArea } from "../test/safeArea";
import { MenuSheet } from "./MenuSheet";
import { Segmented } from "./Segmented";

jest.unmock("./readRole");
afterEach(() => void jest.restoreAllMocks());

/** What the phone is told a row of a menu and the chosen tab are. */
async function kinds(os: "ios" | "android") {
  jest.replaceProperty(Platform, "OS", os);
  await render(
    <>
      <MenuSheet
        visible
        title="Offer"
        testID="menu"
        onClose={jest.fn()}
        items={[{ icon: "share", label: "Share", testID: "row", run: jest.fn() }]}
      />
      <Segmented label="How" value="a" options={[{ value: "a", label: "Send" }]} onChange={jest.fn()} />
    </>,
    { wrapper: SafeArea },
  );
  const row = screen.getByTestId("row").props;
  const tab = screen.getByLabelText("How").children[0] as unknown as { props: Record<string, unknown> };
  return [row.accessibilityRole, tab.props.accessibilityRole, tab.props.accessibilityState];
}

describe("what a control is, for a screen reader", () => {
  it("is a button on an iPhone for a menu's row and a tab, which it has no word for", async () => {
    expect(await kinds("ios")).toEqual(["button", "button", expect.objectContaining({ selected: true })]);
  });
  it("is said as it is on Android", async () => {
    expect(await kinds("android")).toEqual(["menuitem", "tab", expect.objectContaining({ selected: true })]);
  });
});
