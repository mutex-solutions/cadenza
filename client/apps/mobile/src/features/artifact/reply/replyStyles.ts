/** Styles shared by the reply panel's cards. */
import { StyleSheet } from "react-native";
import { MONO } from "../../../theme";

export const replyStyles = StyleSheet.create({
  card: {
    borderWidth: 1,
    borderRadius: 12,
    padding: 12,
    marginBottom: 14,
    gap: 4,
  },
  /** Every line has a size of its own: without one the app's Text size leaves it small. */
  said: { fontFamily: MONO, fontSize: 14, lineHeight: 20 },
  wrap: { flexDirection: "row", flexWrap: "wrap", gap: 8, marginBottom: 6 },
  chip: {
    borderWidth: 1,
    borderRadius: 18,
    paddingHorizontal: 14,
    paddingVertical: 8,
    minHeight: 44,
    justifyContent: "center",
  },
  input: {
    borderRadius: 10,
    padding: 10,
    minHeight: 64,
    fontSize: 16,
    textAlignVertical: "top",
    marginBottom: 6,
  },
  row: { flexDirection: "row", flexWrap: "wrap", gap: 8, marginTop: 6 },
});
