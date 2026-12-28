import { ALSO_OPTIONS, EMPTY_FILTER, pick, WHO_OPTIONS, type LibraryFilter, type SourceLibrary } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { Button } from "../../ui/Button";
import { CellGroup } from "../../ui/CellGroup";
import { SectionLabel } from "../../ui/SectionLabel";
import { Sheet } from "../../ui/Sheet";
import { SheetItem } from "../../ui/SheetItem";
import { whereOptions, whereValue } from "./where";

/** Filter ▾ on the phone: Who, Where (a source or one of its machines) and Also, as a sheet. */
export function FilterSheet(props: {
  visible: boolean;
  filter: LibraryFilter;
  libs: SourceLibrary[];
  onChange: (f: LibraryFilter) => void;
  onClose: () => void;
}) {
  const f = props.filter;
  const current = whereValue(f.where);
  return (
    <Sheet visible={props.visible} title={S.library.filter} onClose={props.onClose} testID="filter-sheet">
      <SectionLabel inSheet>{S.libraryLater.who}</SectionLabel>
      <CellGroup>
        {WHO_OPTIONS.map((o) => (
          <SheetItem
            key={o.id}
            kind="radio"
            label={o.label}
            checked={f.who === o.id}
            onPress={() => props.onChange(pick(f, "who", o.id))}
          />
        ))}
      </CellGroup>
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
            onPress={() => props.onChange(pick(f, "where", o.value))}
          />
        ))}
      </CellGroup>
      <SectionLabel inSheet>{S.libraryLater.also}</SectionLabel>
      <CellGroup>
        {ALSO_OPTIONS.map((o) => (
          <SheetItem
            key={o.id}
            kind="switch"
            label={o.label}
            hint={o.hint}
            checked={f.also.includes(o.id)}
            onPress={() => props.onChange(pick(f, "also", o.id))}
          />
        ))}
      </CellGroup>
      <Button title={S.libraryLater.clear} onPress={() => props.onChange({ ...EMPTY_FILTER, q: f.q })} />
    </Sheet>
  );
}
