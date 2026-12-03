# TZ=UTC and tzdata (Europe/Vienna is CEST, UTC+2, on 30.06.2026); C.UTF-8: U+00E9 is one character; date: 1 on failure
{ date -u -d @0 '+%Y-%m-%d %H:%M:%S %Z'
  date -d @0 '+%Z'
  TZ=Europe/Vienna date -d @1782777600 '+%Y-%m-%d %H:%M %Z'
  date -d 'not a date' 2> /dev/null; echo "rc=$?"
  printf '\303\251' | wc -m; } > "$1"
