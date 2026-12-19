/**
 * The app's Text and TextInput: React Native's, with the reader's type
 * applied live (the mock's Text size and the style's fonts). A size from a
 * style sheet is multiplied by the text size scale, and the app's two
 * families (MONO, SANS) become the current look's. Screens import these
 * instead of React Native's, so every style sheet keeps its base values.
 */
import { createContext, useContext, type ComponentProps } from "react";
import { StyleSheet, Text as RNText, TextInput as RNTextInput, type StyleProp, type TextStyle } from "react-native";
import { MONO, SANS } from "../theme";

/** The reader's type: the text size scale and the families to draw with. */
export interface Type {
  scale: number;
  mono: string;
  sans: string;
}

export const TypeContext = createContext<Type>({ scale: 1, mono: MONO, sans: SANS });

/**
 * A style with the type applied: sizes scaled, the app's families swapped.
 * @internal Exported for its tests.
 */
export function typed(style: StyleProp<TextStyle>, t: Type): StyleProp<TextStyle> {
  if (t.scale === 1 && t.mono === MONO && t.sans === SANS) return style;
  const f = StyleSheet.flatten(style) as TextStyle | undefined;
  if (!f) return style;
  const family = f.fontFamily === MONO ? t.mono : f.fontFamily === SANS ? t.sans : f.fontFamily;
  return {
    ...f,
    ...(typeof f.fontSize === "number" ? { fontSize: f.fontSize * t.scale } : {}),
    ...(typeof f.lineHeight === "number" ? { lineHeight: f.lineHeight * t.scale } : {}),
    ...(family ? { fontFamily: family } : {}),
  };
}

export function Text(props: ComponentProps<typeof RNText>) {
  const t = useContext(TypeContext);
  return <RNText {...props} style={typed(props.style, t)} />;
}

export function TextInput(props: ComponentProps<typeof RNTextInput>) {
  const t = useContext(TypeContext);
  return <RNTextInput {...props} style={typed(props.style, t)} />;
}
