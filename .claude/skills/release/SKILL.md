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
- All releases of one minor share one **native side** of the phone app (`expo.runtimeVersion` in
  `client/apps/mobile/app.json`), so their fixes reach phones over the air. A new minor is a new store build.

| Tag | Hosted server | Phones | Latest, Homebrew |
|---|---|---|---|
| `v0.4.0-rc.1` | no | testers only | no |
| `v0.4.0` | updates itself | testers; **submit to the stores by hand** | yes |
| `v0.4.1`, newest line | updates itself | testers; **run the OTA by hand** | yes |
| `v0.3.6`, older line | no | **run the OTA by hand**, no builds for testers | no |

## Ask your human first

These reach users and can't be taken back quietly. Prepare them, show the exact command, and wait for a yes each time:

- pushing a tag,
- running `ota.yml`, also to roll back,
- creating or ending a release branch,
- anything in App Store Connect or Google Play Console.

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
2. **Does it belong in a patch?** Yes: something broken for users, lost data, security. No: a feature, a change to
   the phone app's native side, a database migration. CI refuses the last two (`cadenza-check patch`). If a fix
   needs one of them, tell your human: it waits for the next minor.
3. **Pick it**, through a pull request so CI runs. `-x` keeps the link to the commit on `main`:

   ```sh
   git switch -c pick/v0.3-short-name origin/release/v0.3
   git cherry-pick -x <commit on main>
   ```

   In the same pull request, or the last one before the tag:
   - `expo.version` in `client/apps/mobile/app.json` becomes the version to tag. **Leave `runtimeVersion` alone.**
   - `CHANGELOG.md` gets a section for it, with only what this patch has. Conflicts there are normal: keep the
     branch's sections and add the new one.

   ```sh
   gh pr create --base release/v0.3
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
   gh run watch "$(gh run list --workflow release.yml --limit 1 --json databaseId -q '.[0].databaseId')"
   ```
7. **Send it to phones** if anything the app runs changed (`client/apps/mobile/src` or `client/packages`), after the yes:

   ```sh
   gh workflow run ota.yml --ref main -f ref=v0.3.5 -f platform=all -f message="Fix the reply sheet"
   ```

   It has no test channel: every phone with this native side gets it. **Not while a store reviews the first build of
   this line**, or the reviewer gets it too. A phone downloads it at one start and runs it from the next.
8. Copy the patch's changelog section to `main` with a pull request.

## Start a new minor

1. `main` already has the new minor in `client/apps/mobile/app.json`: `version` and `runtimeVersion` both `0.4.0`.
2. Make the branch, after the yes: `git push origin origin/main:refs/heads/release/v0.4`
3. Right away, move `main` on with a pull request: `version` and `runtimeVersion` both `0.5.0`, and a new section in
   `CHANGELOG.md`. `main` never waits for the release.
4. Tag a candidate, `v0.4.0-rc.1`, from the branch: steps 5 and 6 above. It goes to testers only. Fixes go to `main`
   and are picked, then `-rc.2`. Until `v0.4.0` is out, native changes and migrations may still be picked; pick
   migrations in the order they have on `main`.
5. Tag `v0.4.0` the same way. The hosted server migrates its database as it updates and can't go back: make sure
   there is a fresh backup first.
6. Your human submits the store builds (TestFlight build to App Review, Play track to production).
7. While the stores review, phones are still on v0.3: keep fixing `release/v0.3` for serious bugs only.
8. When the stores have released v0.4, run the OTA for its newest patch, if there is one, and **end v0.3**: no more
   picks or tags. The branch stays as history.

## When something is wrong

| Problem | Do |
|---|---|
| Release: the tag is not on its release branch | The commit was only on `main`. Pick it, tag the next patch |
| Release: no successful CI, or macOS and iOS, run | Run it on the branch, wait, then re-run the failed job |
| Release: `expo.version` or `runtimeVersion` does not fit | Fix `app.json` on the branch, tag the next patch |
| CI: `cadenza-check patch` fails | The change is not for a patch. Take that part out |
| An update broke the app | `gh workflow run ota.yml --ref main -f ref=v0.3.5 -f platform=all -f rollback=embedded`, after the yes |
| The hosted server is bad | `docs/maintainers/deploying-hosted.md` |
