// tokens' readability test holds these colours to WCAG AA in every look.
import { expect, it } from "@jest/globals";
import { render, screen } from "@testing-library/react-native";
import { colorsFor } from "../lib/palette";
import { Checkbox } from "./Checkbox";
import { AppearanceContext } from "../theme";
import { SwitchTrack } from "./SwitchTrack";

const { colors } = colorsFor("light", null);
const drawn = () => JSON.stringify(screen.toJSON());

it("a box to tick has an edge you can see", async () => {
  await render(<Checkbox label="Remember me" checked={false} onChange={() => undefined} />);
  expect(drawn()).toContain(`"borderColor":"${colors.muted}"`);
});

it.each(["light", "dark"] as const)("a switch can be seen on and off in %s mode, and its knob on both", async (mode) => {
  const c = colorsFor(mode, null).colors;
  // Off it is an outline with a knob of the same grey.
  for (const [value, fill, edge, knob] of [
    [false, "transparent", c.edge, c.edge],
    [true, c.accent, c.accent, c.accentText],
  ] as const) {
    const { unmount } = await render(
      <AppearanceContext.Provider value={mode}>
        <SwitchTrack value={value} />
      </AppearanceContext.Provider>,
    );
    const fills = [...drawn().matchAll(/"backgroundColor":"([^"]*)"/g)].map((m) => m[1]);
    expect(fills).toEqual([fill, knob]);
    expect(drawn()).toContain(`"borderColor":"${edge}"`);
    await unmount();
  }
});
