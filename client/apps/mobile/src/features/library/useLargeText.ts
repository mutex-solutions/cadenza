import { useContext } from "react";
import { useWindowDimensions } from "react-native";
import { TypeContext } from "../../ui/Text";

/** From here on a line made for one row of words has no room for them. */
const LARGE = 1.3;

/** Whether text is drawn large, by the phone's setting and the app's Text size together. */
export function useLargeText(): boolean {
  return useWindowDimensions().fontScale * useContext(TypeContext).scale >= LARGE;
}
