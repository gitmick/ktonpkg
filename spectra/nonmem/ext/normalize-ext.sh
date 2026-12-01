# normalize-ext.sh <in> <out>: the comparable part of a NONMEM .ext file.
# For each estimation table: its title (method, goal function, problem/subproblem), the column names
# and the FINAL row (ITERATION -1000000000: THETA, SIGMA, OMEGA, OBJ), every value rounded to 3
# significant digits (provisional tolerance, MH 18.11.: values that work, marked provisional). The
# iteration history, standard errors and the other special rows (-1000000001 ...) are not compared.
# Line endings are not compared: ICON's .ext files have Windows line endings (CRLF), a run on Linux
# writes LF; every line loses a trailing CR first (defect found by qm-oversight d2770efc, 01.12.2026).
# Runs in busybox (pinned by digest); no network, no clock, no host.
awk '
{ sub(/\r$/, "") }
function r(v) { if (v + 0 == 0) return "0"; return sprintf("%.2e", v) }
/^TABLE NO\./ { t = $0; sub(/^TABLE NO\. *[0-9]+: */, "", t); n++; print "TABLE " n ": " t; next }
$1 == "ITERATION" { h = ""; for (i = 2; i <= NF; i++) h = h " " $i; print "COLUMNS" h; next }
$1 == "-1000000000" { o = "FINAL"; for (i = 2; i <= NF; i++) o = o " " r($i); print o }
' "$1" > "$2"
