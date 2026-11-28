package sm

import (
	"slices"
	"testing"

	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"
)

func TestExpireReservationCommands(t *testing.T) {

	tests := []struct {
		name    string
		command string
		code    parkingv1.ResultCode
		expired []string
	}{
		{
			"before expiration",
			`cutoff_time { seconds: 1800001799 }`,
			parkingv1.ResultCode_RESULT_CODE_OK,
			nil,
		},
		{
			"exact expiration time",
			`cutoff_time { seconds: 1800001800 }`,
			parkingv1.ResultCode_RESULT_CODE_OK,
			[]string{"R0001"},
		},
		{
			"after expiration",
			`cutoff_time { seconds: 1800001801 }`,
			parkingv1.ResultCode_RESULT_CODE_OK,
			[]string{"R0001"},
		},
		{
			"missing cutoff",
			``,
			parkingv1.ResultCode_RESULT_CODE_INVALID_ARGUMENT,
			nil,
		},
		{
			"invalid cutoff",
			`cutoff_time {
				seconds: 1800001800
				nanos: 1000000000
			}`,
			parkingv1.ResultCode_RESULT_CODE_INVALID_ARGUMENT,
			nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {

			state := spaceFixture(t)
			before := proto.Clone(state).(*parkingv1.State)

			cmd := &parkingv1.ExpireReservationsCommand{}

			if err := prototext.Unmarshal(
				[]byte(tc.command),
				cmd,
			); err != nil {
				t.Fatal(err)
			}

			result := executeExpireReservations(state, cmd)

			if result.GetCode() != tc.code {
				t.Fatalf(
					"code=%v, want %v",
					result.GetCode(),
					tc.code,
				)
			}

			if tc.code != parkingv1.ResultCode_RESULT_CODE_OK {

				if !proto.Equal(before, state) {
					t.Fatal("failed expiration modified state")
				}

				return
			}

			actual := result.GetExpireReservations().
				GetReservationIds()

			if !slices.Equal(actual, tc.expired) {
				t.Fatalf(
					"expired=%v, want %v",
					actual,
					tc.expired,
				)
			}

			if state.LastReservationNumber !=
				before.LastReservationNumber {
				t.Fatal("expiration modified reservation counter")
			}

			if len(tc.expired) == 0 {

				if !proto.Equal(before, state) {
					t.Fatal("unexpected state modification")
				}

			} else {

				if len(state.Reservations) != 0 {
					t.Fatal("expired reservation was not removed")
				}

				space := spaceView(
					state,
					state.Spaces["P02"],
				)

				if space.GetStatus() !=
					parkingv1.SpaceStatus_SPACE_STATUS_AVAILABLE {
					t.Fatal("expired reservation did not release space")
				}
			}
		})
	}
}

func TestExpirationDeterministicOrder(t *testing.T) {

	state := spaceFixture(t)

	create := &parkingv1.CreateReservationsCommand{}

	if err := prototext.Unmarshal([]byte(`
		creation_time { seconds: 1800000100 }

		reservations {
			license_plate: "1111111"
			space_id: "P01"
		}

		reservations {
			license_plate: "2222222"
			space_id: "P15"
			has_accessible_permit: true
		}
	`), create); err != nil {
		t.Fatal(err)
	}

	created := executeCreateReservations(state, create)

	if created.GetCode() !=
		parkingv1.ResultCode_RESULT_CODE_OK {
		t.Fatal(created)
	}

	cmd := &parkingv1.ExpireReservationsCommand{}

	if err := prototext.Unmarshal([]byte(`
		cutoff_time { seconds: 1800001900 }
	`), cmd); err != nil {
		t.Fatal(err)
	}

	expected := []string{
		"R0001", "R0002", "R0003",
	}

	for i := 0; i < 100; i++ {

		copyState := proto.Clone(state).(*parkingv1.State)

		result := executeExpireReservations(copyState, cmd)

		if result.GetCode() !=
			parkingv1.ResultCode_RESULT_CODE_OK {
			t.Fatal(result)
		}

		actual := result.GetExpireReservations().
			GetReservationIds()

		if !slices.Equal(actual, expected) {
			t.Fatalf(
				"expired=%v, want %v",
				actual,
				expected,
			)
		}

		if len(copyState.Reservations) != 0 {
			t.Fatal("reservations were not removed")
		}

		if copyState.LastReservationNumber != 3 {
			t.Fatal("incorrect reservation counter")
		}
	}
}

func TestExpirationIdempotence(t *testing.T) {

	state := spaceFixture(t)

	cmd := &parkingv1.ExpireReservationsCommand{}

	if err := prototext.Unmarshal([]byte(`
		cutoff_time { seconds: 1800001800 }
	`), cmd); err != nil {
		t.Fatal(err)
	}

	first := executeExpireReservations(state, cmd)

	if first.GetCode() !=
		parkingv1.ResultCode_RESULT_CODE_OK ||
		len(first.GetExpireReservations().GetReservationIds()) != 1 {
		t.Fatal("first expiration failed")
	}

	before := proto.Clone(state)

	second := executeExpireReservations(state, cmd)

	if second.GetCode() !=
		parkingv1.ResultCode_RESULT_CODE_OK ||
		len(second.GetExpireReservations().GetReservationIds()) != 0 {
		t.Fatal("repeated expiration failed")
	}

	if !proto.Equal(before, state) {
		t.Fatal("repeated expiration modified state")
	}
}
