/** The line beside every Allow for reading: whoever may read it may also make public links to it. Not shown where agents can't. */
import { agentPublishWords } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import { Note } from "../../ui/Note";
import { useAgentPublishing } from "./useAgentPublishing";

export function AlsoLinks(props: {
  client: Client | undefined;
  /** What is being allowed: one agent's request, one artifact, or many. */ about: keyof typeof agentPublishWords.alsoLinks;
}) {
  if (!useAgentPublishing(props.client)) return null;
  return <Note testID="also-links">{agentPublishWords.alsoLinks[props.about]}</Note>;
}
