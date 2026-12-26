/** What the top line and Leave open on somebody else's artifact. */
import { useEffect } from "react";
import { leaveOriginal, leaveWords, personLabel } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { ErrorText, SwitchRow, useAction } from "@cadenza/ui-web";
import { land, LIBRARY_ROW } from "../../../app/land.ts";
import { navigate } from "../../../app/router.tsx";
import { useServices } from "../../../app/services.tsx";
import { Dialog } from "../ui/Dialog.tsx";
import type { Member } from "./useMembership.ts";
import "./member.css";

interface Props {
  id: string;
  title: string;
  member: Member;
  onClose: () => void;
}

interface PeopleProps extends Omit<Props, "title"> {
  /** Why the server didn't say who is in it. */
  error?: unknown;
  /** Asks the server for the people again. */
  onAsk: (agents?: boolean) => void;
  onLeave: () => void;
}

/** Who is in it, by name and with what each may do, as far as the server tells somebody who isn't its owner. */
export function PeopleDialog({ id, member, error, onAsk, onLeave, onClose }: PeopleProps) {
  useEffect(onAsk, [onAsk]);
  const { client } = useServices();
  const change = useAction(async () => {
    const on = !member.agents;
    try {
      await client.call("member-agents-set", { params: { id }, body: { on } });
    } catch (error) {
      onAsk();
      throw error;
    }
    onAsk(on);
  });
  const row = (key: string | number, p: { name: string; handle: string; server?: string }, what: string) => (
    <li key={key}>
      <span>
        <b>{personLabel({ id: "", server: "this server", ...p })}</b>
        {p.name && p.handle && <small>@{p.handle}</small>}
      </span>
      <span>{what}</span>
    </li>
  );
  return (
    <Dialog title={S.member.people} onClose={onClose}>
      <p className="cz-hint">{S.member.all}</p>
      <ul className="cz-members">
        {row("owner", member.owner, S.member.owner)}
        {member.people?.map((p, n) => p.person && row(n, p.person, p.role === "edit" ? S.member.edit : S.member.view))}
      </ul>
      {!member.people && !error && <p className="cz-hint">{S.app.loading}</p>}
      <ErrorText error={error} onRetry={onAsk} />
      {member.agents !== undefined && (
        <div className="cell-g">
          <SwitchRow
            label={S.member.agentSwitch}
            hint={S.member.agentHint}
            on={member.agents}
            disabled={change.busy}
            onToggle={() => void change.run()}
          />
        </div>
      )}
      <ErrorText error={change.error} />
      <div className="cz-send">
        <button type="button" className="cz-btn" onClick={onLeave}>
          {leaveWords.action}
        </button>
      </div>
    </Dialog>
  );
}

/** Leaving has no Undo, so it is asked first. */
export function LeaveDialog({ id, title, member, onClose }: Props) {
  const { client, library, sync, toaster } = useServices();
  const leave = useAction(async () => {
    const said = await leaveOriginal(client, id, title);
    library.removed(id);
    navigate("/");
    land(LIBRARY_ROW);
    toaster.show(said);
    // Its event can come late: reading it again finds it closed, and the copy saved on this device goes.
    void sync.refreshThread(id).catch(() => undefined);
  });
  return (
    <Dialog title={leaveWords.title(title)} onClose={onClose}>
      <p className="cz-hint">{leaveWords.message(member)}</p>
      <ErrorText error={leave.error} />
      <div className="cz-send two">
        <button type="button" className="cz-btn" onClick={onClose} data-autofocus>
          {leaveWords.stay}
        </button>
        <button type="button" className="cz-btn danger" onClick={() => void leave.run()} disabled={leave.busy}>
          {leaveWords.action}
        </button>
      </div>
    </Dialog>
  );
}
