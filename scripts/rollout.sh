#!/bin/sh
# SPDX-License-Identifier: LicenseRef-MITNC-1.0
# Use administrator-configured SSH aliases and pre-verified host keys.
set -eu
prefix=rcfrp-
if [ "${1:-}" = "--organization" ]; then
 prefix=rcfrp-org-
 shift
fi
if [ "$#" -lt 3 ]; then
 echo "Usage: sh rollout.sh [--organization] vMAJOR.MINOR.PATCH CONTROL_PORT node1 node2 ..." >&2
 exit 2
fi
tag=$1
port=$2
shift 2
printf '%s\n' "$tag" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$' || exit 2
case "$tag" in *[!v0-9.]*) exit 2;; esac
case "$port" in ''|*[!0-9]*) exit 2;; esac
test "$port" -ge 1024 && test "$port" -le 65535 || exit 2
for host in "$@"; do
 case "$host" in ''|-*|*[!a-zA-Z0-9_.@-]*) echo "Use an SSH alias" >&2; exit 2;; esac
done
exe="/opt/$prefix$port/rcfrps"
for phase in check install; do
 for host in "$@"; do
  echo "$phase $tag on $host"
  if [ "$phase" = check ]; then
   ssh -o BatchMode=yes -o StrictHostKeyChecking=yes "$host" sudo -n "$exe" update --require "$tag"
  else
   ssh -o BatchMode=yes -o StrictHostKeyChecking=yes "$host" sudo -n "$exe" update --require "$tag" --apply
  fi
 done
done
echo "All requested relays confirmed $tag."
