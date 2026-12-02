# mktemp stat chmod mv rm find mkdir; the user is the image's runner (uid 1002, runtime contract), read through
# the image's /etc/passwd (id is no longer a runner command at qm-packages 48242d8)
{ python3 -c 'import os, pwd; print(os.getuid(), os.getgid(), pwd.getpwuid(os.getuid()).pw_name)'
  d=$(mktemp -d); stat -c '%a %F' "$d"
  printf 'hello\n' > f; chmod 640 f; stat -c '%a %s %F' f
  mv f g; stat -c '%n' g
  rm g; stat g 2> /dev/null; echo "stat rc=$?"
  printf '' > 1.txt; printf '' > 2.txt; printf '' > 3.log; find . -maxdepth 1 -name '*.txt' | sort
  mkdir -p a/b; stat -c '%F' a/b; mkdir a 2> /dev/null; echo "rc=$?"; } > "$1"
