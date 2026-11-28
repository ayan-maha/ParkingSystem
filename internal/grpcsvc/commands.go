package grpcsvc

import (
	"time"

	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// Convert a list-spaces RPC request into a read command.
func listSpacesCommand(
	req *parkingv1.ListSpacesRequest,
) *parkingv1.Command {

	input := &parkingv1.ListSpacesCommand{}

	if req != nil {
		if req.Type != nil {
			value := req.GetType()
			input.Type = &value
		}

		if req.Status != nil {
			value := req.GetStatus()
			input.Status = &value
		}
	}

	return &parkingv1.Command{
		Kind: &parkingv1.Command_ListSpaces{
			ListSpaces: input,
		},
	}
}

// Convert a get-space RPC request into a read command.
func getSpaceCommand(
	req *parkingv1.GetSpaceRequest,
) *parkingv1.Command {

	return &parkingv1.Command{
		Kind: &parkingv1.Command_GetSpace{
			GetSpace: &parkingv1.GetSpaceCommand{
				SpaceId: req.GetSpaceId(),
			},
		},
	}
}

// Convert a space modification into one command.
func editSpaceCommand(
	req *parkingv1.EditSpaceRequest,
) *parkingv1.Command {

	input := &parkingv1.EditSpaceCommand{
		SpaceId: req.GetSpaceId(),
	}

	switch action := req.GetAction().(type) {

	case *parkingv1.EditSpaceRequest_Create:
		input.Action = &parkingv1.EditSpaceCommand_Create{
			Create: &parkingv1.CreateSpaceAction{
				Type: action.Create.GetType(),
			},
		}

	case *parkingv1.EditSpaceRequest_Put:
		input.Action = &parkingv1.EditSpaceCommand_Put{
			Put: &parkingv1.PutSpaceAction{
				Type: action.Put.GetType(),
			},
		}

	case *parkingv1.EditSpaceRequest_Delete:
		input.Action = &parkingv1.EditSpaceCommand_Delete{
			Delete: &parkingv1.DeleteSpaceAction{},
		}
	}

	return &parkingv1.Command{
		Kind: &parkingv1.Command_EditSpace{
			EditSpace: input,
		},
	}
}

// Convert an individual or group reservation into ONE command.
// The timestamp is supplied externally.
func createReservationsCommand(
	req *parkingv1.CreateReservationsRequest,
	now time.Time,
) *parkingv1.Command {

	input := &parkingv1.CreateReservationsCommand{
		CreationTime: timestamppb.New(now),
		Reservations: make(
			[]*parkingv1.ReservationCommandInput,
			0,
			len(req.GetReservations()),
		),
	}

	for _, item := range req.GetReservations() {
		if item == nil {
			input.Reservations = append(
				input.Reservations,
				nil,
			)
			continue
		}

		reservation := &parkingv1.ReservationCommandInput{
			LicensePlate:        item.GetLicensePlate(),
			HasAccessiblePermit: item.GetHasAccessiblePermit(),
		}

		if item.SpaceId != nil {
			value := item.GetSpaceId()
			reservation.SpaceId = &value
		}

		input.Reservations = append(
			input.Reservations,
			reservation,
		)
	}

	return &parkingv1.Command{
		Kind: &parkingv1.Command_CreateReservations{
			CreateReservations: input,
		},
	}
}

// Convert a get-reservation RPC request into a read command.
func getReservationCommand(
	req *parkingv1.GetReservationRequest,
) *parkingv1.Command {

	return &parkingv1.Command{
		Kind: &parkingv1.Command_GetReservation{
			GetReservation: &parkingv1.GetReservationCommand{
				ReservationId: req.GetReservationId(),
			},
		},
	}
}

// Convert a cancellation RPC request into a write command.
func cancelReservationCommand(
	req *parkingv1.CancelReservationRequest,
) *parkingv1.Command {

	return &parkingv1.Command{
		Kind: &parkingv1.Command_CancelReservation{
			CancelReservation: &parkingv1.CancelReservationCommand{
				ReservationId: req.GetReservationId(),
			},
		},
	}
}

// Convert a statistics request into a read command.
func getParkingStatsCommand(
	_ *parkingv1.GetParkingStatsRequest,
) *parkingv1.Command {

	return &parkingv1.Command{
		Kind: &parkingv1.Command_GetParkingStats{
			GetParkingStats: &parkingv1.GetParkingStatsCommand{},
		},
	}
}

// Construct an internal expiration command.
// No clock is consulted inside the state machine.
func expireReservationsCommand(
	cutoff time.Time,
) *parkingv1.Command {

	return &parkingv1.Command{
		Kind: &parkingv1.Command_ExpireReservations{
			ExpireReservations: &parkingv1.ExpireReservationsCommand{
				CutoffTime: timestamppb.New(cutoff),
			},
		},
	}
}
