// This phone's notes as files, one store for the whole app.
import { Notes } from "../../lib/notes/store";
import { noteDisk } from "../../native/noteDisk";

export const notes = new Notes(noteDisk);
