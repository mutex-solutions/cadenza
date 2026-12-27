// What stands above the library's rows: a device that waits for you, and share requests. It is asked for with the rows, so
// they come once and stay where they are; the files that show it load at once only when there is something to show.
// Not with Suspense: React holds back for up to 300 ms what comes out of one, and the rows with it.
import { useEffect, useState, type FunctionComponent } from "react";
import { readVersion, receivedItems, shareEvent, shareRequests } from "@cadenza/app-state";
import type { PendingDevice } from "@cadenza/app-transport/api";
import { quietly } from "../../app/staleChunks.ts";
import { useFirstScreen } from "../../app/firstScreen.ts";
import { useServices, type Services } from "../../app/services.tsx";
import { keepRequests, lastRequests, showsRequests, waitEnds } from "../sharing/requestsWait.ts";

/** A component in its own file: at once when it has loaded before, so nothing moves when you come back. */
interface PartFile<P> {
  load: () => Promise<FunctionComponent<P>>;
  loaded?: FunctionComponent<P>;
}

const requestsFile: PartFile<{ known?: boolean }> = { load: () => import("../sharing/ShareRequests.tsx").then((m) => m.ShareRequests) };
const devicesFile: PartFile<{ known?: PendingDevice[] }> = { load: () => import("../settings/DeviceWaits.tsx").then((m) => m.DeviceWaits) };

/** Asked for; there is something, whose file loads now; or there is nothing, and it loads after the first screen. */
type Part = "asked" | "some" | "none";

export interface AboveRows {
  /** The rows wait, at most 3 s, once. */
  waiting: boolean;
  /** What shows each part and follows it from then on, once loaded. */
  Requests?: (typeof requestsFile)["loaded"];
  Devices?: (typeof devicesFile)["loaded"];
  /**
   * What was just answered, so that a part doesn't ask again as it comes: the requests are kept, these are the devices.
   * An answer still on its way when the part comes is lost, so then the part asks.
   */
  fresh: boolean;
  devices?: PendingDevice[];
}

/** The part's component, loaded once `now`; undefined until then. */
function useLoaded<P>(file: PartFile<P>, now: boolean): FunctionComponent<P> | undefined {
  const [Part, setPart] = useState(() => file.loaded);
  useEffect(() => {
    if (!now || Part) return;
    let live = true;
    quietly(file.load).then((C) => {
      file.loaded = C;
      if (live) setPart(() => C);
    }, console.error);
    return () => {
      live = false;
    };
  }, [file, now, Part]);
  return now ? Part : undefined;
}

/** The devices that wait for approval; none where nobody approves them, or this person can't. */
async function pendingDevices({ client, sources }: Services): Promise<PendingDevice[]> {
  const mode = sources.getState().homeMode || (await readVersion(client)).mode;
  return mode === "local" ? (await client.call("trusted-device-requests")).requests : [];
}

/** `on`: what waits shows above the rows; a search and Archived leave it out. */
export function useAboveRows(on: boolean): AboveRows {
  const services = useServices();
  const { client, onChange } = services;
  const later = useFirstScreen();
  // Back in the library, what the server said last shows at once, and its file asks again.
  const [back] = useState(() => !!lastRequests(client));
  const [over, setOver] = useState(false);
  const [requests, setRequests] = useState<Part>(back ? "some" : "asked");
  const [devices, setDevices] = useState<Part>(back ? "none" : "asked");
  const [found, setFound] = useState<PendingDevice[]>();
  const [fresh, setFresh] = useState(!back);
  const loads = (part: Part) => part === "some" || (later && (over || part === "none"));
  const Requests = useLoaded(requestsFile, on && loads(requests));
  const Devices = useLoaded(devicesFile, on && loads(devices));

  // After a search they are asked for again.
  if (!on && fresh) setFresh(false);

  // Until its own file is there and asks: also when something changed meanwhile, and then only the newest answer counts.
  const asks = on && !back && !Requests;
  const [turn, again] = useState(0);
  const [answered, setAnswered] = useState<number>();
  useEffect(() => (asks ? onChange((e) => (!e || shareEvent(e.kind)) && again((n) => n + 1)) : undefined), [asks, onChange]);
  useEffect(() => {
    if (!asks) return;
    let live = true;
    const take = (items: ReturnType<typeof shareRequests>, error: unknown = null) => {
      if (!live) return;
      const now = { items, error };
      keepRequests(client, now);
      setAnswered(turn);
      setRequests(showsRequests(now) ? "some" : "none");
    };
    receivedItems(client).then(
      (items) => take(shareRequests(items)),
      (e: unknown) => take([], e),
    );
    return () => {
      live = false;
    };
  }, [asks, turn, client]);

  useEffect(() => {
    if (!on || devices !== "asked") return;
    let live = true;
    const take = (list: PendingDevice[]) => {
      if (!live) return;
      setFound(list);
      setDevices(list.length ? "some" : "none");
    };
    pendingDevices(services).then(take, () => take([]));
    return () => {
      live = false;
    };
  }, [on, devices, services]);

  const open = (part: Part, there: unknown) => part !== "none" && !there;
  const waiting = on && !over && (open(requests, Requests) || open(devices, Devices)) && Date.now() < waitEnds(client);
  useEffect(() => {
    if (!waiting) return;
    const timer = setTimeout(() => setOver(true), waitEnds(client) - Date.now());
    return () => clearTimeout(timer);
  }, [client, waiting]);

  return { waiting, Requests, Devices, fresh: fresh && answered === turn, devices: fresh ? found : undefined };
}
