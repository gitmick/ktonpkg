# id mktemp stat chmod mv rm find cmp; the user is the image's runner (uid 1002, runtime contract)
{ id -u; id -g; id -un
  d=$(mktemp -d); stat -c '%a %F' "$d"
  printf 'hello\n' > f; chmod 640 f; stat -c '%a %s %F' f
  mv f g; stat -c '%n' g
  rm g; stat g 2> /dev/null; echo "stat rc=$?"
  printf '' > 1.txt; printf '' > 2.txt; printf '' > 3.log; find . -maxdepth 1 -name '*.txt' | sort
  printf 'abcd' > p; printf 'abXd' > q; cmp p q; echo "rc=$?"; cmp p p; echo "rc=$?"; } > "$1"
