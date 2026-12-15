import { createContext, useContext } from "react";
import { Platform, useColorScheme } from "react-native";
import { colorsFor, type Appearance, type Colors } from "./lib/palette";

export type { Appearance, Colors };
export { APPEARANCES } from "./lib/palette";

/** Monospace for the app (Terminal style); the platform's own until the bundled fonts land. */
export const MONO = Platform.select({ ios: "Menlo", default: "monospace" });

/** The chosen appearance, provided at the top of the app. */
export const AppearanceContext = createContext<Appearance>("auto");

export function useTheme(): { colors: Colors; scheme: "light" | "dark" } {
  const appearance = useContext(AppearanceContext);
  const system = useColorScheme();
  return colorsFor(appearance, system);
}
