package executor

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"
)

func TestStartupFromSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "snapshot.textproto")

	data := []byte(`
		applied: 12

		state {
			spaces {
				key: "P01"
				value {
					space_id: "P01"
					type: SPACE_TYPE_REGULAR
				}
			}

			last_reservation_number: 5
		}
	`)

	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}

	e, err := NewFromSnapshotFile(path)

	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())

	go e.Run(ctx)

	defer func() {
		cancel()
		<-e.stopped
	}()

	// Command 13: verify restored space.
	read := submit(t, e, cmd(t, `
		get_space {
			space_id: "P01"
		}
	`))

	if read.GetCode() !=
		parkingv1.ResultCode_RESULT_CODE_OK {
		t.Fatal(read)
	}

	// Command 14: verify reservation counter continuation.
	created := submit(t, e, cmd(t, `
		create_reservations {
			creation_time { seconds: 1800000000 }

			reservations {
				license_plate: "1111111"
				space_id: "P01"
			}
		}
	`))

	if created.GetCode() !=
		parkingv1.ResultCode_RESULT_CODE_OK {
		t.Fatal(created)
	}

	reservation :=
		created.GetCreateReservations().GetReservations()[0]

	if reservation.GetReservationId() != "R0006" {
		t.Fatal("reservation counter was not restored")
	}

	// Command 15: failed read still counts as executed.
	failed := submit(t, e, cmd(t, `
		get_space {
			space_id: "P99"
		}
	`))

	if failed.GetCode() !=
		parkingv1.ResultCode_RESULT_CODE_NOT_FOUND {
		t.Fatal(failed)
	}

	// Stop before directly inspecting executor-owned fields.
	cancel()
	<-e.stopped

	if e.applied != 15 {
		t.Fatalf("applied=%d, want 15", e.applied)
	}

	if e.state.LastReservationNumber != 6 {
		t.Fatal("incorrect final reservation counter")
	}
}

func TestStartupEmpty(t *testing.T) {
	e, err := NewFromSnapshotFile("")

	if err != nil {
		t.Fatal(err)
	}

	if len(e.state.Spaces) != 0 ||
		len(e.state.Reservations) != 0 ||
		e.applied != 0 ||
		e.state.LastReservationNumber != 0 {
		t.Fatal("expected empty initial state")
	}
}

func TestStartupInvalidSnapshot(t *testing.T) {
	tests := []struct {
		name string
		data string
	}{
		{
			"invalid protobuf",
			"this is not protobuf text",
		},
		{
			"negative applied count",
			`applied: -1 state {}`,
		},
		{
			"missing state",
			`applied: 12`,
		},
		{
			"invalid space",
			`state {
				spaces {
					key: "P01"
					value {
						space_id: "ABC"
					}
				}
			}`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(
				t.TempDir(),
				"invalid.textproto",
			)

			if err := os.WriteFile(
				path, []byte(tc.data), 0600,
			); err != nil {
				t.Fatal(err)
			}

			e, err := NewFromSnapshotFile(path)

			if err == nil || e != nil {
				t.Fatal("invalid snapshot was accepted")
			}
		})
	}
}

func TestStartupMissingSnapshotFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.textproto")

	e, err := NewFromSnapshotFile(path)

	if err == nil || e != nil {
		t.Fatal("missing snapshot file was accepted")
	}
}
