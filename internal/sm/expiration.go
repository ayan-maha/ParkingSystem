package sm

import (
	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"
)

// executeExpireReservations removes all reservations
// that expire at or before the supplied cutoff.
//
// The cutoff is part of the command. The state machine
// never consults the system clock.
func executeExpireReservations(
	state *parkingv1.State,
	cmd *parkingv1.ExpireReservationsCommand,
) *parkingv1.Result {

	if cmd == nil ||
		!validTimestamp(cmd.GetCutoffTime()) {

		return invalid("invalid expiration cutoff timestamp")
	}

	cutoff := cmd.GetCutoffTime().AsTime()

	expiredIDs := make([]string, 0)

	// Identify expired reservations in deterministic order.
	// Validate before making any modifications.
	for _, id := range sortedReservationIDs(state) {

		reservation := state.Reservations[id]

		if !validTimestamp(reservation.GetExpirationTime()) {
			return internalFailure(
				"invalid stored reservation expiration timestamp",
			)
		}

		expiration := reservation.GetExpirationTime().AsTime()

		if !expiration.After(cutoff) {
			expiredIDs = append(expiredIDs, id)
		}
	}

	// Remove reservations only after validation succeeds.
	for _, id := range expiredIDs {
		delete(state.Reservations, id)
	}

	return &parkingv1.Result{
		Code: parkingv1.ResultCode_RESULT_CODE_OK,
		Value: &parkingv1.Result_ExpireReservations{
			ExpireReservations: &parkingv1.ExpireReservationsResult{
				ReservationIds: expiredIDs,
			},
		},
	}
}
