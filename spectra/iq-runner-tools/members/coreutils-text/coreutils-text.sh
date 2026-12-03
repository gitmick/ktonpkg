# fixed input, fixed program: sort seq cut tr head tail wc comm basename dirname tee cat
{ printf 'b\na\nc\n' | sort
  seq 1 3
  echo 'a:b:c' | cut -d: -f2
  echo abc | tr a-z A-Z
  printf '1\n2\n3\n' | head -n 1
  printf '1\n2\n3\n' | tail -n 1
  printf '1\n2\n3\n' | wc -l
  printf 'a\nb\nc\n' > x; printf 'b\nc\nd\n' > y; comm -12 x y
  basename /x/y/z.sh .sh
  dirname /x/y/z.sh
  printf 'tee\n' | tee t > /dev/null; cat t; } > "$1"
