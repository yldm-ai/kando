#!/usr/bin/env bash
# Merges the update manifests of the Package workflow's rows, <dir>/nsgo-update-<platform>.yaml, each listing the installers nsgo build made on that row, into <dir>/nsgo-update.yaml, the one manifest of a release that installed apps read (updates in apps/kando/nsgo.yaml), and deletes them. go tool nsgo sign updates checks the size and the SHA-256 of every installer listed, which must be in <dir>, and signs the merged manifest with the updates key: NSGO_UPDATES_KEY, else the seed of MYGO_UPDATER_PRIVATE_KEY, as the Package workflow's Build step takes it.
#
# Usage: update-manifest.sh <dir>
set -euo pipefail

dir=$1
if [ -z "${NSGO_UPDATES_KEY:-}" ] && [ -n "${MYGO_UPDATER_PRIVATE_KEY:-}" ]; then
  NSGO_UPDATES_KEY=$(printf '%s' "$MYGO_UPDATER_PRIVATE_KEY" | tr -d '[:space:]' | base64 --decode | head -c 32 | base64 | tr -d '[:space:]')
  if [ -n "${GITHUB_ACTIONS:-}" ]; then
    echo "::add-mask::$NSGO_UPDATES_KEY"
  fi
fi
if [ -z "${NSGO_UPDATES_KEY:-}" ]; then
  echo "Neither NSGO_UPDATES_KEY nor MYGO_UPDATER_PRIVATE_KEY is set, so the update manifest cannot be signed." >&2
  exit 1
fi
export NSGO_UPDATES_KEY

manifests=()
for name in macOS Windows Linux; do
  manifest=$dir/nsgo-update-$name.yaml
  if [ ! -f "$manifest" ]; then
    echo "$manifest is missing." >&2
    exit 1
  fi
  manifests+=("$manifest")
done
id=$(sed -nE 's/^id: *"?([^" ]+)"? *$/\1/p' apps/kando/nsgo.yaml)
go tool nsgo sign updates -o "$dir/nsgo-update.yaml" -app "$id" "${manifests[@]}"
rm -f "${manifests[@]}" "$dir/nsgo-update.yaml.sha256"
