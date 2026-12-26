/** What is chosen for a public page: when it ends, Keep up to date and its name. */
import type { ReactNode } from "react";
import { StyleSheet, View } from "react-native";
import { MAX_PAGE_NAME, OLD_HOST, PAGE_ENDS, type PageDays } from "@cadenza/app-state";
import { MONO, useTheme } from "../../theme";
import { CellGroup } from "../../ui/CellGroup";
import { Field } from "../../ui/Field";
import { Note } from "../../ui/Note";
import { Segmented } from "../../ui/Segmented";
import { SwitchCell } from "../../ui/SwitchCell";
import { Text } from "../../ui/Text";

export interface PageFormValue {
  name: string;
  /** Undefined keeps the end the page has. */
  days?: PageDays;
  sync: boolean;
}

/** A part of the form under its label; every label in it looks the same. */
export function FormPart(props: { label: string; children: ReactNode }) {
  const { colors } = useTheme();
  return (
    <View style={styles.field}>
      <Text style={[styles.label, { color: colors.muted }]}>{props.label}</Text>
      {props.children}
    </View>
  );
}

export function PageForm(props: {
  value: PageFormValue;
  onChange: (value: PageFormValue) => void;
  /** Whether its server can end a page; undefined until it is known. */
  canEnd?: boolean;
  /** The end the page has, said while no other is chosen. */
  endNow?: string;
  /** Said under Keep up to date. */
  syncLine: string;
  /** An older version is on screen: a page of it is never kept up to date. */
  noSync?: boolean;
}) {
  const { colors } = useTheme();
  const { value, onChange } = props;
  return (
    <>
      {props.canEnd === false ? (
        <Note>{OLD_HOST}</Note>
      ) : (
        <FormPart label="When it ends">
          <Segmented
            label="When it ends"
            options={PAGE_ENDS.map((e) => ({ value: String(e.days), label: e.label }))}
            value={value.days === undefined ? "" : String(value.days)}
            onChange={(days) => onChange({ ...value, days: Number(days) as PageDays })}
            disabled={!props.canEnd}
            testID="page-ends"
          />
          <Text style={[styles.label, { color: colors.muted }]}>
            {value.days === undefined
              ? `${props.endNow}. After its end nobody can open it.`
              : value.days
                ? "Counted from now, then nobody can open it."
                : "It stays open until you switch it off."}
          </Text>
        </FormPart>
      )}
      {props.noSync ? null : (
        <CellGroup>
          <SwitchCell
            title="Keep up to date"
            sub={props.syncLine}
            value={value.sync}
            onChange={(sync) => onChange({ ...value, sync })}
            testID="page-sync"
          />
        </CellGroup>
      )}
      {/* A field brings room under it; the sheet spaces its parts itself. */}
      <View style={styles.name}>
        <Field
          label="Name, only you see it"
          value={value.name}
          onChangeText={(name) => onChange({ ...value, name })}
          maxLength={MAX_PAGE_NAME}
          testID="page-name"
        />
      </View>
    </>
  );
}

const styles = StyleSheet.create({
  field: { gap: 6 },
  name: { marginBottom: -12 },
  label: { fontFamily: MONO, fontSize: 13, lineHeight: 18 },
});
