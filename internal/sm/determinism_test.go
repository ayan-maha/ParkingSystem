package sm

import (
	"testing"

	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"
	"google.golang.org/protobuf/proto"
)

func TestDeterministicReplay(t *testing.T) {

	commands := []string{
		`edit_space {
			space_id: "P10"
			create { type: SPACE_TYPE_REGULAR }
		}`,
		`edit_space {
			space_id: "P2"
			create { type: SPACE_TYPE_REGULAR }
		}`,
		`edit_space {
			space_id: "P02"
			create { type: SPACE_TYPE_REGULAR }
		}`,
		`edit_space {
			space_id: "P15"
			create { type: SPACE_TYPE_ACCESSIBLE }
		}`,
		`create_reservations {
			creation_time { seconds: 1800000000 }
			reservations {
				license_plate: "1111111"
			}
			reservations {
				license_plate: "2222222"
			}
		}`,
		`list_spaces {}`,
		`get_parking_stats {}`,
		`cancel_reservation {
			reservation_id: "R0001"
		}`,
		`create_reservations {
			creation_time { seconds: 1800000100 }
			reservations {
				license_plate: "3333333"
			}
		}`,
		`expire_reservations {
			cutoff_time { seconds: 1800001800 }
		}`,
		`get_parking_stats {}`,
		`expire_reservations {
			cutoff_time { seconds: 1800001900 }
		}`,
		`list_spaces {}`,
	}

	for run := 0; run < 50; run++ {

		a := NewState()
		b := NewState()

		for i, text := range commands {

			cmdA := parseCommand(t, text)
			cmdB := parseCommand(t, text)

			resultA := Execute(a, cmdA)
			resultB := Execute(b, cmdB)

			if resultA.GetCode() !=
				parkingv1.ResultCode_RESULT_CODE_OK {
				t.Fatalf("command %d failed: %v", i, resultA)
			}

			if !proto.Equal(resultA, resultB) {
				t.Fatalf(
					"run %d command %d produced different results",
					run, i,
				)
			}

			if !proto.Equal(a, b) {
				t.Fatalf(
					"run %d command %d produced different states",
					run, i,
				)
			}
		}

		if len(a.Spaces) != 4 ||
			len(a.Reservations) != 0 ||
			a.LastReservationNumber != 3 {
			t.Fatalf("unexpected final state: %v", a)
		}
	}
}
