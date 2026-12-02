# P6: the normaliser as a member. normalize-expected.sh maps the expected output of sha256-nist to that member's
# name; the same bytes with one digit changed are not mapped but written out in full.
printf '%s  -\n' ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad \
  e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 \
  248d6a61d20638b8e5c026930c3e6039a33ce45964ff2167f6ecedd419db06c1 > a
sed 's/^ba78/ba79/' a > b
{ bash normalize-expected.sh a na; cat na; bash normalize-expected.sh b nb; cat nb; } > "$1"
