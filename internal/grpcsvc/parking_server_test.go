package grpcsvc

import (
	"context"
	"testing"
	"time"

	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestEditSpaceValidation(t *testing.T) {
	server := NewParking("n1")

	create := func(id string, typ parkingv1.SpaceType) *parkingv1.EditSpaceRequest {
		return &parkingv1.EditSpaceRequest{
			SpaceId: id,
			Action: &parkingv1.EditSpaceRequest_Create{
				Create: &parkingv1.CreateSpaceAction{
					Type: typ,
				},
			},
		}
	}

	regular := parkingv1.SpaceType_SPACE_TYPE_REGULAR

	tests := []struct {
		name string
		req  *parkingv1.EditSpaceRequest
		code codes.Code
	}{
		{"nil request", nil, codes.InvalidArgument},
		{"missing action", &parkingv1.EditSpaceRequest{SpaceId: "P30"}, codes.InvalidArgument},
		{"empty ID", create("", regular), codes.InvalidArgument},
		{"invalid ID", create("ABC", regular), codes.InvalidArgument},
		{"missing type", create("P30", 0), codes.InvalidArgument},
		{"unknown type", create("P30", parkingv1.SpaceType(99)), codes.InvalidArgument},
		{"existing ID", create("P02", regular), codes.AlreadyExists},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result, err := server.EditSpace(context.Background(), tc.req)

			if status.Code(err) != tc.code || result != nil {
				t.Fatalf(
					"result=%v, error=%v; want nil and %s",
					result, err, tc.code,
				)
			}
		})
	}
}

func TestEditSpaceResults(t *testing.T) {
	server := NewParking("n1")
	ctx := context.Background()

	regular := parkingv1.SpaceType_SPACE_TYPE_REGULAR
	accessible := parkingv1.SpaceType_SPACE_TYPE_ACCESSIBLE

	created, err := server.EditSpace(ctx, &parkingv1.EditSpaceRequest{
		SpaceId: "P30",
		Action: &parkingv1.EditSpaceRequest_Create{
			Create: &parkingv1.CreateSpaceAction{Type: regular},
		},
	})

	if err != nil {
		t.Fatal(err)
	}

	if !created.GetCreated() ||
		created.GetSpace().GetSpaceId() != "P30" ||
		created.GetSpace().GetType() != regular ||
		created.GetSpace().GetStatus() != parkingv1.SpaceStatus_SPACE_STATUS_AVAILABLE {
		t.Fatalf("unexpected create result: %v", created)
	}

	updated, err := server.EditSpace(ctx, &parkingv1.EditSpaceRequest{
		SpaceId: "P01",
		Action: &parkingv1.EditSpaceRequest_Put{
			Put: &parkingv1.PutSpaceAction{Type: accessible},
		},
	})

	if err != nil {
		t.Fatal(err)
	}

	if updated.GetCreated() || updated.GetSpace().GetType() != accessible {
		t.Fatalf("unexpected update result: %v", updated)
	}

	deleted, err := server.EditSpace(ctx, &parkingv1.EditSpaceRequest{
		SpaceId: "P01",
		Action: &parkingv1.EditSpaceRequest_Delete{
			Delete: &parkingv1.DeleteSpaceAction{},
		},
	})

	if err != nil {
		t.Fatal(err)
	}

	if deleted == nil || deleted.GetSpace() != nil {
		t.Fatalf("unexpected delete result: %v", deleted)
	}
}

func reservationInput(plate, id string, permit bool) *parkingv1.ReservationInput {
	input := &parkingv1.ReservationInput{
		LicensePlate:        plate,
		HasAccessiblePermit: permit,
	}

	if id != "" {
		input.SpaceId = &id
	}

	return input
}

