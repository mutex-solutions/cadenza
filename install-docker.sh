#!/bin/sh
# Cadenza with Docker, without cloning the repository: downloads the release's
# Compose stacks into a folder and starts one, with the server image from
# ghcr.io. Run it again to update: it keeps .env (the stack, ports, passwords),
# compose.override.yml (your own settings) and your data, and moves the folder
# and the image to the new release. A stack file you edited stays in use, with
# the new release's version beside it.
#
#   curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install-docker.sh | sh
#   curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install-docker.sh | sh -s -- postgres-rustfs
#
# Stacks: sqlite (the default), postgres, sqlite-rustfs, postgres-rustfs. The
# README.md it puts in the folder says when to pick which.
#
# Env overrides:
#   CADENZA_VERSION=v0.3.0         a specific release (default: latest)
#   CADENZA_COMPOSE_DIR=~/cadenza  the folder for the stacks and .env; no other account may be able to change it
#   CADENZA_TRUST_FOLDER=1         take the folder without looking at who can change it (a Windows drive in WSL, a network share)
#   CADENZA_SKIP_CHECKSUM=1        install without verifying checksums.txt or its signature (not recommended)
#   CADENZA_SKIP_SIGNATURE=1       install without checking who signed the release (not recommended)
#   CADENZA_UPDATE_CHECK=off       no daily question for the newest version; saved in .env from v0.3.8 on, like DO_NOT_TRACK=1
#                                  (https://github.com/mutex-solutions/cadenza/blob/main/docs/update-check.md)
#
# Everything runs inside main(), called on the last line, so a download cut off
# mid-transfer executes nothing.
set -eu

REPO="mutex-solutions/cadenza"
ARCHIVE="cadenza-compose.tar.gz"
# SHA-256 of every file the releases before .stack-files put in the folder:
# one that matches was not edited.
RELEASED="
3cd91181caa871af61f34911801d1bd85838a0dd53942f18b16cd32ab93a22e2
2f4406357710518b0b3bc80cf4579b4d62dd9421b97891b29cc0360d9780511f
62a8bd3ede5c59d16a2a66f9bdffb131518b6c7d83ce52c20666be83138f0af3
6d85dc3e19e61de854c4c2c4e793a5506591d779b4f8f8f1b89a26326cc10d98
518adb5170aa2cdc0985651eed9b2a1360c3baffbf0cdc3c1c44c145d786206e
f9c097ec67c4a0d0101629028799302e4327db549475b10be58105856d20de89
3371f891b96d5bf731ba1655f3637970853e69d67ccdd337d5729a6d9efb24f4
654dcca68efd33bd80c226d5de7ea2ddd9b9af6a4c3b35a8a8c3525cb67ec0a5
25253047983ec4a21ecbb1d93a17b06a93a622b472909c3cd7a82e36ff4a1990
5316d64cfa09cbd89f57ddec7cbd420de5a9a674c6106b8200d1fd5989285e92
21285c751b11dff4d205b1ed1a5f3819746488871982b914e5ed2e06211306c5
5c70ae28328b585c4db654ddc85cfea0a2985779f401fd31a40b341aba02329e
"

info() { printf '  %s\n' "$1"; }
err()  { printf 'error: %s\n' "$1" >&2; exit 1; }

# Escape a folder name inside double quotes in a command to paste.
inside_quotes() { printf '%s' "$1" | sed 's/[\\$"`]/\\&/g'; }

# quoted prints $1 as one word for sh.
quoted() { printf "'%s'" "$(printf '%s' "$1" | sed "s/'/'\\\\''/g")"; }

