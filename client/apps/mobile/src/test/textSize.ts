/** The text size of the phone, for every component drawn after it. */
import { jest } from "@jest/globals";
import type { useWindowDimensions } from "react-native";

/** The module itself: a spy on "react-native" reaches only the test that sets it, not the components. */
const real = jest.requireActual<{ default: typeof useWindowDimensions }>("react-native/Libraries/Utilities/useWindowDimensions");

export function textSize(fontScale: number): void {
  jest.spyOn(real, "default").mockReturnValue({ width: 390, height: 844, scale: 3, fontScale });
}
