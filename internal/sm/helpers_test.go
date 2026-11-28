package sm

import (
	"slices"
	"testing"

	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"
)

func TestSpaceIDValidation(t *testing.T) {
	tests := []struct {
		id    string
		valid bool
	}{
		{"P1", true},
		{"P01", true},
		{"P000", true},
		{"P123456789012345678901234567890", true},
		{"", false},
		{"P", false},
		{"p01", false},
		{"ABC", false},
		{"P-1", false},
		{"P1A", false},
		{"P 1", false},
		{"P1.5", false},
	}

	for _, tc := range tests {
		t.Run(tc.id, func(t *testing.T) {
			if validSpaceID(tc.id) != tc.valid {
				t.Fatalf(
					"validSpaceID(%q), want %v",
					tc.id, tc.valid,
				)
			}
		})
	}
}

func TestDeterministicSpaceOrder(t *testing.T) {
	state := NewState()

	ids := []string{
		"P100", "P2", "P10", "P1",
		"P001", "P01", "P20", "P3",
		"P999999999999999999999999999999",
	}

	for _, id := range ids {
		state.Spaces[id] = &parkingv1.StoredSpace{
			SpaceId: id,
			Type:    parkingv1.SpaceType_SPACE_TYPE_REGULAR,
		}
	}

	expected := []string{
		"P001", "P01", "P1", "P2",
		"P3", "P10", "P20", "P100",
		"P999999999999999999999999999999",
	}

	for i := 0; i < 100; i++ {
		actual := sortedSpaceIDs(state)

		if !slices.Equal(actual, expected) {
			t.Fatalf(
				"order=%v, want %v",
				actual, expected,
			)
		}
	}
}

func TestDerivedSpaceStatus(t *testing.T) {
	state := NewState()

	space := &parkingv1.StoredSpace{
		SpaceId: "P01",
		Type:    parkingv1.SpaceType_SPACE_TYPE_REGULAR,
	}

	state.Spaces["P01"] = space

	available := spaceView(state, space)

	if available.GetStatus() !=
		parkingv1.SpaceStatus_SPACE_STATUS_AVAILABLE ||
		available.ReservationId != nil {
		t.Fatal("expected available space")
	}

	state.Reservations["R0001"] =
		&parkingv1.StoredReservation{
			ReservationId: "R0001",
			SpaceId:       "P01",
			LicensePlate:  "1234567",
		}

	reserved := spaceView(state, space)

	if reserved.GetStatus() !=
		parkingv1.SpaceStatus_SPACE_STATUS_RESERVED ||
		reserved.GetReservationId() != "R0001" {
		t.Fatal("expected reserved space")
	}

	delete(state.Reservations, "R0001")

	released := spaceView(state, space)

	if released.GetStatus() !=
		parkingv1.SpaceStatus_SPACE_STATUS_AVAILABLE ||
		released.ReservationId != nil {
		t.Fatal("expected released space")
	}
}

func TestSpaceViewIndependence(t *testing.T) {
	state := NewState()

	space := &parkingv1.StoredSpace{
		SpaceId: "P01",
		Type:    parkingv1.SpaceType_SPACE_TYPE_REGULAR,
	}

	state.Spaces["P01"] = space

	result := spaceView(state, space)

	result.Type = parkingv1.SpaceType_SPACE_TYPE_ACCESSIBLE
	result.SpaceId = "P99"

	if space.GetSpaceId() != "P01" ||
		space.GetType() !=
			parkingv1.SpaceType_SPACE_TYPE_REGULAR {
		t.Fatal("returned result modified stored state")
	}
}
