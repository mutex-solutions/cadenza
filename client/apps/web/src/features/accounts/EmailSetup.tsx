/** What a server without email needs before anybody can be invited: the two settings, and where they go. */
export function EmailSetup() {
  return (
    <div className="adm-email">
      <p>
        Invites need email, because people sign in with a code sent to their address. This server can&apos;t send email yet. Put these two
        lines, with your mail server&apos;s values, in its settings and restart it:
      </p>
      <pre className="mono">
        {"CADENZA_SMTP_URL='smtps://user:password@smtp.example.com:465'\nCADENZA_SMTP_FROM='Cadenza <cadenza@example.com>'"}
      </pre>
      <p>
        After install-server.sh the settings are in <span className="mono">~/.config/cadenza-server/env</span>. With Docker, both lines
        already wait in <span className="mono">compose.override.yml</span>: fill them in there without their #, then run{" "}
        <span className="mono">docker compose up -d --wait</span>.
      </p>
    </div>
  );
}
