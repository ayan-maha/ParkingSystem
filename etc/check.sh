#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

TMPDIR_CHECK=$(mktemp -d)
P1=""
P2=""

stop_servers() {
    for pid in "$P1" "$P2"; do
        if [[ -n "$pid" ]]; then
            kill "$pid" 2>/dev/null || true
            wait "$pid" 2>/dev/null || true
        fi
    done

    P1=""
    P2=""
}

cleanup() {
    local status=$?

    stop_servers

    if [[ "$status" != 0 ]]; then
        echo "Verification failed. Server logs:"
        for file in "$TMPDIR_CHECK"/*.log; do
            if [[ -f "$file" ]]; then
                echo "== $file =="
                tail -50 "$file"
            fi
        done
    fi

    rm -rf "$TMPDIR_CHECK"
}

trap cleanup EXIT

wait_ready() {
    local url="$1"
    local pid="$2"

    for i in $(seq 1 50); do
        if ! kill -0 "$pid" 2>/dev/null; then
            echo "ERROR: Server exited unexpectedly."
            return 1
        fi

        if curl -fsS --max-time 1 \
            "$url/v1/spaces" >/dev/null 2>&1; then
            return 0
        fi

        sleep 0.2
    done

    echo "ERROR: Server did not become ready: $url"
    return 1
}

echo "== Building and testing Smart Parking =="
make build
make test-race

echo
echo "== Starting two parking servers =="

./bin/server -id n1 -http :18080 -grpc :15051 \
    >"$TMPDIR_CHECK/n1.log" 2>&1 &
P1=$!

./bin/server -id n2 -http :18081 -grpc :15052 \
    -target localhost:15051 \
    >"$TMPDIR_CHECK/n2.log" 2>&1 &
P2=$!

wait_ready "http://localhost:18080" "$P1"
wait_ready "http://localhost:18081" "$P2"

echo
echo "== Running shared-state demonstration =="

bash etc/demo.sh \
    http://localhost:18080 \
    http://localhost:18081

bash etc/concurrent-demo.sh \
    http://localhost:18080 \
    http://localhost:18081

stop_servers

echo
echo "== Testing snapshot CLI startup =="

python3 - "$TMPDIR_CHECK/snapshot.textproto" <<'PY'
from pathlib import Path
import sys
snapshot = """
applied: 12

state {
    spaces {
        key: "P01"
        value {
            space_id: "P01"
            type: SPACE_TYPE_REGULAR
        }
    }

    reservations {
        key: "R0005"
        value {
            reservation_id: "R0005"
            space_id: "P01"
            license_plate: "1234567"
        }
    }

    last_reservation_number: 5
}
"""

Path(sys.argv[1]).write_text(snapshot)
PY

./bin/server -id snapshot-test \
    -http :18080 -grpc :15051 \
    -snapshot "$TMPDIR_CHECK/snapshot.textproto" \
    >"$TMPDIR_CHECK/snapshot.log" 2>&1 &
P1=$!

wait_ready "http://localhost:18080" "$P1"

response=$(curl -fsS --max-time 5 \
    http://localhost:18080/v1/spaces/P01)

python3 - "$response" <<'PY'
import json
import sys

space = json.loads(sys.argv[1])

assert space["spaceId"] == "P01", space
assert space["status"] == "RESERVED", space
assert space["reservationId"] == "R0005", space

print("PASS: Snapshot restored with active reservation.")
PY

status=$(curl -sS --max-time 5 \
    -o "$TMPDIR_CHECK/response.json" \
    -w '%{http_code}' \
    http://localhost:18080/v1/reservations/R0005)

[[ "$status" == 200 ]]

echo "PASS: Restored reservation remains active."

status=$(curl -sS --max-time 5 -X DELETE \
    -o /dev/null -w '%{http_code}' \
    http://localhost:18080/v1/reservations/R0005)

[[ "$status" == 204 ]]

echo "PASS: Restored reservation cancelled."

status=$(curl -sS --max-time 5 \
    -o /dev/null -w '%{http_code}' \
    http://localhost:18080/v1/reservations/R0005)

[[ "$status" == 404 ]]

echo "PASS: Cancelled reservation no longer exists."

response=$(curl -fsS --max-time 5 \
    http://localhost:18080/v1/spaces/P01)

python3 - "$response" <<'PYTHON'
import json
import sys

space = json.loads(sys.argv[1])
assert space["status"] == "AVAILABLE", space

print("PASS: Explicit cancellation released restored space.")
PYTHON

response=$(curl -fsS --max-time 5 \
    -X POST \
    -H "Content-Type: application/json" \
    -d '{"licensePlate":"7654321","hasAccessiblePermit":false,"spaceId":"P01"}' \
    http://localhost:18080/v1/reservations)

python3 - "$response" <<'PY'
import json
import sys

reservation = json.loads(sys.argv[1])

assert reservation["reservationId"] == "R0006", reservation
assert reservation["spaceId"] == "P01", reservation

print("PASS: Reservation ID counter restored correctly.")
PY

stop_servers

echo
echo "== Testing invalid snapshot rejection =="

printf 'applied: -1 state {}\n' \
    >"$TMPDIR_CHECK/invalid.textproto"

if timeout 10 ./bin/server \
    -http :18080 -grpc :15051 \
    -snapshot "$TMPDIR_CHECK/invalid.textproto" \
    >"$TMPDIR_CHECK/invalid.log" 2>&1; then

    echo "FAIL: Invalid snapshot was accepted."
    exit 1
fi

grep -q "negative applied-command count" \
    "$TMPDIR_CHECK/invalid.log"

echo "PASS: Invalid snapshot rejected."

echo
echo "== Testing missing snapshot rejection =="

if timeout 10 ./bin/server \
    -http :18080 -grpc :15051 \
    -snapshot "$TMPDIR_CHECK/missing.textproto" \
    >"$TMPDIR_CHECK/missing.log" 2>&1; then

    echo "FAIL: Missing snapshot file was accepted."
    exit 1
fi

grep -q "read snapshot" "$TMPDIR_CHECK/missing.log"

echo "PASS: Missing snapshot file rejected."

echo
echo "============================================"
echo "ALL CHECKS PASSED"
echo "============================================"
