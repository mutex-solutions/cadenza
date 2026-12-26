/** What the top line and Leave open on somebody else's artifact. */
import { useEffect } from "react";
import { leaveOriginal, leaveWords } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { Dialog, ErrorText, SwitchRow, useAction } from "@cadenza/ui-web";
import { land, LIBRARY_ROW } from "../../../app/land.ts";
import { navigate } from "../../../app/router.tsx";
import { useServices } from "../../../app/services.tsx";
import { PeopleRows } from "../../sharing/index.ts";
import type { Member } from "./useMembership.ts";

interface Props {
  id: string;
  title: string;
  member: Member;
  onClose: () => void;
}

interface PeopleProps extends Omit<Props, "title" | "onClose"> {
  failed: boolean;
  /** Asks the server for the people again. */
  onAsk: (agents?: boolean) => void;
}

/** Who is in it, by name and with what each may do, as far as the server tells somebody who isn't its owner. */
export function PeopleList({ id, member, failed, onAsk }: PeopleProps) {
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
  return (
    <>
      <p className="dlg-hint">{S.member.all}</p>
      <PeopleRows owner={{ id: "", server: "", ...member.owner }} people={member.people ?? []} />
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
      {failed ? (
        <ErrorText error={S.member.checkFailed} onRetry={() => onAsk()} />
      ) : (
        !member.people && (
          <p className="cz-hint" role="status">
            {S.app.loading}
          </p>
        )
      )}
      <ErrorText error={change.error} />
    </>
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
    <Dialog title={leaveWords.ask} onClose={onClose}>
      <p className="dlg-hint">
        “{title || S.library.untitledCanvas}” — {leaveWords.message(member)}
      </p>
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
