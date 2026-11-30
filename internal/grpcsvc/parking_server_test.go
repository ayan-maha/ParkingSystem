package grpcsvc

import (
	"context"
	"io"
	"net"
	"testing"
	"time"

	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"
	"github.com/ayan-maha/ParkingSystem/internal/executor"
	"github.com/ayan-maha/ParkingSystem/internal/sm"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

const (
	regular    = parkingv1.SpaceType_SPACE_TYPE_REGULAR
	accessible = parkingv1.SpaceType_SPACE_TYPE_ACCESSIBLE
	available  = parkingv1.SpaceStatus_SPACE_STATUS_AVAILABLE
	reserved   = parkingv1.SpaceStatus_SPACE_STATUS_RESERVED
)

// Start a real gRPC server with a fresh state machine.
func newTestClient(
	t *testing.T,
	state *parkingv1.State,
) parkingv1.ParkingServiceClient {

	t.Helper()

	ctx, cancel := context.WithCancel(context.Background())

	e := executor.New(state)
	go e.Run(ctx)

	listener := bufconn.Listen(1024 * 1024)

	server := grpc.NewServer()

	parkingv1.RegisterParkingServiceServer(
		server,
		NewParking("test-node", e),
	)

	go func() {
		_ = server.Serve(listener)
	}()

	t.Cleanup(func() {
		server.Stop()
		_ = listener.Close()
		cancel()
		<-e.Done()
	})

	conn, err := grpc.NewClient(
		"passthrough:///bufnet",
		grpc.WithTransportCredentials(
			insecure.NewCredentials(),
		),
		grpc.WithContextDialer(
			func(context.Context, string) (net.Conn, error) {
				return listener.Dial()
			},
		),
	)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = conn.Close()
	})

	return parkingv1.NewParkingServiceClient(conn)
}

func testContext(t *testing.T) context.Context {
	t.Helper()

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)

	t.Cleanup(cancel)

	return ctx
}

func requireCode(t *testing.T, err error, want codes.Code) {
	t.Helper()

	if status.Code(err) != want {
		t.Fatalf("error=%v, want code=%v", err, want)
	}
}

func createSpace(
	t *testing.T,
	ctx context.Context,
	client parkingv1.ParkingServiceClient,
	id string,
	typ parkingv1.SpaceType,
) {
	t.Helper()

	result, err := client.EditSpace(
		ctx,
		&parkingv1.EditSpaceRequest{
			SpaceId: id,
			Action: &parkingv1.EditSpaceRequest_Create{
				Create: &parkingv1.CreateSpaceAction{
					Type: typ,
				},
			},
		},
	)

	requireCode(t, err, codes.OK)

	if !result.GetCreated() ||
		result.GetSpace().GetSpaceId() != id ||
		result.GetSpace().GetType() != typ ||
		result.GetSpace().GetStatus() != available {
		t.Fatal("incorrect create-space response")
	}
}

func reservationInput(
	plate string,
	id string,
	permit bool,
) *parkingv1.ReservationInput {

	input := &parkingv1.ReservationInput{
		LicensePlate:        plate,
		HasAccessiblePermit: permit,
	}

	if id != "" {
		input.SpaceId = &id
	}

	return input
}

func reserve(
	t *testing.T,
	ctx context.Context,
	client parkingv1.ParkingServiceClient,
	inputs ...*parkingv1.ReservationInput,
) []*parkingv1.Reservation {

	t.Helper()

	result, err := client.CreateReservations(
		ctx,
		&parkingv1.CreateReservationsRequest{
			Reservations: inputs,
		},
	)

	requireCode(t, err, codes.OK)

	if len(result.GetReservations()) != len(inputs) {
		t.Fatal("incorrect reservation count")
	}

	return result.GetReservations()
}

