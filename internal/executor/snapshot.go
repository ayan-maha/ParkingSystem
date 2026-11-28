package executor

import (
	"fmt"
	"os"

	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"
	"github.com/ayan-maha/ParkingSystem/internal/sm"
	"google.golang.org/protobuf/encoding/prototext"
)

// NewFromSnapshotFile initializes an executor from a
// protobuf text-format snapshot.
//
// An empty path means that the system starts empty.
func NewFromSnapshotFile(path string) (*Executor, error) {
	if path == "" {
		return New(sm.NewState()), nil
	}

	data, err := os.ReadFile(path)

	if err != nil {
		return nil, fmt.Errorf("read snapshot: %w", err)
	}

	snapshot := &parkingv1.Snapshot{}

	if err := prototext.Unmarshal(data, snapshot); err != nil {
		return nil, fmt.Errorf("parse snapshot: %w", err)
	}

	if err := sm.ValidateSnapshot(snapshot); err != nil {
		return nil, fmt.Errorf("validate snapshot: %w", err)
	}

	state, applied := sm.Restore(snapshot)

	e := New(state)
	e.applied = applied

	return e, nil
}
