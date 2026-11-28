#!/usr/bin/env bash
set -euo pipefail

# Smart Parking System - Part II stateful demonstration.
# Requires two running servers and an initially empty parking lot.
# Node 2 must forward REST requests to Node 1.

N1="${1:-http://localhost:8080}"
N2="${2:-http://localhost:8081}"

PASSED=0
CONTENT=""

run_test() {
    local title="$1"
    local expected="$2"
    local base="$3"
    local method="$4"
    local path="$5"
    local body="${6:-}"

    echo
    echo "== $title =="
    echo "$method $base$path"

    local response

    if [[ -n "$body" ]]; then
        response=$(curl -sS --max-time 10 -X "$method" \
            -H "Content-Type: application/json" \
            -d "$body" \
            -w '\n%{http_code}' \
            "$base$path")
    else
        response=$(curl -sS --max-time 10 -X "$method" \
            -w '\n%{http_code}' \
            "$base$path")
    fi

    local status="${response##*$'\n'}"
    CONTENT="${response%$'\n'*}"

    echo "Expected: $expected | Actual: $status"
    echo "Response: $CONTENT"

    if [[ "$status" != "$expected" ]]; then
        echo "FAIL: unexpected HTTP status"
        exit 1
    fi

    PASSED=$((PASSED + 1))
    echo "PASS"
}

# Verify response contents independently of JSON field order.
assert_json() {
    python3 - "$CONTENT" "$1" <<'PY'
import json
import sys

actual = json.loads(sys.argv[1])
expected = json.loads(sys.argv[2])

def matches(actual, expected):
    if isinstance(expected, dict):
        return isinstance(actual, dict) and all(
            key in actual and matches(actual[key], value)
            for key, value in expected.items()
        )
    if isinstance(expected, list):
        return (
            isinstance(actual, list)
            and len(actual) == len(expected)
            and all(matches(a, e) for a, e in zip(actual, expected))
        )
    return actual == expected

if not matches(actual, expected):
    print("FAIL: unexpected JSON response")
    print("Actual:", actual)
    print("Expected:", expected)
    sys.exit(1)

print("PASS: JSON content verified")
PY
}

echo "Smart Parking System - Part II"
echo "Node 1: $N1"
echo "Node 2: $N2"

# --------------------------------------------------
# 1. Empty state and cross-server space creation
# --------------------------------------------------

run_test "Initially empty parking lot" 200 "$N1" \
    GET "/v1/spaces"
assert_json '[]'

run_test "Node 1 creates P01" 201 "$N1" \
    POST "/v1/spaces" \
    '{"spaceId":"P01","type":"REGULAR"}'
assert_json '{"spaceId":"P01","status":"AVAILABLE"}'

run_test "Node 2 observes P01" 200 "$N2" \
    GET "/v1/spaces/P01"
assert_json '{"spaceId":"P01","status":"AVAILABLE"}'

run_test "Node 2 creates P02" 201 "$N2" \
    POST "/v1/spaces" \
    '{"spaceId":"P02","type":"REGULAR"}'

run_test "Node 2 creates accessible P15" 201 "$N2" \
    POST "/v1/spaces" \
    '{"spaceId":"P15","type":"ACCESSIBLE"}'

run_test "Node 1 observes all three spaces" 200 "$N1" \
    GET "/v1/spaces"
assert_json '[{"spaceId":"P01"},{"spaceId":"P02"},{"spaceId":"P15"}]'

run_test "Filter accessible spaces" 200 "$N2" \
    GET "/v1/spaces?type=ACCESSIBLE"
assert_json '[{"spaceId":"P15","type":"ACCESSIBLE"}]'

run_test "Duplicate space creation" 409 "$N1" \
    POST "/v1/spaces" \
    '{"spaceId":"P02","type":"REGULAR"}'

run_test "Invalid space filter" 400 "$N1" \
    GET "/v1/spaces?type=INVALID"

run_test "Missing space" 404 "$N2" \
    GET "/v1/spaces/P99999"

# --------------------------------------------------
# 2. Individual reservation and forwarding
# --------------------------------------------------

run_test "Node 2 reserves P02" 201 "$N2" \
    POST "/v1/reservations" \
    '{"licensePlate":"1234567","hasAccessiblePermit":false,"spaceId":"P02"}'
assert_json '{"reservationId":"R0001","spaceId":"P02"}'

run_test "Node 1 observes reserved P02" 200 "$N1" \
    GET "/v1/spaces/P02"
assert_json '{"spaceId":"P02","status":"RESERVED","reservationId":"R0001"}'

