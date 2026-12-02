# hostname is the container's (/etc/hostname); ip: loopback address and route; no route off the host under
# network none (ENETUNREACH)
{ hostname | cmp - /etc/hostname; echo "rc=$?"
  ip -4 -o addr show dev lo | awk '{ print $2, $4 }'
  ip -4 route get 127.0.0.1 | head -n 1 | awk '{ print $1, $2, $3, $4 }'
  ip -4 route get 192.0.2.1 2>&1; echo "rc=$?"; } > "$1"
