// Every key the app keeps in the secure store (Keychain on iOS, Keystore-
// backed storage on Android), in one place. iOS keeps Keychain items after
// the app is deleted, so a fresh install wipes them (freshInstall.ts) and
// must know them all; storeKeys.test.ts fails on a secure-store key that
// isn't named here.

/** Fixed keys, one each. */
export const STORE_KEYS = {
  /** Accounts already reminded to replace short recovery codes. */
  recoverySeen: "cadenza.recovery-seen",
  /** The sources (servers) this phone knows. */
  sources: "cadenza.sources",
  /** "2" once everything that stays on this phone was written so; "1" of a version that did it for the sign-ins only. */
  tokensLocal: "cadenza.tokens-local",
  /** A v0.1 phone's one server, token and push device; read once to move them into the sources. */
  legacyServer: "cadenza.server",
  legacyToken: "cadenza.token",
  legacyDevice: "cadenza.device",
  /** Welcome: "later" after Not now. */
  welcome: "cadenza.welcome",
  /** Appearance: auto, light or dark. */
  appearance: "cadenza.appearance",
  /** Style and colour scheme (Settings → Style, Colours), as JSON. */
  look: "cadenza.look",
  /** An older phone's one Keep new public copies up to date for every source; now kept per source (syncNewCopiesKey). */
  syncNewCopies: "cadenza.sync.new-copies",
  /** Settings sync: on or off, the source it syncs through, and when each setting changed here (JSON). */
  settingsSync: "cadenza.settings-sync",
  settingsSyncStamps: "cadenza.settings-sync.stamps",
  /** The library's Group by. */
  groupBy: "cadenza.library.groupBy",
  /** The library's groups and sources folded by hand (JSON). */
  folded: "cadenza.library.folded",
  /** Where new notes and uploads go (lib/newPlace.ts); none: ask every time. */
  newPlace: "cadenza.new.place",
  /** Notes: whether new ones start for you only ("owner"), and that the notice about access level Everything was seen. */
  notesStart: "cadenza.notes.start",
  /** New notes are kept on this phone only. */
  notesOnPhone: "cadenza.notes.onPhone",
  notesNoticeSeen: "cadenza.notes.notice-seen",
  /** Notes: Vim keys on ("1"), and that a keyboard with real keys was used on this phone ("1"). */
  notesVim: "cadenza.notes.vim",
  hardwareKeyboard: "cadenza.notes.hardware-keyboard",
  /** "1" once a question was answered or skipped here: its card no longer says what Add to queue and Skip do. */
  answeredBefore: "cadenza.answered-before",
  /** This install's own random id: a server it asks to connect again knows the request it made before. */
  install: "cadenza.install",
  /** Sign-outs a server has not heard of yet, each with the token that ends it (JSON). */
  signOutsOwed: "cadenza.signout-owed",
  /** The names of what is kept for each computer that may ask for a key (JSON). */
  keyPins: "cadenza.key-pins",
  /** "1" while Allow notifications is off: no source sends to this phone, and each keeps its own choice. */
  notificationsOff: "cadenza.notifications.off",
  /** The last tests of notifications: which source, when, and whether they came (JSON). */
  notificationTests: "cadenza.notifications.tests",
  /** Recently viewed: what this phone opened (JSON). */
  recent: "cadenza.recent",
  /** When the app first saw each copy of a file shared into it (JSON; native/sharedFiles.ts). */
  sharedSeen: "cadenza.shared-seen",
} as const;

/** Secure-store keys allow only letters, digits, ".", "-" and "_". */
function keyPart(id: string): string {
  return id.replace(/[^A-Za-z0-9._-]/g, "_");
}

/** One source's sign-in (its tokens). */
export const tokenKey = (sourceId: string) => `cadenza.token.${keyPart(sourceId)}`;

/** The account last signed in to one source, so the next sign-in tells the same person from someone else. */
export const accountKey = (sourceId: string) => `cadenza.account.${keyPart(sourceId)}`;

/** The server last signed in to, even when its address changes. */
export const serverKey = (sourceId: string) => `cadenza.server.${keyPart(sourceId)}`;

