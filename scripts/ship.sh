#!/usr/bin/env bash
# Çalışma dalını sınar; yalnızca bütün testler geçerse commit eder, sürüm dalına alır ve iter.
# Kullanım: scripts/ship.sh "<commit iletisi>" "<birleştirme iletisi>" [sürüm dalı]
# Bilgisayar yüklüyken: SERIAL=1 scripts/ship.sh … (testler aynı anda değil, sırayla çalışır)
set -euo pipefail
cd "$(dirname "$0")/.."
branch=$(git branch --show-current); release=${3:-release/6}
case "$branch" in feature/*|fix/*) ;; *) echo "çalışma dalında değilsin: $branch"; exit 1;; esac
case "$release" in release/*) ;; *) echo "yalnızca release dallarına alınır"; exit 1;; esac
logs=$(mktemp -d)
(cd web && npm run check >"$logs/web" 2>&1) & web=$!
[ -z "${SERIAL:-}" ] || wait $web || true
(cd server && { [ -z "$(gofmt -l .)" ] || { echo 'gofmt gerekli:'; gofmt -l .; false; }; } && go vet ./... && go test ./...) >"$logs/server" 2>&1 & server=$!
[ -z "${SERIAL:-}" ] || wait $server || true
if [ -d mobile ]; then (cd mobile && dart format -l 200 --output none --set-exit-if-changed lib test && flutter analyze --no-pub && flutter test --no-pub) >"$logs/mobile" 2>&1 & mobile=$!; fi
ok=1
wait $web || { ok=0; grep -E 'error|×|Error:|Tests ' "$logs/web" | head -40; }
wait $server || { ok=0; grep -vE '^ok|no test files' "$logs/server" | head -60; }
[ ! -d mobile ] || wait $mobile || { ok=0; grep -E 'Changed|error|warning|info|\[E\]|Expected|Actual|Exception' "$logs/mobile" | head -40; }
[ $ok = 1 ] || { echo 'TESTLER GEÇMEDİ: commit ve push yapılmadı'; exit 1; }
grep 'Tests ' "$logs/web"; echo "sunucu: $(grep -c '^ok' "$logs/server") paket geçti"; [ ! -d mobile ] || grep -o '+[0-9]*: All tests passed' "$logs/mobile"
git add -A && git commit -qm "$1"
git switch -q "$release" && git merge -q --no-ff "$branch" -m "$2"
git push -q origin "$release" "$branch" && echo "itildi: $release, $branch"
