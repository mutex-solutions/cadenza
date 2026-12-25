/** On the setup page of a Local server: where the password will work, before anybody relies on it. */
import { useEffect, useState } from "react";
import { useServices } from "../../app/services.tsx";

/** `elsewhere`: the server doesn't see this browser as its own computer's, as with every browser in front of a container. */
export function PasswordNote({ elsewhere }: { elsewhere: boolean }) {
  const { client } = useServices();
  const [local, setLocal] = useState(false);
  useEffect(() => {
    client.call("version").then(
      (v) => setLocal(v.mode === "local"),
      () => undefined,
    );
  }, [client]);
  if (!local) return null;
  return (
    <p className="msg">
      {elsewhere
        ? "The password signs you in only on the server's own computer, and with Docker usually nowhere. Stay signed in here. "
        : "The password signs you in only on this computer. "}
      Other browsers and phones join with a code, which you approve here under Settings → Clients.
    </p>
  );
}
