// The one store of this phone's sources.
import { createSourceStore } from "../lib/sourceStore";
import { secureStore } from "./secureStore";

export const sourceStore = createSourceStore(secureStore);
