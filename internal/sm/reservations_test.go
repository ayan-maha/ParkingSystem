package sm

import (
	"testing"
	"time"

	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"
)

func TestCreateReservationCommands(t *testing.T) {

	tests := []struct {
		name           string
		input          string
		code           parkingv1.ResultCode
		expectedSpaces []string
	}{
		{
			"manual reservation",
			`reservations {
				license_plate: "1111111"
				space_id: "P01"
			}`,
			parkingv1.ResultCode_RESULT_CODE_OK,
			[]string{"P01"},
		},
		{
			"automatic reservation",
			`reservations {
				license_plate: "1111111"
			}`,
			parkingv1.ResultCode_RESULT_CODE_OK,
			[]string{"P01"},
		},
		{
			"accessible reservation with permit",
			`reservations {
				license_plate: "1111111"
				space_id: "P15"
				has_accessible_permit: true
			}`,
			parkingv1.ResultCode_RESULT_CODE_OK,
			[]string{"P15"},
		},
		{
			"accessible reservation without permit",
			`reservations {
				license_plate: "1111111"
				space_id: "P15"
			}`,
			parkingv1.ResultCode_RESULT_CODE_PERMISSION_DENIED,
			nil,
		},
		{
			"reserved space",
			`reservations {
				license_plate: "1111111"
				space_id: "P02"
			}`,
			parkingv1.ResultCode_RESULT_CODE_FAILED_PRECONDITION,
			nil,
		},
		{
			"missing space",
			`reservations {
				license_plate: "1111111"
				space_id: "P99"
			}`,
			parkingv1.ResultCode_RESULT_CODE_NOT_FOUND,
			nil,
		},
		{
			"vehicle already has reservation",
			`reservations {
				license_plate: "1234567"
				space_id: "P01"
			}`,
			parkingv1.ResultCode_RESULT_CODE_ALREADY_EXISTS,
			nil,
		},
		{
			"empty plate",
			`reservations {
				license_plate: ""
			}`,
			parkingv1.ResultCode_RESULT_CODE_INVALID_ARGUMENT,
			nil,
		},
		{
			"invalid space ID",
			`reservations {
				license_plate: "1111111"
				space_id: "ABC"
			}`,
			parkingv1.ResultCode_RESULT_CODE_INVALID_ARGUMENT,
			nil,
		},
		{
			"empty reservation group",
			``,
			parkingv1.ResultCode_RESULT_CODE_INVALID_ARGUMENT,
			nil,
		},
		{
			"successful manual group",
			`reservations {
				license_plate: "1111111"
				space_id: "P15"
				has_accessible_permit: true
			}
			reservations {
				license_plate: "2222222"
				space_id: "P01"
			}`,
			parkingv1.ResultCode_RESULT_CODE_OK,
			[]string{"P15", "P01"},
		},
		{
			"automatic group with accessible fallback",
			`reservations {
				license_plate: "1111111"
			}
			reservations {
				license_plate: "2222222"
				has_accessible_permit: true
			}`,
			parkingv1.ResultCode_RESULT_CODE_OK,
			[]string{"P01", "P15"},
		},
		{
			"duplicate plates",
			`reservations {
				license_plate: "1111111"
				space_id: "P01"
			}
			reservations {
				license_plate: "1111111"
				space_id: "P15"
				has_accessible_permit: true
			}`,
			parkingv1.ResultCode_RESULT_CODE_INVALID_ARGUMENT,
			nil,
		},
		{
			"duplicate requested spaces",
			`reservations {
				license_plate: "1111111"
				space_id: "P01"
			}
			reservations {
				license_plate: "2222222"
				space_id: "P01"
			}`,
			parkingv1.ResultCode_RESULT_CODE_INVALID_ARGUMENT,
			nil,
		},
		{
			"last group item conflicts",
			`reservations {
				license_plate: "1111111"
				space_id: "P01"
			}
			reservations {
				license_plate: "2222222"
				space_id: "P02"
			}`,
			parkingv1.ResultCode_RESULT_CODE_FAILED_PRECONDITION,
			nil,
		},
		{
			"last group item missing space",
			`reservations {
				license_plate: "1111111"
				space_id: "P01"
			}
			reservations {
				license_plate: "2222222"
				space_id: "P99"
			}`,
			parkingv1.ResultCode_RESULT_CODE_NOT_FOUND,
			nil,
		},
		{
			"last group item forbidden",
			`reservations {
				license_plate: "1111111"
				space_id: "P01"
			}
			reservations {
				license_plate: "2222222"
				space_id: "P15"
			}`,
			parkingv1.ResultCode_RESULT_CODE_PERMISSION_DENIED,
			nil,
		},
		{
			"insufficient capacity",
			`reservations {
				license_plate: "1111111"
			}
			reservations {
				license_plate: "2222222"
			}`,
			parkingv1.ResultCode_RESULT_CODE_FAILED_PRECONDITION,
			nil,
		},
		{
			"last vehicle already reserved",
			`reservations {
				license_plate: "1111111"
				space_id: "P01"
			}
			reservations {
				license_plate: "1234567"
				has_accessible_permit: true
				space_id: "P15"
			}`,
			parkingv1.ResultCode_RESULT_CODE_ALREADY_EXISTS,
			nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {

			state := spaceFixture(t)
			before := proto.Clone(state).(*parkingv1.State)

			cmd := &parkingv1.CreateReservationsCommand{}

			err := prototext.Unmarshal(
				[]byte(tc.input+`
					creation_time {
						seconds: 1800000100
					}
				`),
				cmd,
			)

			if err != nil {
				t.Fatal(err)
			}

			result := executeCreateReservations(state, cmd)

			if result.GetCode() != tc.code {
				t.Fatalf(
					"code=%v, want %v: %s",
					result.GetCode(),
					tc.code,
					result.GetMessage(),
				)
			}

			if tc.code != parkingv1.ResultCode_RESULT_CODE_OK {

				// Failed commands must not change ANY state,
				// including the reservation ID counter.
				if !proto.Equal(before, state) {
					t.Fatal("failed command modified state")
				}

				if result.GetValue() != nil {
					t.Fatal("failed command returned partial results")
				}

				return
			}

			reservations :=
				result.GetCreateReservations().GetReservations()

			if len(reservations) != len(tc.expectedSpaces) {
				t.Fatal("incorrect reservation count")
			}

			if state.LastReservationNumber !=
				before.LastReservationNumber+
					uint64(len(reservations)) {
				t.Fatal("incorrect reservation counter")
			}

			if len(state.Reservations) !=
				len(before.Reservations)+len(reservations) {
				t.Fatal("incorrect stored reservation count")
			}

			ids := make(map[string]bool)

			for i, reservation := range reservations {

				if reservation.GetSpaceId() != tc.expectedSpaces[i] {
					t.Fatalf(
						"space=%s, want %s",
						reservation.GetSpaceId(),
						tc.expectedSpaces[i],
					)
				}

				id := reservation.GetReservationId()

				if id == "" || ids[id] {
					t.Fatal("invalid or duplicate reservation ID")
				}

				ids[id] = true

				if !proto.Equal(
					reservation.GetCreationTime(),
					cmd.GetCreationTime(),
				) {
					t.Fatal("incorrect creation timestamp")
				}

				duration :=
					reservation.GetExpirationTime().AsTime().Sub(
						reservation.GetCreationTime().AsTime(),
					)

				if duration != 30*time.Minute {
					t.Fatal("incorrect reservation duration")
				}

				stored := state.Reservations[id]

				if stored == nil ||
					!proto.Equal(
						reservation,
						reservationView(stored),
					) {
					t.Fatal("reservation was not stored correctly")
				}

				space := spaceView(
					state,
					state.Spaces[reservation.GetSpaceId()],
				)

				if space.GetStatus() !=
					parkingv1.SpaceStatus_SPACE_STATUS_RESERVED ||
					space.GetReservationId() != id {
					t.Fatal("space was not reserved correctly")
				}
			}
		})
	}
}

