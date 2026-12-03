# gawk sed grep: fixed programs on fixed input; grep: 1 = no match, 2 = error (POSIX); GNU sed: 1 = invalid command
{ printf 'a b c\nd b f\n' | awk -v col=2 '{ print $col, index($0, "b") }'
  printf 'banana\n' | sed 's/a/X/g'
  printf 'one\ntwo\nthree\n' | grep -n t
  printf 'one\ntwo\n' | grep -c x; echo "rc=$?"
  grep x no-such-file 2> /dev/null; echo "rc=$?"
  printf 'a\n' | sed k 2> /dev/null; echo "rc=$?"; } > "$1"
