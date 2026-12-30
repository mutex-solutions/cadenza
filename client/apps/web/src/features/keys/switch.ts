/** The one way in to the screens about keys for agents: they load only for a source that offers them. */
import { keySwitch, type KeySwitch } from "@cadenza/app-state/keys/switch";
import { untilLoaded } from "../../app/staleChunks.ts";

type Screens = typeof import("./KeySettings.tsx");
type Group = typeof import("./KeysInUse.tsx");

/** Makes the switch for one place. show: draws what was loaded, or nothing. */
export type KeyPart<T> = (show: (screens: T | null) => void) => KeySwitch;

const failed = (e: unknown) => console.error(e);
const loadScreens = (): Promise<Screens> => untilLoaded(() => import("./KeySettings.tsx"));
const loadGroup = (): Promise<Group> => untilLoaded(() => import("./KeysInUse.tsx"));

/** load: another one only in tests. */
export const keyScreens = (show: (screens: Screens | null) => void, load = loadScreens) => keySwitch(load, show, failed);
export const keyGroup: KeyPart<Group> = (show) => keySwitch(loadGroup, show, failed);
