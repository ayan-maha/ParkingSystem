package sm

import (
	"testing"

	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"
)

func TestParkingStatsCommands(t *testing.T) {

	tests := []struct {
		name     string
		setup    func(*testing.T) *parkingv1.State
		expected string
	}{
		{
			"empty parking lot",
			func(t *testing.T) *parkingv1.State {
				return NewState()
			},
			``,
		},
		{
			"parking lot with active reservation",
			spaceFixture,
			`total_spaces: 3
			 available_spaces: 2
			 reserved_spaces: 1
			 regular_spaces: 2
			 accessible_spaces: 1`,
		},
		{
			"after cancellation",
			func(t *testing.T) *parkingv1.State {

				state := spaceFixture(t)

				result := executeCancelReservation(
					state,
					&parkingv1.CancelReservationCommand{
						ReservationId: "R0001",
					},
				)

				if result.GetCode() !=
					parkingv1.ResultCode_RESULT_CODE_OK {
					t.Fatal(result)
				}

				return state
			},
			`total_spaces: 3
			 available_spaces: 3
			 reserved_spaces: 0
			 regular_spaces: 2
			 accessible_spaces: 1`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {

			state := tc.setup(t)
			before := proto.Clone(state)

			expected := &parkingv1.ParkingStats{}

			if err := prototext.Unmarshal(
				[]byte(tc.expected),
				expected,
			); err != nil {
				t.Fatal(err)
			}

			result := executeGetParkingStats(
				state,
				&parkingv1.GetParkingStatsCommand{},
			)

			if result.GetCode() !=
				parkingv1.ResultCode_RESULT_CODE_OK {
				t.Fatal(result)
			}

			actual := result.GetGetParkingStats().GetStats()

			if !proto.Equal(actual, expected) {
				t.Fatalf(
					"stats=%v, want %v",
					actual,
					expected,
				)
			}

			if !proto.Equal(before, state) {
				t.Fatal("statistics command modified state")
			}
		})
	}
}
