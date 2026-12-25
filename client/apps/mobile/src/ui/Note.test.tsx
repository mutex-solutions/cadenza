import { describe, expect, it } from "@jest/globals";
import { render, screen } from "@testing-library/react-native";
import { Note } from "./Note";

describe("Note", () => {
  it("is announced when it says what went wrong or what was done, not when it only explains", async () => {
    await render(
      <>
        <Note tone="error">Wrong code</Note>
        <Note tone="done">Pixel 9 is approved</Note>
        <Note>Kept on this phone.</Note>
        <Note tone="strong">Only approve your own.</Note>
      </>,
    );
    const live = (text: string) => screen.getByText(text).props.accessibilityLiveRegion;
    expect(live("Wrong code")).toBe("polite");
    expect(live("Pixel 9 is approved")).toBe("polite");
    expect(live("Kept on this phone.")).toBeUndefined();
    expect(live("Only approve your own.")).toBeUndefined();
  });
});
