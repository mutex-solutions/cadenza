import { S } from "@cadenza/strings";
import { useLibrary, useShell } from "../../app/shell";
import { useApp } from "../../context";
import { SheetItem } from "../../ui/SheetItem";
import { starSaid } from "../library/starSaid";

/** Star or Unstar in the artifact's menu. Only the library row knows the star, so one not loaded there offers Star. */
export function StarItem(props: { id: string; onPick: () => void }) {
  const { sourceId } = useApp();
  const { sources, toast } = useShell();
  const lib = useLibrary().libs.find((l) => l.source.id === sourceId);
  const starred = [...(lib?.items ?? []), ...(lib?.starred ?? [])].some((x) => x.id === props.id && x.starred);
  return (
    <SheetItem
      icon="star"
      label={starred ? S.menu.unstar : S.menu.star}
      hint={starred ? "Remove from Starred" : "Keep it at the top"}
      onPress={() => {
        props.onPick();
        void sources.library.star(sourceId, props.id, !starred).then((end) => {
          const said = starSaid(!starred, end);
          if (said) toast(said);
        });
      }}
    />
  );
}
