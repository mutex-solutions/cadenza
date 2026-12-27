import { Pressable, StyleSheet, View } from "react-native";
import type { HostQuestion, QuestionAct } from "../../../lib/hostQuestions";
import { MONO, SANS, useTheme } from "../../../theme";
import { Button } from "../../../ui/Button";
import { FermataIcon } from "../../../ui/Icon";
import { RichText } from "../../../ui/RichText";
import { LiveText } from "../../../ui/spoken";
import { Text } from "../../../ui/Text";
import { AttachButton } from "../attach/AttachButton";
import { cardStyles } from "../cardStyles";
import { RecipientLine } from "../Recipient";
import { Choices } from "./Choices";

/** The question at the top of a version, as the page draws the ones at a part. Your own words open a sheet. */
export function AskedCard(props: { card: HostQuestion; onAct: (act: QuestionAct, choice?: number) => void }) {
  const { colors } = useTheme();
  const { card, onAct } = props;
  return (
    <View
      testID="ask-card"
      style={[
        cardStyles.card,
        { backgroundColor: card.open ? colors.accentSoft : colors.sheet2, borderLeftColor: card.open ? colors.accent : colors.lineStrong },
      ]}
    >
      <View style={cardStyles.head}>
        <FermataIcon size={15} color={card.open ? colors.accentInk : colors.mutedOnFill} />
        <Text style={[cardStyles.who, { color: card.open ? colors.accentInk : colors.mutedOnFill }]}>{card.head}</Text>
      </View>
      {card.html ? <RichText style={[cardStyles.question, { color: colors.text }]} html={card.html} /> : null}
      {card.proposal ? (
        <RichText
          testID="ask-proposal"
          style={[styles.box, { color: colors.text, borderColor: colors.line, backgroundColor: colors.sheet }]}
          html={card.proposal}
        />
      ) : null}
      <Choices choices={card.choices} disabled={!card.open} onChoose={(i) => onAct("choose", i)} />
      {card.reason ? <Text style={[cardStyles.small, { color: colors.text2 }]}>{card.reason}</Text> : null}
      {card.words ? (
        <Pressable
          testID="ask-note"
          accessibilityRole="button"
          accessibilityLabel={card.words.empty ? card.words.label : `${card.words.label}: ${card.words.text}`}
          onPress={() => onAct("write")}
          style={[styles.box, { borderColor: colors.edge, backgroundColor: colors.sheet }]}
        >
          <Text style={[styles.words, { color: card.words.empty ? colors.mutedOnFill : colors.text }]}>{card.words.text}</Text>
        </Pressable>
      ) : null}
      {card.attach ? (
        <View style={styles.tools}>
          <AttachButton
            icon="clip"
            label={card.attach.label}
            count={card.attach.count}
            off={card.attach.off}
            onPress={() => onAct("files")}
          />
          <AttachButton icon="image" label={card.attach.picture} off={card.attach.off} onPress={() => onAct("picture")} />
          {card.attach.artifact ? (
            <AttachButton
              icon="canvas"
              label={card.attach.artifact}
              off={card.attach.off || card.attach.full}
              onPress={() => onAct("artifact")}
            />
          ) : null}
        </View>
      ) : null}
      {card.said ? <Text style={[styles.words, { color: colors.text }]}>{card.said}</Text> : null}
      <RecipientLine
        who={card.goes?.who}
        sessionId={card.goes?.sessionId}
        pick={(id) =>
          onAct(
            "to",
            card.goes?.who?.choices.findIndex((c) => c.session_id === id),
          )
        }
      />
      {card.before ? <Text style={[cardStyles.small, { color: colors.mutedOnFill }]}>{card.before}</Text> : null}
      {card.error ? (
        <LiveText accessibilityRole="alert" style={[cardStyles.small, { color: colors.danger }]}>
          {card.error}
        </LiveText>
      ) : null}
      {card.state ? <LiveText style={[cardStyles.small, { color: colors.mutedOnFill }]}>{card.state}</LiveText> : null}
      {card.hint ? <Text style={[cardStyles.small, { color: colors.text2 }]}>{card.hint}</Text> : null}
      <CardButtons card={card} onAct={onAct} />
    </View>
  );
}

/** A card's buttons, in one row that wraps on a narrow phone. */
function CardButtons(props: { card: HostQuestion; onAct: (act: QuestionAct) => void }) {
  if (!props.card.buttons.length) return null;
  return (
    <View style={cardStyles.actions}>
      {props.card.buttons.map((b) => (
        <Button
          key={b.act}
          testID={b.act === "send" ? "send-answer" : `question-${b.act}`}
          title={b.label}
          kind={b.main ? "accent" : "secondary"}
          size="small"
          grow
          disabled={b.off}
          onPress={() => props.onAct(b.act)}
        />
      ))}
    </View>
  );
}

const styles = StyleSheet.create({
  tools: { flexDirection: "row", gap: 4 },
  box: {
    borderWidth: 1,
    borderRadius: 12,
    minHeight: 48,
    paddingHorizontal: 14,
    paddingVertical: 12,
    fontFamily: SANS,
    fontSize: 16,
    lineHeight: 23,
  },
  words: { fontFamily: MONO, fontSize: 16, lineHeight: 22 },
});
