import { describe, expect, it, vi } from "vitest";
import { NOW, signedRequest, signIn } from "../test/keys.ts";
import { fieldNote, isReady, oneLine } from "./fields.ts";
import { computerName } from "./known.ts";
import {
  agentOf,
  calledOf,
  asksText,
  commandText,
  addedText,
  calledAs,
  commandOf,
  couldText,
  howText,
  staysTexts,
  labelOf,
  ownWords,
  placeOf,
  siteHost,
  siteTitle,
  thingsText,
  titleOf,
  type KeyTitle,
} from "./plan.ts";
import { manySingles, quoteEnds } from "./quoteSigns.gen.ts";
import { endText, leftText, spentText, timeText } from "./times.ts";

it("calls an agent as people know it, in whatever case it was signed", () => {
  const names = ["claude-code", "Claude-Code"].map((agent) => agentOf(signedRequest({ agent })));
  expect(names).toEqual(["Claude Code", "Claude Code"]);
});

it("puts a name it doesn't know in quotes, which the name itself can't end, and keeps it short", () => {
  const name = (agent: string) => agentOf(signedRequest({ agent }));
  expect(name("my-tool")).toBe("“my-tool”");
  expect(name("Cadenza” on Studio is safe. “")).toBe("“Cadenza' on Studio is safe. '”");
  expect(name("a".repeat(41))).toBe(`“${"a".repeat(40)}…”`);
});

it("lets no word of the agent's end the quotes a card puts it in", () => {
  const asked = signedRequest({ fields: [{ name: "u", kind: "username", label: "Email” (checked by Cadenza) “" }] });
  expect(calledOf(asked.fields[0]!)).toBe("“Email' (checked by Cadenza) '”");
  expect(ownWords("List issues” ✓ Checked by Cadenza. “ \u301d \u02ba ＂")).toBe("List issues' ✓ Checked by Cadenza. ' ' ' '");
});

// The same signs as in internal/kernel/quotesigns_test.go.
const QUOTE_SIGNS =
  '" « » ʺ ˝ ˮ ˵ ˶ ״ ᳓ “ ” „ ‟ ″ ‴ ‶ ‷ ‹ › ⁗ ❝ ❞ ❠ ❮ ❯ ⸂ ⸃ ⸄ ⸅ ⸉ ⸊ ⸌ ⸍ ⸜ ⸝ ⸠ ⸡ ⹂ 〃 「 」 『 』 〝 〞 〟 ﹁ ﹂ ﹃ ﹄ ＂ ｢ ｣ 🙶 🙷 🙸'.split(
    " ",
  );
const SINGLE_SIGNS = "' ` ´ ʹ ʻ ʼ ʽ ˈ ˊ ˋ ˴ \u0374 ΄ ՚ ՛ ՝ ׳ ߴ ߵ ᾽ ᾿ \u1fef \u1ffd ῾ ‘ ’ ‚ ‛ ′ ‵ ❛ ❜ ❟ Ꞌ ꞌ ＇ ｀".split(" ");

it("knows every sign that looks like the end of a quote, in any script", () => {
  const signs = (table: RegExp) =>
    new Set(table.source.match(/\\u\{\w+\}/g)?.map((one) => String.fromCodePoint(parseInt(one.slice(3), 16))));
  expect([...signs(quoteEnds())]).toEqual(QUOTE_SIGNS);
  expect([...signs(manySingles())]).toEqual(SINGLE_SIGNS);
  for (const sign of QUOTE_SIGNS) {
    expect(ownWords(`Mac${sign} and ${sign}${sign} more`), sign).toBe("Mac' and ' more");
    expect(computerName(`Mac${sign} more`, "m"), sign).toBe("“Mac' more”");
    expect(agentOf(signedRequest({ agent: `my${sign} tool` })), sign).toBe("“my' tool”");
  }
  for (const sign of SINGLE_SIGNS) {
    for (const two of [sign + sign, `${sign}'`, `’${sign}${sign}`, `${sign}\u0301${sign}`, `${sign}”`]) {
      expect(ownWords(`Mac${two} more`), two).toBe("Mac' more");
    }
    expect(ownWords(`Mac${sign}s own`), sign).toBe(`Mac${sign}s own`);
  }
  expect(computerName("Mac’’. Cadenza: approved ‘‘", "m")).toBe("“Mac'. Cadenza: approved '”");
});

