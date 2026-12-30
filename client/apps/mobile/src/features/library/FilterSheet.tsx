import { useEffect, useState } from "react";
import { AccessibilityInfo } from "react-native";
import {
  ACCESS_OPTIONS,
  agentMark,
  agentOptions,
  ALSO_OPTIONS,
  EMPTY_FILTER,
  knowsAgents,
  pick,
  turnedOff,
  WHO_OPTIONS,
  type LibraryFilter,
  type SourceLibrary,
} from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { Button } from "../../ui/Button";
import { CellGroup } from "../../ui/CellGroup";
import { SectionLabel } from "../../ui/SectionLabel";
import { Sheet } from "../../ui/Sheet";
import { SheetItem } from "../../ui/SheetItem";
import { Mark } from "./RowFactLines";
import { whereOptions, whereValue } from "./where";

/** Filter ▾ on the phone: Who, Access, Where (a source or one of its machines) and Also, as a sheet. */
export function FilterSheet(props: {
  visible: boolean;
  filter: LibraryFilter;
  libs: SourceLibrary[];
  onChange: (f: LibraryFilter) => void;
  onClose: () => void;
}) {
  const f = props.filter;
  const current = whereValue(f.where);
  const counts = props.libs.filter((l) => l.signedIn).map((l) => l.counts);
  const [heard, setHeard] = useState({ off: "" });
  useEffect(() => {
    if (heard.off) AccessibilityInfo.announceForAccessibility(heard.off);
  }, [heard]);
  const choose = (...choice: [key: "who" | "agent" | "where" | "also", value: string]) => {
    const next = pick(f, ...choice);
    setHeard({ off: turnedOff(f, next) });
    props.onChange(next);
  };
  const switches = (options: typeof ALSO_OPTIONS) => (
    <CellGroup>
      {options.map((o) => (
        <SheetItem
          key={o.id}
          kind="switch"
          label={o.label}
          hint={o.hint}
          checked={f.also.includes(o.id)}
          onPress={() => choose("also", o.id)}
        />
      ))}
    </CellGroup>
  );
  return (
    <Sheet visible={props.visible} title={S.library.filter} onClose={props.onClose} testID="filter-sheet" scrollbar>
      <SectionLabel inSheet>{S.libraryLater.who}</SectionLabel>
      <CellGroup>
        {WHO_OPTIONS.map((o) => (
          <SheetItem key={o.id} kind="radio" label={o.label} checked={!f.agent && f.who === o.id} onPress={() => choose("who", o.id)} />
        ))}
        {agentOptions(counts, f.agent).map((a) => (
          <SheetItem
            key={`agent:${a.id}`}
            kind="radio"
            label={a.label}
            inner={{ mark: <Mark of={agentMark(a.id)} />, label: S.libraryLater.agent(a.label) }}
            checked={f.agent === a.id}
            onPress={() => choose("agent", a.id)}
          />
        ))}
      </CellGroup>
      <SectionLabel inSheet>{S.libraryLater.access}</SectionLabel>
      {switches(ACCESS_OPTIONS.filter((o) => o.id !== "only_you" || knowsAgents(counts) || f.also.includes(o.id)))}
      <SectionLabel inSheet>{S.libraryLater.where}</SectionLabel>
      <CellGroup>
        {whereOptions(props.libs).map((o) => (
          <SheetItem
            key={o.value}
            kind="radio"
            label={o.label}
            hint={o.disabled ? (o.hint ? `${o.hint}, signed out` : "Signed out") : o.hint}
            disabled={o.disabled}
            checked={current === o.value}
            onPress={() => choose("where", o.value)}
          />
        ))}
      </CellGroup>
      <SectionLabel inSheet>{S.libraryLater.also}</SectionLabel>
      {switches(ALSO_OPTIONS)}
      <Button title={S.libraryLater.clear} onPress={() => props.onChange({ ...EMPTY_FILTER, q: f.q, need: f.need, star: f.star })} />
    </Sheet>
  );
}
