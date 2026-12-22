#!/usr/bin/env bash
set -eu
here=$(cd "$(dirname "$0")" && pwd)
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
export CODEX_HOME="$scratch/codex"
python3 "$here/build.py" "$scratch/plugin.vsix"
python3 -m zipfile -t "$scratch/plugin.vsix"
python3 -m zipfile -e "$scratch/plugin.vsix" "$scratch"
node --check "$scratch/extension/extension.js"
mkdir -p "$scratch/project space/.specrune/tasks/"{active,finished}
cd "$scratch/project space"
git init -q -b feature/demo repo
git -C repo -c user.name=Test -c user.email=test@example.org commit --allow-empty -qm init
touch repo/one
printf '{"title":"Demo","branch":"feature/demo","worktree_path":"%s/repo","status":"in_progress"}' "$PWD" > .specrune/tasks/active/task.json
echo '{"status":"completed"}' > .specrune/tasks/finished/task.json
node "$here/test.cjs" "$scratch/extension"
