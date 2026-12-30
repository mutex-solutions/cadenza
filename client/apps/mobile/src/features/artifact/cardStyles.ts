import { StyleSheet } from "react-native";
import { MONO, SANS } from "../../theme";

/** The look of a card in which an agent asks for something: a question or a review. */
export const cardStyles = StyleSheet.create({
  card: {
    borderLeftWidth: 2.5,
    borderTopRightRadius: 14,
    borderBottomRightRadius: 14,
    paddingTop: 14,
    paddingHorizontal: 16,
    paddingBottom: 16,
    gap: 12,
    marginHorizontal: 16,
    marginTop: 22,
  },
  head: { flexDirection: "row", alignItems: "center", gap: 6 },
  // With very large text the time goes under the words: beside it they would have room for one letter.
  headLarge: { flexWrap: "wrap" },
  whenLarge: { flexBasis: "100%" },
  who: { fontFamily: MONO, fontSize: 13, fontWeight: "600", flex: 1 },
  question: { fontFamily: SANS, fontSize: 19, lineHeight: 27, fontWeight: "500" },
  small: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
  actions: { flexDirection: "row", flexWrap: "wrap", gap: 10, paddingTop: 2 },
});
