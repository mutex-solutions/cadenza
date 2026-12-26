/** Admin → a user → Take @name away, after a report: they get another one, and nobody can have this one here again. */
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
      title={`Take @${handle} away?`}
      confirmLabel="Take it away"
      danger
      onClose={onClose}
      onConfirm={async () => {
        await client.call("account-handle-remove", { params: { id: u.id }, body: { handle } });
        onChanged(`@${handle} is taken away from ${name}`);
      }}
    >
      <p>
        Nobody can have @{handle} on this server again. {firstName(name)} gets another @name, is told, and can choose a new one. What they
        shared stays. This is in the security log.
      </p>
    </Confirm>
  );
}
