package sm

import (
	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// reservationForSpace finds the active reservation
// associated with a parking space.
//
// Valid state contains at most one reservation per space.
func reservationForSpace(
	state *parkingv1.State,
	spaceID string,
) *parkingv1.StoredReservation {

	for _, id := range sortedReservationIDs(state) {
		reservation := state.Reservations[id]

		if reservation.GetSpaceId() == spaceID {
			return reservation
		}
	}

	return nil
}

// reservationForPlate finds an active reservation
// for the supplied vehicle.
func reservationForPlate(
	state *parkingv1.State,
	plate string,
) *parkingv1.StoredReservation {

	for _, id := range sortedReservationIDs(state) {
		reservation := state.Reservations[id]

		if reservation.GetLicensePlate() == plate {
			return reservation
		}
	}

	return nil
}

// spaceView derives a public parking space representation
// from the internal stored state.
func spaceView(
	state *parkingv1.State,
	space *parkingv1.StoredSpace,
) *parkingv1.ParkingSpace {

	if space == nil {
		return nil
	}

	result := &parkingv1.ParkingSpace{
		SpaceId: space.GetSpaceId(),
		Type:    space.GetType(),
		Status:  parkingv1.SpaceStatus_SPACE_STATUS_AVAILABLE,
	}

	reservation := reservationForSpace(
		state,
		space.GetSpaceId(),
	)

	if reservation != nil {
		id := reservation.GetReservationId()

		result.Status =
			parkingv1.SpaceStatus_SPACE_STATUS_RESERVED

		result.ReservationId = &id
	}

	return result
}

func cloneTimestamp(
	ts *timestamppb.Timestamp,
) *timestamppb.Timestamp {

	if ts == nil {
		return nil
	}

	return proto.Clone(ts).(*timestamppb.Timestamp)
}

// reservationView creates an independent public
// representation of an internal reservation.
func reservationView(
	stored *parkingv1.StoredReservation,
) *parkingv1.Reservation {

	if stored == nil {
		return nil
	}

	return &parkingv1.Reservation{
		ReservationId:       stored.GetReservationId(),
		SpaceId:             stored.GetSpaceId(),
		LicensePlate:        stored.GetLicensePlate(),
		HasAccessiblePermit: stored.GetHasAccessiblePermit(),
		CreationTime: cloneTimestamp(
			stored.GetCreationTime(),
		),
		ExpirationTime: cloneTimestamp(
			stored.GetExpirationTime(),
		),
	}
}
