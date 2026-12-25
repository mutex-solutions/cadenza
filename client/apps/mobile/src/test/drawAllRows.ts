/** Stands in for useScrollKeep: the list draws more as you scroll, and a test never scrolls, so it draws every row at once. */
import { jest } from "@jest/globals";

export function drawAllRows() {
  const real = jest.requireActual<typeof import("../features/library/useScrollKeep")>("../features/library/useScrollKeep");
  return {
    ...real,
    useScrollKeep: (...a: Parameters<typeof real.useScrollKeep>) => ({ ...real.useScrollKeep(...a), firstRows: 100 }),
  };
}