/** Tells whether an account is the one last signed in, without naming it: a phone set up from a backup has only this. */
export const personKey = (sourceId: string) => `cadenza.person.${keyPart(sourceId)}`;

/** A random id of whose sign-in a source has: what is kept for the source carries it, and what carries another goes. */
export const signInKey = (sourceId: string) => `cadenza.sign-in.${keyPart(sourceId)}`;

/** One source's push registration (device id and route). */
export const deviceKey = (sourceId: string) => `cadenza.device.${keyPart(sourceId)}`;

/** What the person last answered about notifications from one source on this phone (lib/notifyAsk.ts); none: nothing yet. */
export const notifyKey = (sourceId: string) => `cadenza.notify.${keyPart(sourceId)}`;

/** The notification settings one source had when last seen, and what it hasn't taken yet (JSON; lib/notifySettings.ts). */
export const notifySettingsKey = (sourceId: string) => `cadenza.notify-settings.${keyPart(sourceId)}`;

/** One source's Settings → Sharing → Keep new public copies up to date ("1") or not. */
export const syncNewCopiesKey = (sourceId: string) => `cadenza.sync.new-copies.${keyPart(sourceId)}`;

/** Where Share made or copied a link last for one source: "private", or the address a public link lives at. */
export const shareDestKey = (sourceId: string) => `cadenza.share.last.${keyPart(sourceId)}`;

/** The answers and comments written for one source and not sent yet (JSON). */
export const unsentKey = (sourceId: string) => `cadenza.unsent.${keyPart(sourceId)}`;

/** The canvas text written for one source and not saved yet (JSON). */
export const unsavedCanvasKey = (sourceId: string) => `cadenza.unsaved-canvas.${keyPart(sourceId)}`;

/** What a person wrote for one source: only for them, and only on this phone. */
export const WORDS_KEYS: readonly ((sourceId: string) => string)[] = [unsentKey, unsavedCanvasKey];

/** One computer whose words were compared here. @cadenza/key-card names the rest: the account and the computer. */
const KEY_PIN = "cadenza.key-pin.";

/** The names in the list of those, as it was read. */
export function keyPinNames(raw: string | null): string[] {
  try {
    const names = JSON.parse(raw ?? "[]") as unknown;
    return Array.isArray(names) ? names.filter((n): n is string => typeof n === "string" && n.startsWith(KEY_PIN)) : [];
  } catch {
    return [];
  }
}

/** The fixed keys that hold a sign-in, what somebody read or whose account it was. */
const HERE: readonly string[] = [
  STORE_KEYS.legacyToken,
  STORE_KEYS.signOutsOwed,
  STORE_KEYS.tokensLocal,
  STORE_KEYS.keyPins,
  STORE_KEYS.recent,
  STORE_KEYS.recoverySeen,
  STORE_KEYS.settingsSyncStamps,
  STORE_KEYS.install,
];

/** How high the group of keys in use stood in the library for one source. */
export const keysRoomKey = (sourceId: string) => `cadenza.library.keys-room.${keyPart(sourceId)}`;

/** Whether a key must not move to another phone with a backup. */
export const staysHere = (key: string): boolean =>
  HERE.includes(key) ||
  key.startsWith(KEY_PIN) ||
  [tokenKey, accountKey, serverKey, notifySettingsKey, keysRoomKey, ...WORDS_KEYS].some((k) => key.startsWith(k("")));

/** "1" once one source said that its canvases save themselves (the server feature "notes"). */
export const notesFeatureKey = (sourceId: string) => `cadenza.notes.feature.${keyPart(sourceId)}`;

/** Every key kept per source; a wipe removes each for every source it finds. */
export const PER_SOURCE_KEYS: readonly ((sourceId: string) => string)[] = [
  tokenKey,
  accountKey,
  serverKey,
  personKey,
  signInKey,
  deviceKey,
  notifyKey,
  notifySettingsKey,
  syncNewCopiesKey,
  shareDestKey,
  ...WORDS_KEYS,
  notesFeatureKey,
  keysRoomKey,
];
