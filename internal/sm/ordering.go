package sm

import (
	"sort"
	"strings"

	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"
)

// numericIDLess compares valid numeric identifiers.
// It avoids integer conversion and therefore integer overflow.
//
// Equal numeric values are ordered by their full identifier.
func numericIDLess(a, b string) bool {
	if len(a) < 2 || len(b) < 2 {
		return a < b
	}

	an := strings.TrimLeft(a[1:], "0")
	bn := strings.TrimLeft(b[1:], "0")

	if len(an) != len(bn) {
		return len(an) < len(bn)
	}

	if an != bn {
		return an < bn
	}

	return a < b
}

// sortedSpaceIDs returns space identifiers in deterministic
// numerical order, regardless of Go map iteration order.
func sortedSpaceIDs(state *parkingv1.State) []string {
	ids := make([]string, 0, len(state.GetSpaces()))

	for id := range state.GetSpaces() {
		ids = append(ids, id)
	}

	sort.Slice(ids, func(i, j int) bool {
		return numericIDLess(ids[i], ids[j])
	})

	return ids
}

// sortedReservationIDs returns reservation identifiers
// in deterministic numerical order.
func sortedReservationIDs(state *parkingv1.State) []string {
	ids := make([]string, 0, len(state.GetReservations()))

	for id := range state.GetReservations() {
		ids = append(ids, id)
	}

	sort.Slice(ids, func(i, j int) bool {
		return numericIDLess(ids[i], ids[j])
	})

	return ids
}
