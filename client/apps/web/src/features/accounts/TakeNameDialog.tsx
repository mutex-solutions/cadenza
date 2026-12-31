/** Admin → a user → Take @name away, after a report: they are offered another one, and nobody can have this one here again. */
import { accountName, firstName, type AdminUser } from "@cadenza/app-state/web";
import { Confirm } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

export function TakeNameDialog({
  user: u,
  onClose,
  onChanged,
}: {
  user: AdminUser;
  onClose: () => void;
  onChanged: (message: string) => void;
}) {
  const { client } = useServices();
  // What the dialog asked about: the list may be read again while it is open.
  const handle = u.handle ?? "";
  const name = accountName(u);
  return (
    <Confirm
      title={`Remove the name @${handle}?`}
      confirmLabel="Remove @name"
      danger
      onClose={onClose}
      onConfirm={async () => {
        await client.call("account-handle-remove", { params: { id: u.id }, body: { handle } });
        onChanged(`Removed @${handle} from ${name}`);
      }}
    >
      <p>
        No one can have @{handle} on this server again. {firstName(name)} is told, and is offered another @name or can choose one. What they
        shared stays. This is in the security log.
      </p>
    </Confirm>
  );
}
