# jq (IQS-0018/0020 parse Keycloak JSON with it): fixed filters on fixed JSON, values per the jq manual; exit
# statuses per the manual: -e gives 1 when the last output is false or null, a program compile error gives 3,
# a usage problem gives 2. (The status for an input that is no JSON is not in the manual: jq 1.8.1 gives 5, 1.7 gave
# 2; it is not checked, see CORRECTIONS.md.)
{ printf '{"a":{"b":[1,2]}}' | jq -c '.a.b | map(. * 2)'
  printf '{"name":"x y"}' | jq -r .name
  jq -n '[range(3)] | add'
  printf '{"k":[{"id":"a"},{"id":"b"}]}' | jq -r '.k[] | select(.id == "b") | .id'
  printf '{"x":false}' | jq -e .x; echo "rc=$?"
  jq -n '.[' 2> /dev/null; echo "rc=$?"
  jq --no-such-option . 2> /dev/null < /dev/null; echo "rc=$?"; } > "$1"
