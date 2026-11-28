package grpcsvc

import (
	"context"
	"errors"
	"time"

	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"
	"github.com/ayan-maha/ParkingSystem/internal/executor"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// ParkingServer implements the Smart Parking gRPC service.
type ParkingServer struct {
	parkingv1.UnimplementedParkingServiceServer

	NodeID string
	exec   *executor.Executor
}

// NewParking creates a server connected to a command executor.
func NewParking(
	nodeID string,
	exec *executor.Executor,
) *ParkingServer {
	return &ParkingServer{
		NodeID: nodeID,
		exec:   exec,
	}
}

// identifyServer identifies the responding node.
func (s *ParkingServer) identifyServer(ctx context.Context) {
	_ = grpc.SetHeader(
		ctx,
		metadata.Pairs("x-node-id", s.NodeID),
	)
}

// executorError converts executor failures into transport errors.
func executorError(err error) error {
	if err == nil {
		return nil
	}

	switch {
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, err.Error())

	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, err.Error())

	case errors.Is(err, executor.ErrStopped):
		return status.Error(codes.Unavailable, err.Error())

	default:
		return status.Error(codes.Internal, err.Error())
	}
}

// submit sends a command through the executor.
// Time is obtained outside the deterministic state machine.
func (s *ParkingServer) submit(
	ctx context.Context,
	cmd *parkingv1.Command,
	now time.Time,
) (*parkingv1.Result, error) {

	if s.exec == nil {
		return nil, status.Error(
			codes.Unavailable,
			"parking executor unavailable",
		)
	}

	result, err := s.exec.SubmitWithExpiration(
		ctx,
		expireReservationsCommand(now),
		cmd,
	)

	if err != nil {
		return nil, executorError(err)
	}

	if err := resultError(result); err != nil {
		return nil, err
	}

	return result, nil
}

// ListSpaces streams the matching spaces followed by fin=true.
func (s *ParkingServer) ListSpaces(
	req *parkingv1.ListSpacesRequest,
	stream grpc.ServerStreamingServer[parkingv1.ListSpacesResponse],
) error {

	ctx := stream.Context()
	s.identifyServer(ctx)

	result, err := s.submit(
		ctx,
		listSpacesCommand(req),
		time.Now().UTC(),
	)

	if err != nil {
		return err
	}

	list := result.GetListSpaces()

	if list == nil {
		return status.Error(
			codes.Internal,
			"missing list spaces result",
		)
	}

	for _, space := range list.GetSpaces() {
		if err := stream.Send(
			&parkingv1.ListSpacesResponse{
				Space: space,
			},
		); err != nil {
			return err
		}
	}

	// Always send the terminal message, including empty lists.
	return stream.Send(&parkingv1.ListSpacesResponse{
		Fin: true,
	})
}

// GetSpace reads one parking space.
func (s *ParkingServer) GetSpace(
	ctx context.Context,
	req *parkingv1.GetSpaceRequest,
) (*parkingv1.GetSpaceResponse, error) {

	s.identifyServer(ctx)

	result, err := s.submit(
		ctx,
		getSpaceCommand(req),
		time.Now().UTC(),
	)

	if err != nil {
		return nil, err
	}

	data := result.GetGetSpace()

	if data == nil || data.GetSpace() == nil {
		return nil, status.Error(
			codes.Internal,
			"missing parking space result",
		)
	}

	return &parkingv1.GetSpaceResponse{
		Space: data.GetSpace(),
	}, nil
}

// EditSpace creates, updates or deletes a parking space.
func (s *ParkingServer) EditSpace(
	ctx context.Context,
	req *parkingv1.EditSpaceRequest,
) (*parkingv1.EditSpaceResponse, error) {

	s.identifyServer(ctx)

	result, err := s.submit(
		ctx,
		editSpaceCommand(req),
		time.Now().UTC(),
	)

	if err != nil {
		return nil, err
	}

	data := result.GetEditSpace()

	if data == nil {
		return nil, status.Error(
			codes.Internal,
			"missing edit space result",
		)
	}

	return &parkingv1.EditSpaceResponse{
		Space:   data.GetSpace(),
		Created: data.GetCreated(),
	}, nil
}

// CreateReservations handles individual and atomic group bookings.
func (s *ParkingServer) CreateReservations(
	ctx context.Context,
	req *parkingv1.CreateReservationsRequest,
) (*parkingv1.CreateReservationsResponse, error) {

	s.identifyServer(ctx)

	now := time.Now().UTC()

	result, err := s.submit(
		ctx,
		createReservationsCommand(req, now),
		now,
	)

	if err != nil {
		return nil, err
	}

	data := result.GetCreateReservations()

	if data == nil {
		return nil, status.Error(
			codes.Internal,
			"missing reservation creation result",
		)
	}

	return &parkingv1.CreateReservationsResponse{
		Reservations: data.GetReservations(),
	}, nil
}

// GetReservation reads an active reservation.
func (s *ParkingServer) GetReservation(
	ctx context.Context,
	req *parkingv1.GetReservationRequest,
) (*parkingv1.GetReservationResponse, error) {

	s.identifyServer(ctx)

	result, err := s.submit(
		ctx,
		getReservationCommand(req),
		time.Now().UTC(),
	)

	if err != nil {
		return nil, err
	}

	data := result.GetGetReservation()

	if data == nil || data.GetReservation() == nil {
		return nil, status.Error(
			codes.Internal,
			"missing reservation result",
		)
	}

	return &parkingv1.GetReservationResponse{
		Reservation: data.GetReservation(),
	}, nil
}

// CancelReservation removes an active reservation.
func (s *ParkingServer) CancelReservation(
	ctx context.Context,
	req *parkingv1.CancelReservationRequest,
) (*parkingv1.CancelReservationResponse, error) {

	s.identifyServer(ctx)

	result, err := s.submit(
		ctx,
		cancelReservationCommand(req),
		time.Now().UTC(),
	)

	if err != nil {
		return nil, err
	}

	if result.GetCancelReservation() == nil {
		return nil, status.Error(
			codes.Internal,
			"missing cancellation result",
		)
	}

	return &parkingv1.CancelReservationResponse{}, nil
}

// GetParkingStats returns statistics derived from real state.
func (s *ParkingServer) GetParkingStats(
	ctx context.Context,
	req *parkingv1.GetParkingStatsRequest,
) (*parkingv1.GetParkingStatsResponse, error) {

	s.identifyServer(ctx)

	result, err := s.submit(
		ctx,
		getParkingStatsCommand(req),
		time.Now().UTC(),
	)

	if err != nil {
		return nil, err
	}

	data := result.GetGetParkingStats()

	if data == nil || data.GetStats() == nil {
		return nil, status.Error(
			codes.Internal,
			"missing parking statistics result",
		)
	}

	return &parkingv1.GetParkingStatsResponse{
		Stats: data.GetStats(),
	}, nil
}