main() {
  [ $# -le 1 ] || err "give one stack (sqlite, postgres, sqlite-rustfs, postgres-rustfs)"
  stack="${1:-}"
  case "$stack" in
    ""|sqlite|postgres|sqlite-rustfs|postgres-rustfs) ;;
    -h|--help) usage; return 0 ;;
    *) err "unknown stack \"$stack\" (sqlite, postgres, sqlite-rustfs, postgres-rustfs)" ;;
  esac
  command -v docker >/dev/null 2>&1 || err "Docker is not installed: https://docs.docker.com/get-docker/"
  docker compose version >/dev/null 2>&1 || err "this Docker has no Compose (docker compose): https://docs.docker.com/compose/install/"

  umask go-w # nobody else gets to change what this script and up.sh write
  dir="${CADENZA_COMPOSE_DIR:-$HOME/cadenza}"
  if [ -e "$dir" ] && [ ! -f "$dir/up.sh" ] && [ -n "$(ls -A "$dir" 2>/dev/null)" ]; then
    err "$dir has other files in it; set CADENZA_COMPOSE_DIR to a new or empty folder"
  fi
  tmp="" made=""
  trap '[ -z "$tmp" ] || rm -rf "$tmp"; [ -z "$made" ] || rmdir "$dir" 2>/dev/null || true' EXIT
  # A folder made here goes again when nothing gets into it.
  [ -d "$dir" ] || { mkdir -p "$dir"; made=1; }
  check_folder

  old=""
  if [ -f "$dir/.env" ]; then
    # The stack comes first; files of your own may follow it.
    check_stack_files
    current=$(get COMPOSE_FILE | sed 's/[:;].*//')
    case "$current" in
      ""|sqlite.yml|postgres.yml|sqlite-rustfs.yml|postgres-rustfs.yml) ;;
      *) err "check COMPOSE_FILE in $dir/.env before updating" ;;
    esac
    if [ -n "$stack" ] && [ -n "$current" ] && [ "$current" != "$stack.yml" ]; then
      err "this folder already runs $current; keep it or use a new folder"
    fi
    old=$(get CADENZA_VERSION)
  fi
  version="${CADENZA_VERSION:-}"
  if [ -z "$version" ]; then
    info "Finding the latest release…"
    version=$(curl -fsSL "https://api.github.com/repos/$REPO/releases/latest" \
      | grep '"tag_name":' | head -1 | sed -E 's/.*"([^"]+)".*/\1/')
    [ -n "$version" ] || err "could not determine latest version (is a release published?)"
  fi
  check_version "$old" "$version"
  base="${CADENZA_RELEASE_URL:-https://github.com/$REPO/releases/download/$version}"

  tmp=$(mktemp -d)
  info "Downloading the Compose stacks of Cadenza $version…"
  curl -fsSL "$base/$ARCHIVE" -o "$tmp/$ARCHIVE" \
    || err "download failed: $base/$ARCHIVE (older releases have no Compose stacks to download)"
  verify_checksum
  mkdir "$tmp/stacks"
  tar -xzf "$tmp/$ARCHIVE" -C "$tmp/stacks" || err "extract failed"
  [ -f "$tmp/stacks/up.sh" ] || err "up.sh not found in $ARCHIVE"

  check_folder # again: the download took a while
  copy_stacks
  chmod +x "$dir/up.sh"
  # up.sh writes the release to .env once nothing but the start is left; until
  # then the next start stays with the one from before. The up.sh of a release
  # before the update check expects it there.
  pin=""
  if grep -q CADENZA_PIN "$dir/up.sh"; then pin=$version; save_env "$old"; else save_env "$version"; fi
  if [ -z "$old" ]; then
    info "Put the stacks in $dir"
  elif [ "$old" = "$version" ]; then
    info "Cadenza $version was already installed in $dir"
  else
    info "Updating Cadenza $old → $version in $dir"
  fi

  # up.sh fills in the rest of .env and runs docker compose up.
  if [ -n "$stack" ]; then set -- "$stack"; else set --; fi
  CADENZA_PIN="$pin" sh "$dir/up.sh" "$@" || {
    code=$?
    [ -z "$old" ] || [ "$(get CADENZA_VERSION)" != "$old" ] || info "Still Cadenza $old in $dir."
    exit "$code"
  }
  [ -z "$old" ] || return 0
  printf '\n  Next:\n  New server: open the address above and choose a password. It asks for the setup token in the log:\n'
  printf '    cd "%s" && docker compose logs cadenza\n' "$(inside_quotes "$dir")"
  info "On each computer where you use agents, install the CLI:"
  info "  curl -fsSL https://raw.githubusercontent.com/$REPO/main/install.sh | sh"
  info "Follow any PATH instructions, then run:"
  info "  cadenza login $(get CADENZA_PUBLIC_URL)"
  info "  cadenza setup"
  info "Guide: https://mutex.solutions/docs/cadenza/self-host/docker/"
}

