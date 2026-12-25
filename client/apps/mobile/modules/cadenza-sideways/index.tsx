// JavaScript side of the cadenza-sideways native view. Where it isn't built (iOS, tests, an older build of the app) it
// is a plain view.
import { View, type ViewProps } from "react-native";
import { requireNativeView, requireOptionalNativeModule } from "expo";

type Props = ViewProps & {
  /** A touch that starts this near the window's left edge (dp) is left to the screen, which has a swipe of its own there. */
  edge?: number;
};

const Native = requireOptionalNativeModule("CadenzaSideways") ? requireNativeView<Props>("CadenzaSideways") : null;

/**
 * Around a web page or a sideways list inside a page that scrolls up and down. Android's scroll view takes a finger as
 * soon as it moved a little up or down, also when it moved more sideways; here the direction is decided once, at the start.
 */
export function SidewaysArea({ edge, ...view }: Props) {
  return Native ? <Native edge={edge ?? 0} {...view} /> : <View {...view} />;
}
