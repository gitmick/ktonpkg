# bash /dev/tcp (probe.sh, IQS-0020): to a loopback listener of this member it connects and reads; once the
# listener is gone the same port is closed: the connect fails (status 1) within timeout 5
python3 -c '
import socket
s = socket.socket(); s.bind(("127.0.0.1", 0)); s.listen(1)
open("port.tmp", "w").write(str(s.getsockname()[1])); __import__("os").rename("port.tmp", "port")
c, _ = s.accept(); c.sendall(b"hello\n"); c.close(); s.close()' &
for i in $(seq 1 100); do [ -s port ] && break; sleep 0.1; done
p=$(cat port)
{ timeout 5 bash -c "exec 3<>/dev/tcp/127.0.0.1/$p; head -n 1 <&3"; echo "rc=$?"
  wait
  timeout 5 bash -c "exec 3<>/dev/tcp/127.0.0.1/$p" 2> /dev/null; echo "rc=$?"; } > "$1"
