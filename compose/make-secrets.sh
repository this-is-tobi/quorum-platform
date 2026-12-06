#!/bin/sh
# Makes the three database passwords the Compose file mounts, in the directory it is given (compose/secrets
# by default): the superuser's, the owner's and the app's. Each is written once, from the system's random
# source, and never again, because a new password beside an old volume is a database that refuses the
# platform: to start over, remove the volume and the directory together (docs/10-getting-started).
#
# No password is ever printed. What is the owner's alone is the directory (mode 700), and the files in it are
# readable (mode 644), because a container's user is not yours: a Compose secret is your file mounted as it
# is, and on Linux a file of mode 600 that you own cannot be read by the user 70 or 65532 the containers run
# as. The directory keeps everyone else on this machine out, so a directory that is open to its group or to
# others is refused, and its mode is never changed here: it is not a directory this script made safe. A file
# kept that others cannot read is kept as it is, with a warning, since Docker Desktop reads it all the same.
set -eu
umask 077

dir=${1:-compose/secrets}

if [ -e "$dir" ]; then
  # Any bit of the group's or the others' set, read, write or search.
  open=$(find -H "$dir" -prune \( -perm -g=r -o -perm -g=w -o -perm -g=x -o -perm -o=r -o -perm -o=w -o -perm -o=x \))
  if [ -n "$open" ]; then
    echo "make-secrets: $dir is open to its group or to others, and the passwords in it are readable: run chmod 700 $dir, then make it again" >&2
    exit 1
  fi
else
  mkdir -p "$dir"
  chmod 700 "$dir"
fi

# A file kept, whose mode is left as it is: one that others cannot read is closed to the containers on Linux.
keep() {
  if [ -z "$(find -H "$1" -prune -perm -o=r)" ]; then
    mode=$(stat -L -c %a "$1" 2>/dev/null || stat -L -f %Lp "$1")
    echo "make-secrets: $1 is kept, with mode $mode, which others cannot read: on Linux the containers, whose users are not yours, cannot read it either (Docker Desktop can); run chmod 644 $1" >&2
  fi
}

# 32 bytes as 64 hexadecimal characters: no character a connection string, a shell or a SQL literal trips on.
write_once() {
  target=$dir/$1
  if [ -e "$target" ]; then
    keep "$target"
    return 0
  fi
  tmp=$(mktemp "$dir/.$1.XXXXXX")
  head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n' >"$tmp"
  if [ "$(wc -c <"$tmp" | tr -d ' ')" -ne 64 ]; then
    rm -f "$tmp"
    echo "make-secrets: could not read 32 bytes from /dev/urandom" >&2
    exit 1
  fi
  # Readable by the containers' users: the directory is what is closed, as the header says.
  chmod 644 "$tmp"
  # A link fails when the file appeared meanwhile, which keeps the first one written; with no file there after
  # it, the password could not be written at all.
  if ! failure=$(ln "$tmp" "$target" 2>&1) && [ ! -e "$target" ]; then
    rm -f "$tmp"
    echo "make-secrets: could not write $target: $failure" >&2
    exit 1
  fi
  rm -f "$tmp"
}

write_once superuser_password
write_once owner_password
write_once app_password
