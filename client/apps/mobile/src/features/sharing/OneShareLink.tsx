/** One link to the artifact itself: its switch, its address, what holds for it, who came by it, New address and Delete. */
import { useEffect, useState } from "react";
import {
  cameBy,
  linkAddress,
  readLinkAddress,
  linkHolds,
  roleLabel,
  personKey,
  setShareLink,
  sharedName,
  sharedPersonLine,
  shareLinkLabels,
  shareLinkState,
  shareLinkStateLine,
  shareLinkTitle,
  staysLine,
} from "@cadenza/app-state";
import type { ArtifactSharing, ShareLink as Link } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { errorText, useApp } from "../../context";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { SwitchCell } from "../../ui/SwitchCell";
import type { OriginalStep } from "./originalSteps";
import { Role } from "./Role";
import { ShareLink } from "./ShareLink";
import { StateWord } from "./StateWord";
import { useAct } from "./useAct";
import { useBeginCopy } from "./useCopyLink";

const words = S.shareOriginal;

export function OneShareLink(props: {
  link: Link;
  sharing: ArtifactSharing;
  onPut: (link: Link) => void;
  onStep: (step: OriginalStep) => void;
  onChanged: () => void;
}) {
  const { client } = useApp();
  const { link, sharing, onStep } = props;
  const beginCopy = useBeginCopy();
  const act = useAct(props.onChanged, props.onChanged);
  // As it was asked for this state of the link: with a new one it may have moved, also from elsewhere.
  const [known, setKnown] = useState<{ address: string; of?: Link }>({ address: "" });
  const [noAddress, setNoAddress] = useState("");
  const state = shareLinkState(link);
  // A used link's address leads nobody in, and one taken down stays so.
  const keeps = state !== "used" && state !== "taken_down";
  useEffect(() => {
    if (!keeps) return;
    let live = true;
    readLinkAddress(client, link.id).then(
      (l) => {
        if (!live) return;
        setNoAddress("");
        setKnown({ address: l.address ?? "", of: link });
      },
      (e: unknown) => live && setNoAddress(errorText(e)),
    );
    return () => void (live = false);
  }, [client, link, keeps]);
  const came = cameBy(link, sharing.people);
  const stays = staysLine(came);
  const holds = linkHolds(link);
  const line = shareLinkStateLine(link);
  return (
    <>
      <CellGroup>
        {state === "active" || state === "off" ? (
          <SwitchCell
            title={shareLinkLabels[state]}
            sub={line}
            label={words.letsIn}
            value={state === "active"}
            disabled={act.busy}
            onChange={(on) => void act.run(async () => props.onPut(await setShareLink(client, link.id, { on })))}
            testID="link-switch"
          />
        ) : (
          <Cell
            title={shareLinkTitle(link)}
            sub={line}
            right={<StateWord active={false} label={shareLinkLabels[state]} />}
            testID="link-state"
          />
        )}
      </CellGroup>
      {keeps && !noAddress ? (
        <ShareLink
          link={known.address}
          waits={known.of !== link || state !== "active" || !!sharing.taken_down || act.busy}
          onCopy={() =>
            void act.run(async () => {
              const copyLink = beginCopy();
              await linkAddress(client, link.id, known.address);
              await copyLink(known.address);
            })
          }
          label={shareLinkTitle(link)}
          testID="link-copy"
        />
      ) : null}
      {noAddress ? <Note tone="error">{noAddress}</Note> : null}
      <CellGroup>
        <Cell
          title={holds.line}
          sub={holds.more}
          right={
            state === "taken_down" ? null : (
              <LinkButton
                label={words.changeTitle}
                disabled={act.busy}
                accessibilityLabel={`${words.changeTitle}: ${holds.line}, ${holds.more}`}
                onPress={() => onStep({ at: "link-change", id: link.id })}
                testID="link-change"
              />
            )
          }
        />
      </CellGroup>
      {came.length ? <SectionLabel inSheet>{words.cameByIt}</SectionLabel> : null}
      {came.length ? (
        <CellGroup>
          {came.map((p) => (
            <Cell
              key={personKey(p)}
              title={sharedName(p)}
              oneLine
              accessibilityLabel={[sharedName(p), sharedPersonLine(p), roleLabel(p.role)].filter(Boolean).join(", ")}
              sub={sharedPersonLine(p)}
              right={<Role>{roleLabel(p.role)}</Role>}
              chevron
              onPress={() => onStep({ at: "person", key: personKey(p) })}
              testID={`came-${personKey(p)}`}
            />
          ))}
        </CellGroup>
      ) : null}
      <CellGroup>
        {state === "taken_down" ? null : (
          <Cell
            title={words.newAddress}
            sub={`${words.newAddressHint} ${stays}`.trim()}
            chevron
            disabled={act.busy}
            onPress={() => onStep({ at: "link-address", id: link.id })}
            testID="link-renew"
          />
        )}
        <Cell
          title={words.deleteLink}
          sub={`${words.forGood} ${stays}`.trim()}
          tone="danger"
          chevron
          disabled={act.busy}
          onPress={() => onStep({ at: "link-delete", id: link.id })}
          testID="link-delete"
        />
      </CellGroup>
      {act.error ? (
        <Note tone="error" testID="link-error">
          {act.error}
        </Note>
      ) : null}
    </>
  );
}
