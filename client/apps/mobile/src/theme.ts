/** The phone's theme: the chosen appearance, its colours, and the app's two fonts. */
import { createContext, useContext } from "react";
import { useColorScheme } from "react-native";
import { MONO_FAMILY, SANS_FAMILY } from "./lib/monoFont";
import { colorsFor, DEFAULT_LOOK, type Appearance, type Colors, type LookPrefs } from "./lib/palette";

export type { Appearance, Colors, LookPrefs };
export { APPEARANCES, agentColor } from "./lib/palette";

/** Monospace for the app (Terminal style), bundled with the app on both platforms. */
export const MONO = MONO_FAMILY;

/** Sans for questions, notes and long text, bundled too. */
export const SANS = SANS_FAMILY;

/** The chosen appearance, provided at the top of the app. */
export const AppearanceContext = createContext<Appearance>("auto");

/** The chosen Style and colour scheme, provided at the top of the app. */
export const LookContext = createContext<LookPrefs>(DEFAULT_LOOK);

export function useTheme(): { colors: Colors; scheme: "light" | "dark" } {
  const appearance = useContext(AppearanceContext);
  const system = useColorScheme();
  return colorsFor(appearance, system, useContext(LookContext));
}
