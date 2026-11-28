#!/usr/bin/env bash
set -euo pipefail

N1="${1:-http://localhost:8080}"
N2="${2:-http://localhost:8081}"

TMP=$(mktemp -d)

cleanup() {
    rm -rf "$TMP"
}

trap cleanup EXIT

echo
echo "== Concurrent writes across two servers =="

# Create 20 distinct parking spaces concurrently,
# alternating between both REST endpoints.

for i in $(seq 101 120); do
    if (( i % 2 == 0 )); then
        BASE="$N1"
    else
        BASE="$N2"
    fi

    (
        curl -sS --max-time 10 \
            -X POST "$BASE/v1/spaces" \
            -H "Content-Type: application/json" \
            -d "{\"spaceId\":\"P$i\",\"type\":\"REGULAR\"}" \
            -o "$TMP/create-$i.json" \
            -w '%{http_code}' \
            > "$TMP/create-$i.status"
    ) &
done

wait

python3 - "$TMP" <<'PY'
from pathlib import Path
import sys

files = list(Path(sys.argv[1]).glob("create-*.status"))
codes = [p.read_text().strip() for p in files]

assert len(codes) == 20, codes
assert all(code == "201" for code in codes), codes

print("PASS: All 20 concurrent space creations succeeded.")
PY

# Verify that both nodes observe every created space.

for BASE in "$N1" "$N2"; do
    curl -fsS --max-time 10 "$BASE/v1/spaces" \
        > "$TMP/spaces.json"

    python3 - "$TMP/spaces.json" <<'PY'
import json
import sys

with open(sys.argv[1]) as f:
    spaces = json.load(f)

ids = {space["spaceId"] for space in spaces}

expected = {f"P{i}" for i in range(101, 121)}

assert expected.issubset(ids), ids

print("PASS: All concurrent writes are visible.")
PY
done

echo
echo "== Concurrent reservation conflict =="

# Twenty vehicles compete for the same space.

for i in $(seq 1 20); do
    if (( i % 2 == 0 )); then
        BASE="$N1"
    else
        BASE="$N2"
    fi

    (
        curl -sS --max-time 10 \
            -X POST "$BASE/v1/reservations" \
            -H "Content-Type: application/json" \
            -d "{\"licensePlate\":\"CONCURRENT$i\",\"hasAccessiblePermit\":false,\"spaceId\":\"P101\"}" \
            -o "$TMP/reserve-$i.json" \
            -w '%{http_code}' \
            > "$TMP/reserve-$i.status"
    ) &
done

wait

WINNER=$(python3 - "$TMP" <<'PY'
from pathlib import Path
import json
import sys

folder = Path(sys.argv[1])

files = list(folder.glob("reserve-*.status"))
codes = [p.read_text().strip() for p in files]

assert len(codes) == 20, codes
assert codes.count("201") == 1, codes
assert codes.count("409") == 19, codes

winner = next(
    p for p in files
    if p.read_text().strip() == "201"
)

reservation = json.loads(
    winner.with_suffix(".json").read_text()
)

assert reservation["spaceId"] == "P101"

print(reservation["reservationId"])
PY
)

echo "PASS: Exactly one reservation succeeded."
echo "PASS: All 19 competing reservations returned 409."
echo "Winning reservation: $WINNER"

for BASE in "$N1" "$N2"; do
    curl -fsS --max-time 10 \
        "$BASE/v1/spaces/P101" \
        > "$TMP/reserved-space.json"

    python3 - "$TMP/reserved-space.json" "$WINNER" <<'PY'
import json
import sys

with open(sys.argv[1]) as f:
    space = json.load(f)

assert space["status"] == "RESERVED", space
assert space["reservationId"] == sys.argv[2], space

print("PASS: Both clients observe the winning reservation.")
PY
done

# Release the reservation.

status=$(curl -sS --max-time 10 \
    -X DELETE "$N2/v1/reservations/$WINNER" \
    -o /dev/null \
    -w '%{http_code}')

[[ "$status" == 204 ]]

# Remove the spaces created by this demonstration.

for i in $(seq 101 120); do
    status=$(curl -sS --max-time 10 \
        -X DELETE "$N1/v1/spaces/P$i" \
        -o /dev/null \
        -w '%{http_code}')

    [[ "$status" == 204 ]]
done

echo
echo "CONCURRENT DEMONSTRATION PASSED"