func TestParkingLifecycle(t *testing.T) {

	client := newTestClient(t, sm.NewState())
	ctx := testContext(t)

	createSpace(t, ctx, client, "P01", regular)

	r := reserve(
		t, ctx, client,
		reservationInput("1111111", "P01", false),
	)[0]

	if r.GetReservationId() != "R0001" ||
		r.GetSpaceId() != "P01" {
		t.Fatal("incorrect reservation")
	}

	space, err := client.GetSpace(
		ctx,
		&parkingv1.GetSpaceRequest{SpaceId: "P01"},
	)

	requireCode(t, err, codes.OK)

	if space.GetSpace().GetStatus() != reserved ||
		space.GetSpace().GetReservationId() != "R0001" {
		t.Fatal("space was not reserved")
	}

	read, err := client.GetReservation(
		ctx,
		&parkingv1.GetReservationRequest{
			ReservationId: "R0001",
		},
	)

	requireCode(t, err, codes.OK)

	if read.GetReservation().GetLicensePlate() != "1111111" {
		t.Fatal("incorrect stored reservation")
	}

	stats, err := client.GetParkingStats(
		ctx,
		&parkingv1.GetParkingStatsRequest{},
	)

	requireCode(t, err, codes.OK)

	if stats.GetStats().GetReservedSpaces() != 1 ||
		stats.GetStats().GetAvailableSpaces() != 0 ||
		stats.GetStats().GetTotalSpaces() != 1 {
		t.Fatal("incorrect statistics")
	}

	_, err = client.CancelReservation(
		ctx,
		&parkingv1.CancelReservationRequest{
			ReservationId: "R0001",
		},
	)

	requireCode(t, err, codes.OK)

	space, err = client.GetSpace(
		ctx,
		&parkingv1.GetSpaceRequest{SpaceId: "P01"},
	)

	requireCode(t, err, codes.OK)

	if space.GetSpace().GetStatus() != available {
		t.Fatal("space was not released")
	}

	_, err = client.GetReservation(
		ctx,
		&parkingv1.GetReservationRequest{
			ReservationId: "R0001",
		},
	)

	requireCode(t, err, codes.NotFound)

	// Reservation IDs must not be reused.
	next := reserve(
		t, ctx, client,
		reservationInput("2222222", "P01", false),
	)[0]

	if next.GetReservationId() != "R0002" {
		t.Fatal("reservation ID was reused")
	}
}

func TestSpaceErrors(t *testing.T) {

	client := newTestClient(t, sm.NewState())
	ctx := testContext(t)

	createSpace(t, ctx, client, "P01", regular)

	reserve(
		t, ctx, client,
		reservationInput("1111111", "P01", false),
	)

	tests := []struct {
		name    string
		request *parkingv1.EditSpaceRequest
		code    codes.Code
	}{
		{
			"duplicate space",
			&parkingv1.EditSpaceRequest{
				SpaceId: "P01",
				Action: &parkingv1.EditSpaceRequest_Create{
					Create: &parkingv1.CreateSpaceAction{
						Type: regular,
					},
				},
			},
			codes.AlreadyExists,
		},
		{
			"invalid space ID",
			&parkingv1.EditSpaceRequest{
				SpaceId: "ABC",
				Action: &parkingv1.EditSpaceRequest_Create{
					Create: &parkingv1.CreateSpaceAction{
						Type: regular,
					},
				},
			},
			codes.InvalidArgument,
		},
		{
			"invalid space type",
			&parkingv1.EditSpaceRequest{
				SpaceId: "P02",
				Action: &parkingv1.EditSpaceRequest_Create{
					Create: &parkingv1.CreateSpaceAction{},
				},
			},
			codes.InvalidArgument,
		},
		{
			"missing action",
			&parkingv1.EditSpaceRequest{
				SpaceId: "P02",
			},
			codes.InvalidArgument,
		},
		{
			"change reserved space type",
			&parkingv1.EditSpaceRequest{
				SpaceId: "P01",
				Action: &parkingv1.EditSpaceRequest_Put{
					Put: &parkingv1.PutSpaceAction{
						Type: accessible,
					},
				},
			},
			codes.FailedPrecondition,
		},
		{
			"delete reserved space",
			&parkingv1.EditSpaceRequest{
				SpaceId: "P01",
				Action: &parkingv1.EditSpaceRequest_Delete{
					Delete: &parkingv1.DeleteSpaceAction{},
				},
			},
			codes.FailedPrecondition,
		},
		{
			"delete missing space",
			&parkingv1.EditSpaceRequest{
				SpaceId: "P99",
				Action: &parkingv1.EditSpaceRequest_Delete{
					Delete: &parkingv1.DeleteSpaceAction{},
				},
			},
			codes.NotFound,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {

			_, err := client.EditSpace(ctx, tc.request)

			requireCode(t, err, tc.code)
		})
	}

	_, err := client.GetSpace(
		ctx,
		&parkingv1.GetSpaceRequest{SpaceId: "P99"},
	)

	requireCode(t, err, codes.NotFound)

	_, err = client.GetSpace(
		ctx,
		&parkingv1.GetSpaceRequest{SpaceId: "ABC"},
	)

	requireCode(t, err, codes.InvalidArgument)
}