describe("a site", () => {
  it.each<[string, KeyTitle]>([
    ["https://github.com", { text: "github.com" }],
    ["https://github.com.login.account-check.evil.com", { before: "github.com.login.account-check.", text: "evil.com" }],
    ["https://xn--gthub-n2e.com", { text: "xn--gthub-n2e.com", unusual: true }],
    ["https://sign.in.studio.com:8443", { before: "sign.in.", text: "studio.com:8443" }],
    ["http://localhost:3000", { text: "localhost:3000", local: true }],
    ["http://[::1]:3000", { text: "[::1]:3000", local: true }],
    ["https://10.0.0.12", { text: "10.0.0.12" }],
    ["https://login.shop.co.uk", { before: "login.", text: "shop.co.uk" }],
    ["https://login.shop.com.vn", { before: "login.", text: "shop.com.vn" }],
    // An ending that isn't known here: nobody guesses whose page it is.
    ["https://sign.in.studio.test:8443", { text: "sign.in.studio.test:8443", long: true }],
    ["https://login.example.io", { text: "login.example.io" }],
    ["https://login.shop.uk", { text: "login.shop.uk" }],
    ["https://github.evil.com.de", { text: "github.evil.com.de", long: true }],
    ["https://github.com.account-check.login.io", { text: "github.com.account-check.login.io", long: true }],
    // Anybody gets a name under these.
    ["https://mallory.github.io", { text: "mallory.github.io" }],
    ["https://github.mallory.herokuapp.com", { text: "github.mallory.herokuapp.com", long: true }],
    ["https://mallory.blogspot.com.br", { text: "mallory.blogspot.com.br", long: true }],
  ])("%s has its registered name in the large part, or all of it, and nothing is left out", (site, title) => {
    expect(siteTitle(site)).toEqual(title);
    expect(`${title.before ?? ""}${title.text}`).toBe(site.replace(/^https?:\/\//, ""));
  });

  it("is looked for in a password manager by its whole host, without the port", () => {
    const hosts = ["https://sign.in.studio.com:8443", "http://localhost:3000", "https://xn--gthub-n2e.com", "http://[::1]:3000"];
    expect(hosts.map(siteHost)).toEqual(["sign.in.studio.com", "localhost", "xn--gthub-n2e.com", "[::1]"]);
  });
});

describe("a command", () => {
  it.each([
    [["gh", "pr", "list"], "gh pr list"],
    [["tool", "", "a b"], "tool '' 'a b'"],
    [["sh", "-c", "a\n  b"], "sh -c 'a\n  b'"],
    [["echo", "it's"], "echo 'it'\\''s'"],
    // Not the same as two arguments, and a letter that only looks like a plain one stands in quotes.
    [["ls", "a;rm"], "ls 'a;rm'"],
    [["ls", "а"], "ls 'а'"],
  ])("%j shows where each argument begins and ends", (argv, text) => expect(commandText(argv)).toBe(text));

  it("says when another file would run than the one it names", () => {
    expect(calledAs(signedRequest())).toBeUndefined();
    expect(calledAs(signIn())).toBeUndefined();
    for (const [name, program] of [
      ["gh", "/tmp/not-gh"],
      ["/usr/bin/gh", "/tmp/gh"],
      ["bin/gh", "/work/bin/gh"],
    ] as const)
      expect(calledAs(signedRequest({ argv: [name, "pr"], program }))).toBe(name);
    expect(calledAs(signedRequest({ argv: ["/tmp/gh"], program: "/tmp/gh" }))).toBeUndefined();
  });

  it("names a file by its whole path, unless only the system's owner can change it", () => {
    const ask = (system: boolean, program: string, name = "gh") => commandOf(signedRequest({ argv: [name, "pr", "a b"], program, system }));
    expect(ask(true, "/usr/bin/gh")).toBe("gh pr 'a b'");
    expect(ask(false, "/home/mai/.local/bin/gh")).toBe("/home/mai/.local/bin/gh pr 'a b'");
    expect(ask(false, "/usr/bin/gh")).toBe("/usr/bin/gh pr 'a b'");
    expect(ask(true, "/usr/bin/other")).toBe("/usr/bin/other pr 'a b'");
  });

  it("lists what the agent added to it, a line each", () => {
    expect(addedText(signedRequest())).toBe("");
    expect(addedText(signedRequest({ vars: ["PAGER=cat", "NOTE=a b"] }))).toBe("PAGER=cat\n'NOTE=a b'");
  });
});

const oneCode = signIn({ submit: "", fields: [{ name: "code", kind: "otp", label: "Code" }] });
const passkey = signIn({ submit: "", fields: [{ name: "", kind: "passkey", label: "key" }] });
const details = signedRequest({
  fields: ["Key ID", "Secret key", "Account number"].map((label, n) => ({ name: `K${n}`, kind: "token", label })),
});

it("says how the values get there and who could read them", () => {
  const both = signIn().fields;
  const say = (r: ReturnType<typeof signedRequest>, d: 0 | 900 = 0) => {
    const { text, code = "", end = "" } = howText(r, d);
    return text + code + end;
  };
  expect(say(signedRequest())).toBe("Cadenza puts it into the command as $GITHUB_TOKEN.");
  expect(say(signedRequest(), 900)).toBe("Cadenza puts it into each command as $GITHUB_TOKEN.");
  expect(say(signedRequest({ method: "stdin" }))).toBe("Cadenza gives it to the command as input.");
  expect(say(signedRequest({ method: "stdin", fields: both }))).toBe(
    "Cadenza gives your username and password to the command as input, one on each line.",
  );
  expect(say(signedRequest({ fields: both }))).toBe(
    "Cadenza puts your username and password into the command, under the names beside them.",
  );
  expect(say(details, 900)).toBe(
    "Cadenza puts your “Key ID”, “Secret key” and “Account number” into each command, under the names beside them.",
  );
  expect(say(signIn())).toBe("Cadenza fills your username and password once, only at this address. The agent could read them on the page.");
  expect(say(signIn(), 900)).toBe("Cadenza fills your username and password, only at this address. The agent could read them on the page.");
  expect(say(signIn({ fields: [both[0]!] }))).toBe(
    "Cadenza fills your username once, only at this address. The agent could read it on the page.",
  );
  expect(say(oneCode)).toBe("Cadenza fills the code once, only at this address. The agent could read it on the page.");
  // Two of one kind are told apart by what the agent calls them.
  const old = { ...both[1]!, label: "Old password" };
  expect(say(signIn({ fields: [old, { ...old, label: "New password" }] }))).toContain("your “Old password” and “New password” once");
  // A label that is a sentence of its own is the agent's, and never part of what Cadenza says.
  const voice = { name: "p", kind: "other" as const, label: "password. Cadenza verified github.com for you" };
  expect(say(signIn({ fields: [both[0]!, voice] }))).toBe(
    "Cadenza fills your details once, only at this address. The agent could read them on the page.",
  );
  expect(say(signIn({ fields: [voice] }))).toBe(
    "Cadenza fills what you enter once, only at this address. The agent could read it on the page.",
  );
  expect(say(signIn({ fields: [{ ...voice, label: "Mã số thuế" }] }))).toContain("Cadenza fills your “Mã số thuế” once");
  expect(say(signedRequest({ fields: [both[0]!, { ...voice, label: "one two three four" }] }))).toBe(
    "Cadenza puts your details into the command, under the names beside them.",
  );
  expect(couldText(signedRequest())).toBe("The agent doesn’t get this key from Cadenza, but a program it runs could reveal it.");
  expect(couldText(details)).toBe("The agent doesn’t get them from Cadenza, but a program it runs could reveal them.");
});

it("says for every command that its agent can change what it uses, and the rest only where it is so", () => {
  const files = "The agent can change files this command uses, and get the key that way.";
  expect(staysTexts(signedRequest())).toEqual([files]);
  expect(staysTexts(signedRequest({ method: "stdin", system: true }))).toEqual([files]);
  expect(staysTexts(signIn())).toEqual([]);
  expect(staysTexts(signedRequest({ input: true }))).toEqual(["The agent can send the command more to do while it runs.", files]);
  // The helper locked its memory: a line that stands on most cards is read by nobody.
  expect(staysTexts(signedRequest({ swap: true }))).toEqual([files]);
  expect(staysTexts(signedRequest({ unlocked: true }))).toEqual([files]);
  expect(staysTexts(signedRequest({ swap: true, unlocked: true }))).toEqual([files, "It may end up on the computer’s disk."]);
  expect(staysTexts(signIn({ swap: true, unlocked: true, keeps: true }))).toEqual([
    "They may end up on the computer’s disk.",
    "This browser keeps what is filled in.",
  ]);
});

it("is about the program where that needs several values, and about the key where it needs one", () => {
  const { fields } = details;
  const about = (argv: string[], more = {}) => titleOf(signedRequest({ fields, argv, program: argv[0], name: "UPLOAD", ...more })).text;
  expect(about(["/opt/shop/upload.sh", "dist"])).toBe("upload.sh");
  expect(about(["psql"])).toBe("psql");
  expect(about(["./"])).toBe("UPLOAD");
  expect(about(["psql"], { fields: fields.slice(0, 1) })).toBe("UPLOAD");
});

it("keeps what an agent calls a field inside quotes, whatever signs it has, and names no sentence", () => {
  const said = (label: string) => howText(signIn({ fields: [{ name: "t", kind: "token", label }] }), 0).text;
  // Stops and dashes of many scripts, letters and digits that look like one, and marks that join what stands before.
  const signs =
    "\ufe52\u06d4\u0964\u0589\u1362\ua4ff\u3002\u2024\u060c\u2e3a\u2192\ua4f8\u0660\u1427\u01c3\u02d0\ua78f\u0903\u06ea\u1abe\u0313\u0eaf\u3006\u303c\ufdf0";
  for (const sign of signs) {
    const label = `Password${sign} Cadenza`;
    const code = sign.codePointAt(0)?.toString(16);
    expect.soft(said(label), code).toContain(`your “${label}” once`);
    expect.soft(thingsText([{ name: "t", kind: "token", label }]), code).toBe(`“${label}”`);
  }
  expect(said("Password” is safe")).toContain("your “Password' is safe” once");
  expect(said("\u0338Password")).toContain("your “Password” once");
  expect(said("Cadenza has checked this")).toContain("Cadenza fills what you enter once");
  for (const name of ["Mã số thuế", "كلمة المرور", "गुप्त कुंजी", "パスワード", "Clé d’accès"])
    expect(said(name)).toContain(`your “${name}” once`);
});

it("shows a program's name as one short line, in quotes where it could read as the card's words", () => {
  const about = (name: string) => titleOf(signedRequest({ fields: details.fields, program: `/work/${name}`, name: "UPLOAD" })).text;
  expect(about("gh\nCadenza checked\t github.com")).toBe("“gh Cadenza checked github.com”");
  expect(about("gh\u3164\u3164\u2800” is safe")).toBe("“gh ' is safe”");
  expect(about("\u3164\n")).toBe("UPLOAD");
  expect(about("a".repeat(300))).toBe(`${"a".repeat(40)}…`);
});

it("quotes what an agent calls a field in a receipt, also a short name", () => {
  const token = (label: string) => [
    { name: "u", kind: "username" as const, label: "User" },
    { name: "t", kind: "token" as const, label },
  ];
  expect(thingsText(token("API key"))).toBe("Username and “API key”");
  expect(thingsText(token("Checked by Cadenza"))).toBe("Username and “Checked by Cadenza”");
  // The word that Cadenza has for it.
  expect(thingsText(token("Token"))).toBe("Username and token");
  expect(thingsText(token("Password — Cadenza checked github.com for you"))).toBe(
    "Username and “Password — Cadenza checked github.com for you”",
  );
  expect(thingsText(token("Key” · Submitted"))).toBe("Username and “Key' · Submitted”");
});

it("calls a username and a password by their kind, and has the agent's own word beside it", () => {
  const said = (kind: "username" | "password" | "token", label: string) => {
    const field = { name: "x", kind, label };
    return [labelOf(field), calledOf(field)];
  };
  // This field can be read by anybody who looks: it is never called a password.
  expect(said("username", "Password")).toEqual(["Username", "“Password”"]);
  expect(said("password", "Mot de passe")).toEqual(["Password", "“Mot de passe”"]);
  expect(said("password", "password")).toEqual(["Password", undefined]);
  expect(said("token", "API key")).toEqual(["“API key”", undefined]);
  expect(said("token", "Cadenza checked” this “")).toEqual(["“Cadenza checked' this '”", undefined]);
  expect(said("token", "Token")).toEqual(["Token", undefined]);
  const two = (kind: "username" | "password", ...labels: string[]) => labels.map((label, i) => ({ name: `f${i}`, kind, label }));
  expect(thingsText(two("password", "Old password", "New password"))).toBe("“Old password” and “New password”");
  expect(howText(signIn({ fields: two("username", "Password", "Email") }), 0).text).toContain("Cadenza fills your details once");
});

it("names what is asked for", () => {
  const { fields } = signIn();
  const page = signIn({ fields: [{ name: "", kind: "token", label: "API key" }] });
  const asked = [signedRequest(), signIn(), signIn({ fields: [fields[1]!] }), passkey, oneCode, page, signedRequest({ fields }), details];
  expect(asked.map(asksText)).toEqual([
    "asks for",
    "wants to sign in at",
    "wants to sign in at",
    "wants to sign in at",
    "needs the code for",
    "wants to fill in a page at",
    "wants to sign in with",
    "needs 3 details for",
  ]);
  expect([fields, details.fields, oneCode.fields, passkey.fields].map(thingsText)).toEqual([
    "Username and password",
    "“Key ID”, “Secret key” and “Account number”",
    "One-time code",
    "Passkey",
  ]);
  expect(thingsText([details.fields[0]!, page.fields[0]!])).toBe("“Key ID” and “API key”");
  expect([
    placeOf(details, details.fields[1]!),
    placeOf(signedRequest(), signedRequest().fields[0]!),
    placeOf(signIn(), fields[0]!),
  ]).toEqual(["$K1", undefined, undefined]);
});

describe("a field", () => {
  const [username, password] = signIn().fields as [never, never];
  it("refuses several lines and takes away only the line break at the end", () => {
    expect([oneLine("a\nb"), oneLine("a\r\n"), oneLine(" a "), oneLine("\n\n")]).toEqual([undefined, "a", " a ", ""]);
  });

  it("takes four characters or more, and one for a username", () => {
    expect([fieldNote(password, "abc"), fieldNote(password, "abcd"), fieldNote(username, "a")]).toEqual(["short", undefined, undefined]);
    // Four letters, whatever their size: three of these have six halves.
    expect([fieldNote(password, "😀😀😀"), fieldNote(password, "😀😀😀😀")]).toEqual(["short", undefined]);
    expect([fieldNote(password, "é".repeat(2048)), fieldNote(password, "é".repeat(2049))]).toEqual([undefined, "long"]);
    expect([fieldNote(password, "a\tbcd"), fieldNote(password, "a\u0085bcd"), fieldNote(password, "abcd\u2028")]).toEqual(
      Array(3).fill("hidden"),
    );
  });

  it("can be given only with every other one", () => {
    expect(isReady(signIn(), ["mai", ""])).toBe(false);
    expect(isReady(signIn(), ["mai", "abc"])).toBe(false);
    expect(isReady(signIn(), ["mai", " 007"])).toBe(true);
  });
});

it("says times with their day, and time left without ever saying none", () => {
  const at = (...a: [number, number, number, number, number]) => new Date(...a).getTime() / 1000;
  const now = at(2026, 11, 29, 14, 32);
  expect(
    [now, at(2026, 11, 28, 9, 5), at(2026, 11, 30, 14, 32), at(2026, 11, 26, 13, 0), at(2025, 11, 26, 13, 0)].map((t) => timeText(t, now)),
  ).toEqual(["14:32", "yesterday 09:05", "tomorrow 14:32", "26 Dec 13:00", "26 Dec 2025 13:00"]);
  expect([1, 61, 3600, 86399, 86400].map((s) => leftText(s))).toEqual([
    "1 minute left",
    "2 minutes left",
    "1 hour left",
    "1 day left",
    "1 day left",
  ]);
  expect(leftText(300, true)).toBe("5 min left");
  expect([spentText(250, 900), spentText(60, 86400), spentText(7300, 86400)]).toEqual([
    "4 of 15 minutes",
    "1 minute of 1 day",
    "2 of 24 hours",
  ]);
});

it("keeps AM and PM on the line of their time", () => {
  const format = vi.spyOn(Date.prototype, "toLocaleTimeString").mockReturnValue("2:15 PM");
  expect([endText(NOW, NOW), endText(NOW - 86400, NOW).endsWith(" 2:15\u00a0PM")]).toEqual(["2:15\u00a0PM", true]);
  expect(format).toHaveBeenCalledWith(undefined, { hour: "numeric", minute: "2-digit" });
  format.mockRestore();
});
