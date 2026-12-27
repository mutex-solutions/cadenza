/** The one way in to the screens about keys for agents: they load only for a source that offers them. */
import { keySwitch } from "@cadenza/app-state/keys/switch";

type Screens = typeof import("./KeySettings");

// The phone app is one file of code: require only runs this part of it when it is asked for.
// eslint-disable-next-line @typescript-eslint/no-require-imports -- see above; import() needs a loader the app does not have
const loadScreens = async (): Promise<Screens> => require("./KeySettings") as Screens;

/** load: another one only in tests. */
export const keyScreens = (show: (screens: Screens | null) => void, load = loadScreens) => keySwitch(load, show, (e) => console.error(e));
