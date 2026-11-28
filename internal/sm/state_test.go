package sm

import (
	"testing"
	"time"

	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestNewState(t *testing.T) {
	state := NewState()

	if state == nil {
		t.Fatal("state is nil")
	}

	if state.Spaces == nil {
		t.Fatal("spaces map is nil")
	}

	if state.Reservations == nil {
		t.Fatal("reservations map is nil")
	}

	if len(state.Spaces) != 0 ||
		len(state.Reservations) != 0 ||
		state.LastReservationNumber != 0 {
		t.Fatal("initial state must be empty")
	}
}

func TestRestoreEmpty(t *testing.T) {
	state, applied := Restore(nil)

	if !proto.Equal(state, NewState()) {
		t.Fatal("expected empty state")
	}

	if applied != 0 {
		t.Fatalf("applied=%d, want 0", applied)
	}
}

func TestSnapshotRoundTrip(t *testing.T) {
	state := NewState()

	state.Spaces["P01"] = &parkingv1.StoredSpace{
		SpaceId: "P01",
		Type:    parkingv1.SpaceType_SPACE_TYPE_REGULAR,
	}

	created := time.Date(
		2026, 11, 28, 10, 0, 0, 0, time.UTC,
	)

	state.Reservations["R0001"] =
		&parkingv1.StoredReservation{
			ReservationId: "R0001",
			SpaceId:       "P01",
			LicensePlate:  "1234567",
			CreationTime:  timestamppb.New(created),
			ExpirationTime: timestamppb.New(
				created.Add(30 * time.Minute),
			),
		}

	state.LastReservationNumber = 1

	snapshot := TakeSnapshot(state, 12)

	restored, applied := Restore(snapshot)

	if applied != 12 {
		t.Fatalf("applied=%d, want 12", applied)
	}

	if !proto.Equal(state, restored) {
		t.Fatal("restored state differs from original")
	}
}

func TestSnapshotIndependence(t *testing.T) {
	state := NewState()

	state.Spaces["P01"] = &parkingv1.StoredSpace{
		SpaceId: "P01",
		Type:    parkingv1.SpaceType_SPACE_TYPE_REGULAR,
	}

	snapshot := TakeSnapshot(state, 1)

	// Changing the live state must not modify the snapshot.
	state.Spaces["P01"].Type =
		parkingv1.SpaceType_SPACE_TYPE_ACCESSIBLE

	if snapshot.State.Spaces["P01"].GetType() !=
		parkingv1.SpaceType_SPACE_TYPE_REGULAR {
		t.Fatal("snapshot changed with live state")
	}

	restored, _ := Restore(snapshot)

	// Changing restored state must not modify the snapshot.
	delete(restored.Spaces, "P01")

	if _, exists := snapshot.State.Spaces["P01"]; !exists {
		t.Fatal("restored state shares snapshot data")
	}
}

func TestRestoreInitializesMaps(t *testing.T) {
	snapshot := &parkingv1.Snapshot{
		State:   &parkingv1.State{},
		Applied: 0,
	}

	state, _ := Restore(snapshot)

	if state.Spaces == nil ||
		state.Reservations == nil {
		t.Fatal("restored maps must be initialized")
	}
}