func TestReservationErrors(t *testing.T) {

	client := newTestClient(t, sm.NewState())
	ctx := testContext(t)

	createSpace(t, ctx, client, "P01", regular)
	createSpace(t, ctx, client, "P02", regular)
	createSpace(t, ctx, client, "P15", accessible)

	reserve(
		t, ctx, client,
		reservationInput("1111111", "P02", false),
	)

	tests := []struct {
		name   string
		inputs []*parkingv1.ReservationInput
		code   codes.Code
	}{
		{
			"empty group",
			nil,
			codes.InvalidArgument,
		},
		{
			"empty plate",
			[]*parkingv1.ReservationInput{
				reservationInput("", "P01", false),
			},
			codes.InvalidArgument,
		},
		{
			"invalid space ID",
			[]*parkingv1.ReservationInput{
				reservationInput("2222222", "ABC", false),
			},
			codes.InvalidArgument,
		},
		{
			"missing space",
			[]*parkingv1.ReservationInput{
				reservationInput("2222222", "P99", false),
			},
			codes.NotFound,
		},
		{
			"reserved space",
			[]*parkingv1.ReservationInput{
				reservationInput("2222222", "P02", false),
			},
			codes.FailedPrecondition,
		},
		{
			"missing accessible permit",
			[]*parkingv1.ReservationInput{
				reservationInput("2222222", "P15", false),
			},
			codes.PermissionDenied,
		},
		{
			"existing vehicle reservation",
			[]*parkingv1.ReservationInput{
				reservationInput("1111111", "P01", false),
			},
			codes.AlreadyExists,
		},
		{
			"duplicate group plates",
			[]*parkingv1.ReservationInput{
				reservationInput("2222222", "P01", false),
				reservationInput("2222222", "P15", true),
			},
			codes.InvalidArgument,
		},
		{
			"duplicate group spaces",
			[]*parkingv1.ReservationInput{
				reservationInput("2222222", "P01", false),
				reservationInput("3333333", "P01", false),
			},
			codes.InvalidArgument,
		},
		{
			"insufficient automatic capacity",
			[]*parkingv1.ReservationInput{
				reservationInput("2222222", "", false),
				reservationInput("3333333", "", false),
			},
			codes.FailedPrecondition,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {

			_, err := client.CreateReservations(
				ctx,
				&parkingv1.CreateReservationsRequest{
					Reservations: tc.inputs,
				},
			)

			requireCode(t, err, tc.code)
		})
	}

	_, err := client.GetReservation(
		ctx,
		&parkingv1.GetReservationRequest{
			ReservationId: "ABC",
		},
	)

	requireCode(t, err, codes.InvalidArgument)

	_, err = client.CancelReservation(
		ctx,
		&parkingv1.CancelReservationRequest{
			ReservationId: "ABC",
		},
	)

	requireCode(t, err, codes.InvalidArgument)

	_, err = client.CancelReservation(
		ctx,
		&parkingv1.CancelReservationRequest{
			ReservationId: "R9999",
		},
	)

	requireCode(t, err, codes.NotFound)
}

func TestAtomicGroupReservation(t *testing.T) {

	client := newTestClient(t, sm.NewState())
	ctx := testContext(t)

	createSpace(t, ctx, client, "P01", regular)
	createSpace(t, ctx, client, "P15", accessible)

	// First operation can succeed, but the second must fail.
	_, err := client.CreateReservations(
		ctx,
		&parkingv1.CreateReservationsRequest{
			Reservations: []*parkingv1.ReservationInput{
				reservationInput("1111111", "P01", false),
				reservationInput("2222222", "P15", false),
			},
		},
	)

	requireCode(t, err, codes.PermissionDenied)

	space, err := client.GetSpace(
		ctx,
		&parkingv1.GetSpaceRequest{SpaceId: "P01"},
	)

	requireCode(t, err, codes.OK)

	if space.GetSpace().GetStatus() != available {
		t.Fatal("failed group left a partial reservation")
	}

	_, err = client.GetReservation(
		ctx,
		&parkingv1.GetReservationRequest{
			ReservationId: "R0001",
		},
	)

	requireCode(t, err, codes.NotFound)

	// Retry with a valid accessible permit.
	result := reserve(
		t, ctx, client,
		reservationInput("1111111", "P01", false),
		reservationInput("2222222", "P15", true),
	)

	if result[0].GetReservationId() != "R0001" ||
		result[1].GetReservationId() != "R0002" {
		t.Fatal("failed group consumed reservation IDs")
	}
}

