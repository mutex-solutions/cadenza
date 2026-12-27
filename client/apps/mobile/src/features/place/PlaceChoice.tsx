import type { Source } from "@cadenza/app-state";
import { Checkbox } from "../../ui/Checkbox";
import { SourcePicker } from "../sources/SourcePicker";

/** Where something new goes. While the phone asks, nothing is picked for the person among several, and a tick makes their choice the default. */
export function PlaceChoice(props: {
  label: string;
  places: readonly Source[];
  value: string | undefined;
  onChange: (id: string) => void;
  /** Whether the phone is asking, rather than showing the default. */
  asks: boolean;
  keep: boolean;
  onKeep: (keep: boolean) => void;
}) {
  return (
    <>
      <SourcePicker label={props.label} sources={props.places} value={props.value} onChange={props.onChange} evenOne />
      {props.asks ? <Checkbox label="Don't ask again" checked={props.keep} onChange={props.onKeep} testID="place-keep" /> : null}
    </>
  );
}
