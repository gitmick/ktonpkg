# mktemp stat mv rm find mkdir env (chmod is no longer a runner command at 1ac2d4d: the mode is set with python3); the user is the image's runner (uid 1002, runtime contract), read through
# the image's /etc/passwd (id is no longer a runner command at qm-packages 48242d8)
{ python3 -c 'import os, pwd; print(os.getuid(), os.getgid(), pwd.getpwuid(os.getuid()).pw_name)'
  d=$(mktemp -d); stat -c '%a %F' "$d"
  printf 'hello\n' > f; python3 -c 'import os; os.chmod("f", 0o640)'; stat -c '%a %s %F' f
  mv f g; stat -c '%n' g
  rm g; stat g 2> /dev/null; echo "stat rc=$?"
  printf '' > 1.txt; printf '' > 2.txt; printf '' > 3.log; find . -maxdepth 1 -name '*.txt' | sort
  mkdir -p a/b; stat -c '%F' a/b; mkdir a 2> /dev/null; echo "rc=$?"
  env X=1 bash -c 'echo "env X=$X"'; } > "$1"
