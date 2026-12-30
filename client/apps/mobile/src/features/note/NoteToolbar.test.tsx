import { expect, it, jest } from "@jest/globals";
import { render, screen } from "@testing-library/react-native";
import { StyleSheet } from "react-native";
import { MONO, SANS } from "../../theme";
import { textAt } from "../../test/textSize";
import { SafeArea } from "../../test/safeArea";
import { TypeContext } from "../../ui/Text";
import { NoteToolbar } from "./NoteToolbar";

/** How high a line of these letters is, beside their size. */
const LINE = 1.36;

it.each([1, 1.125, 1.25])("draws no sign higher than its button, with the largest text of the phone and Text size %s", async (scale) => {
  await render(
    <TypeContext.Provider value={{ scale, mono: MONO, sans: SANS }}>
      <NoteToolbar task="open" disabled={false} keyboardUp onAction={jest.fn()} onPhoto={jest.fn()} onAttach={jest.fn()} />
    </TypeContext.Provider>,
    { wrapper: SafeArea },
  );
  const height = (sign: string, largest: number) => {
    const { maxFontSizeMultiplier: most = largest, style } = screen.getByText(sign).props;
    return StyleSheet.flatten(style).fontSize * Math.min(most, largest) * LINE;
  };
  for (const sign of ["☐", "B", "I", "▦", "↶", "↷"]) {
    expect(height(sign, 3.12)).toBeLessThanOrEqual(44);
    // Up to there they grow as before.
    expect(height(sign, 1.35)).toBeCloseTo(17 * scale * 1.35 * LINE);
  }
  expect(height("Tick", 3.12)).toBeLessThanOrEqual(36);
  for (const name of ["Checklist", "Bold", "Italic", "Table", "Undo", "Redo", "Take a photo", "Attach files"])
    expect(screen.getByRole("button", { name })).toHaveStyle({ height: 44 });
});

it.each([1, 1.35, 1.94])("keeps the original toolbar text at scale %s", async (scale) => {
  textAt(scale);
  await render(<NoteToolbar task="open" disabled={false} keyboardUp onAction={jest.fn()} onPhoto={jest.fn()} onAttach={jest.fn()} />, {
    wrapper: SafeArea,
  });
  for (const sign of ["☐", "B", "I", "▦", "↶", "↷", "Tick"]) expect(screen.getByText(sign).props.maxFontSizeMultiplier).toBeUndefined();
  textAt(2);
});
