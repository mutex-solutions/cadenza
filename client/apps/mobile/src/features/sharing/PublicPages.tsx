/** The public pages of an artifact, one line each: the ones anybody can open first, each with Copy. */
import { pageLine, pagePlace, pageState, pageStateLabels, pageTitle, publicPages } from "@cadenza/app-state";
import type { SentCopy } from "@cadenza/app-transport/api";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { LinkButton } from "../../ui/LinkButton";
import { SectionLabel } from "../../ui/SectionLabel";
import type { GiveProps } from "./give";
import { StateWord } from "./StateWord";
import { useCopyLink } from "./useCopyLink";

export function PublicPages({ here, data, onOpen, onNew }: GiveProps & { onOpen: (id: string) => void; onNew: () => void }) {
  const copyLink = useCopyLink();
  const { active, shut } = publicPages(data.copies);
  const row = (c: SentCopy) => {
    const title = pageTitle(c, pagePlace(c, here, data.hosts));
    const state = pageState(c);
    const copy = () => void copyLink(c.link ?? "");
    const copies = state === "active" && !!c.link;
    return (
      <Cell
        key={c.id}
        title={title}
        oneLine
        sub={pageLine(c)}
        accessibilityLabel={`${title}, ${pageStateLabels[state]}, ${pageLine(c)}`}
        actions={copies ? [{ label: `Copy: ${title}`, onPress: copy }] : undefined}
        right={
          copies ? (
            <LinkButton label="Copy" accessibilityLabel={`Copy: ${title}`} onPress={copy} />
          ) : (
            <StateWord active={state === "active"} label={pageStateLabels[state]} />
          )
        }
        chevron
        onPress={() => onOpen(c.id)}
        testID={`page-${c.id}`}
      />
    );
  };
  return (
    <>
      {active.length ? <SectionLabel inSheet>Active</SectionLabel> : null}
      {active.length ? <CellGroup testID="pages-active">{active.map(row)}</CellGroup> : null}
      {shut.length ? <SectionLabel inSheet>Not active</SectionLabel> : null}
      {shut.length ? <CellGroup testID="pages-shut">{shut.map(row)}</CellGroup> : null}
      <CellGroup>
        <Cell icon="plus" tone="add" title="New page" onPress={onNew} testID="page-new" />
      </CellGroup>
    </>
  );
}
