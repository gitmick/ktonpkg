# normalize-ext-iq.sh <in> <out>: ICON's installation-qualification comparison rule applied to a NONMEM
# .ext file (nonmem@7.5.0 v3, MH 02.12.2026: the TQ tolerance is the vendor's own IQ rule).
#
# The rule is XML_COMPARE's, from the 7.5.0 media: util/xml_compare.f90 (IDIFFERENCE, PREC_TEST,
# PRECISION_SETUP) with the default precision util/xml_compare.xtl. Two values a, b differ when
#   |a-b| > rel*max(|a|,|b|) + abs, and when both are zero-tolerance or integers, when a != b;
# values that are not numbers must be equal as text. Precision (xml_compare.xtl):
#   THETA              GENERAL  0.2 rel + 0.2 abs
#   OMEGA/SIGMA (i,i)  DIAG     0.3 rel
#   OMEGA/SIGMA (i,j)  OFFDIAG  0.5 abs
#   OBJ                FOCE/FO/Laplace (OBJ_F) 5 abs, ITS 5 abs, IMP 10 abs, SAEM 100 abs;
#                      MCMC/NUTS (OBJ_BAYES): |a-b| <= 2.0*sqrt(sd_a^2+sd_b^2), sd from the -1000000001 row
#                      (a missing sd counts as 1.0E+300, as in PREC_TEST; sd <= 0 counts as 1)
#   DIRECT sampling    not compared (METHOD=DIRECT ALL=-1)
# The method of a table comes from its title, as XML_COMPARE takes it from nm:estimation_method.
#
# What is compared, per estimation table: the title, the column names and the FINAL row (ITERATION
# -1000000000). That is where the .ext carries what XML_COMPARE compares in the .xml (final
# estimates and the final objective function); several members have no vendor .xml. An OBJ of
# 1.3E+154 or more is NONMEM's "objective function is infinite" (the square root of the largest
# double); the .xml then has no final objective function, so XML_COMPARE compares none: such an OBJ
# matches only another infinite OBJ.
#
# The script carries the reference .ext final rows of every member (the #R lines at the end, written
# by ktonpkg spectra/nonmem/iq from the vendor's expected .ext by hash). The output is the sorted
# list of the members whose reference the input agrees with under the rule, so a reference maps to
# its own name and a candidate within the vendor's tolerance maps to the same bytes. An input that
# agrees with no reference is written out in full (titles, columns, final rows), never as a name.
# An input without estimation tables (the _sim members) is written as an empty file.
# Line endings are not compared (ICON's .ext files are CRLF). Runs in busybox; no network, no clock.
awk -v self="$0" '
function num(s) { return s ~ /^[-+]?([0-9]+\.?[0-9]*|\.[0-9]+)([EeDd][-+]?[0-9]+)?$/ }
function val(s) { gsub(/[Dd]/, "E", s); return s + 0 }
function ab(x) { return x < 0 ? -x : x }
function differ(a, b, g1, g2,   x, y, m) {
  if (!num(a) || !num(b)) return a != b
  x = val(a); y = val(b)
  if ((index(a, ".") + index(b, ".") == 0 || (g1 == 0 && g2 == 0)) && x != y) return 1
  m = ab(x) > ab(y) ? ab(x) : ab(y)
  return ab(x - y) > g1 * m + g2
}
function method(t) {
  if (t ~ /Iterative Two Stage/) return "ITS"
  if (t ~ /Importance Sampling/) return "IMP"
  if (t ~ /MCMC|NUTS/) return "BAYES"
  if (t ~ /Stochastic Approximation/) return "SAEM"
  if (t ~ /Direct Sampling/) return "DIRECT"
  return "FOCE"
}
# objinf: NONMEM writes sqrt(huge) for an infinite objective function
function objinf(s) { return num(s) && val(s) >= 1.3e154 }
function sdof(s) { return num(s) ? val(s) : 1.0e300 }
# agree(r): input tables (I) against reference r (R); 1 when every compared value is within precision
function agree(r,   t, i, n, c, g1, g2, m, a, b, ci, cr, sa, sb, sd) {
  if (nt[r] != nt["@in"]) return 0
  for (t = 1; t <= nt[r]; t++) {
    if (title[r, t] != title["@in", t] || cols[r, t] != cols["@in", t]) return 0
    if ((fin[r, t] == "") != (fin["@in", t] == "")) return 0
    if (fin[r, t] == "") continue
    n = split(cols[r, t], c, " ")
    if (split(fin[r, t], cr, " ") != n || split(fin["@in", t], ci, " ") != n) return 0
    m = method(title[r, t])
    if (m == "DIRECT") continue
    split(sdr[r, t], sb, " "); split(sdr["@in", t], sa, " ")
    for (i = 1; i <= n; i++) {
      a = ci[i]; b = cr[i]
      if (c[i] == "OBJ") {
        if (objinf(a) || objinf(b)) { if (!(objinf(a) && objinf(b))) return 0; continue }
        if (m == "BAYES") {
          if (!num(a) || !num(b)) { if (a != b) return 0; continue }
          if (sdof(sa[i]) >= 1.0e150 || sdof(sb[i]) >= 1.0e150) continue
          sd = sqrt(sdof(sa[i]) ^ 2 + sdof(sb[i]) ^ 2); if (sd <= 0) sd = 1
          if (ab(val(a) - val(b)) > 2.0 * sd) return 0
          continue
        }
        g1 = 0; g2 = (m == "IMP") ? 10 : (m == "SAEM") ? 100 : 5
      } else if (c[i] ~ /^(OMEGA|SIGMA)\(/) {
        split(c[i], ij, /[(,)]/)
        if (ij[2] == ij[3]) { g1 = 0.3; g2 = 0 } else { g1 = 0; g2 = 0.5 }
      } else { g1 = 0.2; g2 = 0.2 }
      if (differ(a, b, g1, g2)) return 0
    }
  }
  return 1
}
function join(f, from,   s, i) { s = ""; for (i = from; i <= NF; i++) s = s (s == "" ? "" : " ") $i; return s }
function take(k,   t) {
  if ($0 ~ /^TABLE NO\./) { t = $0; sub(/^TABLE NO\. *[0-9]+: */, "", t); sub(/ +$/, "", t); nt[k]++; title[k, nt[k]] = t; return }
  if (nt[k] == 0) return
  if ($1 == "ITERATION") cols[k, nt[k]] = join(0, 2)
  else if ($1 == "-1000000000") fin[k, nt[k]] = join(0, 2)
  else if ($1 == "-1000000001") sdr[k, nt[k]] = join(0, 2)
}
BEGIN {
  while ((getline line < self) > 0) {
    if (substr(line, 1, 3) != "#R ") continue
    line = substr(line, 4); r = substr(line, 1, index(line, " ") - 1); $0 = substr(line, index(line, " ") + 1)
    if (!(r in seen)) { seen[r] = 1; refs[++nr] = r }
    take(r)
  }
}
{ sub(/\r$/, ""); take("@in") }
END {
  if (nt["@in"] == 0) exit
  s = ""; for (k = 1; k <= nr; k++) if (agree(refs[k])) s = s " " refs[k]
  if (s != "") { print "agrees under ICON xml_compare rule with:" s; exit }
  print "agrees with no reference; the input:"
  for (t = 1; t <= nt["@in"]; t++) {
    print "TABLE " t ": " title["@in", t]; print "COLUMNS " cols["@in", t]
    if (fin["@in", t] != "") print "FINAL " fin["@in", t]
    if (sdr["@in", t] != "") print "SD " sdr["@in", t]
  }
}
' "$1" > "$2"
exit
# references (#R <member> <line of its .ext>; title, ITERATION, -1000000000 and -1000000001 lines only)