# check_folder stops unless the folder for the stacks and the files in it are
# yours or root's and no other account can change them. An empty folder, as one
# made just now, is put right here; for one with files the message has the
# command that does it. A folder others need too stays as it is: for that one
# there is no command. Folders inside it are not looked at: a container may
# keep its data in one, as an account of its own.
check_folder() {
  [ "${CADENZA_TRUST_FOLDER:-}" != 1 ] || return 0
  trusted=" 0 $(id -u) " own_groups=" " mac="" unpacked=none
  [ "$(uname -s)" != Darwin ] || mac=1
  # Under sudo and doas, what belongs to the person who ran them is yours, too.
  if [ "$(id -u)" = 0 ]; then
    trusted="$trusted${SUDO_UID:-} "
    [ -z "${DOAS_USER:-}" ] || trusted="$trusted$(id -u "$DOAS_USER" 2>/dev/null || true) "
    # Files of the release's archive that root unpacked by hand have the number
    # of the account that made it. Without such an account here they are nobody's.
    if [ -z "$mac" ] && ! accounts | awk -F: '$3 == 1001 { found = 1 } END { exit !found }'; then unpacked=1001; fi
  fi
  here=$(CDPATH='' cd -- "$dir" && pwd -P) || err "can't open $dir; set CADENZA_COMPOSE_DIR to a folder of your own"
  needed=""
  look "$dir/."
  if for_everybody "$here"; then needed=$dir; fi
  if [ -z "$needed" ] && inside=$(ls -A "$dir/" 2>/dev/null) && [ -z "$inside" ]; then close_folder; fi
  why="" fix="" sudo=""
  for f in "$dir/." "$dir"/* "$dir"/.[!.]* "$dir"/..?*; do
    if [ "$f" != "$dir/." ] && { [ -L "$f" ] || [ -d "$f" ] || [ ! -e "$f" ]; }; then continue; fi
    look "$f"
    [ -n "$why" ] || why=$(wrong "${f%/.}")
    # Without the right to change root's folder, closing it to others closes it to you: it becomes yours.
    if ! mine; then sudo="sudo " foreign="$foreign$open"; fi
    for command in "${foreign:+chown $(id -u)}" "${open:+chmod go-w}" "${listed_too:+chmod -N}"; do
      case "$command:$fix" in :*|*" -exec $command "*) ;; *) fix="$fix -exec $command {} +" ;; esac
    done
  done
  if [ -n "$why" ]; then
    # In -path, the characters of a pattern stand for themselves behind a \.
    itself=$(printf '%s' "$dir/" | sed 's/[][*?\\]/\\&/g')
    stop "$dir" "${sudo}find $(quoted "$dir/") -maxdepth 1 \\( -type f -o -path $(quoted "$itself") \\)$fix"
  fi
  for f in "$dir"/* "$dir"/.[!.]* "$dir"/..?*; do
    if [ -L "$f" ]; then check_path "${f#"$dir"/}" folder; fi
  done
}

# close_folder makes the empty folder one that only you can change. It works
# from inside, so it is the folder it looked at whatever its name leads to now.
close_folder() {
  look "$dir/."
  [ -n "$foreign$open$listed_too" ] || return 0
  (
    CDPATH='' cd -- "$dir" || exit
    [ -z "$(ls -A)" ] || exit
    [ -z "$foreign" ] || chown "$(id -u)" . || exit
    # New files would get the folder's list of accounts.
    if [ -n "$mac" ]; then chmod -N .; else case "$mode" in *+) setfacl -b . ;; esac; fi
    chmod go-w .
  ) 2>/dev/null || true
  look "$dir/."
  [ -n "$foreign$open$listed_too" ] || info "Only you can change $dir now."
}

# check_stack_files does the same for every file COMPOSE_FILE names.
check_stack_files() {
  [ "${CADENZA_TRUST_FOLDER:-}" != 1 ] || return 0
  files=$(get COMPOSE_FILE | sed -e 's/[[:space:]]#.*//' -e 's/[[:space:]]*$//' | tr ':' '\n' | tr ';' '\n')
  while IFS= read -r f; do
    [ -z "$f" ] || check_path "$f"
  done <<EOF
$files
EOF
}

