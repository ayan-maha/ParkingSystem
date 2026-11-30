package sm

import (
	"testing"

	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"
	"google.golang.org/protobuf/proto"
)

func TestReservationCounterOverflow(t *testing.T) {

	state := spaceFixture(t)

	// Only one more reservation ID can be generated.
	state.LastReservationNumber = ^uint64(0) - 1

	before := proto.Clone(state)

	cmd := parseCommand(t, `
		create_reservations {

			reservations {
				license_plate: "1111111"
				space_id: "P01"
			}

			reservations {
				license_plate: "2222222"
				space_id: "P15"
				has_accessible_permit: true
			}
		}
	`)

	result := Execute(state, cmd)

	if result.GetCode() !=
		parkingv1.ResultCode_RESULT_CODE_INTERNAL {
		t.Fatalf("unexpected result: %v", result)
	}

	if !proto.Equal(before, state) {
		t.Fatal("counter overflow modified state")
	}

	if result.GetValue() != nil {
		t.Fatal("failed group returned partial results")
	}
}

func TestReservationResultIndependence(t *testing.T) {

	state := spaceFixture(t)

	cmd := parseCommand(t, `
		create_reservations {

			reservations {
				license_plate: "1111111"
				space_id: "P01"
			}
		}
	`)

	result := Execute(state, cmd)

	if result.GetCode() !=
		parkingv1.ResultCode_RESULT_CODE_OK {
		t.Fatal(result)
	}

	before := proto.Clone(state)

	reservation :=
		result.GetCreateReservations().GetReservations()[0]

	// Modify the returned result.
	reservation.LicensePlate = "CHANGED"

	// Modify the original command as well.
	cmd.GetCreateReservations().Reservations[0].LicensePlate = "CHANGED"

	if !proto.Equal(before, state) {
		t.Fatal("command or result shares mutable state")
	}

	// Check that read results are independent too.
	read := Execute(state, parseCommand(t, `
		get_reservation {
			reservation_id: "R0002"
		}
	`))

	if read.GetCode() !=
		parkingv1.ResultCode_RESULT_CODE_OK {
		t.Fatal(read)
	}

	read.GetGetReservation().Reservation.LicensePlate = "CHANGED AGAIN"

	if !proto.Equal(before, state) {
		t.Fatal("read result shares mutable state")
	}
}

func TestAutomaticAllocationNumericOrder(t *testing.T) {

	state := NewState()

	ids := []string{
		"P100", "P10", "P2", "P02",
	}

	for _, id := range ids {
		state.Spaces[id] = &parkingv1.StoredSpace{
			SpaceId: id,
			Type:    parkingv1.SpaceType_SPACE_TYPE_REGULAR,
		}
	}

	cmd := parseCommand(t, `
		create_reservations {

			reservations {
				license_plate: "1111111"
			}

			reservations {
				license_plate: "2222222"
			}

			reservations {
				license_plate: "3333333"
			}
		}
	`)

	result := Execute(state, cmd)

	if result.GetCode() !=
		parkingv1.ResultCode_RESULT_CODE_OK {
		t.Fatal(result)
	}

	expected := []string{"P02", "P2", "P10"}

	reservations :=
		result.GetCreateReservations().GetReservations()

	if len(reservations) != len(expected) {
		t.Fatal("unexpected reservation count")
	}

	for i, id := range expected {
		if reservations[i].GetSpaceId() != id {
			t.Fatalf(
				"allocation %d: got %s, want %s",
				i,
				reservations[i].GetSpaceId(),
				id,
			)
		}
	}
}

// Reservations persist until explicitly cancelled.
func TestReservationRemainsActiveUntilCancellation(t *testing.T) {
	state := spaceFixture(t)
	before := proto.Clone(state)

	for i := 0; i < 100; i++ {
		result := Execute(state, parseCommand(t, `
            get_reservation {
                reservation_id: "R0001"
            }
        `))

		if result.GetCode() !=
			parkingv1.ResultCode_RESULT_CODE_OK {
			t.Fatal(result)
		}

		result = Execute(state, parseCommand(t, `
            get_parking_stats {}
        `))

		if result.GetGetParkingStats().GetStats().
			GetReservedSpaces() != 1 {
			t.Fatal(result)
		}
	}

	if !proto.Equal(before, state) {
		t.Fatal("read commands modified active reservation")
	}

	restored, _ := Restore(TakeSnapshot(state, 200))

	result := Execute(restored, parseCommand(t, `
        cancel_reservation {
            reservation_id: "R0001"
        }
    `))

	if result.GetCode() !=
		parkingv1.ResultCode_RESULT_CODE_OK {
		t.Fatal(result)
	}

	expected := proto.Clone(state).(*parkingv1.State)
	delete(expected.Reservations, "R0001")

	if !proto.Equal(expected, restored) {
		t.Fatal("cancellation modified unexpected state")
	}

	if !proto.Equal(before, state) {
		t.Fatal("restored state aliases original")
	}
}
