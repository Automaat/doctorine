#!/bin/bash
set -euo pipefail

cd "$(dirname "$0")"
work=$(mktemp -d "${TMPDIR:-/tmp}/doctorine-ios.XXXXXX")
device=""
cleanup() {
  if [[ -n "$device" ]]; then
    xcrun simctl shutdown "$device" || true
    xcrun simctl delete "$device"
  fi
  rm -rf "$work"
}
trap cleanup EXIT

xcodebuild -version
selection=$(xcrun simctl list devices available --json | jq -er '
  [.devices | to_entries[]
   | select(.key | contains(".iOS-"))
   | .key as $runtime
   | .value[] | select(.name | startswith("iPhone"))
   | {runtime: $runtime, type: .deviceTypeIdentifier}]
  | sort_by(.runtime | split("iOS-")[1] | split("-") | map(tonumber))
  | last | select(.type != null) | [.type, .runtime] | @tsv')
read -r type runtime <<< "$selection"
device=$(xcrun simctl create "Doctorine tests" "$type" "$runtime")
xcodebuild test -project Doctorine.xcodeproj -scheme Doctorine \
  -configuration Debug -destination "platform=iOS Simulator,id=$device" \
  -derivedDataPath "$work/DerivedData" -resultBundlePath "$work/Tests.xcresult" \
  -parallel-testing-enabled NO
app="$work/DerivedData/Build/Products/Debug-iphonesimulator/Doctorine.app"
test -x "$app/Doctorine"
test -x "$app/PlugIns/DoctorineWidgets.appex/DoctorineWidgets"
xcrun xcresulttool get test-results summary --path "$work/Tests.xcresult" | \
  jq -e '.passedTests >= 27 and .failedTests == 0'
xcrun xcresulttool get test-results tests --path "$work/Tests.xcresult" | \
  jq -e '[.. | objects | select(.nodeType == "Test Case" and .result == "Passed")
    | .name] | unique
    | (map(select(startswith("testHealthKit"))) | length >= 11)
      and (map(select(startswith("testQuick"))) | length >= 10)
      and (map(select(startswith("testQuickEmbeddedWidget"))) | length == 1)'
