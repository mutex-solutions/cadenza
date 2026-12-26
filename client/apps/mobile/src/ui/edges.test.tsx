// tokens' readability test holds these colours to WCAG AA in every look.
import { expect, it } from "@jest/globals";
import { render, screen } from "@testing-library/react-native";
import { colorsFor } from "../lib/palette";
import { Checkbox } from "./Checkbox";
import { SwitchTrack } from "./SwitchTrack";

const { colors } = colorsFor("light", null);
const drawn = () => JSON.stringify(screen.toJSON());

it("a box to tick has an edge you can see", async () => {
  await render(<Checkbox label="Remember me" checked={false} onChange={() => undefined} />);
  expect(drawn()).toContain(`"borderColor":"${colors.muted}"`);
});

it("a switch can be seen on and off, and its knob on both", async () => {
  await render(<SwitchTrack value={false} />);
  expect(drawn()).toContain(`"backgroundColor":"${colors.muted}"`);
  expect(drawn()).toContain(`"backgroundColor":"${colors.accentText}"`);
  await screen.rerender(<SwitchTrack value />);
  expect(drawn()).toContain(`"backgroundColor":"${colors.accent}"`);
});
