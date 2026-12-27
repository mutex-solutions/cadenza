import { agentLabel } from "../format.ts";

/** A drawing changed without a picture, said on the phone and in rows. Copies never name the maker. */
export function drawingNotice(agent?: string): string {
  return `${agent ? `Changed by ${agentLabel(agent)}` : "Drawing changed"}. Open it on the web to see it.`;
}
