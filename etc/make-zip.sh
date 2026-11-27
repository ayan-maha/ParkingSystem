#!/usr/bin/env bash
# Builds the submission archive proj.zip in the project root:
#
#   repo.url        link to the Git repository
#   students.json   names and IDs
#   report.pdf      copy of docs/Smart_Parking_Part_I_Report.pdf
#   src/            the source tree (tracked files only; no gen/, bin/, docs/,
#                   and not this script, which only works inside the repository)
#   src/smr/        empty, reserved for Part III
#
# Run it from anywhere: `make zip`.
set -euo pipefail
cd "$(dirname "$0")/.."

REPORT=docs/Smart_Parking_Part_I_Report.pdf
for f in repo.url students.json "$REPORT"; do
    [[ -f "$f" ]] || { echo "missing $f" >&2; exit 1; }
done

STAGE=build/proj
rm -rf "$STAGE" proj.zip
mkdir -p "$STAGE/src/smr"

cp repo.url students.json "$STAGE/"
cp "$REPORT" "$STAGE/report.pdf"

# Tracked and new (not ignored) files, minus what does not belong in src/.
git ls-files --cached --others --exclude-standard |
    grep -Ev '^(docs/|repo\.url$|students\.json$|\.gitignore$|[^/]*\.zip$|etc/make-zip\.sh$)' |
    while IFS= read -r f; do
        [[ -f "$f" ]] || continue          # deleted in the working tree
        mkdir -p "$STAGE/src/$(dirname "$f")"
        cp -p "$f" "$STAGE/src/$f"
    done

(cd "$STAGE" && zip -qrX ../../proj.zip repo.url students.json report.pdf src)
echo "wrote proj.zip:"
unzip -l proj.zip
