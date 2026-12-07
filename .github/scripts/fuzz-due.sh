#!/usr/bin/env bash
# Says whether tonight's scheduled run is due: exits 0 if it is, 1 if
# not, and says why. It is due
#   - when the code changed since the last scheduled run that passed
#     (Go files, go.mod, go.sum, fuzz seeds, the list of targets), or when
#     there is no such run;
#   - on Mondays and Thursdays while the code changed in the last 28
#     days: code that is quiet is still fuzzed, and what the fuzzing found
#     (kept in the Actions cache, which drops an entry not used for 7
#     days) is used at least every 4 days;
#   - on the first of the month otherwise.
# A run that failed does not count, so a failure is fuzzed again each
# night until it is fixed. Needs GH_TOKEN, with actions: read, and the
# whole history.
set -euo pipefail
cd "$(dirname "$0")/../.."
paths=('*.go' go.mod go.sum ':(glob)**/testdata/fuzz/**' .github/fuzz-targets.txt)
say() {
	echo "$1"
	echo "$1" >> "${GITHUB_STEP_SUMMARY:-/dev/null}"
}
last=$(gh run list --workflow nightly.yml --branch main --event schedule --status success \
	--limit 1 --json headSha --jq '.[0].headSha // empty')
if [ -z "$last" ] || ! git cat-file -e "$last^{commit}" 2>/dev/null; then
	say "Due: no earlier scheduled run passed."
	exit 0
fi
if ! git diff --quiet "$last" HEAD -- "${paths[@]}"; then
	say "Due: the code changed since ${last:0:7}, the last scheduled run that passed."
	exit 0
fi
changed=$(git log -1 --format=%ct HEAD -- "${paths[@]}")
days=$(((${changed:-0} > 0 ? $(date +%s) - changed : 1 << 30) / 86400))
weekday=$(date -u +%u)
if [ "$days" -lt 28 ] && { [ "$weekday" = 1 ] || [ "$weekday" = 4 ]; }; then
	say "Due: the twice-weekly run (the code last changed $days days ago)."
	exit 0
fi
if [ "$(date -u +%d)" = 01 ]; then
	say "Due: the monthly run (the code last changed $days days ago)."
	exit 0
fi
say "Not due: the code has not changed since ${last:0:7} (last changed $days days ago)."
exit 1