func TestListSpacesStream(t *testing.T) {

	client := newTestClient(t, sm.NewState())
	ctx := testContext(t)

	checkStream := func(
		request *parkingv1.ListSpacesRequest,
		expected []string,
	) {

		t.Helper()

		stream, err := client.ListSpaces(ctx, request)

		requireCode(t, err, codes.OK)

		for _, id := range expected {

			reply, err := stream.Recv()

			if err != nil {
				t.Fatal(err)
			}

			if reply.GetFin() ||
				reply.GetSpace().GetSpaceId() != id {
				t.Fatalf("unexpected stream reply: %v", reply)
			}
		}

		// The terminal message must contain fin=true.
		last, err := stream.Recv()

		if err != nil ||
			!last.GetFin() ||
			last.GetSpace() != nil {
			t.Fatalf("missing final stream message: %v %v", last, err)
		}

		// No more messages may follow the final one.
		_, err = stream.Recv()

		if err != io.EOF {
			t.Fatalf("expected EOF, got %v", err)
		}
	}

	// An empty stream must still send fin=true.
	checkStream(
		&parkingv1.ListSpacesRequest{},
		nil,
	)

	createSpace(t, ctx, client, "P10", regular)
	createSpace(t, ctx, client, "P2", regular)
	createSpace(t, ctx, client, "P15", accessible)

	checkStream(
		&parkingv1.ListSpacesRequest{},
		[]string{"P2", "P10", "P15"},
	)

	typ := accessible

	checkStream(
		&parkingv1.ListSpacesRequest{
			Type: &typ,
		},
		[]string{"P15"},
	)

	invalidType := parkingv1.SpaceType_SPACE_TYPE_UNSPECIFIED

	stream, err := client.ListSpaces(
		ctx,
		&parkingv1.ListSpacesRequest{
			Type: &invalidType,
		},
	)

	requireCode(t, err, codes.OK)

	_, err = stream.Recv()

	requireCode(t, err, codes.InvalidArgument)
}

func TestExistingReservationUntilCancellation(t *testing.T) {
	state := sm.NewState()

	state.Spaces["P01"] = &parkingv1.StoredSpace{
		SpaceId: "P01",
		Type:    regular,
	}

	state.Reservations["R0001"] = &parkingv1.StoredReservation{
		ReservationId: "R0001",
		SpaceId:       "P01",
		LicensePlate:  "1111111",
	}

	state.LastReservationNumber = 1

	client := newTestClient(t, state)
	ctx := testContext(t)

	for i := 0; i < 10; i++ {
		result, err := client.GetReservation(
			ctx,
			&parkingv1.GetReservationRequest{
				ReservationId: "R0001",
			},
		)

		requireCode(t, err, codes.OK)

		if result.GetReservation().GetLicensePlate() != "1111111" {
			t.Fatal("existing reservation changed")
		}

		space, err := client.GetSpace(
			ctx,
			&parkingv1.GetSpaceRequest{SpaceId: "P01"},
		)

		requireCode(t, err, codes.OK)

		if space.GetSpace().GetStatus() != reserved {
			t.Fatal("reservation was released without cancellation")
		}
	}

	_, err := client.CancelReservation(
		ctx,
		&parkingv1.CancelReservationRequest{
			ReservationId: "R0001",
		},
	)

	requireCode(t, err, codes.OK)

	_, err = client.GetReservation(
		ctx,
		&parkingv1.GetReservationRequest{
			ReservationId: "R0001",
		},
	)

	requireCode(t, err, codes.NotFound)

	space, err := client.GetSpace(
		ctx,
		&parkingv1.GetSpaceRequest{SpaceId: "P01"},
	)

	requireCode(t, err, codes.OK)

	if space.GetSpace().GetStatus() != available {
		t.Fatal("cancellation did not release space")
	}

	result := reserve(
		t, ctx, client,
		reservationInput("2222222", "P01", false),
	)

	if result[0].GetReservationId() != "R0002" {
		t.Fatal("incorrect ID after cancellation")
	}
}
