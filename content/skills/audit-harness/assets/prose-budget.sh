# Fail when an agent guidance file outgrows its byte budget. Paste into a CI step that runs from the
# repository root. The budget file (PROSE_BUDGET, default prose-budget.txt) holds one "<path> <max bytes>"
# line per file; blank lines and lines starting with # are skipped.
budget="${PROSE_BUDGET:-prose-budget.txt}"
if [ ! -f "$budget" ]; then
  echo "prose budget: $budget not found; create it with one '<path> <max bytes>' line per guidance file" >&2
  exit 1
fi
status=0
checked=0
n=0
while IFS= read -r line || [ -n "$line" ]; do
  n=$((n + 1))
  case "$line" in '' | '#'*) continue ;; esac
  file="${line%% *}"
  max="${line#* }"
  case "$max" in '' | *[!0-9]* | ????????????????*)
    echo "prose budget: $budget:$n is not '<path> <max bytes>'" >&2
    status=1
    continue
    ;;
  esac
  if [ ! -f "$file" ]; then
    echo "prose budget: $file is listed in $budget but missing; restore it, or remove its line in the same pull request" >&2
    status=1
    continue
  fi
  size=$(wc -c < "$file" | tr -d ' ')
  checked=$((checked + 1))
  if [ "$size" -gt "$max" ]; then
    echo "prose budget: $file is $size bytes, over its budget of $max; cut it, or raise its line in $budget in the same pull request with the reason" >&2
    status=1
  fi
done < "$budget"
[ "$status" -eq 0 ] && echo "prose budget: $checked files within budget"
exit "$status"
