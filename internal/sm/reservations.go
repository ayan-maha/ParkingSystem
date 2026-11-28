package sm

import (
	"fmt"
	"time"

	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const reservationDuration = 30 * time.Minute

// executeCreateReservations creates one or more reservations
// as a single atomic operation.
func executeCreateReservations(
	state *parkingv1.State,
	cmd *parkingv1.CreateReservationsCommand,
) *parkingv1.Result {

	if cmd == nil || len(cmd.GetReservations()) == 0 {
		return invalid("at least one reservation is required")
	}

	if !validTimestamp(cmd.GetCreationTime()) {
		return invalid("invalid reservation creation timestamp")
	}

	expiration := timestamppb.New(
		cmd.GetCreationTime().AsTime().Add(reservationDuration),
	)

	if !validTimestamp(expiration) {
		return invalid("invalid reservation expiration timestamp")
	}

	// Validate the complete input before allocating spaces.
	seenPlates := make(map[string]bool)
	seenSpaces := make(map[string]bool)

	for _, input := range cmd.GetReservations() {

		if input == nil {
			return invalid("reservation input is required")
		}

		plate := input.GetLicensePlate()

		if !validLicensePlate(plate) {
			return invalid("invalid license plate")
		}

		if seenPlates[plate] {
			return invalid("duplicate license plate in group")
		}

		seenPlates[plate] = true

		if input.SpaceId != nil {
			id := input.GetSpaceId()

			if !validSpaceID(id) {
				return invalid("invalid parking space ID")
			}

			if seenSpaces[id] {
				return invalid("duplicate requested space in group")
			}

			seenSpaces[id] = true
		}
	}

	// Execute against an independent working copy.
	// Failed operations never modify the original state.
	working := proto.Clone(state).(*parkingv1.State)

	if working.Reservations == nil {
		working.Reservations =
			make(map[string]*parkingv1.StoredReservation)
	}

	results := make(
		[]*parkingv1.Reservation,
		0,
		len(cmd.GetReservations()),
	)

	for _, input := range cmd.GetReservations() {

		plate := input.GetLicensePlate()

		if reservationForPlate(working, plate) != nil {
			return alreadyExists(
				"vehicle already has an active reservation",
			)
		}

		var spaceID string

		if input.SpaceId != nil {

			// Manual allocation.
			spaceID = input.GetSpaceId()

			space, exists := working.Spaces[spaceID]

			if !exists {
				return notFound("parking space not found")
			}

			if space.GetType() ==
				parkingv1.SpaceType_SPACE_TYPE_ACCESSIBLE &&
				!input.GetHasAccessiblePermit() {

				return permissionDenied(
					"accessible parking permit required",
				)
			}

			if reservationForSpace(working, spaceID) != nil {
				return failedPrecondition(
					"parking space already reserved",
				)
			}

		} else {

			// Automatic allocation.
			spaceID = allocateSpace(
				working,
				input.GetHasAccessiblePermit(),
			)

			if spaceID == "" {
				return failedPrecondition(
					"no eligible parking space available",
				)
			}
		}

		// Guard against reservation counter overflow.
		if working.LastReservationNumber == ^uint64(0) {
			return internalFailure(
				"reservation ID counter exhausted",
			)
		}

		working.LastReservationNumber++

		reservationID := fmt.Sprintf(
			"R%04d",
			working.LastReservationNumber,
		)

		if _, exists := working.Reservations[reservationID]; exists {
			return internalFailure(
				"reservation ID already exists",
			)
		}

		reservation := &parkingv1.StoredReservation{
			ReservationId:       reservationID,
			SpaceId:             spaceID,
			LicensePlate:        plate,
			HasAccessiblePermit: input.GetHasAccessiblePermit(),
			CreationTime: cloneTimestamp(
				cmd.GetCreationTime(),
			),
			ExpirationTime: cloneTimestamp(expiration),
		}

		working.Reservations[reservationID] = reservation

		results = append(
			results,
			reservationView(reservation),
		)
	}

	// Commit only after every reservation succeeds.
	state.Reservations = working.Reservations
	state.LastReservationNumber = working.LastReservationNumber

	return &parkingv1.Result{
		Code: parkingv1.ResultCode_RESULT_CODE_OK,
		Value: &parkingv1.Result_CreateReservations{
			CreateReservations: &parkingv1.CreateReservationsResult{
				Reservations: results,
			},
		},
	}
}

// allocateSpace selects the lowest-numbered available
// regular space. Accessible spaces are a fallback for
// drivers with an accessible parking permit.
func allocateSpace(
	state *parkingv1.State,
	hasPermit bool,
) string {

	ids := sortedSpaceIDs(state)

	// First preference: regular parking.
	for _, id := range ids {
		space := state.Spaces[id]

		if space.GetType() ==
			parkingv1.SpaceType_SPACE_TYPE_REGULAR &&
			reservationForSpace(state, id) == nil {

			return id
		}
	}

	// Accessible fallback requires a permit.
	if hasPermit {
		for _, id := range ids {
			space := state.Spaces[id]

			if space.GetType() ==
				parkingv1.SpaceType_SPACE_TYPE_ACCESSIBLE &&
				reservationForSpace(state, id) == nil {

				return id
			}
		}
	}

	return ""
}

// executeGetReservation retrieves an active reservation.
func executeGetReservation(
	state *parkingv1.State,
	cmd *parkingv1.GetReservationCommand,
) *parkingv1.Result {

	if cmd == nil ||
		!validReservationID(cmd.GetReservationId()) {

		return invalid("invalid reservation ID")
	}

	reservation, exists :=
		state.Reservations[cmd.GetReservationId()]

	if !exists {
		return notFound("reservation not found")
	}

	return &parkingv1.Result{
		Code: parkingv1.ResultCode_RESULT_CODE_OK,
		Value: &parkingv1.Result_GetReservation{
			GetReservation: &parkingv1.GetReservationResult{
				Reservation: reservationView(reservation),
			},
		},
	}
}

// executeCancelReservation removes an active reservation.
// Space availability is derived, so removing the reservation
// automatically releases the associated parking space.
func executeCancelReservation(
	state *parkingv1.State,
	cmd *parkingv1.CancelReservationCommand,
) *parkingv1.Result {

	if cmd == nil ||
		!validReservationID(cmd.GetReservationId()) {

		return invalid("invalid reservation ID")
	}

	id := cmd.GetReservationId()

	if _, exists := state.Reservations[id]; !exists {
		return notFound("reservation not found")
	}

	delete(state.Reservations, id)

	return &parkingv1.Result{
		Code: parkingv1.ResultCode_RESULT_CODE_OK,
		Value: &parkingv1.Result_CancelReservation{
			CancelReservation: &parkingv1.CancelReservationResult{},
		},
	}
}
