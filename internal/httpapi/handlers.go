package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"
	"github.com/ayan-maha/ParkingSystem/gen/rest"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Handlers implements the generated REST server interface.
// Each handler forwards requests to the parking gRPC service.
type Handlers struct {
	Parking parkingv1.ParkingServiceClient
}

func NewHTTPHandler(
	parking parkingv1.ParkingServiceClient,
	mux *http.ServeMux,
) http.Handler {
	strict := rest.NewStrictHandlerWithOptions(
		&Handlers{Parking: parking},
		nil,
		rest.StrictHTTPServerOptions{
			RequestErrorHandlerFunc: func(
				w http.ResponseWriter,
				r *http.Request,
				err error,
			) {
				writeParkingError(w, http.StatusBadRequest, err.Error())
			},
			ResponseErrorHandlerFunc: func(
				w http.ResponseWriter,
				r *http.Request,
				err error,
			) {
				writeParkingError(w, httpStatusFromGRPC(err), err.Error())
			},
		},
	)

	return validateRequests(rest.HandlerWithOptions(strict,
		rest.StdHTTPServerOptions{
			BaseURL:    "/v1",
			BaseRouter: mux,
		},
	))
}

// Convert gRPC errors into HTTP status codes.
func httpStatusFromGRPC(err error) int {
	switch status.Code(err) {
	case codes.NotFound:
		return http.StatusNotFound
	case codes.InvalidArgument:
		return http.StatusBadRequest
	case codes.PermissionDenied:
		return http.StatusForbidden
	case codes.AlreadyExists, codes.FailedPrecondition:
		return http.StatusConflict
	case codes.Unimplemented:
		return http.StatusNotImplemented
	case codes.Unavailable:
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}

// Write RFC 9457 Problem Details for API errors.
func writeParkingError(
	w http.ResponseWriter,
	code int,
	message string,
) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(code)

	_ = json.NewEncoder(w).Encode(rest.Problem{
		Status: code,
		Title:  http.StatusText(code),
		Detail: &message,
	})
}

func (h *Handlers) GetSpace(
	ctx context.Context,
	req rest.GetSpaceRequestObject,
) (rest.GetSpaceResponseObject, error) {

	// Forward the REST request to the gRPC service.
	result, err := h.Parking.GetSpace(ctx, &parkingv1.GetSpaceRequest{
		SpaceId: req.SpaceId,
	})
	if err != nil {
		return nil, err
	}

	// Convert the protobuf response into the REST response.
	space := result.GetSpace()

	return rest.GetSpace200JSONResponse(
		parkingSpaceFromProto(space),
	), nil
}

func (h *Handlers) ListSpaces(
	ctx context.Context,
	req rest.ListSpacesRequestObject,
) (rest.ListSpacesResponseObject, error) {

	grpcReq := &parkingv1.ListSpacesRequest{}

	// Optional space-type filter.
	if req.Params.Type != nil {
		t := parkingv1.SpaceType_SPACE_TYPE_REGULAR
		if string(*req.Params.Type) == "ACCESSIBLE" {
			t = parkingv1.SpaceType_SPACE_TYPE_ACCESSIBLE
		}
		grpcReq.Type = &t
	}

	// Optional status filter.
	if req.Params.Status != nil {
		st := parkingv1.SpaceStatus_SPACE_STATUS_AVAILABLE
		if string(*req.Params.Status) == "RESERVED" {
			st = parkingv1.SpaceStatus_SPACE_STATUS_RESERVED
		}
		grpcReq.Status = &st
	}

	result, err := h.Parking.ListSpaces(ctx, grpcReq)
	if err != nil {
		return nil, err
	}

	spaces := make(rest.ListSpaces200JSONResponse, 0)

	fin := false

	for {
		reply, err := result.Recv()
		if err == io.EOF {
			if !fin {
				return nil, status.Error(
					codes.Unavailable,
					"parking spaces stream ended without fin",
				)
			}
			break
		}
		if err != nil {
			return nil, err
		}

		if fin {
			return nil, status.Error(
				codes.Unavailable,
				"received message after stream completion",
			)
		}

		fin = reply.GetFin()

		if space := reply.GetSpace(); space != nil {
			spaces = append(spaces, parkingSpaceFromProto(space))
		}
	}

	return spaces, nil
}

