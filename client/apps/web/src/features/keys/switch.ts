/** The one way in to the screens about keys for agents: they load only for a source that offers them. */
import { keySwitch } from "@cadenza/app-state/keys/switch";
import { untilLoaded } from "../../app/staleChunks.ts";

type Screens = typeof import("./KeySettings.tsx");

const loadScreens = (): Promise<Screens> => untilLoaded(() => import("./KeySettings.tsx"));

/** load: another one only in tests. */
export const keyScreens = (show: (screens: Screens | null) => void, load = loadScreens) => keySwitch(load, show, (e) => console.error(e));
