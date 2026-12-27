// The data in Share, refreshed when this artifact's copies change.
import type { Client, SyncEngine } from "@cadenza/app-transport";
import type { ArtifactSharing, SentCopyList, SendsLeft, SentCopy, ShareHost, Version } from "@cadenza/app-transport/api";
import { askVersion } from "../serverFeatures.ts";
import { isAdmin } from "../accounts/accounts.ts";
import { retryDelay } from "../retry.ts";

export interface ShareCopies {
  hosts: ShareHost[];
  copies: SentCopy[];
  /** What may still be sent to people here; an older server doesn't say. */
  left?: SendsLeft;
  mode?: string;
  /** Nobody new gets an account here by signing in: they need one before they can open what is shared. */
  accountFirst?: boolean;
  /** You can invite them yourself, under Admin → Users. Asked only where it matters. */
  admin?: boolean;
  hostedOff?: boolean;
  /** Public pages have a name, an end and a switch, and there can be several. Without: today's Share. */
  pages?: boolean;
  /** People can be told about a public page. */
  give?: boolean;
  /** The artifact itself can be opened to other people. */
  share?: boolean;
}

export interface ShareCopiesWatch {
  reload: () => Promise<void>;
  /** A copy as a change of it answered: in force at once, whatever a read begun before says. */
  put: (copy: SentCopy) => void;
  stop: () => void;
}

// Local has no send limits. The owner's roster already includes the same copies for this opening.
async function readCopies(
  client: Pick<Client, "call">,
  id: string,
  about: Promise<Version>,
  first?: Promise<ArtifactSharing | undefined>,
): Promise<SentCopyList> {
  if (first) {
    const v = await about;
    if (v.mode === "local" && v.features?.includes("share")) {
      const roster = await first;
      if (roster?.role === "owner" && roster.copies) return { copies: roster.copies };
    }
  }
  return client.call("artifact-copies", { params: { id } });
}

/** Company SSO makes an account at the first sign-in, whatever sign-up says. An older server doesn't say: false. */
const needsAccountFirst = (v: Version | undefined): boolean =>
  v?.mode === "public" && v.signup === "invite" && !v.signin_methods?.includes("sso");

interface Source {
  client: Pick<Client, "call">;
  id: string;
  onChange: SyncEngine["onChange"];
  firstSharing?: Promise<ArtifactSharing | undefined>;
}

/** Whether you are an admin, asked once and only of a server where new people need an account first. */
function askAdmin(client: Source["client"]) {
  let admin: boolean | undefined;
  return async (about: Version | undefined) => {
    if (needsAccountFirst(about)) admin ??= await client.call("me").then(isAdmin, () => undefined);
    return admin;
  };
}

/** Loads the Share window's data and follows changes from its own source while open. */
export function watchShareCopies(
  { client, id, onChange, firstSharing }: Source,
  { loaded, failed }: { loaded: (data: ShareCopies) => void; failed: (error: unknown) => void },
): ShareCopiesWatch {
  let live = true;
  let latest = 0;
  let shown = 0;
  let answered = 0;
  let data: ShareCopies | undefined;
  // What the server can do, from its last answer: a read of it that fails later takes nothing away.
  let known: Version | undefined;
  const asAdmin = askAdmin(client);
  let later: ReturnType<typeof setTimeout> | undefined;
  let tries = 0;
  let failure: { request: number; error: unknown } | undefined;
  const reload = async () => {
    const request = ++latest;
    try {
      const about = askVersion(client).catch((error: unknown) => {
        if (known) return known;
        throw error;
      });
      const [hosts, copies, version, isOne] = await Promise.all([
        client.call("share-hosts"),
        readCopies(client, id, about, request === 1 ? firstSharing : undefined),
        about,
        about.then(asAdmin),
      ]);
      answered = Math.max(answered, request);
      if (live && request > shown) {
        shown = request;
        known = version;
        data = {
          hosts: hosts.hosts,
          copies: copies.copies,
          left: copies.left,
          mode: version?.mode,
          accountFirst: needsAccountFirst(version),
          admin: isOne,
          hostedOff: version?.hosted_off,
          pages: !!version?.features?.includes("several-links"),
          give: !!version?.features?.includes("give"),
          share: !!version?.features?.includes("share"),
        };
        loaded(data);
        if (failure && failure.request > request) failed(failure.error);
        else failure = undefined;
      }
    } catch (error) {
      answered = Math.max(answered, request);
      if (live && request === latest) {
        failure = { request, error };
        failed(error);
        // Nothing shows yet, so nobody can press for it.
        clearTimeout(later);
        if (!data) later = setTimeout(() => void reload(), retryDelay(tries++));
      }
    }
  };
  void reload();
  const unsubscribe = onChange((event) => {
    if (!event || (event.kind === "copy.changed" && event.thread === id)) void reload();
  });
  return {
    reload,
    put: (copy) => {
      if (!live || !data) return;
      shown = latest;
      data = { ...data, copies: data.copies.map((c) => (c.id === copy.id ? copy : c)) };
      loaded(data);
      // A read begun before no longer counts, but may have had other news: another takes its place.
      if (answered < latest) void reload();
    },
    stop: () => {
      live = false;
      clearTimeout(later);
      unsubscribe();
    },
  };
}
