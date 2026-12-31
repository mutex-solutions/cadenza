---
name: release
description: >-
  Release Cadenza: ship a fix, cherry-pick it to a release branch, cut a new minor, tag a candidate or a release,
  send an over-the-air (OTA) update to the phone apps, or end an old release line. Use when asked to release, tag,
  backport, hotfix, cherry-pick, publish an OTA, or when asked where a change has to go to reach users.
---

# Release Cadenza

`RELEASING.md` is the reference. This is the short version, in the order to do it. If the two disagree, follow
`RELEASING.md` and say so.

## The model

- `main` takes every pull request, always. It holds the **next minor**. Never tag it, never freeze it.
- `release/vX.Y` is made from `main` once per minor. It takes **only fixes**, cherry-picked from `main`.
- Every tag is on its release branch. Two branches live normally (`main` and the newest line), three while the
  stores review a new minor.
- The releases of one minor share one **native side** of the phone app (`expo.runtimeVersion` in
  `client/apps/mobile/app.json`), so their fixes reach phones over the air, until a patch changes it and is a store
  build of its own. So does a new minor whose native side is the same;
  another one is a new store build.

| Tag | Hosted server | Phones | Latest, Homebrew |
|---|---|---|---|
| `v0.4.0-rc.1` | no | testers only | no |
| `v0.4.0` | updates itself | testers; **App Review after an approval, Google Play by hand** | yes |
| `v0.4.1`, newest line | updates itself | testers; **over the air after an approval** | yes |
| `v0.3.6`, older line | no | **over the air after an approval**, no builds for testers | no |

While `v0.4.0-rc.1` is out and `v0.4.0` is not, v0.3 is still the newest line for everybody but the testers.

## Ask your human first

These reach users and can't be taken back quietly. Prepare them, show the exact command, and wait for a yes each time:

- pushing a tag,
- running `ota.yml`, also to roll back,
- the approval of **Phone release**: your human gives it on the page of the run. Never approve it for them,
- creating or ending a release branch,
- anything in App Store Connect or Google Play Console,
- pinning the hosted server to another version or restoring its database.

Never move or delete a tag that was pushed: fix forward with the next patch. Never force-push a release branch.

## Look first

```sh
git fetch origin --tags --prune
git branch -r | grep -E 'origin/release/v[0-9]+\.[0-9]+$'   # the release lines; older names with three numbers are not lines
gh release list --limit 10
git log --oneline origin/release/v0.3 -10
git show origin/release/v0.3:client/apps/mobile/app.json | grep -E '"version"|"runtimeVersion"'
```

The examples below use v0.3 as the line and v0.3.5 as the release. Put in the real ones.

## Ship a fix

1. **Fix it on `main`** with a normal pull request and wait until it is merged. Only when the bug is no longer on
   `main` does the fix go straight to the release branch.
2. **Does it belong in a patch?** Before 1.0 a patch may hold fixes, features and database migrations
   (a migration keeps the number it has on `main`). A change to the phone app's native side needs a build of its
   own: `expo.runtimeVersion` in `app.json` set to the patch's version, or CI refuses it (`cadenza-check patch`). It also refuses a new one when nothing native changed.
   Tell your human before you do that: phones then need the new build from the stores.
3. **Pick it**, through a pull request so CI runs. `-x` keeps the link to the commit on `main`:

   ```sh
   git switch --no-track -c pick/v0.3-short-name origin/release/v0.3
   git cherry-pick -x <commit on main>
   ```

   In the same pull request, or the last one before the tag:
   - `expo.version` in `client/apps/mobile/app.json` becomes the version to tag. **Leave `runtimeVersion` alone.**
   - `CHANGELOG.md` gets a section for it, with only what this patch has. Conflicts there are normal: keep the
     branch's sections and add the new one.

   ```sh
   git push -u origin HEAD
   gh pr create --base release/v0.3 --fill
   ```
4. Pick it to the other live line too, if that one has the bug.
5. **Check the commit you will tag.** The Release workflow wants both green on exactly that commit:

   ```sh
   gh workflow run macos.yml --ref release/v0.3
   gh run list --branch release/v0.3 --limit 10      # CI, and macOS and iOS
   ```
6. **Tag it**, after the yes:

   ```sh
   git fetch origin
   git tag -a v0.3.5 -m "cadenza v0.3.5" origin/release/v0.3
   git push origin v0.3.5
   ```

   Then wait for the run of **this** tag, and stop if it fails. The list is empty for the first seconds:

   ```sh
   gh run list --workflow release.yml --branch v0.3.5 --limit 1 --json databaseId,status
   gh run watch --exit-status <that id>
   gh release view v0.3.5
   ```
7. **Send it to phones.** `phone-release.yml` starts by itself after the Release run and says on its page which way the
   release goes, over the air or to App Review. Then it waits for your human's approval. Give them the link:

   ```sh
   gh run list --workflow phone-release.yml --limit 3 --json displayTitle,status,url
   ```

   It is worth an approval only when something under
   `client/apps/mobile` or `client/packages` changed since the last release that was sent to phones (or since the line's
   store build): `git diff --stat v0.3.3 v0.3.5 -- client/apps/mobile client/packages`.

   A store build needs its What's New first: `client/apps/mobile/fastlane/whats-new/0.3.5.txt` on `main` ("Store builds" in
   `RELEASING.md`), unless an earlier release with the same `runtimeVersion` is still in review: then this one goes over the
   air later. Without the text the run asks nobody. After adding or changing it, or when the App Store released the build only later, ask
   again with `gh workflow run phone-release.yml --ref main -f ref=v0.3.5`.

   There is no test channel: every phone with this native side gets it, so first try the tag's test builds (TestFlight,
   Play's internal track). **Not while a store reviews a build with this `runtimeVersion`**, or the reviewer gets it too. A phone downloads it at one start and runs it from the next.
   v0.3.8 is the first one that goes this way: follow "The first update over the air" in `RELEASING.md` step by step.
