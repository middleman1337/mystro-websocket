#!/usr/bin/env bash
# Sync this fork with the upstream Mythic C2 profile repository.
#
#   scripts/sync-upstream.sh            # report only
#   scripts/sync-upstream.sh --merge    # fetch + merge upstream/master
#
# The fork keeps upstream history: `upstream/master` is the base branch and the
# hardening commits sit on top of it, so upstream releases are merged, not
# re-applied by hand.
set -euo pipefail

cd "$(dirname "$0")/.."

UPSTREAM_REMOTE="${UPSTREAM_REMOTE:-upstream}"
UPSTREAM_BRANCH="${UPSTREAM_BRANCH:-master}"
MERGE=0
[[ "${1:-}" == "--merge" ]] && MERGE=1

git remote get-url "$UPSTREAM_REMOTE" >/dev/null 2>&1 || {
  echo "missing remote '$UPSTREAM_REMOTE'" >&2
  exit 1
}

echo "==> fetching $UPSTREAM_REMOTE/$UPSTREAM_BRANCH"
git fetch "$UPSTREAM_REMOTE" "$UPSTREAM_BRANCH" --tags

BASE=$(git merge-base HEAD "$UPSTREAM_REMOTE/$UPSTREAM_BRANCH")
echo "==> vendor baseline: $BASE ($(git log -1 --format=%s "$BASE"))"
echo
echo "==> upstream commits touching the profile since the baseline"
git log --oneline "$BASE".."$UPSTREAM_REMOTE/$UPSTREAM_BRANCH" -- C2_Profiles/websocket | head -40
echo
echo "==> upstream diffstat for C2_Profiles/websocket since the baseline"
git diff --stat "$BASE".."$UPSTREAM_REMOTE/$UPSTREAM_BRANCH" -- C2_Profiles/websocket
echo
echo "==> files where our hardening overlaps upstream changes"
git diff --name-only "$BASE".."$UPSTREAM_REMOTE/$UPSTREAM_BRANCH" -- C2_Profiles/websocket \
  | while read -r f; do
      [[ -f "C2_Profiles/mystro-websocket/${f#C2_Profiles/websocket/}" ]] && echo "  $f"
    done

if [[ "$MERGE" -eq 0 ]]; then
  echo
  echo "re-run with --merge to merge $UPSTREAM_REMOTE/$UPSTREAM_BRANCH into $(git rev-parse --abbrev-ref HEAD)"
  exit 0
fi

echo
echo "==> merging $UPSTREAM_REMOTE/$UPSTREAM_BRANCH"
if git merge --no-edit "$UPSTREAM_REMOTE/$UPSTREAM_BRANCH"; then
  echo "merge clean - rebuild and redeploy to verify"
else
  echo
  echo "merge conflicts: resolve under C2_Profiles/mystro-websocket (upstream renames websocket -> mystro-websocket)" >&2
  git --no-pager diff --name-only --diff-filter=U
  exit 1
fi
