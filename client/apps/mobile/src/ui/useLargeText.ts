import { useContext } from "react";
import { useWindowDimensions } from "react-native";
import { TypeContext } from "./Text";

/** From here on a line made for one row of words has no room for them. */
const LARGE = 1.3;
/** From here on a title has no room beside anything: only a few of its letters would fit. */
const VERY_LARGE = 2;

/** Whether text is drawn large, by the phone's setting and the app's Text size together. */
export function useLargeText(): boolean {
  return useWindowDimensions().fontScale * useContext(TypeContext).scale >= LARGE;
}

/** Whether text is drawn so large that what stands beside a title goes below it. */
export const useVeryLargeText = (): boolean => useTextScale() >= VERY_LARGE;

/** How much larger than at 100 % text is drawn: what stands beside words grows with them. */
export function useTextScale(): number {
  return useWindowDimensions().fontScale * useContext(TypeContext).scale;
}