func TestGetReservationCommands(t *testing.T) {

	tests := []struct {
		id   string
		code parkingv1.ResultCode
	}{
		{"R0001", parkingv1.ResultCode_RESULT_CODE_OK},
		{"R9999", parkingv1.ResultCode_RESULT_CODE_NOT_FOUND},
		{"ABC", parkingv1.ResultCode_RESULT_CODE_INVALID_ARGUMENT},
	}

	for _, tc := range tests {
		t.Run(tc.id, func(t *testing.T) {

			state := spaceFixture(t)
			before := proto.Clone(state)

			result := executeGetReservation(
				state,
				&parkingv1.GetReservationCommand{
					ReservationId: tc.id,
				},
			)

			if result.GetCode() != tc.code {
				t.Fatalf("unexpected result: %v", result)
			}

			if tc.code == parkingv1.ResultCode_RESULT_CODE_OK {
				if !proto.Equal(
					result.GetGetReservation().GetReservation(),
					reservationView(state.Reservations[tc.id]),
				) {
					t.Fatal("incorrect reservation result")
				}
			}

			if !proto.Equal(before, state) {
				t.Fatal("read command modified state")
			}
		})
	}
}

func TestCancelReservationCommands(t *testing.T) {

	tests := []struct {
		id   string
		code parkingv1.ResultCode
	}{
		{"R0001", parkingv1.ResultCode_RESULT_CODE_OK},
		{"R9999", parkingv1.ResultCode_RESULT_CODE_NOT_FOUND},
		{"ABC", parkingv1.ResultCode_RESULT_CODE_INVALID_ARGUMENT},
	}

	for _, tc := range tests {
		t.Run(tc.id, func(t *testing.T) {

			state := spaceFixture(t)
			before := proto.Clone(state).(*parkingv1.State)

			result := executeCancelReservation(
				state,
				&parkingv1.CancelReservationCommand{
					ReservationId: tc.id,
				},
			)

			if result.GetCode() != tc.code {
				t.Fatalf("unexpected result: %v", result)
			}

			if tc.code != parkingv1.ResultCode_RESULT_CODE_OK {

				if !proto.Equal(before, state) {
					t.Fatal("failed cancellation modified state")
				}

				return
			}

			if _, exists := state.Reservations[tc.id]; exists {
				t.Fatal("reservation was not removed")
			}

			space := spaceView(state, state.Spaces["P02"])

			if space.GetStatus() !=
				parkingv1.SpaceStatus_SPACE_STATUS_AVAILABLE {
				t.Fatal("parking space was not released")
			}

			if state.LastReservationNumber !=
				before.LastReservationNumber {
				t.Fatal("cancellation modified reservation counter")
			}
		})
	}
}
