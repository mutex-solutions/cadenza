import { Command } from "../../app/Command.tsx";

/** What a server without email needs before anybody can be invited: the two settings, and where they go. */
export function EmailSetup() {
  return (
    <div className="adm-email">
      <p>
        Invites need email, because people sign in with a code sent to their address. This server can&apos;t send email yet. Put these two
        lines, with your mail server&apos;s values, in its settings and restart it:
      </p>
      <div className="mono">
        <span>
          CADENZA_SMTP_URL=
          <wbr />
          &apos;smtps://user:password@
          <wbr />
          smtp.example.com:465&apos;
        </span>
        <span>
          CADENZA_SMTP_FROM=
          <wbr />
          &apos;Cadenza &lt;cadenza@example.com&gt;&apos;
        </span>
      </div>
      <p>
        After <Command>install-server.sh</Command> the settings are in <Command>~/.config/cadenza-server/env</Command>. With Docker, both
        lines already wait in <Command>compose.override.yml</Command>: fill them in there without their #, then run{" "}
        <Command>docker compose up -d --wait</Command>.
      </p>
    </div>
  );
}
