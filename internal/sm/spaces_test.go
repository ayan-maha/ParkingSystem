package sm

import (
	"testing"

	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"
)

// spaceFixture returns fresh state for each test.
func spaceFixture(t *testing.T) *parkingv1.State {
	t.Helper()

	state := NewState()

	err := prototext.Unmarshal([]byte(`
		spaces: {
			key: "P01"
			value: {
				space_id: "P01"
				type: SPACE_TYPE_REGULAR
			}
		}
		spaces: {
			key: "P02"
			value: {
				space_id: "P02"
				type: SPACE_TYPE_REGULAR
			}
		}
		spaces: {
			key: "P15"
			value: {
				space_id: "P15"
				type: SPACE_TYPE_ACCESSIBLE
			}
		}
		reservations: {
			key: "R0001"
			value: {
				reservation_id: "R0001"
				space_id: "P02"
				license_plate: "1234567"
				creation_time: {
					seconds: 1800000000
				}
				expiration_time: {
					seconds: 1800001800
				}
			}
		}
		last_reservation_number: 1
	`), state)

	if err != nil {
		t.Fatal(err)
	}

	return state
}

func TestEditSpaceCommands(t *testing.T) {
	tests := []struct {
		name    string
		command string
		code    parkingv1.ResultCode
		created bool
	}{
		{
			"create new space",
			`space_id: "P20"
			 create { type: SPACE_TYPE_REGULAR }`,
			parkingv1.ResultCode_RESULT_CODE_OK,
			true,
		},
		{
			"create existing space",
			`space_id: "P01"
			 create { type: SPACE_TYPE_REGULAR }`,
			parkingv1.ResultCode_RESULT_CODE_ALREADY_EXISTS,
			false,
		},
		{
			"invalid ID",
			`space_id: "ABC"
			 create { type: SPACE_TYPE_REGULAR }`,
			parkingv1.ResultCode_RESULT_CODE_INVALID_ARGUMENT,
			false,
		},
		{
			"invalid type",
			`space_id: "P20"
			 create { type: SPACE_TYPE_UNSPECIFIED }`,
			parkingv1.ResultCode_RESULT_CODE_INVALID_ARGUMENT,
			false,
		},
		{
			"missing action",
			`space_id: "P20"`,
			parkingv1.ResultCode_RESULT_CODE_INVALID_ARGUMENT,
			false,
		},
		{
			"put creates missing space",
			`space_id: "P20"
			 put { type: SPACE_TYPE_ACCESSIBLE }`,
			parkingv1.ResultCode_RESULT_CODE_OK,
			true,
		},
		{
			"put updates available space",
			`space_id: "P01"
			 put { type: SPACE_TYPE_ACCESSIBLE }`,
			parkingv1.ResultCode_RESULT_CODE_OK,
			false,
		},
		{
			"put reserved unchanged type",
			`space_id: "P02"
			 put { type: SPACE_TYPE_REGULAR }`,
			parkingv1.ResultCode_RESULT_CODE_OK,
			false,
		},
		{
			"put reserved changed type",
			`space_id: "P02"
			 put { type: SPACE_TYPE_ACCESSIBLE }`,
			parkingv1.ResultCode_RESULT_CODE_FAILED_PRECONDITION,
			false,
		},
		{
			"delete available space",
			`space_id: "P01" delete {}`,
			parkingv1.ResultCode_RESULT_CODE_OK,
			false,
		},
		{
			"delete reserved space",
			`space_id: "P02" delete {}`,
			parkingv1.ResultCode_RESULT_CODE_FAILED_PRECONDITION,
			false,
		},
		{
			"delete missing space",
			`space_id: "P99" delete {}`,
			parkingv1.ResultCode_RESULT_CODE_NOT_FOUND,
			false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			state := spaceFixture(t)
			before := proto.Clone(state)

			cmd := &parkingv1.EditSpaceCommand{}

			if err := prototext.Unmarshal(
				[]byte(tc.command), cmd,
			); err != nil {
				t.Fatal(err)
			}

			result := executeEditSpace(state, cmd)

			if result.GetCode() != tc.code {
				t.Fatalf(
					"code=%v, want %v: %s",
					result.GetCode(),
					tc.code,
					result.GetMessage(),
				)
			}

			if tc.code != parkingv1.ResultCode_RESULT_CODE_OK {
				if !proto.Equal(before, state) {
					t.Fatal("failed command modified state")
				}

				if result.GetValue() != nil {
					t.Fatal("failed command returned success data")
				}

				return
			}

			edit := result.GetEditSpace()

			if edit == nil || edit.GetCreated() != tc.created {
				t.Fatalf("unexpected edit result: %v", result)
			}

			if _, deleting :=
				cmd.GetAction().(*parkingv1.EditSpaceCommand_Delete); deleting {

				if _, exists := state.Spaces[cmd.GetSpaceId()]; exists {
					t.Fatal("space was not deleted")
				}

				if edit.GetSpace() != nil {
					t.Fatal("delete returned a space")
				}

			} else {
				expectedType := cmd.GetCreate().GetType()

				if cmd.GetPut() != nil {
					expectedType = cmd.GetPut().GetType()
				}

				stored := state.Spaces[cmd.GetSpaceId()]

				if stored == nil ||
					stored.GetType() != expectedType {
					t.Fatal("space was not stored correctly")
				}

				if !proto.Equal(
					edit.GetSpace(),
					spaceView(state, stored),
				) {
					t.Fatal("result differs from stored space")
				}
			}
		})
	}
}

