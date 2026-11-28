package sm

import (
	"testing"

	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"
)

func parseCommand(
	t *testing.T,
	text string,
) *parkingv1.Command {

	t.Helper()

	cmd := &parkingv1.Command{}

	if err := prototext.Unmarshal([]byte(text), cmd); err != nil {
		t.Fatal(err)
	}

	return cmd
}

func parseResult(
	t *testing.T,
	text string,
) *parkingv1.Result {

	t.Helper()

	result := &parkingv1.Result{}

	if err := prototext.Unmarshal([]byte(text), result); err != nil {
		t.Fatal(err)
	}

	return result
}

func TestExecuteCommands(t *testing.T) {

	tests := []struct {
		name      string
		command   string
		expected  string
		unchanged bool
	}{
		{
			"list spaces",
			`list_spaces {
				type: SPACE_TYPE_ACCESSIBLE
			}`,
			`list_spaces {
				spaces {
					space_id: "P15"
					type: SPACE_TYPE_ACCESSIBLE
					status: SPACE_STATUS_AVAILABLE
				}
			}`,
			true,
		},
		{
			"get reserved space",
			`get_space {
				space_id: "P02"
			}`,
			`get_space {
				space {
					space_id: "P02"
					type: SPACE_TYPE_REGULAR
					status: SPACE_STATUS_RESERVED
					reservation_id: "R0001"
				}
			}`,
			true,
		},
		{
			"create space",
			`edit_space {
				space_id: "P20"
				create {
					type: SPACE_TYPE_REGULAR
				}
			}`,
			`edit_space {
				created: true
				space {
					space_id: "P20"
					type: SPACE_TYPE_REGULAR
					status: SPACE_STATUS_AVAILABLE
				}
			}`,
			false,
		},
		{
			"create reservation",
			`create_reservations {
				creation_time {
					seconds: 1800000100
				}
				reservations {
					license_plate: "1111111"
					space_id: "P01"
				}
			}`,
			`create_reservations {
				reservations {
					reservation_id: "R0002"
					space_id: "P01"
					license_plate: "1111111"
					creation_time {
						seconds: 1800000100
					}
					expiration_time {
						seconds: 1800001900
					}
				}
			}`,
			false,
		},
		{
			"get reservation",
			`get_reservation {
				reservation_id: "R0001"
			}`,
			`get_reservation {
				reservation {
					reservation_id: "R0001"
					space_id: "P02"
					license_plate: "1234567"
					creation_time {
						seconds: 1800000000
					}
					expiration_time {
						seconds: 1800001800
					}
				}
			}`,
			true,
		},
		{
			"cancel reservation",
			`cancel_reservation {
				reservation_id: "R0001"
			}`,
			`cancel_reservation {}`,
			false,
		},
		{
			"get statistics",
			`get_parking_stats {}`,
			`get_parking_stats {
				stats {
					total_spaces: 3
					available_spaces: 2
					reserved_spaces: 1
					regular_spaces: 2
					accessible_spaces: 1
				}
			}`,
			true,
		},
		{
			"expire reservation",
			`expire_reservations {
				cutoff_time {
					seconds: 1800001800
				}
			}`,
			`expire_reservations {
				reservation_ids: "R0001"
			}`,
			false,
		},
		{
			"missing space",
			`get_space {
				space_id: "P99"
			}`,
			`code: RESULT_CODE_NOT_FOUND
			 message: "parking space not found"`,
			true,
		},
		{
			"missing command kind",
			``,
			`code: RESULT_CODE_INVALID_ARGUMENT
			 message: "unknown or missing command kind"`,
			true,
		},
		{
			"failed group reservation",
			`create_reservations {
				creation_time {
					seconds: 1800000100
				}
				reservations {
					license_plate: "1111111"
					space_id: "P01"
				}
				reservations {
					license_plate: "2222222"
					space_id: "P02"
				}
			}`,
			`code: RESULT_CODE_FAILED_PRECONDITION
			 message: "parking space already reserved"`,
			true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {

			state := spaceFixture(t)
			before := proto.Clone(state)

			cmd := parseCommand(t, tc.command)
			expected := parseResult(t, tc.expected)

			commandBefore := proto.Clone(cmd)

			actual := Execute(state, cmd)

			if !proto.Equal(actual, expected) {
				t.Fatalf(
					"result:\n%s\nexpected:\n%s",
					prototext.Format(actual),
					prototext.Format(expected),
				)
			}

			if !proto.Equal(commandBefore, cmd) {
				t.Fatal("Execute modified its command")
			}

			if tc.unchanged && !proto.Equal(before, state) {
				t.Fatal("command unexpectedly modified state")
			}

			if !tc.unchanged && proto.Equal(before, state) {
				t.Fatal("successful write did not modify state")
			}
		})
	}
}

func TestExecuteNilCommand(t *testing.T) {
	state := spaceFixture(t)
	before := proto.Clone(state)

	result := Execute(state, nil)

	if result.GetCode() !=
		parkingv1.ResultCode_RESULT_CODE_INVALID_ARGUMENT {
		t.Fatal(result)
	}

	if !proto.Equal(before, state) {
		t.Fatal("nil command modified state")
	}
}

func TestExecuteNilState(t *testing.T) {
	result := Execute(nil, &parkingv1.Command{})

	if result.GetCode() !=
		parkingv1.ResultCode_RESULT_CODE_INTERNAL {
		t.Fatal(result)
	}
}
