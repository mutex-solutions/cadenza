// cadenza setup wrote this file, and `cadenza setup --remove --agent opencode` deletes it.
// It tells the cadenza command which OpenCode session runs it: OpenCode gives its shell no session id.

export const Cadenza = async () => ({
  "shell.env": async (input, output) => {
    if (input.sessionID) output.env.CADENZA_OPENCODE_SESSION = input.sessionID
  },
})
