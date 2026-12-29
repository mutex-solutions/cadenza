#!/bin/sh
# Tests which folders install-docker.sh takes: its own with everything in them,
# and none that another account can change. No network and no Docker: a release
# on disk with a stand-in for up.sh, and stand-ins for docker, curl and the
# lists of accounts and groups. Runs on Linux and macOS; as root it also tests files
# that really belong to others. With the tags of the releases in this clone, it
# also updates the folders that each release since v0.3.7 made.
#   sh scripts/test-install-docker-folder.sh
#   CADENZA_TEST_SH=dash sh scripts/test-install-docker-folder.sh   # the shell that runs the installer
#   CADENZA_TEST_AS=darwin sh scripts/test-install-docker-folder.sh # goes on as on a Mac, on Linux
set -eu
# As sh, the bash of macOS keeps NAME=value from in front of a function call.
# shellcheck disable=SC3040 # only bash gets here
[ -z "${BASH_VERSION:-}" ] || set +o posix

root=$(cd "$(dirname "$0")/.." && pwd)
# shellcheck source=scripts/test-guard.sh
. "$root/scripts/test-guard.sh"
t=$(cd "$(mktemp -d)" && pwd -P)
trap 'rm -rf "$t"' EXIT
guard "$t"
# The parts share nothing, so they run side by side: one for each umask, and the rest.
part=${1:-}
if [ -z "$part" ]; then
  for part in 002 022 077 rest; do
    { sh "$root/scripts/test-install-docker-folder.sh" "$part" >"$t/$part" 2>&1 && : >"$t/$part.passed"; } &
  done
  wait
  cat "$t/002" "$t/022" "$t/077" "$t/rest"
  for part in 002 022 077 rest; do [ -e "$t/$part.passed" ] || exit 1; done
  echo "install-docker.sh folders: all tests pass"
  exit 0
fi
fails=0
fail() { printf 'FAIL: %s\n' "$1" >&2; fails=$((fails + 1)); }
umask 022
me=$(id -u)
group=$(id -g)
mac=""
[ "$(uname -s)" != Darwin ] || mac=1

mkdir "$t/release" "$t/stacks" "$t/bin" "$t/home"
cp "$root"/deploy/compose/*.yml "$root/deploy/compose/README.md" "$t/stacks/"
# shellcheck disable=SC2016 # the stand-in expands it
printf '#!/bin/sh\necho "the stack starts"\n: >>"%s/started"\n: >"$(dirname "$0")/.update-check-told"\n' "$t" >"$t/stacks/up.sh"
tar -czf "$t/release/cadenza-compose.tar.gz" -C "$t/stacks" .

# The accounts: "me" is the one that runs this, "bob" is somebody else. $AS is
# the number the installer runs as, $PRIMARY and $MEMBERS who has the group.
printf '#!/bin/sh\nexit 0\n' >"$t/bin/docker"
# shellcheck disable=SC2016 # the stand-in expands it
# curl -fsSL address -o file; what $t/meanwhile says happens during the download
printf '#!/bin/sh\ncp "${2#file://}" "$4" || exit\n[ ! -e "%s/meanwhile" ] || . "%s/meanwhile"\n' "$t" "$t" >"$t/bin/curl"
cat >"$t/bin/id" <<EOF
#!/bin/sh
case "\$*" in
  -u) echo "\${AS:-$me}" ;;
  "-u me"|"-u doer") echo $me ;;
  "-u bob") echo 5002 ;;
  "-u root") echo 0 ;;
  -un) echo me ;;
  *) exit 1 ;;
esac
EOF
# Where the installer tries what a new file looks like is in this folder, too.
cat >"$t/bin/mktemp" <<EOF
#!/bin/sh
case "\$*" in -d|"$t"/*) PATH=/usr/bin:/bin; exec mktemp "\$@" ;; esac
exit 1
EOF
cat >"$t/bin/getent" <<EOF
#!/bin/sh
case "\$1" in
  group) echo "\${GROUPNAME:-me}:x:\$2:\${MEMBERS:-}" ;;
  passwd) for name in me \${PRIMARY:-}; do echo "\$name:x:${me}9:$group::/:"; done; [ -z "\${UNPACKER:-}" ] || echo "bob:x:1001:7::/:" ;;
esac
EOF
# Drives that show their own rights for everything on them, whatever chmod did:
# "drive" as a Windows drive in WSL does, "share" with another owner, too, and
# "nas" only another owner. In "root's open" everything shows as root's.
cat >"$t/bin/ls" <<EOF
#!/bin/sh
case "\$1 \$2" in
  "-ldn \${SHARED:-none}"|"-ldn \${SHARED:-none}/.") /bin/ls "\$@" | sed 's/^\(.\)[^ ]*/\1rwxrwxrwx/' ;; # as if everybody could write there
  "-ldn $t/drive"*) /bin/ls "\$@" | sed 's/^\(.\)[^ ]*/\1rwxrwxrwx/' ;;
  "-ldn $t/share"*) /bin/ls "\$@" | awk '{ sub(/^..........[+@.]?/, substr(\$1, 1, 1) "rwxrwxrwx"); \$3 = 1024; print }' ;;
  "-ldn $t/nas"*) /bin/ls "\$@" | awk '{ \$3 = 1024; print }' ;;
  "-ldn $t/root's open"*) /bin/ls "\$@" | awk '{ \$3 = 0; print }' ;;
  "-ldn "*/.cadenza-*) /bin/ls "\$@" | awk -v as="\${AS:-$me}" '{ \$3 = as; print }' ;; # made by \$AS just now
  "-ldn $t/group of a directory"*) /bin/ls "\$@" | awk '{ \$4 = 4711; print }' ;; # a group /etc/group does not have
  "-ldn "*" of bob's") /bin/ls "\$@" | awk '{ \$3 = 5002; print }' ;; # as if bob had made it
  *) exec /bin/ls "\$@" ;;
