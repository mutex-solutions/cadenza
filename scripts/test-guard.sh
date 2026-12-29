#!/bin/sh
# Keeps the installer tests in their own folder. An installer that is being
# changed may print any command, so a test never runs one that it printed: it
# compares the command with the words it expects, and then runs a command of its
# own. The tests source this first; it stops them when they run as root outside
# a container.
#
#   guard DIR                  from here on sudo and the like only refuse, and chmod, chown, chgrp
#                              and setfacl refuse what is not in DIR; the stand-ins are in DIR/guard
#   same_words LINE WORD…      reports whether sh would read the printed LINE as exactly these WORDs.
#                              An operator is a WORD of its own, ';' or '&&', and $path_here in a
#                              WORD stands for a $PATH that sh fills in. Nothing is run. It also looks
#                              whether it would notice the LINE with a change, so LINE names something in DIR
#   printed_under WORDS FILE   prints the command in FILE under the line with WORDS: all lines up to an
#                              empty one or one of the installer's own, which start with two spaces
#   nothing_refused            reports whether the stand-ins had nothing to refuse

if [ "$(id -u)" = 0 ] && [ ! -e /.dockerenv ] && [ ! -e /run/.containerenv ]; then
  echo "error: as root these tests run only in a container (docker, podman)" >&2
  exit 2
fi

guard() {
  guarded=$(CDPATH='' cd -- "$1" && pwd -P) || exit 2
  mkdir "$guarded/guard"
  {
    printf "#!/bin/sh\nown='%s'\n" "$(printf '%s' "$guarded" | sed "s/'/'\\\\''/g")"
    cat <<'STANDIN'
name=${0##*/}
# in_own reports whether $1 is in the test's folder, wherever links lead.
in_own() {
  at=$1 links=0
  while [ -L "$at" ]; do
    links=$((links + 1))
    [ "$links" -le 40 ] || return 1
    to=$(readlink "$at") || return 1
    case "$to" in /*) at=$to ;; *) at=$(dirname "$at")/$to ;; esac
  done
  until [ -e "$at" ]; do at=$(dirname "$at"); done
  [ -d "$at" ] || at=$(dirname "$at")
  at=$(CDPATH='' cd -- "$at" && pwd -P) || return 1
  case "$at/" in "$own"/*) return 0 ;; esac
  return 1
}
if [ "$name" = in-own ]; then in_own "$1"; exit; fi
allowed=1
case "$name" in chmod|chown|chgrp|setfacl) ;; *) allowed="" ;; esac
for word in "$@"; do
  # Options that name no other file and follow no links in a folder.
  case "$name $word" in "chmod -R"|"chmod -N"|"chown -R"|"chown -h"|"setfacl -b"|"setfacl -d"|"setfacl -m") continue ;; esac
  case "$word" in -*) allowed="" ;; esac
  if [ -e "$word" ] || [ -L "$word" ]; then in_own "$word" || allowed=""; fi
done
if [ -z "$allowed" ]; then
  echo "$name: a test does not do this: $name $*" | tee -a "$own/guard/refused" >&2
  exit 1
fi
PATH=/usr/bin:/bin:/usr/sbin:/sbin
exec "$name" "$@"
STANDIN
  } >"$guarded/guard/in-own"
  /bin/chmod 755 "$guarded/guard/in-own"
  for name in sudo doas su pkexec run0 chmod chown chgrp setfacl; do
    # Without the real one, a test finds none.
    if [ "$name" = setfacl ] && [ ! -e /usr/bin/setfacl ] && [ ! -e /bin/setfacl ]; then continue; fi
    ln -s in-own "$guarded/guard/$name"
  done
  # On a drive that runs no programs the shell would go past them to the real ones.
  "$guarded/guard/in-own" "$guarded/guard" 2>/dev/null || { echo "error: no program runs in $guarded; set TMPDIR to a folder where one does" >&2; exit 2; }
  PATH="$guarded/guard:$PATH"
  export PATH
}

nothing_refused() { [ ! -e "$guarded/guard/refused" ]; }

printed_under() {
  UNDER=$1 awk 'found { if (/^$/ || /^  [^ ]/) exit; print } index($0, ENVIRON["UNDER"]) { found = 1 }' "$2"
}

# shellcheck disable=SC2034 # for the tests
path_here=$(printf '\001')

same_words() {
  if ! words_are "$@"; then
    {
      printf 'not the command that is expected: %s\n  expected:' "$1"
      shift
      printf ' [%s]' "$@"
      echo
    } | tr '\001' '~' >&2
    return 1
  fi
  # The same comparison must refuse the line with another folder, a word more,
  # a second command and a second line.
  given=$1
  shift
  for wrong in "${given%%"$guarded"*}/elsewhere${given#*"$guarded"}" "$given more" "$given; more" "$given
more"; do
    if words_are "$wrong" "$@"; then
      echo "the comparison does not notice a wrong command: $wrong" >&2
      return 1
    fi
  done
}

words_are() { LC_ALL=C awk "$compare_words" "$@" </dev/null; }

# Takes the first argument apart as sh does and compares it with the others.
# What sh would do anything else with than pass it on as a word ends it with 1:
# a variable but $PATH, a pattern, a second line, |, &, <, >, ( and the like.
# shellcheck disable=SC2016 # awk's own $
compare_words='
function no() { exit 1 }
function add(c) { word = word c; open = 1 }
# A word is compared as text, also one that looks like a number.
function next_is(kind, text) {
  n++
  if (n + 1 >= ARGC) no()
  if (kind != ((ARGV[n + 1] == ";" || ARGV[n + 1] == "&&") ? "operator" : "word")) no()
  if ((text "") != (ARGV[n + 1] "")) no()
}
function endword() { if (open) next_is("word", word); word = ""; open = 0 }
BEGIN {
  PATH_HERE = "\001"
  line = ARGV[1]
  if (ARGC < 3 || line ~ /[\001\n\r]/) no()
  for (i = 1; i <= length(line); i++) {
    c = substr(line, i, 1)
    if (c == " " || c == "\t") endword()
    else if (c == "\047") {
      end = index(substr(line, i + 1), "\047")
      if (!end) no()
      add(substr(line, i + 1, end - 1))
      i += end
    } else if (c == "\"") {
      add("")
      for (i++; (c = substr(line, i, 1)) != "\""; i++) {
        if (c == "" || c == "`") no()
        if (c == "\\" && index("\\$`\"", substr(line, i + 1, 1))) add(substr(line, ++i, 1))
        else if (c == "$") {
          if (substr(line, i, 6) != "$PATH\"") no()
          add(PATH_HERE)
          i += 4
        } else add(c)
      }
    } else if (c == "\\") { if (i == length(line)) no(); add(substr(line, ++i, 1)) }
    else if (c == ";") { endword(); next_is("operator", ";") }
    else if (substr(line, i, 2) == "&&") { endword(); next_is("operator", "&&"); i++ }
    else if (!open && substr(line, i, 2) == "{}") { add("{}"); i++ }
    else if (index("&|<>()$`*?[]{}#~!", c)) no()
    else add(c)
  }
  endword()
  exit n + 2 != ARGC
}
'