8. Copy the patch's changelog section to `main` with a pull request.

## Start a new minor

1. Check that `main` has the new minor in `client/apps/mobile/app.json`: `version` is `0.4.0`. `runtimeVersion` becomes
   `0.4.0` only when the phone app's native side changed; otherwise it stays, and phones get the minor over the air
   (`cadenza-check patch` says which). Get that merged to `main` first.
2. Make the branch, after the yes: `git push origin origin/main:refs/heads/release/v0.4`
3. Right away, move `main` on with a pull request: `version` and `runtimeVersion` both `0.5.0`, and a new section in
   `CHANGELOG.md`. `main` never waits for the release.
4. Rehearse it on Linux with Docker, with the release branch checked out: before the first candidate, and again on the
   commit that becomes `v0.4.0`. Both must end without an error. If one doesn't, tell your human and don't tag:

   ```sh
   scripts/e2e-together.sh        # several agents, browsers and CLIs on one server
   scripts/upgrade-rehearsal.sh   # a used server of the last release, upgraded to this commit
   ```

   The second one upgrades from the release named at its top: set the last one first (`tools/rehearsal/README.md`).
5. Tag a candidate, `v0.4.0-rc.1`, from the branch: steps 5 and 6 above. It goes to testers only. Fixes go to `main`
   and are picked, then `-rc.2`. Until `v0.4.0` is out, native changes and migrations may still be picked; pick
   migrations in the order they have on `main`.
6. Tag `v0.4.0` the same way. The hosted server migrates its database as it updates and can't go back: make sure
   there is a fresh backup first.
7. Write What's New (step 7 of "Ship a fix"). Your human approves **Phone release**, which submits the TestFlight build to App
   Review. It goes to the App Store by itself once Apple has approved it. The Play track to production is by hand.
8. While the stores review, phones are still on v0.3: keep fixing `release/v0.3` for serious bugs only.
9. When the stores have released v0.4, start `phone-release.yml` with its newest patch, if there is one, and **end v0.3**: no more
   picks or tags. The branch stays as history.

## When something is wrong

| Problem | Do |
|---|---|
| Release: the tag is not on its release branch | The commit was only on `main`. Pick it, tag the next patch |
| Release: no successful CI run | Re-run what failed in the CI run of that commit (`gh run rerun <id> --failed`), then re-run the Release run |
| Release: no successful macOS and iOS run | `gh workflow run macos.yml --ref release/v0.3`, then re-run the Release run. It tests the branch's newest commit: if that is no longer the tagged one, tag the next patch |
| Release: `expo.version` or `runtimeVersion` does not fit | Fix `app.json` on the branch, tag the next patch |
| Release: a later job failed (images, signing, archives, publish, Homebrew, image tags) | `gh run rerun <id> --failed`. Until **Publish the release** passes, nobody sees anything. Never publish the draft by hand and never create a release for the tag: its files would have no signature |
| Release: "already has a public release" | Somebody made a release for the tag by hand. Ask your human, delete that release, keep the tag, then `gh run rerun <id> --failed` |
| Release passed, but no test builds or APK | They start only when the whole Release run is green, and only for the newest line. Look at the runs of `android-release.yml`, `android-firebase.yml`, `android-play.yml`, `ios-testflight.yml` on `main` |
| Phone release: the environment has no required reviewers | Its settings are not in this repository. Tell your human; nothing was sent |
| Phone release: it says a store build is needed, but the App Store has it | Start `phone-release.yml` again with the tag |
| Phone release: **Submit to App Review** failed | It says why. TestFlight has no build of the tag yet, or the reviewer's sign-in is missing: settle that, then `gh run rerun <id> --failed`. Another version is not released yet: wait for it, then start `phone-release.yml` again with the tag, because the way may have changed |
| Apple rejected a store build | "When Apple rejects a build" in `RELEASING.md`: your human submits the fix by hand |
| CI: `cadenza-check patch` fails | It names what changed in the native side: take that out, or set `runtimeVersion` to the patch's version (a new build). Or nothing native changed and `runtimeVersion` is new: set it back to the one it names |
| An update broke the app | See below |
| The hosted server is bad | `docs/maintainers/deploying-hosted.md` |

### An update broke the app

Two ways back, both after the yes. `ref` is the tag of the broken update:

- **To an earlier update that was good.** Its id is in the summary of its `ota.yml` run, one per platform, so run this
  once for `ios` and once for `android`:

  ```sh
  gh workflow run ota.yml --ref main -f ref=v0.3.5 -f platform=ios -f rollback=<update id>
  ```
- **To the store build**, when there was no good update. This also takes back every earlier fix that came over the air:

  ```sh
  gh workflow run ota.yml --ref main -f ref=v0.3.5 -f platform=all -f rollback=embedded
  ```

Phones take it at their next start and run it from the one after. Then fix the bug on `main` and ship the next patch.
[docs/maintainers/ota-updates.md](../../../docs/maintainers/ota-updates.md) has the details.
