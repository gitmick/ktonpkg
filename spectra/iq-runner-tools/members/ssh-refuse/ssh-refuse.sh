# ssh refuses (255): a key the server does not know; an unknown host key under StrictHostKeyChecking=yes; a changed
# host key with the old known_hosts, even with accept-new. scp to a read-only directory fails (1).
. ./sshd-setup.sh
ssh-keygen -q -t ed25519 -N '' -f otherkey
printf 'scp payload\n' > payload; d2=$(mktemp -d -p "$d"); python3 -c 'import os, sys; os.chmod(sys.argv[1], 0o555)' "$d2"
{ ssh "${o[@]}" -o StrictHostKeyChecking=accept-new -i otherkey -p 2222 runner@127.0.0.1 echo wrong-key 2> /dev/null; echo "rc=$?"
  ssh -o UserKnownHostsFile="$d/kh-empty" "${o[@]}" -o StrictHostKeyChecking=yes -i userkey -p 2222 runner@127.0.0.1 echo unknown-host 2> /dev/null; echo "rc=$?"
  scp -q "${o[@]}" -o StrictHostKeyChecking=accept-new -i userkey -P 2222 payload "runner@127.0.0.1:$d2/x" 2> /dev/null; echo "rc=$?"
  stopd; rm hostkey hostkey.pub; ssh-keygen -q -t ed25519 -N '' -f hostkey; startd
  ssh "${o[@]}" -o StrictHostKeyChecking=accept-new -i userkey -p 2222 runner@127.0.0.1 echo changed-host 2> /dev/null; echo "rc=$?"; } > "$1"
stopd
