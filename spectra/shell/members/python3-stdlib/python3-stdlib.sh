# the modules the steps import: json re sys os hashlib secrets; an uncaught exception exits 1
printf '{"b": [1, 2.5, "x"], "a": {"c": null, "d": true}}' > data.json
printf '{"a": ' > bad.json
{ python3 -c 'import json, sys; print(json.dumps(json.load(open(sys.argv[1])), sort_keys=True, separators=(",", ":")))' data.json
  python3 -c 'import hashlib; print(hashlib.sha256(b"abc").hexdigest())'
  python3 -c 'import re; print(re.sub(r"(\d+)", r"<\1>", "a1b22"))'
  python3 -c 'import secrets; print(len(secrets.token_hex(16)))'
  python3 -c 'import os, sys; print(os.path.basename(sys.argv[1]))' /x/y.json
  python3 -c 'import json, sys; json.load(open(sys.argv[1]))' bad.json 2> /dev/null; echo "rc=$?"; } > "$1"
