# negative: a file that is not the NIST "abc" message fails sha256sum -c against the "abc" digest (exit 1)
printf 'abd' > f
printf 'ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad  f\n' > sums
{ sha256sum -c sums 2>/dev/null; echo "rc=$?"; } > "$1"
