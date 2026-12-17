---
title: Quickstart
description: Run a Cadenza server, pair your machine, and answer an agent's first question on your phone.
---

Run Cadenza on your computer and answer a first question from your phone.

**For:** anyone trying Cadenza for the first time.

## Before you start

- A computer with Docker. The image is linux/amd64 only; elsewhere, use a release binary as in [Deploy for yourself](../self-host/deploy-for-yourself.md).
- An Android phone on the same Wi-Fi. Without one, answer in a browser instead.
- Your computer's network address. These steps use `192.168.1.20`; put yours in its place.
- **v0.2.4 isn't tagged yet.** These steps pin `v0.2.4`; the latest published release is still v0.1.7, which has no setup token, skills or device approval. Until the tag exists, build both in a clone of the repository: `docker build -t ghcr.io/mutex-solutions/cadenza:v0.2.4 .` for the image, and `make build` for `bin/cadenza`.

## Steps

1. Start the server. It starts in [Local mode](choose-your-setup.md).

   ```sh
   docker run -d --name cadenza -p 8080:8080 -v cadenza:/data \
     -e CADENZA_PUBLIC_URL=http://192.168.1.20:8080 ghcr.io/mutex-solutions/cadenza:v0.2.4
   ```

2. Print the setup token.

   ```sh
   docker logs cadenza 2>&1 | grep -o 'cz_setup_[A-Za-z0-9_-]*'
   ```

   Open `http://192.168.1.20:8080`. Under **Set your password**, choose a password, paste the **Setup token** and press **Save password**. You see an empty library.

3. Install the CLI and pair this machine.

   ```sh
   curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install.sh | CADENZA_VERSION=v0.2.4 sh
   cadenza login http://192.168.1.20:8080
   ```

   Your browser opens **Pair a machine**. Check that the code matches the one in your terminal, then press **Approve**. The terminal prints:

   ```json
   {"paired": "vm-03", "server": "http://192.168.1.20:8080", "next": "run `cadenza setup` to teach your agents to use Cadenza"}
   ```

4. Teach your agents to use Cadenza. This installs a skill for Claude Code, Codex and Gemini CLI.

   ```sh
   cadenza setup
   ```

5. On your phone, install `cadenza-android-arm64.apk` from the [latest release](https://github.com/mutex-solutions/cadenza/releases/latest). Open it, enter `http://192.168.1.20:8080` as the **Server address** and tap **Continue in the browser**. The phone shows **Approve this phone** and a code.

6. In the web app, open **Settings → Your devices → Connect a phone or browser**. Check the code and press **Approve**.

7. Ask a question by hand, the way an agent would.

   ```sh
   cadenza ask --session try "Deploy to staging now?" --choice yes --choice later --waiting
   ```

   ```json
   {"question": "q_123", "thread": "t_123", "url": "http://192.168.1.20:8080/a/t_123"}
   ```

8. The question appears on your phone within a few seconds. Tap **yes**, then **Send answer**.

## Check it worked

Use the question id your `ask` printed:

```sh
cadenza wait --session try q_123
```

```json
{"question": "q_123", "status": "answered", "answer": {"choice": "yes", …}}
```

## Next

- [Use Cadenza with Claude Code](../agents/claude-code.md)
- [Notifications](../devices/notifications.md)
- [Choose your setup](choose-your-setup.md)
