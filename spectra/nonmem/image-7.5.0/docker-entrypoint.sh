#!/bin/sh
# As in scinteco/improve-docker-tool:nonmem751: improve passes the licence text in $nonmem_lic and the
# entrypoint writes it to /opt/nm/license/nonmem.lic; other runs mount it there read-only. Unlike the
# nonmem751 entrypoint, the licence is not also logged to /tmp/nminfo.txt.
[ -n "${nonmem_lic:-}" ] && printf '%s\n' "$nonmem_lic" > /opt/nm/license/nonmem.lic
exec /opt/nm/run/nmfe "$@"
