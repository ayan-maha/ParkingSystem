package sm

import (
	"fmt"
	"strconv"

	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"
)

// ValidateSnapshot checks externally supplied snapshot data
// before it becomes the executor's live state.
func ValidateSnapshot(snapshot *parkingv1.Snapshot) error {
	if snapshot == nil {
		return nil
	}

	if snapshot.GetApplied() < 0 {
		return fmt.Errorf("negative applied-command count")
	}

	state := snapshot.GetState()

	if state == nil {
		return fmt.Errorf("snapshot state is missing")
	}

	for _, id := range sortedSpaceIDs(state) {
		space := state.Spaces[id]

		if space == nil ||
			!validSpaceID(id) ||
			space.GetSpaceId() != id ||
			!validSpaceType(space.GetType()) {

			return fmt.Errorf("invalid stored space: %q", id)
		}
	}

	seenSpaces := make(map[string]bool)
	seenPlates := make(map[string]bool)

	for _, id := range sortedReservationIDs(state) {
		r := state.Reservations[id]

		if r == nil ||
			!validReservationID(id) ||
			r.GetReservationId() != id {

			return fmt.Errorf("invalid stored reservation: %q", id)
		}

		number, err := strconv.ParseUint(id[1:], 10, 64)

		if err != nil ||
			number == 0 ||
			number > state.LastReservationNumber ||
			fmt.Sprintf("R%04d", number) != id {

			return fmt.Errorf("invalid reservation counter or ID: %q", id)
		}

		spaceID := r.GetSpaceId()
		space, exists := state.Spaces[spaceID]

		if !exists {
			return fmt.Errorf(
				"reservation %s references missing space %s",
				id, spaceID,
			)
		}

		if seenSpaces[spaceID] {
			return fmt.Errorf("duplicate reservation for space %s", spaceID)
		}

		seenSpaces[spaceID] = true

		plate := r.GetLicensePlate()

		if !validLicensePlate(plate) {
			return fmt.Errorf("invalid license plate in %s", id)
		}

		if seenPlates[plate] {
			return fmt.Errorf("duplicate active license plate: %s", plate)
		}

		seenPlates[plate] = true

		if space.GetType() ==
			parkingv1.SpaceType_SPACE_TYPE_ACCESSIBLE &&
			!r.GetHasAccessiblePermit() {

			return fmt.Errorf("missing accessible permit in %s", id)
		}

		if !validTimestamp(r.GetCreationTime()) ||
			!validTimestamp(r.GetExpirationTime()) {

			return fmt.Errorf("invalid timestamps in %s", id)
		}

		expectedExpiration :=
			r.GetCreationTime().AsTime().Add(reservationDuration)

		if !r.GetExpirationTime().AsTime().Equal(expectedExpiration) {
			return fmt.Errorf("invalid reservation duration in %s", id)
		}
	}

	return nil
}
