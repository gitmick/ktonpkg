# cloud-localds: the NoCloud seed is an ISO 9660 image with volume id "cidata" (primary volume descriptor at
# byte 32768, volume identifier at offset 40, 32 bytes), holding the user-data bytes; a missing input fails
printf '#cloud-config\nhostname: shell-member\n' > user-data; printf 'instance-id: shell-member\n' > meta-data
{ cloud-localds seed.iso user-data meta-data > /dev/null 2>&1; echo "rc=$?"
  python3 -c 'import sys; b = open(sys.argv[1], "rb").read(); print(b[32808:32840].decode().strip()); print(b.count(open(sys.argv[2], "rb").read()))' seed.iso user-data
  cloud-localds seed2.iso no-such-file meta-data > /dev/null 2>&1; echo "rc=$?"; } > "$1"
