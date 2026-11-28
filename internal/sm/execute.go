package sm

import (
	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"
)

// Execute applies one command to the supplied state.
//
// The caller must have exclusive ownership of the state.
//
// Successful write commands modify state in place.
// Read commands and failed commands leave state unchanged.
//
// Execution is deterministic: the same state and command
// produce equivalent resulting state and result.
//
// Execute performs no I/O, accesses no system clock,
// launches no goroutines, and uses no randomness.
func Execute(
	state *parkingv1.State,
	cmd *parkingv1.Command,
) *parkingv1.Result {

	if state == nil {
		return internalFailure("state is required")
	}

	if cmd == nil {
		return invalid("command is required")
	}

	switch kind := cmd.GetKind().(type) {

	case *parkingv1.Command_ListSpaces:
		if kind == nil {
			return invalid("list spaces command is required")
		}

		return executeListSpaces(state, kind.ListSpaces)

	case *parkingv1.Command_GetSpace:
		if kind == nil {
			return invalid("get space command is required")
		}

		return executeGetSpace(state, kind.GetSpace)

	case *parkingv1.Command_EditSpace:
		if kind == nil {
			return invalid("edit space command is required")
		}

		return executeEditSpace(state, kind.EditSpace)

	case *parkingv1.Command_CreateReservations:
		if kind == nil {
			return invalid("create reservations command is required")
		}

		return executeCreateReservations(
			state,
			kind.CreateReservations,
		)

	case *parkingv1.Command_GetReservation:
		if kind == nil {
			return invalid("get reservation command is required")
		}

		return executeGetReservation(
			state,
			kind.GetReservation,
		)

	case *parkingv1.Command_CancelReservation:
		if kind == nil {
			return invalid("cancel reservation command is required")
		}

		return executeCancelReservation(
			state,
			kind.CancelReservation,
		)

	case *parkingv1.Command_GetParkingStats:
		if kind == nil {
			return invalid("statistics command is required")
		}

		return executeGetParkingStats(
			state,
			kind.GetParkingStats,
		)

	case *parkingv1.Command_ExpireReservations:
		if kind == nil {
			return invalid("expiration command is required")
		}

		return executeExpireReservations(
			state,
			kind.ExpireReservations,
		)

	default:
		return invalid("unknown or missing command kind")
	}
}
