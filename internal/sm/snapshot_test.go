package sm

import (
	"os"
	"path/filepath"
	"testing"

	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"
)

func TestSnapshotFileRoundTrip(t *testing.T) {

	original := spaceFixture(t)

	snapshot := TakeSnapshot(original, 12)

	data, err := prototext.MarshalOptions{
		Multiline: true,
		Indent:    "  ",
	}.Marshal(snapshot)

	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(
		t.TempDir(),
		"snapshot.textproto",
	)

	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}

	loadedData, err := os.ReadFile(path)

	if err != nil {
		t.Fatal(err)
	}

	loaded := &parkingv1.Snapshot{}

	if err := prototext.Unmarshal(
		loadedData, loaded,
	); err != nil {
		t.Fatal(err)
	}

	if !proto.Equal(snapshot, loaded) {
		t.Fatal("serialized snapshot differs from original")
	}

	restored, applied := Restore(loaded)

	if applied != 12 {
		t.Fatalf("applied=%d, want 12", applied)
	}

	if !proto.Equal(original, restored) {
		t.Fatal("restored state differs from original")
	}

	commands := []string{
		`create_reservations {
			creation_time { seconds: 1800000100 }

			reservations {
				license_plate: "1111111"
				space_id: "P01"
			}
		}`,
		`cancel_reservation {
			reservation_id: "R0001"
		}`,
		`get_parking_stats {}`,
		`list_spaces {}`,
		`expire_reservations {
			cutoff_time { seconds: 1800001900 }
		}`,
	}

	for i, text := range commands {

		cmd := parseCommand(t, text)

		a := Execute(original, cmd)
		b := Execute(restored, cmd)

		if a.GetCode() !=
			parkingv1.ResultCode_RESULT_CODE_OK {
			t.Fatalf("command %d failed: %v", i, a)
		}

		if !proto.Equal(a, b) {
			t.Fatalf(
				"command %d: different results after restore",
				i,
			)
		}

		if !proto.Equal(original, restored) {
			t.Fatalf(
				"command %d: different states after restore",
				i,
			)
		}
	}

	if restored.LastReservationNumber != 2 {
		t.Fatal("reservation counter was not preserved")
	}

	if len(restored.Reservations) != 0 {
		t.Fatal("expected no active reservations")
	}
}