run_test "Node 1 retrieves forwarded reservation" 200 "$N1" \
    GET "/v1/reservations/R0001"
assert_json '{"reservationId":"R0001","licensePlate":"1234567","spaceId":"P02"}'

run_test "Prevent double booking" 409 "$N1" \
    POST "/v1/reservations" \
    '{"licensePlate":"7654321","hasAccessiblePermit":false,"spaceId":"P02"}'

run_test "Prevent duplicate vehicle reservation" 409 "$N2" \
    POST "/v1/reservations" \
    '{"licensePlate":"1234567","hasAccessiblePermit":false,"spaceId":"P01"}'

run_test "Prevent deletion of reserved space" 409 "$N2" \
    DELETE "/v1/spaces/P02"

run_test "Prevent type change of reserved space" 409 "$N1" \
    PUT "/v1/spaces/P02" \
    '{"type":"ACCESSIBLE"}'

run_test "Allow unchanged reserved space type" 200 "$N1" \
    PUT "/v1/spaces/P02" \
    '{"type":"REGULAR"}'
assert_json '{"status":"RESERVED"}'

# --------------------------------------------------
# 3. Failed atomic group reservation
# --------------------------------------------------

run_test "Group fails on its second reservation" 403 "$N2" \
    POST "/v1/reservations/groups" \
    '{"reservations":[{"licensePlate":"1111111","hasAccessiblePermit":false,"spaceId":"P01"},{"licensePlate":"2222222","hasAccessiblePermit":false,"spaceId":"P15"}]}'

run_test "Failed group leaves P01 available" 200 "$N1" \
    GET "/v1/spaces/P01"
assert_json '{"status":"AVAILABLE"}'

run_test "Failed group leaves P15 available" 200 "$N1" \
    GET "/v1/spaces/P15"
assert_json '{"status":"AVAILABLE"}'

run_test "Failed group leaves no reservation" 404 "$N1" \
    GET "/v1/reservations/R0002"

run_test "Statistics remain unchanged after failed group" 200 "$N2" \
    GET "/v1/parking/stats"
assert_json '{"totalSpaces":3,"availableSpaces":2,"reservedSpaces":1}'

run_test "Reject duplicate group plates" 400 "$N1" \
    POST "/v1/reservations/groups" \
    '{"reservations":[{"licensePlate":"1111111","hasAccessiblePermit":false,"spaceId":"P01"},{"licensePlate":"1111111","hasAccessiblePermit":true,"spaceId":"P15"}]}'

run_test "Reject empty group" 400 "$N2" \
    POST "/v1/reservations/groups" \
    '{"reservations":[]}'

run_test "Reject insufficient automatic capacity" 409 "$N1" \
    POST "/v1/reservations/groups" \
    '{"reservations":[{"licensePlate":"1111111","hasAccessiblePermit":false},{"licensePlate":"2222222","hasAccessiblePermit":false}]}'

# --------------------------------------------------
# 4. Successful atomic group reservation
# --------------------------------------------------

run_test "Successful group through Node 2" 201 "$N2" \
    POST "/v1/reservations/groups" \
    '{"reservations":[{"licensePlate":"1111111","hasAccessiblePermit":false,"spaceId":"P01"},{"licensePlate":"2222222","hasAccessiblePermit":true,"spaceId":"P15"}]}'
assert_json '{"reservations":[{"reservationId":"R0002","spaceId":"P01"},{"reservationId":"R0003","spaceId":"P15"}]}'

run_test "Node 1 observes full occupancy" 200 "$N1" \
    GET "/v1/parking/stats"
assert_json '{"totalSpaces":3,"availableSpaces":0,"reservedSpaces":3,"regularSpaces":2,"accessibleSpaces":1}'

run_test "Node 2 observes identical occupancy" 200 "$N2" \
    GET "/v1/parking/stats"
assert_json '{"totalSpaces":3,"availableSpaces":0,"reservedSpaces":3,"regularSpaces":2,"accessibleSpaces":1}'

run_test "Empty available-space stream" 200 "$N2" \
    GET "/v1/spaces?status=AVAILABLE"
assert_json '[]'

# --------------------------------------------------
# 5. Cancellation and automatic allocation
# --------------------------------------------------

run_test "Node 1 cancels R0002" 204 "$N1" \
    DELETE "/v1/reservations/R0002"

run_test "Node 2 observes released P01" 200 "$N2" \
    GET "/v1/spaces/P01"
assert_json '{"status":"AVAILABLE"}'

run_test "Other group reservation remains active" 200 "$N2" \
    GET "/v1/reservations/R0003"
