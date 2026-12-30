/** The destination can add a field, a sender and a button after the sheet is already taking presses. */
import type { ReactNode } from "react";
import { View } from "react-native";
import { useNameLineState } from "../names/useNameLine";
import { TELL_PEOPLE, type NameLine } from "@cadenza/app-state";
import { Text, TextInput } from "../../ui/Text";
import { useLargeText, useTextScale } from "../../ui/useLargeText";
import { emptyField } from "./PeopleField";

export function SendRoom({
  keep,
  line,
  children,
}: {
  line?: NameLine;
  keep: false | "field" | "sender" | "senderAndButton";
  children: ReactNode;
}) {
  const large = useLargeText();
  const scale = useTextScale();
  const state = useNameLineState(line);
  // Keep the same parent for a focused sender field when its minimum height goes away.
  if (!keep && !state?.name && !state?.look) return children;
  if (keep === "field") {
    // Let native layout size the empty input and wrap its hint at the actual sheet width.
    return (
      children ?? (
        <View style={{ opacity: 0 }} pointerEvents="none" accessibilityElementsHidden importantForAccessibility="no-hide-descendants">
          {large ? <Text style={emptyField.hint}>{TELL_PEOPLE}</Text> : null}
          <View style={emptyField.box}>
            <TextInput style={emptyField.input} value="" editable={false} focusable={false} accessible={false} />
          </View>
        </View>
      )
    );
  }
  const sender = large ? 44 + 3 * 19 * scale : Math.max(44, 2 * 19 * scale);
  // Until Send appears, its height and the gap before Copy link are part of the sender's row.
  const height = { sender, senderAndButton: sender + 50 + 10 };
  return <View style={{ minHeight: keep ? height[keep] : undefined }}>{children}</View>;
}
