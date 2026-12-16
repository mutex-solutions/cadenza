/** Layout shared by the reply panel's cards: the card frame, text boxes, button rows and choice chips. */
import { StyleSheet } from "react-native";

export const replyStyles = StyleSheet.create({
  card: {
    borderWidth: 1,
    borderRadius: 12,
    padding: 12,
    marginBottom: 14,
    gap: 4,
  },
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
    borderWidth: 1,
    borderRadius: 10,
    padding: 10,
    minHeight: 64,
    fontSize: 16,
    textAlignVertical: "top",
    marginVertical: 6,
  },
  row: { flexDirection: "row", flexWrap: "wrap", gap: 8, marginTop: 6 },
});
