/** What a request asks for, in words and lines: its site or name, its command, how the values get there. */
import { agentLabel } from "../format.ts";
import type { AskedField, Duration, SignedRequest } from "./parts.ts";

/** The largest line of a card. before: the part of an address in front of the name somebody registered, never cut. */
export interface KeyTitle {
  text: string;
  before?: string;
  /** The address has letters that aren't plain ones; it stands in its xn-- form. */
  unusual?: boolean;
  /** A page on the computer itself, without HTTPS. */
  local?: boolean;
  /** Four parts or more, and nobody knows here which of them say whose it is: the person has to read its end. */
  long?: boolean;
}

/**
 * Endings under which a name belongs to whoever registered it, directly or below a second one as in co.uk. A name of
 * three letters or fewer may be another ending (com.de), so it isn't taken for a registered one.
 */
const REGISTERED =
  /^(.+\.)?([a-z0-9-]{4,}\.(com|org|net|edu|gov|de|nl|ch|eu)|[a-z0-9-]+\.((co|org|ac|ltd|plc)\.uk|(com|net|org|edu|gov)\.(au|br|cn|hk|mx|sg|tr|tw|vn)|(co|or|ne|ac|go)\.(jp|kr)|(co|org|ac)\.(nz|za|in|il)))$/;
/** Names under which anybody gets a page: whose it is stands before them. */
const SHARED =
  /(^|\.)(blogspot\.[a-z.]+|(herokuapp|firebaseapp|appspot|amazonaws|googleapis|googleusercontent|myshopify|wordpress|weebly|wixsite|ngrok|cloudapp|github|gitlab|githubusercontent|onrender|repl|surge|duckdns|dyndns|no-ip|azurewebsites|cloudfront|fastly|akamaized|windows|azure|sharepoint|atlassian|zendesk|salesforce|force|okta|auth0)\.(com|org|net))$/;

/**
 * An address without its https://. Only where its ending is one of those above is a part of it small: this app has no
 * list of all endings, and nothing that says whose page it is may be the small part.
 * @internal Exported for its test.
 */
export function siteTitle(site: string): KeyTitle {
  const [scheme = "", rest = ""] = site.split("://");
  const host = siteHost(site);
  const title = { unusual: /(^|\.)xn--/.test(host) || undefined, local: scheme === "http" || undefined };
  const [, before, name] = (!SHARED.test(host) && REGISTERED.exec(host)) || [];
  if (before && name) return { ...title, before, text: name + rest.slice(host.length) };
  const long = (host.split(".").length > 3 && !/\.\d+$/.test(host)) || undefined;
  return { ...title, text: rest, long };
}

/** The whole host of an address, as a password manager keeps it. */
export const siteHost = (site: string): string => siteText(site).replace(/:\d+$/, "");