# check_path checks the file $1, named from the folder, and each folder and
# link on the way to it: from the folder on, or from / when it is elsewhere.
# A link in the folder may lead to a folder ($2 is folder): that one is not
# looked at, as a folder inside is not.
check_path() {
  rest=${1#"$here"/} at=$here links=0
  while [ -n "$rest" ]; do
    case "$rest" in /*) at=""; check_entry / above ;; esac
    part=${rest%%/*}
    case "$rest" in */*) rest=${rest#*/} ;; *) rest="" ;; esac
    while [ "${rest#/}" != "$rest" ]; do rest=${rest#/}; done # a/b, also when it is written a//b
    case "$part" in
      ""|.) continue ;;
      ..) if [ "$at" = "$here" ]; then rest="${here%/*}/$rest"; else at=${at%/*}; fi
        continue ;;
    esac
    next="$at/$part"
    if [ -L "$next" ]; then
      links=$((links + 1))
      [ "$links" -le 40 ] || err "$1 leads through too many links; set CADENZA_COMPOSE_DIR to another folder"
      check_entry "$next" link
      to=$(readlink "$next") || err "can't read the link $next"
      rest="$to/$rest"
      continue
    fi
    [ -e "$next" ] || return 0
    if [ -z "$rest" ] && [ "${2:-}" = folder ] && [ -d "$next" ]; then
      # Where others may add to the folder around it, it is yours or root's.
      look "${at:-/}"
      [ -z "$open$listed_too" ] || check_entry "$next" link
      return 0
    fi
    check_entry "$next" above
    at=$next
  done
  check_entry "${at:-/}"
}

# check_entry stops when look finds something wrong with $1.
check_entry() {
  look "$1" "${2:-}"
  why=$(wrong "$1")
  [ -n "$why" ] || return 0
  sudo="" needed=""
  mine || sudo="sudo "
  name=$(quoted "$1") around=$(dirname "$1")
  if [ -d "$1" ] && [ "${2:-}" != link ]; then around=$1; fi
  if for_everybody "$1"; then needed=$1; stop "$around" ""; fi
  if [ "${2:-}" = link ]; then stop "$around" "${sudo}chown -h $(id -u) $name"; fi
  fix="${foreign:+ && ${sudo}chown $(id -u) $name}${open:+ && ${sudo}chmod go-w $name}${listed_too:+ && ${sudo}chmod -N $name}"
  stop "$around" "${fix# && }"
}

# for_everybody reports whether $1, which look just saw, is a folder that the
# system or other people need as it is: one of the system's, a drive, or
# somebody else's home folder. Closed to others or given to another account, it
# would stop their programs.
for_everybody() {
  for s in / /bin /boot /dev /dev/shm /etc /home /lib /lib32 /lib64 /media /mnt /opt /proc /root /run /run/lock /run/media \
    /run/user /sbin /srv /sys /tmp /usr /usr/bin /usr/include /usr/lib /usr/lib32 /usr/lib64 /usr/libexec /usr/local \
    /usr/local/bin /usr/local/etc /usr/local/lib /usr/local/sbin /usr/local/share /usr/sbin /usr/share /usr/src /var \
    /var/cache /var/lib /var/log /var/opt /var/run /var/spool /var/tmp /var/www /Applications /Library /System /Users \
    /Users/Shared /Volumes /private /private/etc /private/tmp /private/var; do
    if same "$1" "$s"; then return 0; fi
  done
  case "$1" in /dev/shm/*) ;; /dev/*|/proc/*|/sys/*) return 0 ;; esac
  up=$(dirname "$1")
  for s in /mnt /media /run/media /run/user /Volumes; do
    if same "$up" "$s"; then return 0; fi
  done
  # /media/name/drive
  over=$(dirname "$up")
  if same "$over" /media || same "$over" /run/media; then return 0; fi
  [ -n "$foreign" ] && { same "$up" /home || same "$up" /Users; }
}

# same reports whether $1 is the folder $2, also when it has two paths, as on a
# disk that ignores case. A link is not the folder it leads to.
same() {
  [ "$1" != "$2" ] || return 0
  # shellcheck disable=SC3013 # a shell without -ef goes by the paths
  [ ! -L "$1" ] && [ "$1" -ef "$2" ] 2>/dev/null
}

# mine reports whether this account may change the rights of what look saw.
mine() { [ "$(id -u)" = 0 ] || [ "$owner" = "$(id -u)" ]; }

# look sets $foreign when $1 is neither yours nor root's, $open when its mode
# lets another account write to it, and $listed_too when its access list on a
# Mac does. For a folder on the way ($2 is above), others may add to it where
# they can't replace what is there, as in /tmp. A link ($2 is link) has no rights.
look() {
  foreign="" open="" listed_too=""
  # shellcheck disable=SC2012 # one entry, in the form every system prints
  entry=$(ls -ldn "$1" 2>/dev/null) || err "can't look at $1; set CADENZA_COMPOSE_DIR to a folder of your own"
  read -r mode _ owner group _ <<EOF
$entry
EOF
  case "$trusted$mode:$owner" in
    *" $owner "*|*" -"*":$unpacked") ;;
    *) foreign=1 ;;
  esac
  case "${2:-}:$mode" in link:*|above:?????????[tT]*) return 0 ;; esac
  case "$mode" in
    ????????w*) open=1 ;;
    ?????w????+*) open=1 ;; # it has a list of accounts, and the group's w stands for theirs
    ?????w*) own_group "$group" || open=1 ;;
  esac
  if [ -n "$mac" ] && shared_on_mac "$1"; then listed_too=1; fi
}

# wrong says what look found, about the name $1.
wrong() {
  if [ -n "$foreign" ]; then
    printf '%s belongs to another account' "$1"
  elif [ -n "$open$listed_too" ]; then
    printf 'other accounts can change %s' "$1"
  fi
}

# stop ends the script because of $why, with the command $2 that puts it right,
# or without one when $needed is to stay as it is.
# On a drive that shows every file as open, no command does: a file made in the
# folder $1 just now tells.
stop() {
  if probe=$(umask 077; mktemp "$1/.cadenza-XXXXXX" 2>/dev/null); then
    look "$probe"
    rm -f "$probe"
    [ -z "$foreign$open" ] || err "$why, and the drive it is on shows that for every file, as Windows drives in WSL (/mnt/c) and some network shares do, so nothing was installed or started: use a folder in your home folder, such as ~/cadenza, or, if you know that nobody else can change this one, run this again with CADENZA_TRUST_FOLDER=1 in front of sh"
  fi
  [ -z "$needed" ] || [ "$needed" != "$dir" ] \
    || err "$why, so nothing was installed or started. Leave $needed as it is, others need it too: set CADENZA_COMPOSE_DIR to a folder of your own, such as ~/cadenza"
  [ -z "$needed" ] \
    || err "$why, so nothing was installed or started. Leave $needed as it is, others need it too: keep the files that $dir/.env names in COMPOSE_FILE, and those that links in $dir lead to, in a folder of your own, such as $dir"
  err "$why, so nothing was installed or started: set CADENZA_COMPOSE_DIR to a folder only you can change or, if you know everything in this one, run $2 and then this again"
}

# own_group reports whether only trusted accounts are in the group with number
# $1: many Linux systems give each person a group of their own and let it write.
# On a Mac everybody starts in the same one, staff.
own_group() {
  [ -z "$mac" ] || return 1
  case "$own_groups" in *" $1 "*) return 0 ;; esac
  entry=$(getent group "$1" 2>/dev/null || awk -F: -v g="$1" '$3 == g' /etc/group)
  [ -n "$entry" ] || return 1
  # A directory service may not list everybody in a group; one named after its person is theirs.
  awk -F: -v g="$1" '$3 == g { found = 1 } END { exit !found }' /etc/group || is_trusted "${entry%%:*}" || return 1
  members=$(printf '%s\n' "${entry##*:}" | tr ',' '\n')
  # Group 0 is root's: the accounts that start in it are the system's own.
  [ "$1" = 0 ] || members=$(printf '%s\n' "$members"; accounts | awk -F: -v g="$1" '$4 == g { print $1 }')
  while IFS= read -r name; do
    [ -z "$name" ] || is_trusted "$name" || return 1
  done <<EOF
$members
EOF
  own_groups="$own_groups$1 "
}

# accounts prints the accounts of this computer as in /etc/passwd.
accounts() { getent passwd 2>/dev/null || cat /etc/passwd; }

# is_trusted reports whether the account named $1 is one of the trusted ones.
is_trusted() {
  number=$(id -u "$1" 2>/dev/null) || return 1
  case "$trusted" in *" $number "*) return 0 ;; esac
  return 1
}

# shared_on_mac reports whether the access list of $1, which its mode does not
# show, lets another account change it.
shared_on_mac() {
  /bin/ls -lden "$1" | ME=$(id -un) awk '
    NR > 1 && $2 != "user:" ENVIRON["ME"] && / allow / && /write|append|add_|delete|chown/ { found = 1 }
    END { exit !found }'
}

# copy_stacks puts the release's files in the folder; .env, compose.override.yml
# and anything else there stay. An edited stack file stays in use, so the server
# comes back with the same ports and settings, and the release's goes beside it.
# up.sh and README.md are replaced, and an edited one is kept beside the new one.
copy_stacks() {
  for f in "$tmp/stacks"/*; do
    [ -f "$f" ] || continue
    name=$(basename "$f")
    if [ ! -f "$dir/$name" ] || cmp -s "$f" "$dir/$name" || released "$dir/$name"; then
      cp "$f" "$dir/"
      continue
    fi
    case "$name" in
      *.yml)
        cp "$f" "$dir/$name.new"
        info "You edited $name, so yours stays in use. The new release's is $name.new."
        info "  To take it: move your changes to compose.override.yml, which updates never touch, then"
        info "  cd \"$(inside_quotes "$dir")\" && mv $name.new $name && ./up.sh" ;;
      *)
        kept="$name.old" n=1
        while [ -e "$dir/$kept" ]; do n=$((n + 1)); kept="$name.old$n"; done
        cp -p "$dir/$name" "$dir/$kept"
        cp "$f" "$dir/"
        info "You edited $name: yours is now $kept, and the new release's is in use." ;;
    esac
  done
  for f in "$tmp/stacks"/*; do
    [ ! -f "$f" ] || sha256_of "$f" || true
  done >"$dir/.stack-files"
}

# released reports whether $1 is as a release put it here, not edited since.
released() {
  sum=$(sha256_of "$1") || return 1
  { printf '%s' "$RELEASED"; cat "$dir/.stack-files" 2>/dev/null || true; } | grep -qx "$sum"
}

get() { sed -n "s/^$1=//p" "$dir/.env" | tail -1; }

usage() {
  cat <<'USAGE'
usage: install-docker.sh [sqlite|postgres|sqlite-rustfs|postgres-rustfs]
Downloads the release's Docker Compose stacks into ~/cadenza (CADENZA_COMPOSE_DIR)
and starts one: sqlite unless you name another, or the one the folder already runs.
CADENZA_VERSION=v0.3.0 picks a release. Run it again to update: your own settings
in .env and compose.override.yml stay.
USAGE
}

# save_env sets the image tag $1 in .env, or none, keeping every other line,
# and with it what this shell says about the update check: no later start has
# the new version without that.
save_env() {
  old_umask=$(umask)
  umask 077
  {
    [ ! -f "$dir/.env" ] || grep -v -e '^CADENZA_VERSION=' ${CADENZA_UPDATE_CHECK:+-e '^CADENZA_UPDATE_CHECK='} \
      ${DO_NOT_TRACK:+-e '^DO_NOT_TRACK='} "$dir/.env" || true
    [ -z "$1" ] || printf 'CADENZA_VERSION=%s\n' "$1"
    [ -z "${CADENZA_UPDATE_CHECK:-}" ] || printf 'CADENZA_UPDATE_CHECK=%s\n' "$CADENZA_UPDATE_CHECK"
    [ -z "${DO_NOT_TRACK:-}" ] || printf 'DO_NOT_TRACK=%s\n' "$DO_NOT_TRACK"
  } >"$dir/.env.tmp"
  umask "$old_umask"
  mv "$dir/.env.tmp" "$dir/.env"
}

sha256_of() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | cut -d' ' -f1
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | cut -d' ' -f1
  else
    return 1
  fi
}

verify_checksum() {
  if [ "${CADENZA_SKIP_CHECKSUM:-}" = "1" ]; then
    info "Checksum and signature checks skipped (CADENZA_SKIP_CHECKSUM=1)."
    return 0
  fi
  curl -fsSL "$base/checksums.txt" -o "$tmp/checksums.txt" \
    || err "could not download checksums.txt (set CADENZA_SKIP_CHECKSUM=1 to install anyway)"
  verify_signature
  expected=$(awk -v f="$ARCHIVE" '$2 == f || $2 == "*" f { print $1; exit }' "$tmp/checksums.txt")
  [ -n "$expected" ] || err "no checksum for $ARCHIVE in checksums.txt"
  actual=$(sha256_of "$tmp/$ARCHIVE") || err "need sha256sum or shasum to verify the download (or set CADENZA_SKIP_CHECKSUM=1)"
  [ "$actual" = "$expected" ] || err "checksum mismatch for $ARCHIVE: expected $expected, got $actual"
  info "Checksum verified."
}

check_version() {
  case "$1" in ""|latest|"$2") return 0 ;; esac
  if newer_than "$1" "$2"; then
    printf 'error: keeping %s; refusing to downgrade to %s\n' "$1" "$2" >&2
    exit 1
  fi
}

# newer_than reports whether version $1 is newer than $2; an unknown $1 is not.
newer_than() {
  [ -n "$1" ] || return 1
  # This script runs standalone, including on macOS without sort -V.
  LC_ALL=C awk -v old="${1#v}" -v new="${2#v}" 'BEGIN {
    i = index(old, "-"); if (i) { oldpre = substr(old, i + 1); old = substr(old, 1, i - 1) }
    i = index(new, "-"); if (i) { newpre = substr(new, i + 1); new = substr(new, 1, i - 1) }
    split(old, a, "."); split(new, b, ".")
    for (i = 1; i <= 3; i++) {
      if (a[i] + 0 != b[i] + 0) exit !(a[i] + 0 > b[i] + 0)
    }
    # A release is newer than its pre-releases, and rc.10 is newer than rc.9.
    if (oldpre == "" || newpre == "") exit !(oldpre == "" && newpre != "")
    n = split(oldpre, a, "."); m = split(newpre, b, ".")
    for (i = 1; i <= n && i <= m; i++) {
      if (a[i] "" == b[i] "") continue
      x = a[i] ~ /^[0-9]+$/; y = b[i] ~ /^[0-9]+$/
      if (x && y) exit !(a[i] + 0 > b[i] + 0)
      if (x || y) exit !y
      exit !(a[i] "" > b[i] "")
    }
    exit !(n > m)
  }'
}

# From FIRST_SIGNED on, the release workflow signs checksums.txt (SECURITY.md,
# "Supply chain"); an older release is installed only when CADENZA_VERSION names it.
FIRST_SIGNED=0.3.5
SIGNER="https://github.com/mutex-solutions/cadenza/.github/workflows/release.yml"
ISSUER="https://token.actions.githubusercontent.com"

# verify_signature checks that checksums.txt.sigstore.json is that workflow's
# signature of checksums.txt: its certificate comes from Sigstore, names the
# workflow at this version's tag, and its key signed this file. The
# certificate lives ten minutes, so it is checked at the moment it was made.
verify_signature() {
  if [ "${CADENZA_SKIP_SIGNATURE:-}" = "1" ]; then
    info "Signature check skipped (CADENZA_SKIP_SIGNATURE=1)."
    return 0
  fi
  if older_than "$version" "$FIRST_SIGNED"; then
    [ -n "${CADENZA_VERSION:-}" ] \
      || err "the latest release, $version, has no signature: releases are signed from v$FIRST_SIGNED on. To install it anyway, name it: CADENZA_VERSION=$version"
    info "$version is from before releases were signed: only its checksum is checked."
    return 0
  fi
  command -v openssl >/dev/null 2>&1 \
    || err "need openssl to check the signature of the release (install openssl, or set CADENZA_SKIP_SIGNATURE=1 to go on without the check)"
  s="$tmp/signature"
  mkdir -p "$s/none"
  # Only "not found" (37 for a file:// address) means unsigned; a busy server or a broken connection does not.
  code=$(curl -fsSL -w '%{http_code}' "$base/checksums.txt.sigstore.json" -o "$s/bundle" 2>"$s/why") || case "$?:$code" in
    37:*|*:404) err "release $version has no signature (checksums.txt.sigstore.json), so it is not installed. $REPORT" ;;
    *) err "could not download the signature of release $version (checksums.txt.sigstore.json), so it is not installed. Try again later ($(cat "$s/why"))" ;;
  esac
  bundle_field rawBytes >"$s/leaf.der" || true
  openssl x509 -inform DER -in "$s/leaf.der" -out "$s/leaf.pem" 2>/dev/null || bad_signature "it holds no certificate"
  sigstore_ca | awk -v dir="$s" '/BEGIN/ { n++ } { print >(dir "/ca" n ".pem") }'
  at=$(openssl x509 -in "$s/leaf.pem" -noout -startdate | LC_ALL=C awk '{
    sub(/^notBefore=/, ""); split($3, t, ":"); y = $4
    m = (index("JanFebMarAprMayJunJulAugSepOctNovDec", $1) + 2) / 3
    if (m <= 2) { y--; m += 12 }
    days = 365 * y + int(y / 4) - int(y / 100) + int(y / 400) + int((153 * (m - 3) + 2) / 5) + $2 - 719469
    printf "%.0f", days * 86400 + t[1] * 3600 + t[2] * 60 + t[3] }')
  [ "$(openssl verify -CApath "$s/none" -CAfile "$s/ca1.pem" -untrusted "$s/ca2.pem" -attime "$at" "$s/leaf.pem" 2>/dev/null)" = "$s/leaf.pem: OK" ] \
    || bad_signature "its certificate is not from Sigstore"
  openssl x509 -in "$s/leaf.pem" -noout -text >"$s/leaf.txt"
  [ "$(after_line 'X509v3 Subject Alternative Name:' <"$s/leaf.txt")" = "URI:$SIGNER@refs/tags/v${version#v}" ] \
    || bad_signature "it was not made by the release workflow for $version"
  [ "$(after_line '1.3.6.1.4.1.57264.1.1:' <"$s/leaf.txt")" = "$ISSUER" ] \
    || bad_signature "GitHub does not vouch for its signer"
  openssl x509 -in "$s/leaf.pem" -noout -pubkey >"$s/key.pem"
  bundle_field signature >"$s/sig"
  [ "$(openssl dgst -sha256 -verify "$s/key.pem" -signature "$s/sig" "$tmp/checksums.txt" 2>/dev/null)" = "Verified OK" ] \
    || bad_signature "checksums.txt is not the file that was signed"
  info "Signature verified: the release workflow made $version."
}

REPORT="Report it at https://github.com/mutex-solutions/cadenza/issues"
bad_signature() { err "the signature of release $version is wrong ($1), so it is not installed. $REPORT"; }

# bundle_field prints the bytes of base64 field $1 of the signature file.
bundle_field() {
  tr -d ' \t\r\n' <"$s/bundle" | sed -n 's/.*"'"$1"'":"\([A-Za-z0-9+\/=]*\)".*/\1/p' | openssl base64 -d -A
}

# after_line prints the line after the first one that is $1, both without
# the spaces around them and the first without a trailing "critical".
after_line() {
  awk -v want="$1" '{ gsub(/^ +| +$/, "") } found { print; exit } { sub(/ critical$/, "") } $0 == want { found = 1 }'
}

# older_than reports whether release $1 (v1.2.3, with or without a suffix)
# comes before $2 (1.2.3); a name that is no version does not.
older_than() {
  awk -v a="${1#v}" -v b="$2" 'BEGIN {
    sub(/-.*/, "", a); if (a !~ /^[0-9]+\.[0-9]+\.[0-9]+$/) exit 1
    split(a, x, "."); split(b, y, ".")
    for (i = 1; i <= 3; i++) if (x[i] + 0 != y[i] + 0) exit !(x[i] + 0 < y[i] + 0)
    exit 1 }'
}

