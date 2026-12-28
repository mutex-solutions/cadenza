#!/bin/sh
# Installs, updates or removes the Cadenza key helper on a Linux computer. A
# person runs it, in a login no agent runs in:
#
#   sudo sh install.sh [<user>]   install it, or put this version in place of the one there
#   sudo sh install.sh remove     take everything away again
#
# <user> is whose programs may ask for a key: whoever called sudo, if left out.
# The built program lies beside this script, or PROGRAM= says where:
#   go build -o packaging/keyhelper/linux ./cmd/cadenza-keyhelper
# With DESTDIR= the files go under that folder, and nothing else is done.
set -eu
umask 022

N=cadenza-keyhelper
D=${DESTDIR:-}
here=$(cd "$(dirname "$0")" && pwd)
units="$N.service $N.socket $N-recheck.path $N-recheck.service"

# unit says where a unit lies beside this script.
unit() {
	case $1 in
	$N-recheck.*) echo "$here/../recheck/linux/$1" ;;
	*) echo "$here/$1" ;;
	esac
}

fail() {
	echo "install.sh: $*" >&2
	exit 1
}

# system runs what changes more than files.
system() {
	if [ -n "$D" ]; then
		echo "not run: $*"
	else
		"$@"
	fi
}

check_system() {
	[ "$(uname -s)" = Linux ] || fail "this is for Linux, not $(uname -s). Nothing was changed."
	[ -d "$D/run/systemd/system" ] || fail "this computer wasn't started with systemd. Nothing was changed."
	# shellcheck disable=SC1091 # the system's own file
	os=$(. "$D/etc/os-release" 2>/dev/null && echo "${ID:-} ${ID_LIKE:-}") || os=
	case " $os " in
	*" debian "* | *" ubuntu "* | *" arch "*) ;;
	*) fail "it knows Debian, Ubuntu and Arch, and what is made from them, not '${os% }'. Nothing was changed." ;;
	esac
	version=$(systemctl --version | sed -n '1s/^systemd \([0-9]*\).*/\1/p')
	[ "${version:-0}" -ge 249 ] || fail "it needs systemd 249 or later, this is '$version'. Nothing was changed."
}

# to_disk makes the changes outlast a power cut.
to_disk() {
	system sync -f /usr/bin /etc /var/lib
}

# put copies a file beside its place, then moves it there: never half a file.
put() {
	mkdir -p "$D$(dirname "$3")"
	install -m "$1" "$2" "$D$3.new"
	sync "$D$3.new"
	mv -f "$D$3.new" "$D$3"
}

add() {
	check_system
	program=${PROGRAM:-$here/$N}
	[ -f "$program" ] || fail "there is no program at $program. Build it or name it, as this script's first lines say."
	for f in $units $N.sysusers.conf $N.tmpfiles.conf; do
		[ -f "$(unit "$f")" ] || fail "$(unit "$f") is missing. Nothing was changed."
	done
	user=${1:-${SUDO_USER:-}}
	allowed=/etc/$N/allowed-user
	what="installs" account="makes the account" ends=""
	if [ -f "$D$allowed" ]; then
		what="updates" account="keeps the account" ends=" A key in use ends."
		before=$(id -nu "$(cat "$D$allowed")") || fail "the user in $allowed is gone. Nothing was changed."
		[ -z "${1:-}" ] || [ "$1" = "$before" ] || fail "it lets in the programs of $before. Nothing was changed. To change that: sudo $N reset, then sudo $N allow $1"
		user=$before
	fi
	[ "${user:-root}" != root ] || fail "say whose programs may ask: sudo sh install.sh <user>. Nothing was changed."
	id -u "$user" >/dev/null 2>&1 || fail "there is no user $user. Nothing was changed."

	cat <<-END
		This $what the Cadenza key helper from $program:
		  $D/usr/bin/$N
		  $D/usr/lib/systemd/system/$N.service, $N.socket, $N-recheck.path, $N-recheck.service
		  $D/usr/lib/sysusers.d/$N.conf, $D/usr/lib/tmpfiles.d/$N.conf
		It $account $N, which nobody can sign in to, and the folders
		  $D/var/lib/$N, $D/etc/$N, $D/run/$N, $D/etc/systemd/system/$N.socket.d
		Then it starts the helper, for the programs of $user.$ends
		After a restart the first program that asks starts it again.

	END

	put 0755 "$program" "/usr/bin/$N"
	for f in $units; do
		put 0644 "$(unit "$f")" "/usr/lib/systemd/system/$f"
	done
	put 0644 "$here/$N.sysusers.conf" "/usr/lib/sysusers.d/$N.conf"
	put 0644 "$here/$N.tmpfiles.conf" "/usr/lib/tmpfiles.d/$N.conf"
	system systemd-sysusers "$N.conf"
	system systemctl daemon-reload
	system systemd-tmpfiles --create "$N.conf"
	system "/usr/bin/$N" allow "$user" # stops the old one, starts this one
	to_disk
	if [ "$what" = installs ]; then
		echo "Next: $user runs cadenza key pair"
	fi
}

take_away() {
	echo "This removes the Cadenza key helper: its program, units, folders, key and account. A key in use ends."
	# The program stops everything first, and says so if something still runs.
	if [ -x "$D/usr/bin/$N" ]; then
		system "/usr/bin/$N" remove
	else
		for f in $N.socket $N.service $N-recheck.path $N-recheck.service; do
			[ ! -e "$D/usr/lib/systemd/system/$f" ] || system systemctl disable --now "$f"
		done
	fi
	# Whatever an installation that broke off left.
	for f in $units; do
		rm -f "$D/etc/systemd/system/"*".wants/$f"
		rm -f "$D/usr/lib/systemd/system/$f" "$D/usr/lib/systemd/system/$f.new"
	done
	for f in "/usr/bin/$N" "/usr/lib/sysusers.d/$N.conf" "/usr/lib/tmpfiles.d/$N.conf"; do
		rm -f "$D$f" "$D$f.new"
	done
	rm -rf "$D/etc/systemd/system/$N.socket.d" "$D/var/lib/${N:?}" "$D/etc/${N:?}" "$D/run/${N:?}"
	system systemctl daemon-reload
	if [ -n "$D" ] || id -u "$N" >/dev/null 2>&1; then
		system userdel "$N"
	fi
	to_disk
	echo "Everything is gone."
}

[ $# -le 1 ] || fail "usage: sudo sh install.sh [<user>] | remove"
case ${1:-} in
-*) fail "usage: sudo sh install.sh [<user>] | remove" ;;
esac
[ -n "$D" ] || [ "$(id -u)" = 0 ] || fail "run it with sudo. Nothing was changed."
if [ "${1:-}" = remove ]; then
	take_away
else
	add "$@"
fi
