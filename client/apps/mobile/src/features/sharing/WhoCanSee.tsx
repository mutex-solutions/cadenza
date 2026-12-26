/** Who can see the artifact itself: its owner first, then everybody who is in or invited. Its owner also gets the links, pages, copies and agents; the others get the list alone. */
import {
  copiesSentCount,
  pagesCount,
  personCopies,
  personKey,
  personLabel,
  publicPages,
  roleLabel,
  sharedName,
  sharedPersonLine,
  shareLinks,
} from "@cadenza/app-state";
import type { ArtifactSharing, SentCopy } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { StyleSheet } from "react-native";
import { MONO, useTheme } from "../../theme";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { Text } from "../../ui/Text";
import type { OriginalStep } from "./originalSteps";

const words = S.shareOriginal;

function Role({ children }: { children: string }) {
  const { colors } = useTheme();
  // Broken in two, a 2x Android screen cut the second word off.
  return (
    <Text numberOfLines={1} style={[styles.role, { color: colors.text2 }]}>
      {children}
    </Text>
  );
}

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
      <CellGroup testID="who-people">
        <Cell
          title={mine ? words.you : personLabel(owner)}
          oneLine
          sub={owner.handle ? `@${owner.handle}` : undefined}
          right={<Role>{words.owner}</Role>}
        />
        {people.map((p, i) => {
          // Without ids for everybody but the owner.
          const key = personKey(p) || String(i);
          const line = sharedPersonLine(p, links);
          return (
            <Cell
              key={key}
              title={sharedName(p)}
              oneLine
              sub={line}
              subLines={2}
              accessibilityLabel={`${sharedName(p)}, ${line}, ${roleLabel(p.role)}`}
              right={<Role>{roleLabel(p.role)}</Role>}
              chevron={mine}
              onPress={mine ? () => onStep({ at: "person", key }) : undefined}
              testID={`who-${key}`}
            />
          );
        })}
      </CellGroup>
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
            <Cell title="Copies sent" sub={copiesSentCount(sent)} chevron onPress={props.onCopies} testID="who-copies" />
          ) : null}
          {props.onAgents ? (
            <Cell title={words.agents} sub={props.agents || undefined} chevron onPress={props.onAgents} testID="who-agents" />
          ) : null}
        </CellGroup>
      ) : null}
    </>
  );
}

const styles = StyleSheet.create({ role: { fontFamily: MONO, fontSize: 13, lineHeight: 18 } });