# Sigstore's certificate authority: its root, then its intermediate. Both end
# in October 2031.
sigstore_ca() {
  cat <<'PEM'
-----BEGIN CERTIFICATE-----
MIIB9zCCAXygAwIBAgIUALZNAPFdxHPwjeDloDwyYChAO/4wCgYIKoZIzj0EAwMw
KjEVMBMGA1UEChMMc2lnc3RvcmUuZGV2MREwDwYDVQQDEwhzaWdzdG9yZTAeFw0y
MTEwMDcxMzU2NTlaFw0zMTEwMDUxMzU2NThaMCoxFTATBgNVBAoTDHNpZ3N0b3Jl
LmRldjERMA8GA1UEAxMIc2lnc3RvcmUwdjAQBgcqhkjOPQIBBgUrgQQAIgNiAAT7
XeFT4rb3PQGwS4IajtLk3/OlnpgangaBclYpsYBr5i+4ynB07ceb3LP0OIOZdxex
X69c5iVuyJRQ+Hz05yi+UF3uBWAlHpiS5sh0+H2GHE7SXrk1EC5m1Tr19L9gg92j
YzBhMA4GA1UdDwEB/wQEAwIBBjAPBgNVHRMBAf8EBTADAQH/MB0GA1UdDgQWBBRY
wB5fkUWlZql6zJChkyLQKsXF+jAfBgNVHSMEGDAWgBRYwB5fkUWlZql6zJChkyLQ
KsXF+jAKBggqhkjOPQQDAwNpADBmAjEAj1nHeXZp+13NWBNa+EDsDP8G1WWg1tCM
WP/WHPqpaVo0jhsweNFZgSs0eE7wYI4qAjEA2WB9ot98sIkoF3vZYdd3/VtWB5b9
TNMea7Ix/stJ5TfcLLeABLE4BNJOsQ4vnBHJ
-----END CERTIFICATE-----
-----BEGIN CERTIFICATE-----
MIICGjCCAaGgAwIBAgIUALnViVfnU0brJasmRkHrn/UnfaQwCgYIKoZIzj0EAwMw
KjEVMBMGA1UEChMMc2lnc3RvcmUuZGV2MREwDwYDVQQDEwhzaWdzdG9yZTAeFw0y
MjA0MTMyMDA2MTVaFw0zMTEwMDUxMzU2NThaMDcxFTATBgNVBAoTDHNpZ3N0b3Jl
LmRldjEeMBwGA1UEAxMVc2lnc3RvcmUtaW50ZXJtZWRpYXRlMHYwEAYHKoZIzj0C
AQYFK4EEACIDYgAE8RVS/ysH+NOvuDZyPIZtilgUF9NlarYpAd9HP1vBBH1U5CV7
7LSS7s0ZiH4nE7Hv7ptS6LvvR/STk798LVgMzLlJ4HeIfF3tHSaexLcYpSASr1kS
0N/RgBJz/9jWCiXno3sweTAOBgNVHQ8BAf8EBAMCAQYwEwYDVR0lBAwwCgYIKwYB
BQUHAwMwEgYDVR0TAQH/BAgwBgEB/wIBADAdBgNVHQ4EFgQU39Ppz1YkEZb5qNjp
KFWixi4YZD8wHwYDVR0jBBgwFoAUWMAeX5FFpWapesyQoZMi0CrFxfowCgYIKoZI
zj0EAwMDZwAwZAIwPCsQK4DYiZYDPIaDi5HFKnfxXx6ASSVmERfsynYBiX2X6SJR
nZU84/9DZdnFvvxmAjBOt6QpBlc4J/0DxvkTCqpclvziL6BCCPnjdlIB3Pu3BxsP
mygUY7Ii2zbdCdliiow=
-----END CERTIFICATE-----
PEM
}

main "$@"
