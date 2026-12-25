#!/usr/bin/env bash
set -euo pipefail

# Monotonically increments build/BUILD_NUMBER (+1 per compile) and syncs
# CFBundleVersion in macOS Info.plist / Info.dev.plist.

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/../.." && pwd)"
BUILD_FILE="${ROOT_DIR}/build/BUILD_NUMBER"
PLISTS=(
  "${ROOT_DIR}/build/darwin/Info.plist"
  "${ROOT_DIR}/build/darwin/Info.dev.plist"
)

current=0
if [[ -f "${BUILD_FILE}" ]]; then
  raw="$(tr -d '[:space:]' < "${BUILD_FILE}")"
  if [[ "${raw}" =~ ^[0-9]+$ ]]; then
    current="${raw}"
  fi
fi

next=$((current + 1))
printf '%s\n' "${next}" > "${BUILD_FILE}"

for plist in "${PLISTS[@]}"; do
  [[ -f "${plist}" ]] || continue
  if [[ -x /usr/libexec/PlistBuddy ]]; then
    /usr/libexec/PlistBuddy -c "Set :CFBundleVersion ${next}" "${plist}"
  else
    perl -0777 -i -pe "s{(<key>CFBundleVersion</key>\s*<string>)[^<]*(</string>)}{\${1}${next}\${2}}s" "${plist}"
  fi
done

echo "DuoGit build number bumped: ${current} -> ${next}"
