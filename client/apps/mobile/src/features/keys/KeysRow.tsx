import { useShell } from "../../app/shell";
import { useApp } from "../../context";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { SectionLabel } from "../../ui/SectionLabel";
import { useKeyScreens } from "./useKeyScreens";

/** The way in from a source's settings. Nothing where the source offers no keys. */
export function KeysRow() {
  const { client, sourceId, serverUrl } = useApp();
  const { nav } = useShell();
  const { screens } = useKeyScreens(client, serverUrl);
  if (!screens) return null;
  const open = () => nav({ type: "push", screen: { name: "agent-keys", source: sourceId, client } });
  return (
    <>
      <SectionLabel>{screens.title}</SectionLabel>
      <CellGroup>
        <Cell title={screens.title} sub={screens.hint} chevron onPress={open} />
      </CellGroup>
    </>
  );
}
