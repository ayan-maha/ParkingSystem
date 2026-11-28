package sm

import (
	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"
	"google.golang.org/protobuf/proto"
)

// NewState creates an empty parking state.
// No dummy parking spaces or reservations are inserted.
func NewState() *parkingv1.State {
	return &parkingv1.State{
		Spaces: make(
			map[string]*parkingv1.StoredSpace,
		),
		Reservations: make(
			map[string]*parkingv1.StoredReservation,
		),
		LastReservationNumber: 0,
	}
}

// Restore reconstructs the application state and applied
// command count from a snapshot.
//
// A nil snapshot represents an empty initial state.
// The restored state does not share mutable data with
// the supplied snapshot.
func Restore(
	snapshot *parkingv1.Snapshot,
) (*parkingv1.State, int64) {

	if snapshot == nil {
		return NewState(), 0
	}

	if snapshot.GetState() == nil {
		return NewState(), snapshot.GetApplied()
	}

	state := proto.Clone(
		snapshot.GetState(),
	).(*parkingv1.State)

	if state.Spaces == nil {
		state.Spaces = make(
			map[string]*parkingv1.StoredSpace,
		)
	}

	if state.Reservations == nil {
		state.Reservations = make(
			map[string]*parkingv1.StoredReservation,
		)
	}

	return state, snapshot.GetApplied()
}

// TakeSnapshot captures an independent copy of the
// complete application state and applied-command count.
//
// The caller must own the state while taking a snapshot.
func TakeSnapshot(
	state *parkingv1.State,
	applied int64,
) *parkingv1.Snapshot {

	if state == nil {
		state = NewState()
	}

	return &parkingv1.Snapshot{
		State:   proto.Clone(state).(*parkingv1.State),
		Applied: applied,
	}
}
