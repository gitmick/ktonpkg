# GNU timeout: 124 when the time limit is hit, otherwise the command's own status
{ timeout 1 sleep 5; echo "rc=$?"; timeout 5 sleep 0; echo "rc=$?"; timeout 5 bash -c 'exit 3'; echo "rc=$?"; } > "$1"