esac
EOF
[ "${CADENZA_TEST_AS:-}" != darwin ] || printf '#!/bin/sh\necho Darwin\n' >"$t/bin/uname"
like_mac=$mac
[ "${CADENZA_TEST_AS:-}" != darwin ] || like_mac=1
# Only a Mac's own ls prints access lists. Where a Mac is played, the installer
# asks for them without that option: each system's ls refuses it in other words.
played=$root/install-docker.sh
if [ -n "$like_mac" ] && [ -z "$mac" ]; then
  played=$t/played.sh
  sed 's|/bin/ls -lden |/bin/ls -ldn |' "$root/install-docker.sh" >"$played"
  if cmp -s "$root/install-docker.sh" "$played"; then echo "the installer asks for access lists in another way now" >&2; exit 1; fi
fi
chmod +x "$t/bin"/*

run() {
  rm -f "$t/started"
  env -i PATH="$t/bin:$t/guard:/usr/bin:/bin:/usr/sbin:/sbin" HOME="$t/home" ${TMPDIR:+TMPDIR=$TMPDIR} \
    CADENZA_VERSION="${RELEASE:-v9.9.9}" CADENZA_RELEASE_URL="file://$t/${RELEASE:+$RELEASE/}release" CADENZA_SKIP_CHECKSUM=1 \
    ${DIR:+CADENZA_COMPOSE_DIR="$DIR"} ${AS:+AS=$AS} ${BY_SUDO:+SUDO_UID=$BY_SUDO} ${BY_DOAS:+DOAS_USER=$BY_DOAS} \
    ${PRIMARY:+PRIMARY=$PRIMARY} ${MEMBERS:+MEMBERS=$MEMBERS} ${GROUPNAME:+GROUPNAME=$GROUPNAME} ${UNPACKER:+UNPACKER=1} \
    ${TRUST:+CADENZA_TRUST_FOLDER=$TRUST} ${SHARED:+SHARED=$SHARED} "${CADENZA_TEST_SH:-/bin/sh}" "${INSTALLER:-$played}" </dev/null >"$t/out" 2>&1
}
# goes_on: the installer takes the folder and starts the stack.
goes_on() {
  run || { cat "$t/out"; fail "$1: it stopped"; return 0; }
  [ -e "$t/started" ] || fail "$1: nothing was started"
}
# quietly: it goes on and says nothing about the folder's rights.
quietly() {
  goes_on "$1"
  if grep -v -e '^  Checksum and signature checks skipped' -e '^  Downloading the Compose stacks' -e '^  Put the stacks in ' \
    -e '^  Updating Cadenza ' -e '^  Cadenza v9.9.9 was already installed' -e '^  You edited ' -e '^the stack starts$' "$t/out" \
    | sed '/^$/,$d' | grep .; then fail "$1: it says more than before"; fi
}
# closed: nobody else can write to the folder or a file in it.
closed() { [ -z "$(find "$DIR/" -maxdepth 1 ! -type l \( -perm -020 -o -perm -002 \))" ] || fail "$1: others may write to it"; }
# stops: it says what is wrong with $2, starts nothing and changes nothing.
stops() {
  state "$DIR" >"$t/before"
  if run; then fail "$1: it went on"; return 0; fi
  [ ! -e "$t/started" ] || fail "$1: it started the stack"
  state "$DIR" | cmp -s - "$t/before" || fail "$1: it changed the folder"
  if grep -q Downloading "$t/out"; then fail "$1: it stopped only after the download"; fi
  [ "$(grep -c '^error: ' "$t/out")" = 1 ] || fail "$1: not one error: $(cat "$t/out")"
  grep -qF -- "$2" "$t/out" || fail "$1: it does not say \"$2\": $(cat "$t/out")"
  grep -q "${3:-set CADENZA_COMPOSE_DIR to a folder only you can change or, .* run .* and then this again}" "$t/out" || fail "$1: it does not say what to do: $(cat "$t/out")"
}
# Without the times: looking for a drive that shows every file as open sets the folder's.
# shellcheck disable=SC2012 # the rights, owners and sizes as ls prints them
state() { if [ -e "$1" ]; then ls -lAnR "$1/" | awk '{ $6 = $7 = $8 = ""; print }'; else echo none; fi; }
# folder makes $DIR an installed folder.
folder() { DIR="$t/$1"; run || { cat "$t/out"; fail "$1: install"; }; }
# fixes compares the command the message gives with the one that puts $3 right:
# for the folder with the files in it ($2 is folder), for one file or folder
# (entry) or for a link itself (link). What follows says what it changes, in
# the order of the command: own, open, list. The test then puts $3 right with
# its own words, and the installer goes on.
fixes() {
  name=$1 kind=$2 at=$3
  shift 3
  changes=$*
  case "$kind" in
    folder) set -- find "$at/" -maxdepth 1 '(' -type f -o -path "${PATTERN:-$at/}" ')' ;;
    *) set -- ;;
  esac
  for change in $changes; do
    case "$kind:$change" in
      folder:own) set -- "$@" -exec chown "$me" '{}' + ;;
      folder:open) set -- "$@" -exec chmod go-w '{}' + ;;
      folder:list) set -- "$@" -exec chmod -N '{}' + ;;
      link:own) set -- chown -h "$me" "$at" ;;
      entry:own) set -- "$@" ${1:+'&&'} chown "$me" "$at" ;;
      entry:open) set -- "$@" ${1:+'&&'} chmod go-w "$at" ;;
      entry:list) set -- "$@" ${1:+'&&'} chmod -N "$at" ;;
    esac
  done
  line=$(sed -n 's/^error: .* in this one, run \(.*\) and then this again$/\1/p' "$t/out")
  same_words "$line" "$@" || fail "$name: the command it gives"
  if [ "$kind" = entry ]; then
    for change in $changes; do
      case "$change" in own) chown "$me" "$at" ;; open) chmod go-w "$at" ;; list) chmod -N "$at" ;; esac
    done
  else
    "$@" || fail "$name: the test's own command"
  fi
  goes_on "$name, put right"
}

# 1. What goes on as before: the default folder, new, again and empty.
DIR=""
goes_on "a new default folder"
goes_on "the default folder again"
DIR="$t/empty"; mkdir "$DIR"
goes_on "an empty folder"
cd "$t"
DIR=relative
goes_on "a relative folder"
goes_on "a relative folder again"
cd "$root"

# 2. umask 002, as Ubuntu has it, 022 and 077: a new folder, the folders of
# earlier releases, and one of another account. A group of one's own may write;
# a group with somebody else in it, and on a Mac any, may not.
masks=$part
[ "$part" != rest ] || masks=""
tags=$(git -C "$root" tag -l 'v0.3.*' 2>/dev/null | grep -E '^v0\.3\.([7-9]|[1-9][0-9]+)$' || true)
[ -n "$masks" ] || tags=""
if [ -n "$masks" ] && [ -z "$tags" ]; then echo "not tested: umask $part with folders of earlier releases (no tags in this clone)"; fi
# Releases with the same installer and stacks make the same folder: one of them does.
tags=$(for tag in $tags; do echo "$tag $(git -C "$root" rev-parse "$tag:install-docker.sh" "$tag:deploy/compose" | tr '\n' ' ')"; done | awk '!seen[$2 $3]++ { print $1 }')
for tag in $tags; do
  mkdir -p "$t/$tag/release"
  git -C "$root" show "$tag:install-docker.sh" >"$t/$tag/install-docker.sh"
  git -C "$root" archive --format=tar.gz -o "$t/$tag/release/cadenza-compose.tar.gz" "$tag:deploy/compose"
done
for mask in $masks; do
  umask "$mask"
  DIR="$t/new $mask"
  MEMBERS=bob quietly "umask $mask, a new folder"
  closed "umask $mask, a new folder"
  MEMBERS=bob quietly "umask $mask, the folder again"
  for tag in $tags; do
    DIR="$t/$tag/cadenza $mask"
    # Its up.sh asks Docker for nothing but success, and starts nothing.
    INSTALLER="$t/$tag/install-docker.sh" RELEASE=$tag run || { cat "$t/out"; fail "umask $mask, $tag"; }
    [ -f "$DIR/.env" ] || fail "umask $mask, $tag: it made no .env"
    cp -Rp "$DIR" "$DIR team"
    if [ -n "$like_mac" ] && [ "$mask" = 002 ]; then
      stops "umask $mask, the folder of $tag" "other accounts can change $DIR,"
      fixes "umask $mask, the folder of $tag" folder "$DIR" open
    else
      quietly "umask $mask, the folder of $tag"
    fi
    DIR="$DIR team"
    if [ "$mask" = 002 ]; then
      MEMBERS=bob stops "umask $mask, the folder of $tag, a group with a member" "other accounts can change $DIR,"
      MEMBERS=bob; fixes "umask $mask, the folder of $tag, a group with a member" folder "$DIR" open; MEMBERS=""
    else
      MEMBERS=bob quietly "umask $mask, the folder of $tag, a group with a member"
    fi
  done
  folder "found $mask"
  chmod -R "$(printf '%03o' $((0777 & ~0$mask)))" "$DIR"
  if [ "$me" != 0 ]; then
    AS=4242 stops "umask $mask, somebody else's folder" "$DIR belongs to another account"
    grep -q " run sudo find .* -exec chown 4242 {} +" "$t/out" || fail "umask $mask, somebody else's folder: no chown"
  else
    chown -R 5002 "$DIR"
    stops "umask $mask, bob's folder" "$DIR belongs to another account"
    fixes "umask $mask, bob's folder" folder "$DIR" own
  fi
done
umask 022
finish() {
  nothing_refused || fail "outside of the test's folder: $(cat "$t/guard/refused")"
  [ "$fails" = 0 ] || { echo "$part: $fails install-docker.sh folder test(s) failed" >&2; exit 1; }
  exit 0
}
[ "$part" = rest ] || finish

if [ -z "$like_mac" ]; then
  folder "group of one's own"
  chmod -R g+w "$DIR"
  chmod g+w "$t/home"
  MEMBERS=me quietly "umask 002, listed in the group"
  BY_SUDO=$me AS=0 quietly "umask 002 and sudo"
  if [ "$group" != 0 ]; then
    PRIMARY=bob stops "a group others start in" "other accounts can change $DIR,"
  else
    PRIMARY=bob quietly "root's group, in which accounts of the system start"
  fi
  # A group that only a directory service knows is one's own when it has one's name.
  folder "group of a directory"
  chmod -R g+w "$DIR"
  quietly "a directory's group with your name"
  GROUPNAME=team stops "a directory's group with another name" "other accounts can change $DIR,"
else
  folder "group on a mac"
  chmod -R g+w "$DIR"
  stops "a group may write, on a Mac" "other accounts can change $DIR,"
  fixes "a group may write, on a Mac" folder "$DIR" open
fi

# 3. With umask 000, what the installer writes is for itself alone. It closes
# an empty folder itself.
umask 000
DIR="$t/no umask"
quietly "umask 000"
closed "umask 000"
umask 022
mkdir "$t/empty and open"; chmod 777 "$t/empty and open"
DIR="$t/empty and open"
goes_on "an empty open folder"
closed "an empty open folder"
grep -qxF "  Only you can change $DIR now." "$t/out" || fail "an empty open folder: it does not say what it did"
quietly "the open folder again"
mkdir "$t/empty team"; chmod 2775 "$t/empty team"
DIR="$t/empty team"
MEMBERS=bob goes_on "a team's empty folder"
closed "a team's empty folder"
if [ "$me" != 0 ]; then
  mkdir "$t/bob's empty"
  DIR="$t/bob's empty" AS=4242 stops "somebody else's empty folder" "belongs to another account"
fi

# 4. sudo and doas on a folder of the person who ran them, and root on
# somebody's folder.
folder sudo
if [ "$me" != 0 ]; then
  AS=0 BY_SUDO=$me goes_on "sudo"
  AS=0 BY_DOAS=doer goes_on "doas"
  AS=0 stops "root in somebody's folder" "belongs to another account"
  AS=4242 stops "somebody else's folder" "belongs to another account"
  AS=0 BY_SUDO=4242 stops "sudo by somebody else" "belongs to another account"
fi

# 5. Links are followed, for the folder and for .env.
folder target
mkdir "$t/links"
ln -s ../target "$t/links/relative"
ln -s "$t/links/relative" "$t/links/full"
DIR="$t/links/full" goes_on "a link to a link"
DIR="$t/links/../links/full/" goes_on "a path with .. and / at the end"
mv "$t/target/.env" "$t/links/env" && ln -s "$t/links/env" "$t/target/.env"
goes_on "an .env that is a link"
rm "$t/target/.env"; cp "$t/links/env" "$t/links/env2"; ln -s ../links/env2 "$t/target/.env"
chmod 666 "$t/links/env2"
stops "an .env behind a link" "other accounts can change $t/links/env2,"
fixes "an .env behind a link" entry "$t/links/env2" open
chmod 777 "$t/target"
DIR="$t/links/full" stops "a link to an open folder" "other accounts can change $t/links/full,"
chmod 755 "$t/target"
ln -s loop "$t/links/loop"
if DIR="$t/links/loop" run; then fail "a link to itself"; fi
# A link in the folder is yours or root's, also one that leads to a folder.
# Where your own leads is up to you.
folder "with links"
mkdir "$t/data elsewhere"; chmod 777 "$t/data elsewhere"
ln -s "$t/data elsewhere" "$DIR/data"
quietly "a link of your own to a container's data"
ln -s "$t/data elsewhere" "$DIR/link of bob's"
stops "somebody else's link to a folder" "$DIR/link of bob's belongs to another account"
grep -q " run \(sudo \)\{0,1\}chown -h $me '$DIR/link of bob'\\\\''s' and then this again" "$t/out" || fail "somebody else's link to a folder: no chown -h: $(cat "$t/out")"
# Who ran sudo counts only for root.
if [ "$me" != 0 ]; then BY_SUDO=5002 stops "somebody else's link, and SUDO_UID is theirs" "$DIR/link of bob's belongs to another account"; fi
rm "$DIR/link of bob's"
# The folders on the way to that folder are closed, as on the way to a file. It
# may be another account's where only you can put something else in its place.
mkdir -p "$t/open way/data" "$t/closed way/folder of bob's" "$t/sticky way/folder of bob's" "$t/sticky way/mine"
chmod 777 "$t/open way"; chmod 1777 "$t/sticky way"
ln -s "$t/closed way/folder of bob's" "$DIR/kept"
ln -s "$t/sticky way/mine/" "$DIR/mine"
quietly "links to a container's folder and to one of your own among others"
ln -s "$t/open way/data" "$DIR/more data"
stops "a link to a folder in an open one" "other accounts can change $t/open way,"
rm "$DIR/more data"
ln -s "$t/sticky way/folder of bob's" "$DIR/shared"
stops "a link to somebody else's folder among others" "$t/sticky way/folder of bob's belongs to another account"
rm "$DIR/shared"

# 6. The folder or a file in it that anyone can write to; the command it gives
# is the one that puts it right.
folder "it's \$(open)"
chmod 777 "$DIR"; chmod 666 "$DIR/sqlite.yml" "$DIR/up.sh"
stops "an open folder" "other accounts can change $DIR,"
fixes "an open folder" folder "$DIR" open
for f in sqlite.yml up.sh .env .stack-files; do
  chmod 666 "$DIR/$f"
  stops "an open $f" "other accounts can change $DIR/$f,"
  fixes "an open $f" folder "$DIR" open
done
# The data of a container may be open: nothing in there is read or run.
mkdir "$DIR/data"; touch "$DIR/data/file"; chmod 777 "$DIR/data"; chmod 666 "$DIR/data/file"
goes_on "a folder with a container's data"

# Root's folder that everybody may write to: the command also makes it yours,
# or closing it to the others would close it to you.
if [ "$me" != 0 ]; then
  folder "root's open"
  chmod 777 "$DIR"
  stops "root's folder that all may write to" "other accounts can change $DIR,"
  grep -q " run sudo find .* -exec chown $me {} + -exec chmod go-w {} + and then this again" "$t/out" || fail "root's folder that all may write to: the command does not make it yours: $(cat "$t/out")"
fi

# A name with the characters of a pattern, and a folder both open and with
# files of another account's: one command for all of it.
folder 'a [b]* \c?'
chmod 777 "$DIR"; chmod 666 "$DIR/up.sh"
stops "an open folder with odd characters" "other accounts can change $DIR,"
# In the pattern after -path they stand for themselves.
PATTERN="$t/a \\[b\\]\\* \\\\c\\?/" fixes "an open folder with odd characters" folder "$DIR" open
PATTERN=""

# 7. The folders above it may be open: what counts is the folder and its files.
mkdir "$t/above"; folder above/cadenza
chmod 777 "$t/above"
quietly "a folder in an open one"
DIR="$t/above/new"
quietly "a new folder in an open one"
quietly "the new folder in an open one again"
closed "a new folder in an open one"

# The folder is looked at again after the download.
folder "taken during the download"
printf 'chmod 666 "%s/up.sh"\n' "$DIR" >"$t/meanwhile"
if run; then fail "a file opened during the download: it went on"; fi
rm "$t/meanwhile"
[ ! -e "$t/started" ] || fail "a file opened during the download: it started the stack"
grep -q "^error: other accounts can change $DIR/up.sh," "$t/out" || fail "a file opened during the download: $(cat "$t/out")"

# A download that fails leaves no empty folder.
DIR="$t/above/none"
if RELEASE=v9.9.8 run; then fail "a release that is not there"; fi
[ ! -e "$DIR" ] || fail "it left an empty folder"

# 8. Every file COMPOSE_FILE names, in the folder and elsewhere.
folder names
mkdir "$t/names/more" "$t/elsewhere"
for f in "$t/names/more/mine.yml" "$t/elsewhere/mine.yml"; do echo 'services: {}' >"$f"; done
names() { sed '/^COMPOSE_FILE=/d' "$DIR/.env" >"$t/env"; echo "COMPOSE_FILE=$1" >>"$t/env"; cp "$t/env" "$DIR/.env"; }
names "sqlite.yml:compose.override.yml"
goes_on "a file of your own that is not there yet"
names "sqlite.yml:compose.override.yml:more/mine.yml:$t/elsewhere/mine.yml # mine"
goes_on "files of your own"
chmod 666 "$t/elsewhere/mine.yml"
stops "an open last file" "other accounts can change $t/elsewhere/mine.yml,"
fixes "an open last file" entry "$t/elsewhere/mine.yml" open
chmod 666 "$t/names/more/mine.yml"
touch -t 202001010000 "$t/names/more" # a folder is rarely as new as this test's
stops "an open third file" "other accounts can change $t/names/more/mine.yml,"
names "sqlite.yml:$t/names/more/../more/mine.yml"
stops "an open file in the folder by its full name" "other accounts can change $t/names/more/mine.yml,"
names "sqlite.yml:more//mine.yml"
stops "an open file named with two slashes" "other accounts can change $t/names/more/mine.yml,"
ln -s "$t/names/more/" "$t/names/way"
names "sqlite.yml:way/mine.yml"
stops "an open file behind a link that ends with a slash" "other accounts can change $t/names/more/mine.yml,"
rm "$t/names/way"
names "sqlite.yml;more/mine.yml"
stops "an open second file after ;" "other accounts can change $t/names/more/mine.yml,"
chmod 644 "$t/names/more/mine.yml"; chmod 777 "$t/names/more"
stops "a file in an open folder" "other accounts can change $t/names/more,"
chmod 755 "$t/names/more"
names "sqlite.yml:../elsewhere/mine.yml"
goes_on "a file of your own beside the folder"
chmod 777 "$t/elsewhere"
stops "a file beside the folder in an open one" "other accounts can change $t/elsewhere,"
fixes "a file beside the folder in an open one" entry "$t/elsewhere" open
names "sqlite.yml:$t/sticky way"
stops "a folder among others named itself" "other accounts can change $t/sticky way,"
folder above/beside
echo 'services: {}' >"$t/above/mine.yml"
names "sqlite.yml:../mine.yml"
stops "a file in the open folder around it" "other accounts can change $t/above,"

# 9. A list of accounts who may write, beside the mode.
folder listed
if [ -n "$mac" ]; then
  chmod +a "everyone deny delete" "$DIR"
  goes_on "a list that only denies"
  chmod +a "everyone allow add_file,delete_child" "$DIR"
  stops "a list that allows" "other accounts can change $DIR,"
  fixes "a list that allows" folder "$DIR" list
elif [ -z "$like_mac" ] && command -v setfacl >/dev/null 2>&1 && setfacl -m u:5002:rwx "$DIR" 2>/dev/null \
  && find "$DIR" -maxdepth 0 -exec ls -ld {} + | grep -q '^[^ ]*+'; then
  stops "a list that allows" "other accounts can change $DIR,"
  fixes "a list that allows" folder "$DIR" open
  # A new folder gets the list its parent has for new ones, and so would its files.
  mkdir "$t/lists"; setfacl -d -m u:5002:rwx "$t/lists"
  DIR="$t/lists/new"
  goes_on "a new folder that gets a list"
  closed "a new folder that gets a list"
  quietly "a new folder that gets a list, again"
else
  echo "not tested: a list of accounts (as on a Mac on Linux, without setfacl, or with an ls that does not show one)"
fi

# 10. Drives on which every file shows as open: chmod does nothing there. It
# says so and names the switch, which takes the folder as it is.
mkdir "$t/drive" "$t/share" "$t/nas"
for d in drive share nas; do
  for found in new empty found; do
    DIR="$t/$d/$found"
    [ "$found" != empty ] || mkdir "$DIR"
    [ "$found" != found ] || TRUST=1 quietly "$d, found, made with the switch"
    if run; then fail "$d, $found: it went on"; fi
    [ ! -e "$t/started" ] || fail "$d, $found: it started the stack"
    for words in "other accounts can change $DIR,\|$DIR belongs to another account," "/mnt/c" "some network shares" "a folder in your home folder" "CADENZA_TRUST_FOLDER=1 in front of sh"; do
      grep -q "^error: .*$words" "$t/out" || fail "$d, $found: it does not say \"$words\": $(cat "$t/out")"
    done
    if [ "$found" = new ] && [ -e "$DIR" ]; then fail "$d: it left an empty folder"; fi
    [ -z "$(find "$t/$d" -name '.cadenza-*')" ] || fail "$d, $found: it left a file"
    TRUST=0; if run; then fail "$d, $found: CADENZA_TRUST_FOLDER=0 went on"; fi
    TRUST=1 quietly "$d, $found, with the switch"
    TRUST=1 quietly "$d, $found, with the switch again"
    TRUST=""
  done
done
folder "trusted"
echo 'services: {}' >"$t/elsewhere/open.yml"; chmod 666 "$t/elsewhere/open.yml"
names "sqlite.yml:$t/elsewhere/open.yml"
stops "an open file elsewhere" "other accounts can change $t/elsewhere/open.yml,"
TRUST=1 quietly "an open file elsewhere, with the switch"

# 11. Folders that the system or others need as they are: the message says to
# take another folder and gives no command, and nothing closes them.
leaves() {
  if run; then fail "$1: it went on"; fi
  [ ! -e "$t/started" ] || fail "$1: it started the stack"
  grep -qF ", so nothing was installed or started. Leave $2 as it is, others need it too: $3" "$t/out" || fail "$1: it does not say to leave it: $(cat "$t/out")"
  if grep -q -e chmod -e chown -e ' run ' "$t/out"; then fail "$1: it gives a command: $(cat "$t/out")"; fi
}
folder "names of the system's"
for s in / /tmp /dev/shm /home /srv /opt /mnt /media /usr/local /var/tmp; do
  if [ ! -d "$s" ] || [ -L "$s" ]; then continue; fi
  names "sqlite.yml:${s%/}/of cadenza's tests/mine.yml"
  SHARED=$s leaves "a file in $s, open" "$s" "keep the files that $DIR/.env names in COMPOSE_FILE,"
done
names "sqlite.yml:/dev/null"
if [ "$me" != 0 ]; then leaves "/dev/null as a file" /dev/null "keep the files"; fi
# As the folder for the stacks. An installer that goes on can't write there, or it is a container's.
for s in /srv /opt /mnt /media /dev/shm; do
  if [ ! -d "$s" ] || [ -L "$s" ] || [ -n "$(ls -A "$s")" ]; then continue; fi
  if [ -w "$s" ] && [ "$me" != 0 ]; then continue; fi
  DIR=$s SHARED=$s leaves "$s as the folder" "$s" "set CADENZA_COMPOSE_DIR to a folder of your own"
done
# The folders this computer does not have, or not open.
sed -n '/^for_everybody() {$/,/^}$/p; /^same() {$/,/^}$/p' "${INSTALLER:-$root/install-docker.sh}" >"$t/for_everybody.sh"
# shellcheck disable=SC1091,SC2034 # the installer's own lines; they read $foreign
# needs prints whether others need folder $1; $2 is 1 for one of another account.
needs() { (foreign=${2:-}; . "$t/for_everybody.sh"; if for_everybody "$1"; then echo yes; else echo no; fi); }
for s in / /tmp /var/tmp /dev/shm /home /Users /srv /opt /mnt /mnt/c /media/usb /media/bob/stick /run/media/bob/stick \
  /Volumes /Volumes/Disk /private/tmp /usr/local/bin /etc /root /dev/null /proc/self /usr/../tmp //tmp; do
  [ "$(needs "$s")" = yes ] || fail "$s may be closed"
done
for s in /srv/cadenza /opt/cadenza /mnt/c/cadenza /dev/shm/cadenza /home/me /home/me/cadenza /Users/me /cadenza /var/lib/cadenza "$t/cadenza"; do
  [ "$(needs "$s")" = no ] || fail "$s is somebody's own, and it says that others need it"
done
for s in /home/bob /Users/bob; do [ "$(needs "$s" 1)" = yes ] || fail "$s, somebody else's home, may be taken over"; done
[ "$(needs /home/bob/cadenza 1)" = no ] || fail "/home/bob/cadenza is no home folder"
ln -s /tmp "$t/links/tmp"
[ "$(needs "$t/links/tmp")" = no ] || fail "a link of your own to /tmp is taken for /tmp"

# 12. As root: what really belongs to others.
if [ "$me" = 0 ]; then
  folder root
  chown 5002 "$DIR"
  stops "bob's folder" "$DIR belongs to another account"
  fixes "bob's folder" folder "$DIR" own
  chown 5002 "$DIR/sqlite.yml"
  stops "bob's file" "$DIR/sqlite.yml belongs to another account"
  fixes "bob's file" folder "$DIR" own
  chown 5002 "$DIR/sqlite.yml"; chmod 777 "$DIR"
  stops "bob's file in an open folder" "other accounts can change $DIR,"
  fixes "bob's file in an open folder" folder "$DIR" open own
  mkdir "$t/bob's empty"; chown 5002 "$t/bob's empty"
  DIR="$t/bob's empty" goes_on "bob's empty folder"
  [ -z "$(find "$t/bob's empty" -user 5002)" ] || fail "bob's empty folder is still bob's"
  chown 5002 "$DIR/sqlite.yml"
  BY_SUDO=5002 goes_on "bob's file, and bob ran sudo"
  chown 0 "$DIR/sqlite.yml"
  mkdir "$DIR/data"; chown 5002 "$DIR/data"
  goes_on "a container's data"
  # Root unpacked the release's archive by hand: on Linux the files keep its number.
  if [ -z "$mac" ] && [ "${CADENZA_TEST_AS:-}" != darwin ]; then
    chown 1001 "$DIR"/*.yml "$DIR/up.sh"
    UNPACKER=1 stops "files of account 1001" "belongs to another account"
    goes_on "files of the archive"
  fi
  chown 21001 "$DIR/up.sh"
  stops "a file of account 21001" "$DIR/up.sh belongs to another account"
  fixes "a file of account 21001" folder "$DIR" own
  mkdir "$t/bobs"; chown 5002 "$t/bobs"
  DIR="$t/bobs/cadenza" quietly "a new folder in bob's"
  folder "bob's link"
  mv "$DIR/.env" "$t/links/env3"; ln -s "$t/links/env3" "$DIR/.env"; chown -h 5002 "$DIR/.env"
  stops "bob's link" "$DIR/.env belongs to another account"
  fixes "bob's link" link "$DIR/.env" own
else
  echo "not tested: files of other accounts (only as root)"
fi

finish