/** An address as one line, for a list and a sentence. */
export const siteText = (site: string): string => site.replace(/^https?:\/\//, "");

/**
 * Letters that are only room, also those Unicode doesn't call a space. A row of them would push the rest of an agent's
 * words onto a line of its own, where they read as the app's. Marks that don't show are room too where they stand in it;
 * elsewhere they are left, for they make some emoji.
 */
const ROOM =
  /[\s\u115f\u1160\u2800\u3164\uffa0](?:[\s\u115f\u1160\u2800\u3164\uffa0]|\u034f|[\u17b4-\u17b5]|[\u180b-\u180d]|\u180f|[\ufe00-\ufe0f])*/g;
export const oneRoom = (text: string) => text.replace(ROOM, " ").trim();

const NAME_LETTERS = 40;
const short = (name: string) => {
  const letters = Array.from(name);
  return letters.length > NAME_LETTERS ? `${letters.slice(0, NAME_LETTERS).join("").trim()}…` : name;
};

/** A program's name as one line. A name with a space or a sign in it is quoted, so that it doesn't read as the card's words. */
const programName = (path: string) => {
  const name = oneRoom(last(path) ?? "");
  return !name || PLAIN.test(name) ? short(name) : `“${short(ownWords(name))}”`;
};

/** What a card is about: the site, the key, or the program where it needs several values, each with a name of its own. */
export const titleOf = (r: SignedRequest): KeyTitle =>
  r.method === "fill" ? siteTitle(r.site) : { text: (r.fields.length > 1 && programName(r.program)) || r.name };

const has = (fields: AskedField[], ...kinds: AskedField["kind"][]) => fields.some((f) => kinds.includes(f.kind));

/** One key without a name of its own: the card calls it "Key" and says "it". */
export const isOneKey = (r: SignedRequest): boolean =>
  r.method !== "fill" && r.fields.length === 1 && r.fields[0]?.kind === "token" && r.fields[0].label === r.fields[0].name;

export const isCode = (r: SignedRequest): boolean => r.fields[0]?.kind === "otp";

/** A site that takes only a passkey, which signs nowhere but there: the person signs in themselves. */
export const isPasskey = (r: SignedRequest): boolean => r.fields[0]?.kind === "passkey";

/**
 * An agent's words as they stand inside the quotes of a card: no sign of theirs ends those, or what follows would read
 * as the card's own.
 */
export const ownWords = (text: string): string =>
  text.replace(/["\u02ba\u02dd\u02ee\u201c-\u201f\u2033\u2036\u275d\u275e\u301d-\u301f\uff02]/g, "'");

/** The agent as people know it; a computer signs "claude-code", in any case. Any other name is its own word for itself: in quotes. */
export const agentOf = ({ agent }: SignedRequest): string => {
  const known = agent.toLowerCase();
  const label = agentLabel(known);
  if (label !== known) return label;
  return `“${short(ownWords(agent))}”`;
};

/** What stands between the agent's name and the site or name. */
export function asksText(r: SignedRequest): string {
  const { fields } = r;
  if (r.method === "fill") {
    if (isCode(r)) return "needs the code for";
    return has(fields, "username", "password", "passkey") ? "wants to sign in at" : "wants to fill in a page at";
  }
  if (has(fields, "username") && has(fields, "password")) return "wants to sign in with";
  return fields.length > 1 ? `needs ${fields.length} details for` : "asks for";
}

const KINDS = { username: "Username", password: "Password", otp: "One-time code", passkey: "Passkey" };

/** What stands over a field: its kind, so that a field people can read is never called a password; or what the agent calls it. */
export const labelOf = ({ kind, label }: AskedField): string => KINDS[kind as "otp"] ?? label;

/** What the agent calls a username or a password, where that says more than its kind. In quotes: it is the agent's word. */
export const calledOf = ({ kind, label }: AskedField): string | undefined =>
  (kind === "username" || kind === "password") && label.toLowerCase() !== kind ? `“${ownWords(label)}”` : undefined;

/** "Key ID" becomes "key ID", and "API key" stays. */
const low = (name: string) => (/^.[A-Z]/.test(name) ? name : name.charAt(0).toLowerCase() + name.slice(1));
const listed = (names: string[]) => (names.length > 1 ? `${names.slice(0, -1).join(", ")} and ${names.at(-1)}` : (names[0] ?? ""));

const alone = (fields: AskedField[], { kind }: AskedField) => fields.filter((f) => f.kind === kind).length < 2;

/**
 * A word without a sign that ends or joins sentences: no punctuation and no symbol of any script, but for - and _. Some
 * letters look like one: the modifiers of every script, of which only those that repeat or lengthen what stands before
 * them count, the clicks of African languages, and a few dots. Two zeros of Arabic look like a full stop, so such a zero
 * has to follow another digit. Made from a string: the phone's build would else write out a large table for the classes.
 */
const WORD =
  "(?:[^\\s\\p{P}\\p{S}\\p{Lm}\\u01c0-\\u01c3\\u1427-\\u1429\\ua78f\\u0660-\\u0669\\u06f0-\\u06f9][\\u0e46\\u0ec6\\u3005\\u303b\\u309d\\u309e\\u30fc-\\u30fe\\uff70]*|[-_]|[\\u0661-\\u0669\\u06f1-\\u06f9][\\u0660\\u06f0]*)+";
/** A label that is a name of at most three words: only such a one may stand in a sentence of Cadenza's own. */
const NAME = new RegExp(`^${WORD}( ${WORD}){0,2}$`, "u");

/**
 * "Username and password", or two passwords by what the agent calls them: in quotes where that is more than a name. A
 * receipt says what was asked for, never a value.
 */
export const thingsText = (fields: AskedField[]): string => {
  const own = (field: AskedField) => (field.kind === "password" && !alone(fields, field) ? field.label : labelOf(field));
  const name = (field: AskedField) =>
    NAME.test(own(field)) || KINDS[field.kind as "otp"] === own(field) ? own(field) : `“${ownWords(own(field))}”`;
  return listed(fields.map((field, i) => (i ? low(name(field)) : name(field))));
};

/**
 * "your username and password": by its kind, or by its label where another one has the same kind. Where a label is a
 * sentence of the agent's, none is named: its words would read as Cadenza's.
 */
function yours({ fields }: SignedRequest): string {
  const byKind = (field: AskedField) => (alone(fields, field) ? KINDS[field.kind as "otp"] : undefined);
  if (fields.some((field) => !byKind(field) && (field.kind === "username" || !NAME.test(field.label))))
    return fields.length > 1 ? "your details" : "what you enter";
  return `your ${listed(fields.map((field) => low(byKind(field) ?? field.label)))}`;
}

/** The sentence about how the values get there, in pieces: code is a variable's name. On a page it also says who could read them. */
export function howText(r: SignedRequest, duration: Duration): { text: string; code?: string; end?: string } {
  const many = r.fields.length > 1;
  if (r.method === "fill") {
    const it = many ? "them" : "it";
    return {
      text: `Cadenza fills ${isCode(r) ? "the code" : yours(r)}${duration ? "" : " once"}, only at this address. The agent could read ${it} on the page.`,
    };
  }
  const command = duration ? "each command" : "the command";
  if (r.method === "stdin")
    return { text: `Cadenza gives ${many ? yours(r) : "it"} to ${command} as input${many ? ", one on each line" : ""}.` };
  if (many) return { text: `Cadenza puts ${yours(r)} into ${command}, under the names beside them.` };
  return { text: `Cadenza puts it into ${command} as `, code: `$${r.fields[0]?.name}`, end: "." };
}

/** Which way a key goes to a program: under Details, for who wants to know. */
export const wayText = (r: SignedRequest): string =>
  r.method === "stdin"
    ? "As its input."
    : "As an environment variable: other programs of yours on that computer can read it while it runs.";

/** Who could read what is given to a program, besides the program. */
export const couldText = (r: SignedRequest): string =>
  r.fields.length > 1
    ? "The agent doesn’t get them from Cadenza, but a program it runs could reveal them."
    : "The agent doesn’t get this key from Cadenza, but a program it runs could reveal it.";

/**
 * What else its helper signed: that the agent can write to the program while it runs, settings that the program reads by itself, and what may stay of
 * it there. A line each, and none where nothing does. A swap others may read counts only where the helper couldn't lock
 * its memory: a line on every card is read by nobody.
 */
export const staysTexts = (r: SignedRequest): string[] => [
  ...(r.input ? ["The agent can send the command more to do while it runs."] : []),
  ...(r.settings ? ["It also uses settings from its folder and your home folder."] : []),
  ...(r.swap && r.unlocked ? [`${r.fields.length > 1 ? "They" : "It"} may end up on the computer’s disk.`] : []),
  ...(r.keeps ? ["This browser keeps what is filled in."] : []),
];

/** The variable a value goes into, beside its field. */
export const placeOf = (r: SignedRequest, field: AskedField): string | undefined =>
  r.method === "env" && r.fields.length > 1 ? `$${field.name}` : undefined;

const PLAIN = /^[A-Za-z0-9_@%+=:,./-]+$/;

/**
 * The command as a shell would take it, so that every argument, also an empty one, shows where it begins and ends.
 * @internal Exported for its tests.
 */
export const commandText = (argv: string[]): string =>
  argv.map((arg) => (PLAIN.test(arg) ? arg : `'${arg.replaceAll("'", "'\\''")}'`)).join(" ");

const last = (path: string) => path.split("/").at(-1);

/**
 * What the file is called by, where that isn't its own name. A name with a folder in it has to be the whole path. The
 * details that say so stand open then.
 */
export const calledAs = ({ method, argv: [name = ""], program }: SignedRequest): string | undefined =>
  method === "fill" || name === program || (!name.includes("/") && name === last(program)) ? undefined : commandText([name]);

/**
 * The command of a request, with the whole path of its file. The short name stands for it only where nobody but the
 * system's owner can change the file or a folder above it.
 */
export const commandOf = (r: SignedRequest): string =>
  commandText([r.system && !calledAs(r) ? (r.argv[0] ?? "") : r.program, ...r.argv.slice(1)]);

/** What the agent added to the program's environment, a line each. */
export const addedText = (r: SignedRequest): string => r.vars.map((variable) => commandText([variable])).join("\n");

const SYSTEM = /^\/(usr\/)?s?bin\/[^/]+$/;

/** The command of one use. Its file was never signed as the system's, so only one in the system's own folders goes by its name. */
export const usedText = ([name = "", ...rest]: string[], program: string): string =>
  commandText([SYSTEM.test(program) && name === last(program) ? name : program, ...rest]);
