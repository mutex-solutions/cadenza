import { expect, it } from "vitest";
import { fakeLibrary, libItem } from "../test/library.ts";
import { LibraryStore } from "./store.ts";

it("keeps the library empty when sign-out races the last steps of Show more", async () => {
  // Let sign-out land at each promise boundary between the server's answer and the store publishing it.
  for (let step = 0; step <= 12; step++) {
    const { client } = fakeLibrary(Array.from({ length: 8 }, (_, i) => libItem(`a${i}`, { updated_at: 1000 - i })));
    const store = new LibraryStore({ client, pageSize: 5, now: () => 1000 });
    await store.reload();
    expect(store.getState().items).toHaveLength(5);
    const more = store.openBox("s:s1", 10);
    for (let i = 0; i < step; i++) await Promise.resolve();
    store.stop();
    await more;
    expect(
      store.getState().items.map((row) => row.id),
      `sign-out at step ${step}`,
    ).toEqual([]);
  }
});
