/** The least height of Share, so that its tabs stay where they are while it loads and when another one is chosen. */
import { useWindowDimensions } from "react-native";

/** What the tab Share needs before the first share, at the usual text size. */
const FIRST_SHARE = 620;

export function useSteadyBody(): number {
  const { height, fontScale } = useWindowDimensions();
  return Math.min(FIRST_SHARE * Math.max(fontScale, 1), Math.round(height * 0.74));
}
