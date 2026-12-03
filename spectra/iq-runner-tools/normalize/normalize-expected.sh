# normalize-expected.sh <in> <out>: the spectrum normaliser of com.scinteco/iq-runner-tools (qm-oversight V1, B6).
# A member writes its raw output (digests, decoded bytes, exit statuses, listings); what it must write is fixed
# beforehand from outside the image (NIST and RFC vectors, the git object format, documented exit statuses,
# qualification's control cases) as members/<m>/expected.out. This script carries the sha256 of every expected
# output (the #E lines at the end, written by the package generator) and maps an output that is byte-equal
# to one of them to "expected output of: <members>", so a reference run and a candidate run agree exactly when
# both wrote the expected bytes. Anything else is written out in full after "unexpected output:", never as a
# name. Nothing is removed or rewritten: the members write no timestamps or temporary paths.
# Runs in the pinned busybox (sh, sha256sum, sed, sort, tr); no network, no clock.
h=$(sha256sum "$1" | cut -d' ' -f1)
m=$(sed -n "s/^#E $h //p" "$0" | sort | tr '\n' ' ')
if [ -n "$m" ]; then echo "expected output of: ${m% }" > "$2"; else { echo "unexpected output:"; cat "$1"; } > "$2"; fi
exit
# expected outputs (#E <sha256> <member>)
