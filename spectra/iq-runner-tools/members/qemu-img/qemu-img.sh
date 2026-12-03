# qemu-img: a 64 MiB qcow2 has virtual size 67108864; a text file is not qcow2 (1)
qemu-img create -q -f qcow2 d.qcow2 64M
printf 'not an image\n' > n.img
{ qemu-img info --output=json d.qcow2 | python3 -c 'import json, sys; d = json.load(sys.stdin); print(d["format"], d["virtual-size"])'
  qemu-img info -f qcow2 n.img > /dev/null 2>&1; echo "rc=$?"; } > "$1"
