# sshd-setup.sh: an sshd of the image's own openssh build (/opt/test/bin/sshd, test tooling, not on PATH) on
# 127.0.0.1:2222, as the runner user, for this member only. Sourced by the ssh members.
d=$PWD
ssh-keygen -q -t ed25519 -N '' -f hostkey
ssh-keygen -q -t ed25519 -N '' -f userkey
cat userkey.pub > authorized_keys
cat > sshd_config <<CFG
Port 2222
ListenAddress 127.0.0.1
HostKey $d/hostkey
AuthorizedKeysFile $d/authorized_keys
PidFile $d/sshd.pid
StrictModes no
PasswordAuthentication no
KbdInteractiveAuthentication no
Subsystem sftp internal-sftp
CFG
startd() { /opt/test/bin/sshd -f "$d/sshd_config" -E "$d/sshd.log"; for i in $(seq 1 100); do [ -s "$d/sshd.pid" ] && break; sleep 0.1; done; }
stopd() { kill "$(cat "$d/sshd.pid")"; for i in $(seq 1 100); do [ -e "$d/sshd.pid" ] || break; sleep 0.1; done; }
o=(-o BatchMode=yes -o IdentitiesOnly=yes -o GlobalKnownHostsFile=/dev/null -o UserKnownHostsFile="$d/kh")
startd
