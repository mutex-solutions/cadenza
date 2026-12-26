/** The steps of sharing the artifact itself, one behind the other in the Share sheet. */
import { personKey, removePersonWords, sharedName, shareLinkTitle } from "@cadenza/app-state";
import type { ArtifactSharing, ShareLink, SharedWith } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";

export type OriginalStep =
  | { at: "choices" | "who" | "links" | "new-link" }
  /** key: what the server knows the person by. */
  | { at: "person" | "remove"; key: string }
  | { at: "link" | "link-change" | "link-address" | "link-delete"; id: string };

type Known = Pick<ArtifactSharing, "people" | "links">;

export const personOf = (step: OriginalStep, s: Known): SharedWith | undefined =>
  "key" in step ? s.people.find((p) => personKey(p) === step.key) : undefined;

export const linkOf = (step: OriginalStep, s: Known): ShareLink | undefined =>
  "id" in step ? s.links.find((l) => l.id === step.id) : undefined;

/** The steps whose person or link is still there: one removed here or elsewhere has nothing to show. */
export const standing = (trail: readonly OriginalStep[], s: Known): OriginalStep[] => {
  const gone = trail.findIndex((step) => ("key" in step && !personOf(step, s)) || ("id" in step && !linkOf(step, s)));
  return gone < 0 ? [...trail] : trail.slice(0, gone);
};

export function stepTitle(step: OriginalStep, s: Known): string {
  const words = S.shareOriginal;
  const person = personOf(step, s);
  const link = linkOf(step, s);
  switch (step.at) {
    case "choices":
    case "link-change":
      return words.changeTitle;
    case "who":
      return words.who;
    case "links":
      return words.links;
    case "new-link":
      return words.newLink;
    case "person":
      // An address may be longer than a title has room for: the page says it whole.
      return person?.person ? sharedName(person) : words.invite;
    case "remove":
      return person ? removePersonWords(person).title : "";
    case "link":
      return !link ? "" : link.name ? `Link “${link.name}”` : shareLinkTitle(link);
    case "link-address":
      return "Make a new address?";
    case "link-delete":
      return "Delete this link?";
  }
}
