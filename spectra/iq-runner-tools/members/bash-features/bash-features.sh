# bash >= 5: mapfile, printf %q, the version; what the steps rely on
{ mapfile -t a < <(printf 'x\ny z\n'); echo "${#a[@]} ${a[1]}"
  printf '%q\n' "a b'c"
  echo "${BASH_VERSINFO[0]}"; } > "$1"
