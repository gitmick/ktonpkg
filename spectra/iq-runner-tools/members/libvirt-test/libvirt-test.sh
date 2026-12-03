# virsh and virt-install against libvirt's built-in test driver (test:///default: one running domain "test"),
# no daemon; qemu-img makes the disk. virsh: 1 on failure; virt-install: argparse usage error 2.
export HOME=$PWD
qemu-img create -q -f qcow2 d.qcow2 64M
printf '<domain>' > bad.xml
{ virsh -q -c test:///default list --all --name | grep -v '^$'
  virsh -q -c test:///default domstate test | grep -v '^$'
  virsh -q -c test:///default define bad.xml > /dev/null 2>&1; echo "rc=$?"
  virt-install --connect test:///default --dry-run --name m1 --memory 64 --vcpus 1 --import \
    --disk "path=$PWD/d.qcow2,format=qcow2" --osinfo generic --graphics none --noautoconsole > /dev/null 2>&1; echo "rc=$?"
  virt-install --no-such-option > /dev/null 2>&1; echo "rc=$?"; } > "$1"