// POST /v1/spaces
// Creates a new REGULAR or ACCESSIBLE parking space.
func (h *Handlers) CreateSpace(
	ctx context.Context,
	req rest.CreateSpaceRequestObject,
) (rest.CreateSpaceResponseObject, error) {

	spaceType := parkingv1.SpaceType_SPACE_TYPE_REGULAR
	if req.Body.Type == rest.CreateSpaceRequestTypeACCESSIBLE {
		spaceType = parkingv1.SpaceType_SPACE_TYPE_ACCESSIBLE
	}

	result, err := h.Parking.EditSpace(ctx, &parkingv1.EditSpaceRequest{
		SpaceId: req.Body.SpaceId,
		Action: &parkingv1.EditSpaceRequest_Create{
			Create: &parkingv1.CreateSpaceAction{
				Type: spaceType,
			},
		},
	})
	if err != nil {
		return nil, err
	}

	return rest.CreateSpace201JSONResponse(
		parkingSpaceFromProto(result.GetSpace()),
	), nil
}

// PUT /v1/spaces/{spaceId}
// Creates a space or replaces its configuration.
func (h *Handlers) PutSpace(
	ctx context.Context,
	req rest.PutSpaceRequestObject,
) (rest.PutSpaceResponseObject, error) {

	spaceType := parkingv1.SpaceType_SPACE_TYPE_REGULAR
	if req.Body.Type == rest.UpdateSpaceRequestTypeACCESSIBLE {
		spaceType = parkingv1.SpaceType_SPACE_TYPE_ACCESSIBLE
	}

	result, err := h.Parking.EditSpace(ctx, &parkingv1.EditSpaceRequest{
		SpaceId: req.SpaceId,
		Action: &parkingv1.EditSpaceRequest_Put{
			Put: &parkingv1.PutSpaceAction{
				Type: spaceType,
			},
		},
	})
	if err != nil {
		return nil, err
	}

	space := parkingSpaceFromProto(result.GetSpace())

	if result.GetCreated() {
		return rest.PutSpace201JSONResponse(space), nil
	}

	return rest.PutSpace200JSONResponse(space), nil
}

// DELETE /v1/spaces/{spaceId}
// Removes an available parking space.
func (h *Handlers) DeleteSpace(
	ctx context.Context,
	req rest.DeleteSpaceRequestObject,
) (rest.DeleteSpaceResponseObject, error) {

	_, err := h.Parking.EditSpace(ctx, &parkingv1.EditSpaceRequest{
		SpaceId: req.SpaceId,
		Action: &parkingv1.EditSpaceRequest_Delete{
			Delete: &parkingv1.DeleteSpaceAction{},
		},
	})
	if err != nil {
		return nil, err
	}

	return rest.DeleteSpace204Response{}, nil
}

// Convert a protobuf ParkingSpace into a REST ParkingSpace.
func parkingSpaceFromProto(
	space *parkingv1.ParkingSpace,
) rest.ParkingSpace {

	result := rest.ParkingSpace{
		SpaceId: space.GetSpaceId(),
		Type:    rest.ParkingSpaceTypeREGULAR,
		Status:  rest.ParkingSpaceStatusAVAILABLE,
	}

	if space.GetType() == parkingv1.SpaceType_SPACE_TYPE_ACCESSIBLE {
		result.Type = rest.ParkingSpaceTypeACCESSIBLE
	}

	if space.GetStatus() == parkingv1.SpaceStatus_SPACE_STATUS_RESERVED {
		result.Status = rest.ParkingSpaceStatusRESERVED
	}

	if space.ReservationId != nil {
		id := space.GetReservationId()
		result.ReservationId = &id
	}

	return result
}

// Converts a protobuf Reservation to a REST Reservation.

func reservationFromProto(
	r *parkingv1.Reservation,
) (rest.Reservation, error) {

	if r == nil {
		return rest.Reservation{}, status.Error(
			codes.Internal, "missing reservation in RPC response",
		)
	}

	createdAt := r.GetCreationTime()
	expiresAt := r.GetExpirationTime()

	if err := createdAt.CheckValid(); err != nil {
		return rest.Reservation{}, status.Error(
			codes.Internal, "invalid reservation creation timestamp",
		)
	}

	if err := expiresAt.CheckValid(); err != nil {
		return rest.Reservation{}, status.Error(
			codes.Internal, "invalid reservation expiration timestamp",
		)
	}

	return rest.Reservation{
		ReservationId:       r.GetReservationId(),
		SpaceId:             r.GetSpaceId(),
		LicensePlate:        r.GetLicensePlate(),
		HasAccessiblePermit: r.GetHasAccessiblePermit(),
		CreatedAt:           createdAt.AsTime(),
		ExpiresAt:           expiresAt.AsTime(),
	}, nil
}

