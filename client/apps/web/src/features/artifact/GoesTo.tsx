import { useState } from "react";
import {
  agentLabel,
  attachArtifactWords,
  correctionRecipient,
  editWords,
  recipient,
  type AgentRef,
  type Recipient,
} from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import type { AccessData } from "./useArtifactAccess.ts";

/** Who gets what is written, and who was picked when that agent can't. */
export interface Goes {
  to?: Recipient;
  /**
   * The session that gets it, sent along: the one named here or picked instead, so that the server never gives it to
   * another. None on a server that doesn't name it.
   */
  session?: string;
  /** Nothing is sent while the agent can't get it and nobody was picked. */
  ready: boolean;
  pick: (session: string) => void;
}

function goesTo(to: AgentRef | undefined, access: AccessData): Recipient | undefined {
  return recipient(to, access.access);
}

/**
 * How a card names the agent that asked, and who gets the answer. With several agents on one artifact each card names
 * its own; of one that is gone the name may be too. agent is the artifact's.
 */
export function askedBy(a: AgentRef | undefined, access: AccessData, agent: string): { agent: string; goes?: Recipient } {
  const other = !!a?.session_id && !!access.access?.editors && a.session_id !== access.access.maker?.session_id;
  return { agent: a?.agent ? agentLabel(a.agent) : other ? "An agent" : agent, goes: goesTo(a, access) };
}

/** The same for an answer already sent: named after who got it, and a correction goes there. */
export function answeredBy(
  to: AgentRef | undefined,
  asker: AgentRef | undefined,
  access: AccessData,
  agent: string,
): { agent: string; goes?: Recipient } {
  return { agent: askedBy(to ?? asker, access, agent).agent, goes: correctionRecipient(to, access.access) };
}

export function useGoes(to: Recipient | undefined): Goes {
  const [picked, pick] = useState<string>();
  const session = to?.blocked ? to.choices.find((c) => c.session_id === picked)?.session_id : to?.session_id;
  return { to, session, ready: !to?.blocked || !!session, pick };
}

/** Sends; when the server refuses, who can get it is asked again, so the choice is there with the words still written. */
export async function orAskAgain<T>(send: () => Promise<T>, reload: () => void): Promise<T> {
  try {
    return await send();
  } catch (e) {
    if (e instanceof ApiError && e.status >= 400 && e.status < 500) reload();
    throw e;
  }
}

/** Who it went to, for the message after sending. */
export function sentTo({ to, session }: Goes, agent: string): string {
  return to?.choices.find((c) => c.session_id === session)?.label ?? agent;
}

/** The warning follows the chosen recipient, not the agent that could no longer take the answer. */
export function computerOf({ to, session }: Goes, agent: string): string {
  if (to?.blocked) return to.choices.find((c) => c.session_id === session)?.machine || attachArtifactWords.computer();
  return to?.machine || attachArtifactWords.computer(agent);
}

/** "Goes to Codex on vm-03", or that it is gone and who gets it instead. */
export function GoesTo({ goes }: { goes: Goes }) {
  const { to, session, pick } = goes;
  if (!to) return null;
  if (to.choices.length === 0) return <p className="cz-hint cz-goes">{to.line}</p>;
  return (
    <label className="cz-hint cz-goes">
      {to.line}{" "}
      <select className="select" value={session ?? ""} onChange={(e) => pick(e.target.value)}>
        <option value="" disabled>
          {editWords.choose}
        </option>
        {to.choices.map((c) => (
          <option key={c.session_id} value={c.session_id}>
            {c.label}
          </option>
        ))}
      </select>
    </label>
  );
}
