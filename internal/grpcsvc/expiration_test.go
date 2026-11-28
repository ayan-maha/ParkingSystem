package grpcsvc

import (
	"context"
	"testing"
	"time"

	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"
	"github.com/ayan-maha/ParkingSystem/internal/executor"
	"github.com/ayan-maha/ParkingSystem/internal/sm"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestPeriodicExpirationWithoutRequests(t *testing.T) {
	state := sm.NewState()

	now := time.Now().UTC()

	state.Spaces["P01"] = &parkingv1.StoredSpace{
		SpaceId: "P01",
		Type:    parkingv1.SpaceType_SPACE_TYPE_REGULAR,
	}

	state.Reservations["R0001"] = &parkingv1.StoredReservation{
		ReservationId: "R0001",
		SpaceId:       "P01",
		LicensePlate:  "1234567",
		CreationTime: timestamppb.New(
			now.Add(-time.Hour),
		),
		ExpirationTime: timestamppb.New(
			now.Add(-30 * time.Minute),
		),
	}

	state.LastReservationNumber = 1

	exec := executor.New(state)

	execCtx, stopExecutor :=
		context.WithCancel(context.Background())

	go exec.Run(execCtx)

	server := NewParking("test-node", exec)

	expirationCtx, stopExpiration :=
		context.WithCancel(context.Background())

	expirationDone := make(chan struct{})

	go func() {
		defer close(expirationDone)

		server.RunExpiration(
			expirationCtx,
			10*time.Millisecond,
		)
	}()

	// No REST or gRPC requests are submitted.
	time.Sleep(200 * time.Millisecond)

	stopExpiration()
	<-expirationDone

	stopExecutor()
	<-exec.Done()

	// Executor ownership has ended, so reading state is safe.
	if len(state.Reservations) != 0 {
		t.Fatal("periodic expiration did not remove reservation")
	}

	if state.LastReservationNumber != 1 {
		t.Fatal("expiration modified reservation counter")
	}

	if len(state.Spaces) != 1 {
		t.Fatal("expiration removed parking space")
	}
}
