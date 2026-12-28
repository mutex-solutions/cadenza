/**
 * The owner's browser in the tests of the whole flow (internal/e2e/keys): what the screens about keys show and do, with
 * the rules, the checks, the sealing and the storage the web app has, and without the page around them.
 */
import { keyCalls } from "@cadenza/app-state/keys/calls";
import { RequestCard, stopLine, type CardView } from "@cadenza/app-state/keys/card";
import { historyFace, Receipt, receiptFace, RequestHistory } from "@cadenza/app-state/keys/receipt";
import { askKeys, keysKnown } from "@cadenza/app-state/keys/switch";
import { createClient } from "@cadenza/app-transport";
import { callsOf, computerButtons, Computers, keyPins, strongest, type KeyTools } from "@cadenza/key-card";
import { keyCrypto } from "@cadenza/key-card/seal";
import { agentKeys } from "@cadenza/strings/agentKeys";
import { browserPins } from "../pinStore.ts";

const tools: KeyTools = { crypto: keyCrypto, pins: keyPins, store: browserPins };

const said = (error: unknown) => (error === undefined ? undefined : error instanceof Error ? error.message : "failed");

/** Waits until done says so, or gives up. */
async function until(done: () => boolean): Promise<void> {
  for (let i = 0; i < 1500 && !done(); i++) await new Promise((next) => setTimeout(next, 10));
  if (!done()) throw new Error("the device waits for something that doesn't happen");
}

type Call = ReturnType<typeof keyCalls>;
type Client = ReturnType<typeof createClient>;

/** The screen with the owner's computers. */
function computersOf(client: Client, call: Call) {
  const computers = new Computers(
    tools,
    callsOf(async () => (await client.call("me")).owner_id, call),
  );
  const list = () => {
    const { computers: all, comparing, error } = computers.getState();
    return {
      computers: (all ?? []).map((c) => ({
        machine: c.row.machine,
        name: c.name,
        state: c.row.state,
        round: c.row.round,
        warn: c.warn,
        fits: c.fits,
        why: c.why,
        buttons: computerButtons(c),
      })),
      words: comparing?.words,
      error: said(error),
    };
  };
  const find = (machine: string) => {
    const c = computers.getState().computers?.find((one) => one.row.machine === machine);
    if (!c) throw new Error("no such computer on this device");
    return c;
  };
  return {
    async computers() {
      await computers.load();
      return list();
    },
    async press({ button, machine }: { button: string; machine: string }) {
      const one = computerButtons(find(machine)).find((b) => b === button);
      if (!one) throw new Error("this computer has no such button");
      await computers.press(one, find(machine));
      return list();
    },
    async same({ name, oneLogin }: { name: string; oneLogin: boolean }) {
      await computers.same(name, oneLogin);
      return list();
    },
  };
}

/** The card of one request at a time. */
function cardsOf(client: Client, call: Call) {
  let card: RequestCard<typeof browserPins> | undefined;
  let view: CardView | undefined;
  const face = () => ({
    step: view?.step,
    stop: view?.stop,
    line: view?.stop && stopLine(view.stop, view.name),
    face: view?.face,
    typed: view?.typed.length,
    warning: view?.face && view.face.warn !== "no" ? agentKeys[view.face.warn === "yes" ? "admin" : "unknown"].title(view.face.name) : "",
    error: said(view?.error),
  });
  const settled = async () => {
    await until(() => view?.step === "open" || view?.step === "stopped");
    return face();
  };

  return {
    /** Opens the card of a request that waits. A second one closes the first. */
    async card({ id }: { id: string }) {
      card?.close();
      view = undefined;
      const row = await call("key-request", { params: { id } });
      card = new RequestCard({
        client,
        row,
        tools,
        strongest,
        reload: () => undefined,
        show: () => undefined,
        tell: (now) => (view = now),
      });
      void card.open();
      return settled();
    },
    async send({ key }: { key: string }) {
      card?.type(key);
      if (view?.step !== "open") throw new Error("the card has no field");
      await card?.send();
      return settled();
    },
    async refuse() {
      await card?.refuse();
      return settled();
    },
  };
}

/** The page of one request, and the list of them all. */
function requestsOf(client: Client, call: Call) {
  return {
    async history() {
      const history = new RequestHistory({ client, tools, strongest });
      await history.load();
      const { rows = [], known, error } = history.getState();
      return { rows: rows.map((r) => ({ id: r.id, state: r.state, ...historyFace(r, known.get(r.id)) })), error: said(error) };
    },
    async receipt({ id }: { id: string }) {
      const row = await call("key-request", { params: { id } });
      const receipt = new Receipt({ client, tools, strongest });
      const done = receipt.show(row, () => undefined);
      await new Promise((next) => setTimeout(next, 300));
      done();
      const { known, unchecked } = receipt.getState();
      return { state: row.state, result: row.result, ...receiptFace(row, known, strongest, agentKeys), error: said(unchecked) };
    },
    async stop({ id }: { id: string }) {
      const row = await call("key-request", { params: { id } });
      const receipt = new Receipt({ client, tools, strongest });
      const done = receipt.show(row, () => undefined);
      await receipt.stop();
      done();
      return { error: said(receipt.getState().error) };
    },
  };
}

/** One browser, signed in with token at url. Each method is what the person does; the answer is what they see. */
export function openDevice(url: string, token: string) {
  const client = createClient({ baseUrl: url, token: () => token });
  const call = keyCalls(client);
  return {
    async offered() {
      await askKeys(client);
      return { offered: keysKnown(client, url) ?? null };
    },
    ...computersOf(client, call),
    ...cardsOf(client, call),
    ...requestsOf(client, call),
  };
}
