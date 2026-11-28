package sm

import (
	"testing"

	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"
	"google.golang.org/protobuf/proto"
)

func TestValidateSnapshot(t *testing.T) {
	tests := []struct {
		name   string
		modify func(*parkingv1.Snapshot)
		valid  bool
	}{
		{
			"valid snapshot",
			func(s *parkingv1.Snapshot) {},
			true,
		},
		{
			"negative applied count",
			func(s *parkingv1.Snapshot) {
				s.Applied = -1
			},
			false,
		},
		{
			"missing state",
			func(s *parkingv1.Snapshot) {
				s.State = nil
			},
			false,
		},
		{
			"invalid space type",
			func(s *parkingv1.Snapshot) {
				s.State.Spaces["P01"].Type =
					parkingv1.SpaceType_SPACE_TYPE_UNSPECIFIED
			},
			false,
		},
		{
			"mismatched space ID",
			func(s *parkingv1.Snapshot) {
				s.State.Spaces["P01"].SpaceId = "P99"
			},
			false,
		},
		{
			"orphan reservation",
			func(s *parkingv1.Snapshot) {
				delete(s.State.Spaces, "P02")
			},
			false,
		},
		{
			"counter behind reservation ID",
			func(s *parkingv1.Snapshot) {
				s.State.LastReservationNumber = 0
			},
			false,
		},
		{
			"duplicate space reservation",
			func(s *parkingv1.Snapshot) {
				r := proto.Clone(
					s.State.Reservations["R0001"],
				).(*parkingv1.StoredReservation)

				r.ReservationId = "R0002"
				r.LicensePlate = "2222222"

				s.State.Reservations["R0002"] = r
				s.State.LastReservationNumber = 2
			},
			false,
		},
		{
			"duplicate vehicle reservation",
			func(s *parkingv1.Snapshot) {
				r := proto.Clone(
					s.State.Reservations["R0001"],
				).(*parkingv1.StoredReservation)

				r.ReservationId = "R0002"
				r.SpaceId = "P01"

				s.State.Reservations["R0002"] = r
				s.State.LastReservationNumber = 2
			},
			false,
		},
		{
			"invalid accessible reservation",
			func(s *parkingv1.Snapshot) {
				s.State.Reservations["R0001"].SpaceId = "P15"
			},
			false,
		},
		{
			"invalid expiration timestamp",
			func(s *parkingv1.Snapshot) {
				s.State.Reservations["R0001"].ExpirationTime = nil
			},
			false,
		},
		{
			"incorrect reservation duration",
			func(s *parkingv1.Snapshot) {
				s.State.Reservations["R0001"].
					ExpirationTime.Seconds++
			},
			false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			snapshot := TakeSnapshot(spaceFixture(t), 12)

			tc.modify(snapshot)

			before := proto.Clone(snapshot)

			err := ValidateSnapshot(snapshot)

			if (err == nil) != tc.valid {
				t.Fatalf(
					"validation error=%v, expected valid=%v",
					err, tc.valid,
				)
			}

			if !proto.Equal(before, snapshot) {
				t.Fatal("validation modified snapshot")
			}
		})
	}
}