func TestGetSpaceCommands(t *testing.T) {
	tests := []struct {
		id   string
		code parkingv1.ResultCode
	}{
		{"P01", parkingv1.ResultCode_RESULT_CODE_OK},
		{"P02", parkingv1.ResultCode_RESULT_CODE_OK},
		{"P15", parkingv1.ResultCode_RESULT_CODE_OK},
		{"P99", parkingv1.ResultCode_RESULT_CODE_NOT_FOUND},
		{"ABC", parkingv1.ResultCode_RESULT_CODE_INVALID_ARGUMENT},
	}

	for _, tc := range tests {
		t.Run(tc.id, func(t *testing.T) {
			state := spaceFixture(t)
			before := proto.Clone(state)

			result := executeGetSpace(
				state,
				&parkingv1.GetSpaceCommand{
					SpaceId: tc.id,
				},
			)

			if result.GetCode() != tc.code {
				t.Fatalf("unexpected result: %v", result)
			}

			if tc.code == parkingv1.ResultCode_RESULT_CODE_OK {
				expected := spaceView(state, state.Spaces[tc.id])

				if !proto.Equal(
					result.GetGetSpace().GetSpace(),
					expected,
				) {
					t.Fatal("unexpected returned space")
				}
			}

			if !proto.Equal(before, state) {
				t.Fatal("read command modified state")
			}
		})
	}
}

func TestListSpacesCommands(t *testing.T) {
	tests := []struct {
		name     string
		command  string
		expected []string
		code     parkingv1.ResultCode
	}{
		{
			"all spaces",
			``,
			[]string{"P01", "P02", "P15"},
			parkingv1.ResultCode_RESULT_CODE_OK,
		},
		{
			"regular spaces",
			`type: SPACE_TYPE_REGULAR`,
			[]string{"P01", "P02"},
			parkingv1.ResultCode_RESULT_CODE_OK,
		},
		{
			"accessible spaces",
			`type: SPACE_TYPE_ACCESSIBLE`,
			[]string{"P15"},
			parkingv1.ResultCode_RESULT_CODE_OK,
		},
		{
			"reserved spaces",
			`status: SPACE_STATUS_RESERVED`,
			[]string{"P02"},
			parkingv1.ResultCode_RESULT_CODE_OK,
		},
		{
			"available spaces",
			`status: SPACE_STATUS_AVAILABLE`,
			[]string{"P01", "P15"},
			parkingv1.ResultCode_RESULT_CODE_OK,
		},
		{
			"combined filters",
			`type: SPACE_TYPE_REGULAR
			 status: SPACE_STATUS_AVAILABLE`,
			[]string{"P01"},
			parkingv1.ResultCode_RESULT_CODE_OK,
		},
		{
			"no matches",
			`type: SPACE_TYPE_ACCESSIBLE
			 status: SPACE_STATUS_RESERVED`,
			nil,
			parkingv1.ResultCode_RESULT_CODE_OK,
		},
		{
			"invalid type filter",
			`type: SPACE_TYPE_UNSPECIFIED`,
			nil,
			parkingv1.ResultCode_RESULT_CODE_INVALID_ARGUMENT,
		},
		{
			"invalid status filter",
			`status: SPACE_STATUS_UNSPECIFIED`,
			nil,
			parkingv1.ResultCode_RESULT_CODE_INVALID_ARGUMENT,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			state := spaceFixture(t)
			before := proto.Clone(state)

			cmd := &parkingv1.ListSpacesCommand{}

			if err := prototext.Unmarshal(
				[]byte(tc.command), cmd,
			); err != nil {
				t.Fatal(err)
			}

			result := executeListSpaces(state, cmd)

			if result.GetCode() != tc.code {
				t.Fatalf("unexpected result: %v", result)
			}

			if !proto.Equal(before, state) {
				t.Fatal("list command modified state")
			}

			if tc.code != parkingv1.ResultCode_RESULT_CODE_OK {
				return
			}

			if result.GetListSpaces() == nil {
				t.Fatal("missing list result")
			}

			spaces := result.GetListSpaces().GetSpaces()

			if len(spaces) != len(tc.expected) {
				t.Fatalf(
					"got %d spaces, want %d",
					len(spaces),
					len(tc.expected),
				)
			}

			for i, id := range tc.expected {
				if spaces[i].GetSpaceId() != id {
					t.Fatalf(
						"position %d: got %s, want %s",
						i,
						spaces[i].GetSpaceId(),
						id,
					)
				}
			}
		})
	}
}