func TestCreateReservationsValidation(t *testing.T) {
	server := NewParking("n1")

	tests := []struct {
		name   string
		inputs []*parkingv1.ReservationInput
		code   codes.Code
	}{
		{
			"empty request",
			nil,
			codes.InvalidArgument,
		},
		{
			"nil item",
			[]*parkingv1.ReservationInput{nil},
			codes.InvalidArgument,
		},
		{
			"empty license plate",
			[]*parkingv1.ReservationInput{
				reservationInput("", "P01", false),
			},
			codes.InvalidArgument,
		},
		{
			"invalid space ID",
			[]*parkingv1.ReservationInput{
				reservationInput("111", "ABC", false),
			},
			codes.InvalidArgument,
		},
		{
			"duplicate license plate",
			[]*parkingv1.ReservationInput{
				reservationInput("111", "P01", false),
				reservationInput("111", "P15", true),
			},
			codes.InvalidArgument,
		},
		{
			"duplicate requested space",
			[]*parkingv1.ReservationInput{
				reservationInput("111", "P01", false),
				reservationInput("222", "P01", false),
			},
			codes.InvalidArgument,
		},
		{
			"last space missing",
			[]*parkingv1.ReservationInput{
				reservationInput("111", "P01", false),
				reservationInput("222", "P99999", false),
			},
			codes.NotFound,
		},
		{
			"last space reserved",
			[]*parkingv1.ReservationInput{
				reservationInput("111", "P01", false),
				reservationInput("222", "P02", false),
			},
			codes.FailedPrecondition,
		},
		{
			"last vehicle has no accessible permit",
			[]*parkingv1.ReservationInput{
				reservationInput("111", "P01", false),
				reservationInput("222", "P15", false),
			},
			codes.PermissionDenied,
		},
		{
			"insufficient automatic allocation capacity",
			[]*parkingv1.ReservationInput{
				reservationInput("111", "", false),
				reservationInput("222", "", false),
			},
			codes.FailedPrecondition,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result, err := server.CreateReservations(
				context.Background(),
				&parkingv1.CreateReservationsRequest{
					Reservations: tc.inputs,
				},
			)

			if status.Code(err) != tc.code || result != nil {
				t.Fatalf(
					"result=%v, error=%v; want nil and %s",
					result, err, tc.code,
				)
			}
		})
	}
}

func TestCreateReservationsResults(t *testing.T) {
	server := NewParking("n1")

	inputs := []*parkingv1.ReservationInput{
		reservationInput("111", "P15", true),
		reservationInput("222", "P01", false),
	}

	for _, items := range [][]*parkingv1.ReservationInput{
		inputs[:1],
		inputs,
	} {
		result, err := server.CreateReservations(
			context.Background(),
			&parkingv1.CreateReservationsRequest{
				Reservations: items,
			},
		)

		if err != nil {
			t.Fatal(err)
		}

		reservations := result.GetReservations()

		if len(reservations) != len(items) {
			t.Fatalf(
				"got %d reservations, want %d",
				len(reservations), len(items),
			)
		}

		ids := make(map[string]bool)

		for i, r := range reservations {
			if r.GetSpaceId() != items[i].GetSpaceId() ||
				r.GetLicensePlate() != items[i].GetLicensePlate() ||
				r.GetHasAccessiblePermit() != items[i].GetHasAccessiblePermit() {
				t.Fatalf("unexpected reservation at index %d: %v", i, r)
			}

			if r.GetReservationId() == "" || ids[r.GetReservationId()] {
				t.Fatalf("missing or duplicate reservation ID")
			}

			ids[r.GetReservationId()] = true

			if err := r.GetCreationTime().CheckValid(); err != nil {
				t.Fatal(err)
			}

			if err := r.GetExpirationTime().CheckValid(); err != nil {
				t.Fatal(err)
			}

			duration := r.GetExpirationTime().AsTime().Sub(
				r.GetCreationTime().AsTime(),
			)

			if duration != 30*time.Minute {
				t.Fatalf("reservation duration=%v, want 30 minutes", duration)
			}
		}
	}
}
