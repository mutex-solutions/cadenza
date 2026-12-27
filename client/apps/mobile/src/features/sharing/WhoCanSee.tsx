/** Who can see the artifact itself: its owner first, then everybody who is in or invited. Its owner also gets the links, pages, copies and agents; the others get the list alone. */
import { copiesSentCount, copiesTitle, pagesCount, personCopies, publicPages, shareLinks } from "@cadenza/app-state";
import type { ArtifactSharing, SentCopy } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { PeopleRows } from "./PeopleRows";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { signOf } from "../../ui/signOf";
import type { OriginalStep } from "./originalSteps";

const words = S.shareOriginal;

export function WhoCanSee(props: {
  sharing: ArtifactSharing;
  /** Its pages and copies as they are now: what came with sharing misses those sent since. */
  copies: readonly SentCopy[];
  /** Which agents can read it, in one line. */
  agents: string;
  onAgents?: () => void;
  onStep: (step: OriginalStep) => void;
  onPages: () => void;
  onCopies: () => void;
}) {
  const { sharing, copies, onStep } = props;
  const { owner, people, links } = sharing;
  const mine = sharing.role === "owner";
  const pages = publicPages(copies);
  const sent = personCopies(copies);
  return (
    <>
      <PeopleRows
        owner={owner}
        people={people}
        links={mine ? links : undefined}
        onPerson={mine ? (key) => onStep({ at: "person", key }) : undefined}
      />
      {mine ? (
        <CellGroup>
          <Cell
            title={words.links}
            sub={links.length ? pagesCount(shareLinks(links)) : words.noLinks}
            chevron
            onPress={() => onStep({ at: "links" })}
            testID="who-links"
          />
          {pages.active.length + pages.shut.length ? (
            <Cell title="Public pages" sub={pagesCount(pages)} chevron onPress={props.onPages} testID="who-pages" />
          ) : null}
          {sent.length ? (
            <Cell title={copiesTitle(sent)} sub={copiesSentCount(sent)} chevron onPress={props.onCopies} testID="who-copies" />
          ) : null}
          {props.onAgents ? (
            <Cell
              icon={signOf(props.agents)}
              title={S.menu.whoCanRead}
              sub={props.agents || undefined}
              chevron
              onPress={props.onAgents}
              testID="who-agents"
            />
          ) : null}
        </CellGroup>
      ) : null}
    </>
  );
}
