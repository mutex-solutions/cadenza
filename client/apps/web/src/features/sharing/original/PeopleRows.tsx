/** The same people and roles on the owner and reader sheets. */
import { useEffect, useState } from "react";
import { personKey, roleLabel, sharedName, sharedPersonLine } from "@cadenza/app-state";
import type { ArtifactSharing } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { useServices } from "../../../app/services.tsx";
import { Cell } from "../Cell.tsx";

const W = S.shareOriginal;

/** Member responses omit account ids. Compare the signed-in handle, never the display name. */
export function PeopleRows({
  owner,
  people,
  links,
  onPerson,
}: Pick<ArtifactSharing, "owner" | "people"> & { links?: ArtifactSharing["links"]; onPerson?: (key: string) => void }) {
  const { client } = useServices();
  const [mine, setMine] = useState("");
  useEffect(() => {
    if (onPerson) return;
    let live = true;
    client.call("people").then(
      (p) => {
        if (live) setMine(p.handle);
      },
      () => undefined,
    );
    return () => {
      live = false;
    };
  }, [client, onPerson]);
  return (
    <ul className="cell-g" aria-label="People">
      <li>
        <Cell line={onPerson ? W.you : sharedName({ person: owner, role: "", state: "in" })} more={owner.handle && `@${owner.handle}`}>
          <span className="share-may">{W.owner}</span>
        </Cell>
      </li>
      {people.map((p, i) => {
        const key = personKey(p);
        return (
          <li key={key || i}>
            <Cell
              line={mine && mine === p.person?.handle ? W.you : sharedName(p)}
              more={sharedPersonLine(p, onPerson ? links : undefined)}
              onOpen={onPerson && key ? () => onPerson(key) : undefined}
            >
              <span className="share-may">{roleLabel(p.role)}</span>
            </Cell>
          </li>
        );
      })}
    </ul>
  );
}
