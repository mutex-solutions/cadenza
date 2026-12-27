// Asks for the sources while the rest of the app's code still loads: the phone needs tens of milliseconds for its first
// answer from the secure store, and nothing shows before it. index.ts imports this before the app.
import { ranBefore } from "../native/installMarker";
import { sourceStore } from "../native/sourceStore";

// A fresh install first clears what an earlier one left (useInstallCheck): there is nothing to read ahead.
if (ranBefore()) sourceStore.readAhead();
