#!/bin/sh
# Run as DSM administrator after Package Center has registered PlayArr.
set -eu
PATH=/usr/syno/sbin:/usr/syno/bin:/usr/sbin:/usr/bin:/sbin:/bin
export PATH
fail(){ echo "$*" >&2; exit 1; }
[ "$(id -u)" = 0 ] || fail "Run as root."
share=/volume1/download-playarr
[ -d "$share" ] && [ ! -L "$share" ] || fail "Expected a real directory at $share."
[ "$(readlink -f /var/packages/PlayArr/shares/download-playarr)" = "$share" ] || fail "DSM has not linked the expected PlayArr share."
account=$(stat -c %U /var/packages/PlayArr/target/bin/playarr)
case "$account" in PlayArr|sc-playarr) ;; *) fail "Cannot identify PlayArr service account.";; esac
id "$account"
gid=$(awk -F: '$1=="download"{print $3}' /etc/group)
case "$gid" in ''|*[!0-9]*|0) fail "Expected an existing local download group.";; esac
member(){ id -G "$account" | tr ' ' '\n' | grep -Fxq "$gid"; }
if ! member; then
 synogroup --memberadd download "$account" || fail "DSM rejected additive group membership. No member list was replaced. Grant PlayArr access directly in DSM Shared Folder permissions."
 member || fail "PlayArr membership could not be verified."
fi
if [ "$(stat -c %g "$share")" != "$gid" ]; then
 chgrp -h download "$share"
fi
[ "$(stat -c %g "$share")" = "$gid" ] || fail "Check group ownership in DSM."
id "$account"
echo "Group owner set on $share only. Check download group read/write ACLs in DSM."
echo "Restart PlayArr when idle so the service picks up its groups."
if sudo -u "$account" -- test -w /volume1/media-video-tv && sudo -u "$account" -- test -x /volume1/media-video-tv; then
 echo "TV root passes write and traversal checks."
else
 echo "Check PlayArr read/write permission on media-video-tv in DSM Control Panel."
fi
