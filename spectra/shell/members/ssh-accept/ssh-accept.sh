# ssh and scp to the member's sshd: host key learned with accept-new, then known; scp copies byte for byte
. ./sshd-setup.sh
printf 'scp payload\n' > payload
{ ssh "${o[@]}" -o StrictHostKeyChecking=accept-new -i userkey -p 2222 runner@127.0.0.1 echo ssh-ok 2> /dev/null; echo "rc=$?"
  ssh "${o[@]}" -o StrictHostKeyChecking=yes -i userkey -p 2222 runner@127.0.0.1 echo ssh-known 2> /dev/null; echo "rc=$?"
  scp -q "${o[@]}" -o StrictHostKeyChecking=yes -i userkey -P 2222 payload "runner@127.0.0.1:$d/copied" 2> /dev/null; echo "rc=$?"
  sha256sum < copied; } > "$1"
stopd