assert_json '{"spaceId":"P15"}'

run_test "Cancelled reservation no longer exists" 404 "$N2" \
    GET "/v1/reservations/R0002"

run_test "Automatically allocate released P01" 201 "$N2" \
    POST "/v1/reservations" \
    '{"licensePlate":"3333333","hasAccessiblePermit":false}'
assert_json '{"reservationId":"R0004","spaceId":"P01"}'

# --------------------------------------------------
# 6. Release all reservations and test space editing
# --------------------------------------------------

run_test "Cancel R0001" 204 "$N1" \
    DELETE "/v1/reservations/R0001"

run_test "Cancel R0003" 204 "$N2" \
    DELETE "/v1/reservations/R0003"

run_test "Cancel R0004" 204 "$N1" \
    DELETE "/v1/reservations/R0004"

run_test "Update available space" 200 "$N2" \
    PUT "/v1/spaces/P01" \
    '{"type":"ACCESSIBLE"}'

run_test "Node 1 observes updated space type" 200 "$N1" \
    GET "/v1/spaces/P01"
assert_json '{"type":"ACCESSIBLE","status":"AVAILABLE"}'

run_test "Create missing space using PUT" 201 "$N1" \
    PUT "/v1/spaces/P99" \
    '{"type":"REGULAR"}'

run_test "Node 2 deletes P99" 204 "$N2" \
    DELETE "/v1/spaces/P99"

run_test "Node 1 observes deletion" 404 "$N1" \
    GET "/v1/spaces/P99"

run_test "Delete missing space" 404 "$N2" \
    DELETE "/v1/spaces/P99"

run_test "Cancel missing reservation" 404 "$N1" \
    DELETE "/v1/reservations/R9999"

# --------------------------------------------------
# 7. Final shared state
# --------------------------------------------------

run_test "Final statistics through Node 1" 200 "$N1" \
    GET "/v1/parking/stats"
assert_json '{"totalSpaces":3,"availableSpaces":3,"reservedSpaces":0,"regularSpaces":1,"accessibleSpaces":2}'

run_test "Final statistics through Node 2" 200 "$N2" \
    GET "/v1/parking/stats"
assert_json '{"totalSpaces":3,"availableSpaces":3,"reservedSpaces":0,"regularSpaces":1,"accessibleSpaces":2}'

run_test "No active reservations remain" 200 "$N1" \
    GET "/v1/spaces?status=RESERVED"
assert_json '[]'


# --------------------------------------------------
# 8. Additional documented application errors
# --------------------------------------------------

run_test "Invalid create-space body" 400 "$N1" \
    POST "/v1/spaces" \
    '{"spaceId":"P30","type":"INVALID"}'

run_test "Invalid GET space ID" 400 "$N2" \
    GET "/v1/spaces/ABC"

run_test "Invalid PUT space type" 400 "$N1" \
    PUT "/v1/spaces/P01" \
    '{"type":"INVALID"}'

run_test "Invalid DELETE space ID" 400 "$N2" \
    DELETE "/v1/spaces/ABC"

run_test "Invalid reservation input" 400 "$N1" \
    POST "/v1/reservations" \
    '{"licensePlate":"","hasAccessiblePermit":false}'

run_test "Individual reservation without permit" 403 "$N2" \
    POST "/v1/reservations" \
    '{"licensePlate":"ERROR1","hasAccessiblePermit":false,"spaceId":"P15"}'

run_test "Individual reservation of missing space" 404 "$N1" \
    POST "/v1/reservations" \
    '{"licensePlate":"ERROR2","hasAccessiblePermit":false,"spaceId":"P99999"}'

run_test "Group containing missing space" 404 "$N2" \
    POST "/v1/reservations/groups" \
    '{"reservations":[{"licensePlate":"ERROR3","hasAccessiblePermit":false,"spaceId":"P02"},{"licensePlate":"ERROR4","hasAccessiblePermit":false,"spaceId":"P99999"}]}'

run_test "Invalid GET reservation ID" 400 "$N1" \
    GET "/v1/reservations/ABC"

run_test "Invalid DELETE reservation ID" 400 "$N2" \
    DELETE "/v1/reservations/ABC"

run_test "Failed requests leave state unchanged" 200 "$N1" \
    GET "/v1/parking/stats"

assert_json '{"totalSpaces":3,"availableSpaces":3,"reservedSpaces":0}'

echo
echo "============================================"
echo "ALL $PASSED HTTP STATUS CHECKS PASSED"
echo "SHARED STATE AND ATOMICITY VERIFIED"
echo "============================================"
