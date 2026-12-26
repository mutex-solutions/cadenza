import { createServer, type Server } from "node:net";

interface SentMail {
  readonly to: string[];
  readonly data: string;
}

/** Quoted-printable text as it was written. */
const plain = (data: string) =>
  data.replace(/=\r?\n/g, "").replace(/=([0-9A-F]{2})/g, (_, h: string) => String.fromCharCode(parseInt(h, 16)));

/**
 * A minimal SMTP server on this computer that keeps every email: the Public
 * mode scenario's people sign up with the codes it catches. Plain SMTP is
 * fine here: the server sends unencrypted only to a relay on this computer.
 */
export interface SmtpSink {
  readonly url: string;
  readonly mail: SentMail[];
  /**
   * The newest 6-digit code sent to address, waiting up to 10 s for it (the server sends from an outbox). after skips
   * the emails already caught by then (mail.length).
   */
  codeFor(address: string, after?: number): Promise<string>;
  /** The same for the newest link whose address holds `path`. */
  linkFor(address: string, path: string, after?: number): Promise<string>;
  stop(): Promise<void>;
}

export async function startSmtpSink(): Promise<SmtpSink> {
  const mail: SentMail[] = [];
  const server: Server = createServer((sock) => {
    let buf = "";
    let to: string[] = [];
    let data: string[] | undefined;
    const say = (line: string) => sock.write(line + "\r\n");
    say("220 e2e-smtp ready");
    sock.on("data", (chunk) => {
      buf += chunk.toString("utf8");
      let i: number;
      while ((i = buf.indexOf("\r\n")) >= 0) {
        const line = buf.slice(0, i);
        buf = buf.slice(i + 2);
        if (data) {
          if (line === ".") {
            mail.push({ to, data: data.join("\n") });
            data = undefined;
            to = [];
            say("250 queued");
          } else {
            data.push(line.startsWith("..") ? line.slice(1) : line);
          }
          continue;
        }
        const cmd = line.slice(0, 4).toUpperCase();
        if (cmd === "EHLO") say("250 e2e-smtp");
        else if (cmd === "HELO") say("250 e2e-smtp");
        else if (cmd === "RCPT") {
          to.push((/<([^>]*)>/.exec(line)?.[1] ?? "").toLowerCase());
          say("250 ok");
        } else if (cmd === "DATA") {
          data = [];
          say("354 end with .");
        } else if (cmd === "QUIT") {
          say("221 bye");
          sock.end();
        } else say("250 ok");
      }
    });
    sock.on("error", () => sock.destroy());
  });
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
  const addr = server.address();
  const port = typeof addr === "object" && addr ? addr.port : 0;
  const find = async (address: string, after = 0, what: string, look: (text: string) => string | undefined) => {
    const want = address.toLowerCase();
    const deadline = Date.now() + 10_000;
    while (Date.now() < deadline) {
      for (let i = mail.length - 1; i >= after; i--) {
        const m = mail[i]!;
        const found = m.to.includes(want) ? look(plain(m.data)) : undefined;
        if (found) return found;
      }
      await new Promise((r) => setTimeout(r, 50));
    }
    throw new Error(`no ${what} was emailed to ${address} (${mail.length} emails caught)`);
  };
  return {
    url: `smtp://127.0.0.1:${port}`,
    mail,
    codeFor: (address, after) => find(address, after, "sign-in code", (text) => /\b(\d{6})\b/.exec(text)?.[1]),
    linkFor: (address, path, after) =>
      find(address, after, `link to ${path}`, (text) => text.match(/https?:\/\/\S+/g)?.find((link) => link.includes(path))),
    stop: () => new Promise((resolve) => server.close(() => resolve())),
  };
}
