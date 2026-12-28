/** The links to the artifact itself, one line each: those that let people in first, each with Copy. */
import { linkAddress, shareLinkLabels, shareLinkLine, shareLinks, shareLinkState, shareLinkTitle } from "@cadenza/app-state";
import type { ArtifactSharing, ShareLink } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { useApp } from "../../context";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import type { OriginalStep } from "./originalTrail";
import { StateWord } from "./StateWord";
import { useAct } from "./useAct";
import { useBeginCopy } from "./useCopyLink";

const words = S.shareOriginal;

export function ShareLinksList({
  closed,
  sharing,
  onStep,
  onChanged,
}: {
  closed: string;
  sharing: ArtifactSharing;
  onStep: (step: OriginalStep) => void;
  onChanged: () => void;
}) {
  const { client } = useApp();
  const beginCopy = useBeginCopy();
  const act = useAct(() => undefined, onChanged);
  const { active, shut } = shareLinks(sharing.links);
  const row = (l: ShareLink) => {
    const title = shareLinkTitle(l);
    const line = shareLinkLine(l, sharing.people);
    const state = shareLinkState(l);
    const label = `${words.copy}: ${title}`;
    const copy = () =>
      void act.run(async () => {
        const copyLink = beginCopy();
        const { address } = await linkAddress(client, l.id);
        if (address) await copyLink(address);
      });
    const copies = !closed && state === "active";
    return (
      <Cell
        key={l.id}
        title={title}
        oneLine
        sub={line}
        accessibilityLabel={`${title}, ${shareLinkLabels[state]}, ${line}`}
        actions={copies ? [{ label, onPress: copy }] : undefined}
        right={
          copies ? (
            <LinkButton label={words.copy} accessibilityLabel={label} disabled={act.busy} onPress={copy} />
          ) : (
            <StateWord active={false} label={shareLinkLabels[state]} />
          )
        }
        chevron
        onPress={() => onStep({ at: "link", id: l.id })}
        testID={`link-${l.id}`}
      />
    );
  };
  return (
    <>
      {active.length ? <SectionLabel inSheet>{words.active}</SectionLabel> : null}
      {active.length ? <CellGroup testID="links-active">{active.map(row)}</CellGroup> : null}
      {shut.length ? <SectionLabel inSheet>{words.notActive}</SectionLabel> : null}
      {shut.length ? <CellGroup testID="links-shut">{shut.map(row)}</CellGroup> : null}
      {closed ? (
        <Note>{closed}</Note>
      ) : (
        <CellGroup>
          <Cell icon="plus" tone="add" title={words.newLink} onPress={() => onStep({ at: "new-link" })} testID="link-new" />
        </CellGroup>
      )}
      {act.error ? (
        <Note tone="error" testID="links-error">
          {act.error}
        </Note>
      ) : null}
    </>
  );
}
