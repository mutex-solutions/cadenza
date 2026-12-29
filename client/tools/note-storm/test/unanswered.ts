// One proven unanswered save per seed. Keep the edit history so the check need not guess from a diff.
import { NoteHold } from "@cadenza/app-state";
import { createClient } from "@cadenza/app-transport";
import { World } from "./world.ts";

export async function unanswered(seed: number) {
  const world = new World(seed);
  const { server } = world;
  const lines = Array.from({ length: 3 + world.random(15) }, (_, i) => `step ${i}`);
  const at = 1 + world.random(lines.length - 1);
  const copy = ["go", "", "- [ ] pack", "# Plan"][world.random(4)]!;
  const mine = [...lines];
  const kind = world.random(7);
  if (kind === 0) mine.splice(at, 1, copy);
  else if (kind === 1) mine.splice(at, 0, copy);
  else if (kind === 2) mine.splice(at, 1);
  else if (kind === 3) mine.unshift(...mine.splice(at, 1));
  else if (kind === 4) mine.splice(at, 0, copy, copy);
  else if (kind === 5) mine.unshift(...mine.splice(-2));
  else mine.unshift(mine.pop()!);

  const undo = world.chance(50);
  const other = world.chance(50) ? "stop" : copy;
  const text = (prefix: string, body: string[]) => ({ title: "T", body: ["first", prefix, "second", ...body].join("\n"), files: [] });
  server.note("t_1", text(copy, lines).body);
  const h = new NoteHold(createClient({ fetch: server.fetch }), { artifactId: "t_1" });
  await h.open();
  server.state.loseAnswer = true;
  const saved = text(copy, mine);
  const failed = await h.save(saved).then(
    () => false,
    () => true,
  );
  if (!failed || server.state.loseAnswer) throw new Error(`expected lost answer: ${seed}`);
  server.idle();
  // Undo only one crossing of the move, leaving the other lines in their saved order.
  const remote = [...(undo && kind !== 6 ? lines : mine)];
  if (undo && kind === 6) remote.unshift(...remote.splice(2, 1));
  remote.push("agent");
  const theirs = text(other, remote);
  if (!server.agentPost("t_1", theirs.body)) throw new Error(`post refused: ${seed}`);
  const prefix = world.chance(50) ? "local\n" : "";
  const out = await h.save({ ...saved, body: prefix + saved.body });
  if (out.text.body !== prefix + theirs.body) throw new Error(`unexpected merge: ${seed}`);
  return { lost: undo, announced: out.strip?.version === 2, warned: !!out.strip };
}
