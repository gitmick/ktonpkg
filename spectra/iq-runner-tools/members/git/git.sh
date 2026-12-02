# git object ids are defined by the object format (sha1 over "<type> <len>\0<body>"): blob of "hello\n",
# its tree, and the commit with the fixed author/committer below; archive and bundle carry that commit.
export HOME=$PWD GIT_CONFIG_NOSYSTEM=1 GIT_AUTHOR_NAME='A U Thor' GIT_AUTHOR_EMAIL=author@example.test \
  GIT_AUTHOR_DATE='1782777600 +0000' GIT_COMMITTER_NAME='A U Thor' GIT_COMMITTER_EMAIL=author@example.test \
  GIT_COMMITTER_DATE='1782777600 +0000'
git init -q -b main repo; printf 'hello\n' > repo/hello.txt
git -C repo add hello.txt; git -C repo commit -q -m 'shell@1 member commit'
{ git -C repo rev-parse HEAD:hello.txt
  git -C repo rev-parse 'HEAD^{tree}'
  git -C repo rev-parse HEAD
  git -C repo archive --format=tar HEAD | git get-tar-commit-id
  git -C repo bundle create ../b.bundle HEAD main 2> /dev/null; git clone -q b.bundle clone 2> /dev/null; git -C clone rev-parse HEAD
  git -C clone cat-file -p HEAD:hello.txt
  git -C clone rev-parse -q --verify '0000000000000000000000000000000000000001^{commit}'; echo "rc=$?"; } > "$1"
