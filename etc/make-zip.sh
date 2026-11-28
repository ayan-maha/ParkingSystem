#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

REPORT=docs/Smart_Parking_Part_I_II_Report.pdf

for f in repo.url students.json "$REPORT"; do
    [[ -f "$f" ]] || {
        echo "Missing required file: $f" >&2
        exit 1
    }
done

STAGE=build/proj

rm -rf "$STAGE"
rm -f proj.zip

mkdir -p "$STAGE/src/smr"

# Required submission files.
cp repo.url students.json "$STAGE/"
cp "$REPORT" "$STAGE/report.pdf"

# Project configuration files.
for f in Makefile README.md go.mod go.sum .gitignore; do
    if [[ -f "$f" ]]; then
        cp -p "$f" "$STAGE/src/"
    fi
done

# Application source directories.
for dir in api proto cmd internal etc docker; do
    if [[ -d "$dir" ]]; then
        cp -rp "$dir" "$STAGE/src/"
    fi
done

# Exclude generated and unnecessary files.
rm -f "$STAGE/src/internal/apidocs/openapi.yaml"
rm -f "$STAGE/src/etc/make-zip.sh"

find "$STAGE/src" -type d -name '__pycache__' \
    -prune -exec rm -rf {} +

# Create the submission archive.
(
    cd "$STAGE"
    zip -qrX ../../proj.zip \
        repo.url students.json report.pdf src
)

echo "Submission archive created successfully:"
ls -lh proj.zip

unzip -l proj.zip
