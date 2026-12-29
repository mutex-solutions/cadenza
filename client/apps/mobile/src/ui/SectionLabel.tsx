import type { ComponentRef, Ref } from "react";
import { StyleSheet, type Text as NativeText } from "react-native";
import { Title } from "./Title";
import { MONO, useTheme } from "../theme";

/**
 * A muted, title-case label over a group. In a sheet, whose body already
 * spaces its parts, it sits tight on its group; a sub label names a group
 * inside a section.
 */
export function SectionLabel(props: {
  children: string;
  first?: boolean;
  inSheet?: boolean;
  sub?: boolean;
  /** For a page that opens here: where a screen reader starts. */
  ref?: Ref<ComponentRef<typeof NativeText>>;
}) {
  const { colors } = useTheme();
  return (
    <Title
      ref={props.ref}
      accessibilityRole="header"
      style={[styles.lbl, props.first && styles.first, props.inSheet && styles.sheet, props.sub && styles.sub, { color: colors.muted }]}
    >
      {props.children}
    </Title>
  );
}

const styles = StyleSheet.create({
  lbl: { fontFamily: MONO, fontSize: 13, lineHeight: 24, fontWeight: "600", marginTop: 26, marginBottom: 8, marginHorizontal: 4 },
  first: { marginTop: 8 },
  sheet: { marginTop: 4, marginBottom: -6 },
  sub: { fontSize: 12, fontWeight: "500", marginTop: 12, marginBottom: 6 },
});
