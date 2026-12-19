import { StyleSheet } from "react-native";
import { MONO } from "../../theme";

/** The mock's `.ask.req`, shared by the access and publish request cards: the pencil edge, rounded on the right. */
export const req = StyleSheet.create({
  card: {
    borderLeftWidth: 2.5,
    borderTopRightRadius: 14,
    borderBottomRightRadius: 14,
    paddingTop: 14,
    paddingHorizontal: 16,
    paddingBottom: 16,
    gap: 8,
    marginHorizontal: 16,
    marginTop: 22,
  },
  head: { fontFamily: MONO, fontSize: 13, fontWeight: "600" },
  body: { fontFamily: MONO, fontSize: 15, lineHeight: 21 },
  small: { fontFamily: MONO, fontSize: 12 },
  actions: { flexDirection: "row", gap: 10, marginTop: 4 },
});
