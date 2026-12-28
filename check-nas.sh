#!/bin/sh
set -eu
cd "$(dirname "$0")"
. ./target.env
root=${DSM_TEST_ROOT:-}
version="$root/etc.defaults/VERSION"
model="$root/proc/sys/kernel/syno_hw_version"
if [ ! -r "$version" ] || [ ! -r "$model" ]; then
  echo "DSM system information unavailable. Run this on the NAS." >&2
  exit 2
fi
field() {
  awk -F= -v key="$1" '$1 == key {gsub(/"/,"",$2); print $2; exit}' "$version"
}
actual=$(cat "$model")
cpu=$(uname -m)
release="$(field productversion)-$(field buildnumber) Update $(field smallfixnumber)"
echo "$actual ($cpu), DSM $release"
if [ "$actual" != "$NAS_MODEL" ] || [ "$cpu" != x86_64 ]; then
  echo "Hardware differs from the selected build target." >&2
  exit 1
fi
echo "Docker $DOCKER_PLATFORM, native package $SPK_ARCH"
if [ "$release" != "$DSM_VERSION-$DSM_BUILD Update $DSM_UPDATE" ]; then
  echo "DSM differs from the selected test version." >&2
  exit 1
fi
if [ -z "${DSM_TEST_ROOT:-}" ]; then
  version=$(getconf GNU_LIBC_VERSION 2>/dev/null || true)
  echo "Native tools require glibc 2.28 or later. Found ${version:-unknown}."
  echo "$version" | awk '$1=="glibc"{split($2,v,"."); ok=v[1]>2 || (v[1]==2 && v[2]>=28)} END{exit !ok}' || exit 1
fi
