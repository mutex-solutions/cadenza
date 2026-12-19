import { describe, expect, it } from "@jest/globals";
import { render, screen } from "@testing-library/react-native";
import { StyleSheet } from "react-native";
import { MONO, SANS } from "../theme";
import { Text, typed, TypeContext } from "./Text";

describe("typed", () => {
  it("leaves the default type alone", () => {
    const style = { fontSize: 14 };
    expect(typed(style, { scale: 1, mono: MONO, sans: SANS })).toBe(style);
  });
  it("scales sizes and swaps the app's families", () => {
    expect(typed([{ fontFamily: MONO, fontSize: 16, lineHeight: 20 }], { scale: 1.125, mono: "Fira Code", sans: "Fira Sans" })).toEqual({
      fontFamily: "Fira Code",
      fontSize: 18,
      lineHeight: 22.5,
    });
    expect(typed({ fontFamily: SANS }, { scale: 0.875, mono: "X", sans: "Manrope" })).toEqual({ fontFamily: "Manrope" });
  });
});

describe("Text", () => {
  it("draws with the reader's type", async () => {
    await render(
      <TypeContext.Provider value={{ scale: 0.875, mono: "IBM Plex Mono", sans: "IBM Plex Sans" }}>
        <Text style={{ fontFamily: MONO, fontSize: 16 }}>Hello</Text>
      </TypeContext.Provider>,
    );
    expect(StyleSheet.flatten(screen.getByText("Hello").props.style)).toMatchObject({ fontFamily: "IBM Plex Mono", fontSize: 14 });
  });
});
