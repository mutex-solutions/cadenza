/** A name opens the person here, not their account on another source. */
import { useState } from "react";
import { roleLabel, sharedName, sharedPersonLine } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { CellGroup } from "../../ui/CellGroup";
import { Cell } from "../../ui/Cell";
import { Sheet } from "../../ui/Sheet";
import { RemoveShared } from "./RemoveShared";
import type { Mentions } from "./useMentions";

export function MentionCard({ mentions }: { mentions: Mentions }) {
  const { data, person, close } = mentions;
  const [remove, ask] = useState(false);
  if (!data || !person) return null;
  const { owner, id } = data;
  const links = mentions.roster?.links ?? [];
  return (
    <Sheet visible title={sharedName(person)} onClose={close}>
      {remove && owner ? (
        <RemoveShared id={id} person={person} links={links} onChanged={mentions.refresh} onDone={close} onCancel={() => ask(false)} />
      ) : (
        <CellGroup>
          <Cell
            title={person.role === "owner" ? "Owner" : roleLabel(person.role)}
            sub={
              person.state === "invited"
                ? `${S.shareOriginal.invited} · ${S.shareOriginal.invitedHint}`
                : sharedPersonLine(person, owner ? links : undefined)
            }
          />
          {owner ? (
            <Cell title={person.state === "invited" ? "Revoke" : "Remove"} testID="person-remove" tone="danger" onPress={() => ask(true)} />
          ) : null}
        </CellGroup>
      )}
    </Sheet>
  );
}