// Convert a REST reservation request into a shared RPC input.
func reservationInputFromREST(
	input rest.CreateReservationRequest,
) *parkingv1.ReservationInput {
	return &parkingv1.ReservationInput{
		LicensePlate:        input.LicensePlate,
		HasAccessiblePermit: input.HasAccessiblePermit,
		SpaceId:             input.SpaceId,
	}
}

// POST /v1/reservations
func (h *Handlers) CreateReservation(
	ctx context.Context,
	req rest.CreateReservationRequestObject,
) (rest.CreateReservationResponseObject, error) {

	if req.Body == nil {
		return nil, status.Error(
			codes.InvalidArgument, "reservation body is required",
		)
	}

	grpcReq := &parkingv1.CreateReservationsRequest{
		Reservations: []*parkingv1.ReservationInput{
			reservationInputFromREST(*req.Body),
		},
	}

	result, err := h.Parking.CreateReservations(ctx, grpcReq)
	if err != nil {
		return nil, err
	}

	reservations := result.GetReservations()

	if len(reservations) != 1 {
		return nil, status.Error(
			codes.Internal, "expected exactly one reservation",
		)
	}

	reservation, err := reservationFromProto(reservations[0])
	if err != nil {
		return nil, err
	}

	return rest.CreateReservation201JSONResponse(reservation), nil
}

// GET /v1/reservations/{reservationId}
func (h *Handlers) GetReservation(
	ctx context.Context,
	req rest.GetReservationRequestObject,
) (rest.GetReservationResponseObject, error) {

	result, err := h.Parking.GetReservation(ctx, &parkingv1.GetReservationRequest{
		ReservationId: req.ReservationId,
	})
	if err != nil {
		return nil, err
	}

	reservation, err := reservationFromProto(result.GetReservation())
	if err != nil {
		return nil, err
	}

	return rest.GetReservation200JSONResponse(reservation), nil
}

// DELETE /v1/reservations/{reservationId}
func (h *Handlers) CancelReservation(
	ctx context.Context,
	req rest.CancelReservationRequestObject,
) (rest.CancelReservationResponseObject, error) {

	_, err := h.Parking.CancelReservation(ctx, &parkingv1.CancelReservationRequest{
		ReservationId: req.ReservationId,
	})
	if err != nil {
		return nil, err
	}

	return rest.CancelReservation204Response{}, nil
}

// GET /v1/parking/stats
func (h *Handlers) GetParkingStats(
	ctx context.Context,
	req rest.GetParkingStatsRequestObject,
) (rest.GetParkingStatsResponseObject, error) {

	result, err := h.Parking.GetParkingStats(ctx, &parkingv1.GetParkingStatsRequest{})
	if err != nil {
		return nil, err
	}

	stats := result.GetStats()

	return rest.GetParkingStats200JSONResponse{
		TotalSpaces:      int(stats.GetTotalSpaces()),
		AvailableSpaces:  int(stats.GetAvailableSpaces()),
		ReservedSpaces:   int(stats.GetReservedSpaces()),
		RegularSpaces:    int(stats.GetRegularSpaces()),
		AccessibleSpaces: int(stats.GetAccessibleSpaces()),
	}, nil
}

// POST /v1/reservations/groups
// Submit all reservation inputs through a single unary RPC.
func (h *Handlers) CreateReservationGroup(
	ctx context.Context,
	req rest.CreateReservationGroupRequestObject,
) (rest.CreateReservationGroupResponseObject, error) {

	if req.Body == nil || len(req.Body.Reservations) < 2 {
		return nil, status.Error(
			codes.InvalidArgument,
			"a reservation group must contain at least two vehicles",
		)
	}

	inputs := make(
		[]*parkingv1.ReservationInput,
		0,
		len(req.Body.Reservations),
	)

	for _, input := range req.Body.Reservations {
		inputs = append(inputs, reservationInputFromREST(input))
	}

	// A single RPC represents the complete atomic operation.
	result, err := h.Parking.CreateReservations(
		ctx,
		&parkingv1.CreateReservationsRequest{
			Reservations: inputs,
		},
	)

	if err != nil {
		return nil, err
	}

	if len(result.GetReservations()) != len(inputs) {
		return nil, status.Error(
			codes.Internal,
			"unexpected number of reservations in RPC response",
		)
	}

	reservations := make(
		[]rest.Reservation,
		0,
		len(inputs),
	)

	for _, item := range result.GetReservations() {
		reservation, err := reservationFromProto(item)
		if err != nil {
			return nil, err
		}

		reservations = append(reservations, reservation)
	}

	return rest.CreateReservationGroup201JSONResponse{
		Reservations: reservations,
	}, nil
}
