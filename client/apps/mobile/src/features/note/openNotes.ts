// The notes and canvases on screen now: their page sends them, so nothing else does, and their source stays.
const open = new Set<string>();
const name = (place: string, key: string) => `${place}/${key}`;

export const openNotes = {
  add: (place: string, key: string) => void open.add(name(place, key)),
  remove: (place: string, key: string) => void open.delete(name(place, key)),
  has: (place: string, key: string) => open.has(name(place, key)),
  any: (place: string) => [...open].some((n) => n.startsWith(name(place, ""))),
};
