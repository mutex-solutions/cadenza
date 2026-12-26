/** What is chosen before giving the artifact itself, or changed on a link that is there: a link keeps its role and how many it is for. */
import type { ReactNode } from "react";
import { StyleSheet, View } from "react-native";
import { MAX_PAGE_NAME, PAGE_ENDS, type PageDays, type ShareChoices, type ShareRole } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { MONO, useTheme } from "../../theme";
import { CellGroup } from "../../ui/CellGroup";
import { Field } from "../../ui/Field";
import { Segmented } from "../../ui/Segmented";
import { SwitchCell } from "../../ui/SwitchCell";
import { Text } from "../../ui/Text";
import { useLargeText } from "../../ui/useLargeText";
import { FormPart } from "./PageForm";

const words = S.shareOriginal;
const ROLES = [
  { value: "view", label: words.canView },
  { value: "edit", label: words.canEdit },
] as const;

/** days is undefined while a link keeps the end it has. */
export type LinkForm = Pick<ShareChoices, "name"> & { days?: PageDays };

/** all: what it can say here. It keeps the room of the longest, so that a choice doesn't move under the finger; with large text the sheet is full and stays put anyway. */
function Hint({ now, all }: { now: string; all: readonly string[] }) {
  const { colors } = useTheme();
  const large = useLargeText();
  const longest = [now, ...all].reduce((a, b) => (b.length > a.length ? b : a));
  const line = [styles.hint, { color: colors.muted }];
  if (large || longest === now) return <Text style={line}>{now}</Text>;
  return (
    <View>
      <Text style={[line, styles.unseen]} accessibilityElementsHidden importantForAccessibility="no-hide-descendants">
        {longest}
      </Text>
      <Text style={[line, styles.over]}>{now}</Text>
    </View>
  );
}

export function LinkFields<T extends LinkForm>({
  value,
  onChange,
  endNow,
  children,
}: {
  value: T;
  onChange: (v: T) => void;
  /** The end it has, said while no other is chosen. */
  endNow?: string;
  children?: ReactNode;
}) {
  return (
    <>
      <FormPart label={words.until}>
        <Segmented
          label={words.until}
          options={PAGE_ENDS.map((e) => ({ value: String(e.days), label: e.label }))}
          value={value.days === undefined ? "" : String(value.days)}
          onChange={(days) => onChange({ ...value, days: Number(days) as PageDays })}
          testID="share-ends"
        />
        <Hint
          now={value.days === undefined ? `${endNow}. ${words.staysIn}` : value.days ? words.untilHint : words.neverHint}
          all={[words.untilHint, words.neverHint]}
        />
      </FormPart>
      {children}
      {/* A field brings room under it; the sheet spaces its parts itself. */}
      <View style={styles.name}>
        <Field
          label={words.linkName}
          value={value.name}
          onChangeText={(name) => onChange({ ...value, name })}
          maxLength={MAX_PAGE_NAME}
          testID="share-link-name"
        />
      </View>
    </>
  );
}

export function ShareChoicesForm({ value, onChange }: { value: ShareChoices; onChange: (v: ShareChoices) => void }) {
  return (
    <>
      <FormPart label={words.they}>
        <Segmented<ShareRole>
          label={words.they}
          options={ROLES}
          value={value.role}
          onChange={(role) => onChange({ ...value, role })}
          testID="share-role"
        />
        <Hint now={value.role === "edit" ? words.editHint : words.viewHint} all={[words.viewHint, words.editHint]} />
      </FormPart>
      <LinkFields value={value} onChange={onChange}>
        <CellGroup>
          <SwitchCell
            title={words.onePerson}
            sub={words.onePersonHint}
            value={value.onePerson}
            onChange={(onePerson) => onChange({ ...value, onePerson })}
            testID="share-one-person"
          />
        </CellGroup>
      </LinkFields>
    </>
  );
}

const styles = StyleSheet.create({
  hint: { fontFamily: MONO, fontSize: 13, lineHeight: 18 },
  unseen: { opacity: 0 },
  over: { position: "absolute", top: 0, left: 0, right: 0 },
  name: { marginBottom: -12 },
});
