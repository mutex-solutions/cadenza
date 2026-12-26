// This phone's notes as files, one store for the whole app.
import { Notes } from "../../lib/notes/store";
import { signInKey } from "../../lib/storeKeys";
import { noteDisk } from "../../native/noteDisk";
import { secureStore } from "../../native/secureStore";

export const notes = new Notes(noteDisk, (sourceId) => secureStore.getItemAsync(signInKey(sourceId)));
