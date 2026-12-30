import { sourceHint } from "@cadenza/app-state";
import { useContext } from "react";
import { ShellContext } from "../../app/shell";
import { CellGroup } from "../../ui/CellGroup";
import { SectionLabel } from "../../ui/SectionLabel";
import { SheetItem } from "../../ui/SheetItem";

/** Where something goes, in a sheet: one radio per signed-in source, with its address when two share a name. Hidden for one, unless evenOne. */
export function SourcePicker(props: {
  label: string;
  sources: readonly { id: string; name: string }[];
  value: string | undefined;
  onChange: (id: string) => void;
  evenOne?: boolean;
}) {
  const list = useContext(ShellContext)?.sources.list ?? props.sources;
  if (props.sources.length < (props.evenOne ? 1 : 2)) return null;
  return (
    <>
      <SectionLabel inSheet>{props.label}</SectionLabel>
      <CellGroup>
        {props.sources.map((s) => (
          <SheetItem
            key={s.id}
            kind="radio"
            label={s.name}
            hint={sourceHint(list, s)}
            checked={props.value === s.id}
            onPress={() => props.onChange(s.id)}
            testID={`source-${s.id}`}
          />
        ))}
      </CellGroup>
    </>
  );
}
