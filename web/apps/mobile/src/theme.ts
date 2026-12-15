/** The phone's theme: the chosen appearance, its colours, and the app's monospace. */
import { createContext, useContext } from "react";
import { useColorScheme } from "react-native";
import { MONO_FAMILY } from "./lib/monoFont";
import { colorsFor, type Appearance, type Colors } from "./lib/palette";

export type { Appearance, Colors };
export { APPEARANCES } from "./lib/palette";

/** Monospace for the app (Terminal style), bundled with the app on both platforms. */
export const MONO = MONO_FAMILY;

/** The chosen appearance, provided at the top of the app. */
export const AppearanceContext = createContext<Appearance>("auto");

export function useTheme(): { colors: Colors; scheme: "light" | "dark" } {
  const appearance = useContext(AppearanceContext);
  const system = useColorScheme();
  return colorsFor(appearance, system);
}
