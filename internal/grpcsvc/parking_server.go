package grpcsvc

import (
	"context"
	"fmt"
	"strings"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// ParkingServer implements our Smart Parking gRPC service.
type ParkingServer struct {
	parkingv1.UnimplementedParkingServiceServer

	NodeID string
}

// NewParking creates a parking server with a node identifier.
func NewParking(nodeID string) *ParkingServer {
	return &ParkingServer{NodeID: nodeID}
}

// identifyServer sends the responding server's ID as gRPC metadata.
func (s *ParkingServer) identifyServer(ctx context.Context) {
	_ = grpc.SetHeader(ctx, metadata.Pairs("x-node-id", s.NodeID))
}

// GetSpace returns dummy parking-space information.
func (s *ParkingServer) GetSpace(
	ctx context.Context,
	req *parkingv1.GetSpaceRequest,
) (*parkingv1.GetSpaceResponse, error) {

	s.identifyServer(ctx)

	// Simulate a nonexistent parking space.
	if req.GetSpaceId() == "P99999" {
		return nil, status.Error(
			codes.NotFound,
			"parking space not found",
		)
	}

	// Return dummy information.
	spaceType := parkingv1.SpaceType_SPACE_TYPE_REGULAR
	spaceStatus := parkingv1.SpaceStatus_SPACE_STATUS_AVAILABLE

	if req.GetSpaceId() == "P15" {
		spaceType = parkingv1.SpaceType_SPACE_TYPE_ACCESSIBLE
	}

	if req.GetSpaceId() == "P02" {
		spaceStatus = parkingv1.SpaceStatus_SPACE_STATUS_RESERVED
	}

	space := &parkingv1.ParkingSpace{
		SpaceId: req.GetSpaceId(),
		Type:    spaceType,
		Status:  spaceStatus,
	}

	return &parkingv1.GetSpaceResponse{
		Space: space,
	}, nil
}

// ListSpaces returns a dummy list of parking spaces.
func (s *ParkingServer) ListSpaces(
	req *parkingv1.ListSpacesRequest,
	stream grpc.ServerStreamingServer[parkingv1.ListSpacesResponse],
) error {
	ctx := stream.Context()
	s.identifyServer(ctx)

	spaces := []*parkingv1.ParkingSpace{
		{
			SpaceId: "P01",
			Type:    parkingv1.SpaceType_SPACE_TYPE_REGULAR,
			Status:  parkingv1.SpaceStatus_SPACE_STATUS_AVAILABLE,
		},
		{
			SpaceId: "P02",
			Type:    parkingv1.SpaceType_SPACE_TYPE_REGULAR,
			Status:  parkingv1.SpaceStatus_SPACE_STATUS_RESERVED,
		},
		{
			SpaceId: "P15",
			Type:    parkingv1.SpaceType_SPACE_TYPE_ACCESSIBLE,
			Status:  parkingv1.SpaceStatus_SPACE_STATUS_AVAILABLE,
		},
	}

	// Apply optional filters to dummy data.
	// Send one reply per matching space.

	for _, space := range spaces {
		if req.Type != nil && space.Type != req.GetType() {
			continue
		}

		if req.Status != nil && space.Status != req.GetStatus() {
			continue
		}

		if err := stream.Send(&parkingv1.ListSpacesResponse{Space: space}); err != nil {
			return err
		}
	}

	return stream.Send(&parkingv1.ListSpacesResponse{
		Fin: true,
	})
}

// validSpaceID checks the parking space identifier format.
func validSpaceID(id string) bool {
	if len(id) < 2 || id[0] != 'P' {
		return false
	}
	for _, c := range id[1:] {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// validSpaceType checks the supported parking space types.
func validSpaceType(t parkingv1.SpaceType) bool {
	return t == parkingv1.SpaceType_SPACE_TYPE_REGULAR ||
		t == parkingv1.SpaceType_SPACE_TYPE_ACCESSIBLE
}

// EditSpace handles creation, create-or-update and deletion.
// These are temporary dummy responses until Part II.
func (s *ParkingServer) EditSpace(
	ctx context.Context,
	req *parkingv1.EditSpaceRequest,
) (*parkingv1.EditSpaceResponse, error) {
	s.identifyServer(ctx)

	id := req.GetSpaceId()

	if !validSpaceID(id) {
		return nil, status.Error(
			codes.InvalidArgument, "invalid parking space ID",
		)
	}

	space := &parkingv1.ParkingSpace{
		SpaceId: id,
		Status:  parkingv1.SpaceStatus_SPACE_STATUS_AVAILABLE,
	}

	created := false

	switch action := req.GetAction().(type) {

	case *parkingv1.EditSpaceRequest_Create:
		space.Type = action.Create.GetType()

		if !validSpaceType(space.Type) {
			return nil, status.Error(
				codes.InvalidArgument, "invalid parking space type",
			)
		}

		if id == "P02" {
			return nil, status.Error(
				codes.AlreadyExists, "parking space already exists",
			)
		}

		created = true

	case *parkingv1.EditSpaceRequest_Put:
		space.Type = action.Put.GetType()

		if !validSpaceType(space.Type) {
			return nil, status.Error(
				codes.InvalidArgument, "invalid parking space type",
			)
		}

		if id == "P02" {
			if space.Type != parkingv1.SpaceType_SPACE_TYPE_REGULAR {
				return nil, status.Error(
					codes.FailedPrecondition,
					"cannot change the type of a reserved space",
				)
			}

			space.Status = parkingv1.SpaceStatus_SPACE_STATUS_RESERVED
		}

		created = id == "P99"

	case *parkingv1.EditSpaceRequest_Delete:
		if id == "P99999" {
			return nil, status.Error(
				codes.NotFound, "parking space not found",
			)
		}

		if id == "P02" {
			return nil, status.Error(
				codes.FailedPrecondition,
				"cannot delete a reserved parking space",
			)
		}

		return &parkingv1.EditSpaceResponse{}, nil

	default:
		return nil, status.Error(
			codes.InvalidArgument, "space action is required",
		)
	}

	return &parkingv1.EditSpaceResponse{
		Space:   space,
		Created: created,
	}, nil
}

// CreateReservations handles both individual and group reservations.
// No actual parking state is changed until Part II.
func (s *ParkingServer) CreateReservations(
	ctx context.Context,
	req *parkingv1.CreateReservationsRequest,
) (*parkingv1.CreateReservationsResponse, error) {
	s.identifyServer(ctx)

	inputs := req.GetReservations()

	if len(inputs) == 0 {
		return nil, status.Error(
			codes.InvalidArgument, "at least one reservation is required",
		)
	}

	seenPlates := make(map[string]bool)
	seenSpaces := make(map[string]bool)

	// Validate group inputs.
	for _, input := range inputs {
		plate := input.GetLicensePlate()

		if strings.TrimSpace(plate) == "" {
			return nil, status.Error(
				codes.InvalidArgument, "license plate is required",
			)
		}

		if seenPlates[plate] {
			return nil, status.Error(
				codes.InvalidArgument, "duplicate license plate",
			)
		}
		seenPlates[plate] = true

		if input.SpaceId != nil {
			id := input.GetSpaceId()

			if !validSpaceID(id) {
				return nil, status.Error(
					codes.InvalidArgument, "invalid parking space ID",
				)
			}

			if seenSpaces[id] {
				return nil, status.Error(
					codes.InvalidArgument, "duplicate requested space",
				)
			}
			seenSpaces[id] = true
		}
	}

	// Temporary dummy allocation data.
	usedSpaces := make(map[string]bool)
	reservations := make([]*parkingv1.Reservation, 0, len(inputs))

	created := time.Date(2026, 11, 14, 10, 0, 0, 0, time.UTC)
	expires := created.Add(30 * time.Minute)

	for i, input := range inputs {
		spaceID := input.GetSpaceId()

		if input.SpaceId == nil {
			switch {
			case !usedSpaces["P01"]:
				spaceID = "P01"
			case input.GetHasAccessiblePermit() && !usedSpaces["P15"]:
				spaceID = "P15"
			default:
				return nil, status.Error(
					codes.FailedPrecondition, "no eligible space available",
				)
			}
		}

		if spaceID == "P99999" {
			return nil, status.Error(
				codes.NotFound, "parking space not found",
			)
		}

		if spaceID == "P02" || usedSpaces[spaceID] {
			return nil, status.Error(
				codes.FailedPrecondition, "parking space already reserved",
			)
		}

		if spaceID == "P15" && !input.GetHasAccessiblePermit() {
			return nil, status.Error(
				codes.PermissionDenied,
				"accessible parking permit required",
			)
		}

		usedSpaces[spaceID] = true

		reservations = append(reservations, &parkingv1.Reservation{
			ReservationId:       fmt.Sprintf("R%d-%s", 1001+i, s.NodeID),
			SpaceId:             spaceID,
			LicensePlate:        input.GetLicensePlate(),
			HasAccessiblePermit: input.GetHasAccessiblePermit(),
			CreationTime:        timestamppb.New(created),
			ExpirationTime:      timestamppb.New(expires),
		})
	}

	return &parkingv1.CreateReservationsResponse{
		Reservations: reservations,
	}, nil
}

// GetReservation returns dummy reservation information.
func (s *ParkingServer) GetReservation(
	ctx context.Context,
	req *parkingv1.GetReservationRequest,
) (*parkingv1.GetReservationResponse, error) {
	s.identifyServer(ctx)

	if req.GetReservationId() == "missing" {
		return nil, status.Error(
			codes.NotFound,
			"reservation not found",
		)
	}

	reservation := &parkingv1.Reservation{
		ReservationId:       req.GetReservationId(),
		SpaceId:             "P15",
		LicensePlate:        "1234567",
		HasAccessiblePermit: true,
		CreationTime:        timestamppb.New(time.Date(2026, 11, 14, 10, 0, 0, 0, time.UTC)),
		ExpirationTime:      timestamppb.New(time.Date(2026, 11, 14, 10, 30, 0, 0, time.UTC)),
	}

	return &parkingv1.GetReservationResponse{
		Reservation: reservation,
	}, nil
}

// CancelReservation returns a dummy successful cancellation.
func (s *ParkingServer) CancelReservation(
	ctx context.Context,
	req *parkingv1.CancelReservationRequest,
) (*parkingv1.CancelReservationResponse, error) {
	s.identifyServer(ctx)

	if req.GetReservationId() == "missing" {
		return nil, status.Error(
			codes.NotFound,
			"reservation not found",
		)
	}

	return &parkingv1.CancelReservationResponse{}, nil
}

// GetParkingStats returns fixed dummy statistics.
func (s *ParkingServer) GetParkingStats(
	ctx context.Context,
	req *parkingv1.GetParkingStatsRequest,
) (*parkingv1.GetParkingStatsResponse, error) {
	s.identifyServer(ctx)

	return &parkingv1.GetParkingStatsResponse{
		Stats: &parkingv1.ParkingStats{
			TotalSpaces:      100,
			AvailableSpaces:  25,
			ReservedSpaces:   75,
			RegularSpaces:    90,
			AccessibleSpaces: 10,
		},
	}, nil
}
