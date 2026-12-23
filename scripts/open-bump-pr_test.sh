#!/usr/bin/env bash
# Tests scripts/open-bump-pr.sh against a local bare repository as origin and a fake
# `gh` that logs its arguments. Usage: scripts/open-bump-pr_test.sh   (needs git)
set -euo pipefail

script=$(cd "$(dirname "$0")" && pwd)/open-bump-pr.sh
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
failed=0
fail() { echo "FAIL: $*" >&2; failed=1; }

# Fake gh: logs each call; `gh pr list` prints $tmp/open-pr (the open PR number, if any).
mkdir "$tmp/bin"
cat >"$tmp/bin/gh" <<EOF
#!/usr/bin/env bash
echo "\$*" >>"$tmp/gh.log"
if [ "\$1 \$2" = "pr list" ]; then cat "$tmp/open-pr" 2>/dev/null || true; fi
EOF
chmod +x "$tmp/bin/gh"
export PATH="$tmp/bin:$PATH"
export GIT_AUTHOR_NAME=test GIT_AUTHOR_EMAIL=test@example.com GIT_COMMITTER_NAME=test GIT_COMMITTER_EMAIL=test@example.com

git init -q --bare -b main "$tmp/origin.git"
git clone -q "$tmp/origin.git" "$tmp/work" 2>/dev/null
cd "$tmp/work"
mkdir -p schemas/gen
printf 'hashicorp/azurerm 5.16.0\nhashicorp/kubernetes 3.6.0\n' >schemas/gen/versions.txt
printf 'azurerm_a\n' >schemas/azurerm_tags.txt
git add -A && git commit -q -m init && git push -q origin main
echo "report body" >"$tmp/report.md"

reset() { git checkout -q main && git reset -q --hard origin/main && : >"$tmp/gh.log"; }
remote_branch() { git ls-remote origin refs/heads/bot/bump-providers | cut -f1; }

# 1. Nothing changed: no push, no gh call.
reset
"$script" "$tmp/report.md" >/dev/null
[ -z "$(remote_branch)" ] || fail "nothing changed: branch was pushed"
[ ! -s "$tmp/gh.log" ] || fail "nothing changed: gh was called: $(cat "$tmp/gh.log")"

# 2. A bump without an open PR: push the branch, create the PR, turn on auto-merge, dispatch CI on it.
reset
printf 'hashicorp/azurerm 5.17.0\nhashicorp/kubernetes 3.6.0\n' >schemas/gen/versions.txt
printf 'azurerm_a\nazurerm_b\n' >schemas/azurerm_tags.txt
"$script" "$tmp/report.md" >/dev/null
pushed=$(remote_branch)
[ -n "$pushed" ] || fail "bump: branch not pushed"
[ "$(git show "$pushed:schemas/azurerm_tags.txt" 2>/dev/null)" = "$(printf 'azurerm_a\nazurerm_b')" ] || fail "bump: pushed commit lacks the regenerated list"
[ "$(git log -1 --format=%s "$pushed")" = "Bump hashicorp/azurerm to 5.17.0" ] || fail "bump: commit subject is '$(git log -1 --format=%s "$pushed")'"
grep -qx -- "pr create --base main --head bot/bump-providers --title Bump hashicorp/azurerm to 5.17.0 --body-file $tmp/report.md" "$tmp/gh.log" || fail "bump: PR not created: $(cat "$tmp/gh.log")"
grep -qx -- "pr merge bot/bump-providers --auto --merge" "$tmp/gh.log" || fail "bump: auto-merge not enabled: $(cat "$tmp/gh.log")"
grep -qx -- "workflow run build.yml --ref bot/bump-providers" "$tmp/gh.log" || fail "bump: CI not dispatched: $(cat "$tmp/gh.log")"

# 3. The same bump again while its PR is open: nothing to do.
reset
echo 7 >"$tmp/open-pr"
printf 'hashicorp/azurerm 5.17.0\nhashicorp/kubernetes 3.6.0\n' >schemas/gen/versions.txt
printf 'azurerm_a\nazurerm_b\n' >schemas/azurerm_tags.txt
"$script" "$tmp/report.md" >/dev/null
[ "$(remote_branch)" = "$pushed" ] || fail "same bump: branch was pushed again"
! grep -q -e "^pr create" -e "^pr edit" -e "^pr merge" -e "^workflow run" "$tmp/gh.log" || fail "same bump: gh changed something: $(cat "$tmp/gh.log")"

# 4. A newer bump while the PR is open: force-push, update that PR, turn on auto-merge, dispatch CI.
reset
printf 'hashicorp/azurerm 5.18.0\nhashicorp/kubernetes 3.7.0\n' >schemas/gen/versions.txt
"$script" "$tmp/report.md" >/dev/null
[ "$(remote_branch)" != "$pushed" ] || fail "newer bump: branch not updated"
grep -qx -- "pr edit 7 --title Bump hashicorp/azurerm to 5.18.0, hashicorp/kubernetes to 3.7.0 --body-file $tmp/report.md" "$tmp/gh.log" || fail "newer bump: PR not updated: $(cat "$tmp/gh.log")"
! grep -q "^pr create" "$tmp/gh.log" || fail "newer bump: a second PR was created"
grep -qx -- "pr merge bot/bump-providers --auto --merge" "$tmp/gh.log" || fail "newer bump: auto-merge not enabled"
grep -qx -- "workflow run build.yml --ref bot/bump-providers" "$tmp/gh.log" || fail "newer bump: CI not dispatched"

[ "$failed" = 0 ] && echo "ok"
exit "$failed"
