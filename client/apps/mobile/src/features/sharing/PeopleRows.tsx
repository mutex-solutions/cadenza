/** Who can see it, for the owner and for invited people. A member sees no invitation details or account ids. */
import { useState, useEffect } from "react";
import { personKey, personLabel, roleLabel, sharedName, sharedPersonLine, type Membership } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import type { ArtifactSharing } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { Role } from "./Role";

const words = S.shareOriginal;
export function PeopleRows({
  owner,
  people,
  links,
  onPerson,
  client,
}: {
  owner: Membership["owner"];
  people: ArtifactSharing["people"];
  links?: ArtifactSharing["links"];
  onPerson?: (key: string) => void;
  client?: Client;
}) {
  const [handle, setHandle] = useState("");
  useEffect(() => {
    if (!client) return;
    let live = true;
    void client.call("people").then(
      (p) => {
        if (live) setHandle(p.handle);
      },
      () => undefined,
    );
    return () => {
      live = false;
    };
  }, [client]);
  return (
    <CellGroup testID="who-people">
      <Cell
        title={onPerson ? words.you : personLabel({ id: "", server: "this server", ...owner })}
        sub={owner.handle ? `@${owner.handle}` : undefined}
        right={<Role>{words.owner}</Role>}
      />
      {people.map((p, i) => {
        // Without ids for everybody but the owner.
        const key = personKey(p) || String(i);
        const self = handle && handle === p.person?.handle;
        const title = self ? words.you : sharedName(p);
        const line = self ? `@${handle}` : sharedPersonLine(p, links);
        return (
          <Cell
            key={key}
            title={title}
            oneLine
            sub={line}
            subLines={onPerson ? 2 : 1}
            accessibilityLabel={[title, line, roleLabel(p.role)].filter(Boolean).join(", ")}
            right={<Role>{roleLabel(p.role)}</Role>}
            chevron={!!onPerson}
            onPress={onPerson ? () => onPerson(key) : undefined}
            testID={`who-${key}`}
          />
        );
      })}
    </CellGroup>
  );
}
