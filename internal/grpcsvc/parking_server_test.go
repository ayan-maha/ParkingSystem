package grpcsvc

import (
	"context"
	"testing"

	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestCreationValidation(t *testing.T) {
	server := NewParking("n1")
	for _, tc := range []struct {
		name  string
		input *parkingv1.CreateSpaceInput
		code  codes.Code
	}{
		{"missing input", nil, codes.InvalidArgument},
		{"empty ID", &parkingv1.CreateSpaceInput{Type: parkingv1.SpaceType_SPACE_TYPE_REGULAR}, codes.InvalidArgument},
		{"missing type", &parkingv1.CreateSpaceInput{SpaceId: "P30"}, codes.InvalidArgument},
		{"unknown type", &parkingv1.CreateSpaceInput{SpaceId: "P30", Type: parkingv1.SpaceType(99)}, codes.InvalidArgument},
		{"existing ID", &parkingv1.CreateSpaceInput{SpaceId: "P02", Type: parkingv1.SpaceType_SPACE_TYPE_REGULAR}, codes.AlreadyExists},
	} {
		t.Run(tc.name, func(t *testing.T) {
			one, err := server.CreateSpace(context.Background(), &parkingv1.CreateSpaceRequest{Space: tc.input})
			if status.Code(err) != tc.code || one != nil {
				t.Fatalf("single result=%v, error=%v; want nil and %s", one, err, tc.code)
			}
			// A valid first item must not turn a failing last item into partial success.
			batch, err := server.CreateSpacesBatch(context.Background(), &parkingv1.CreateSpacesBatchRequest{
				Spaces: []*parkingv1.CreateSpaceInput{{SpaceId: "P31", Type: parkingv1.SpaceType_SPACE_TYPE_ACCESSIBLE}, tc.input},
			})
			if status.Code(err) != tc.code || batch != nil {
				t.Fatalf("batch result=%v, error=%v; want nil and %s", batch, err, tc.code)
			}
		})
	}
	for _, req := range []*parkingv1.CreateSpacesBatchRequest{
		nil,
		{},
		{Spaces: []*parkingv1.CreateSpaceInput{
			{SpaceId: "P30", Type: parkingv1.SpaceType_SPACE_TYPE_REGULAR},
			{SpaceId: "P30", Type: parkingv1.SpaceType_SPACE_TYPE_ACCESSIBLE},
		}},
	} {
		result, err := server.CreateSpacesBatch(context.Background(), req)
		if status.Code(err) != codes.InvalidArgument || result != nil {
			t.Fatalf("invalid batch result=%v, error=%v", result, err)
		}
	}
	if result, err := server.CreateSpace(context.Background(), nil); status.Code(err) != codes.InvalidArgument || result != nil {
		t.Fatalf("nil single request result=%v, error=%v", result, err)
	}
}

func TestCreationResults(t *testing.T) {
	server := NewParking("n1")
	inputs := []*parkingv1.CreateSpaceInput{
		{SpaceId: "P31", Type: parkingv1.SpaceType_SPACE_TYPE_ACCESSIBLE},
		{SpaceId: "P30", Type: parkingv1.SpaceType_SPACE_TYPE_REGULAR},
	}
	for _, input := range inputs {
		one, err := server.CreateSpace(context.Background(), &parkingv1.CreateSpaceRequest{Space: input})
		if err != nil {
			t.Fatal(err)
		}
		if space := one.GetSpace(); space.GetSpaceId() != input.GetSpaceId() || space.GetType() != input.GetType() || space.GetStatus() != parkingv1.SpaceStatus_SPACE_STATUS_AVAILABLE {
			t.Fatalf("unexpected single space: %v", space)
		}
	}
	for _, items := range [][]*parkingv1.CreateSpaceInput{inputs[:1], inputs} {
		batch, err := server.CreateSpacesBatch(context.Background(), &parkingv1.CreateSpacesBatchRequest{Spaces: items})
		if err != nil {
			t.Fatal(err)
		}
		if len(batch.GetSpaces()) != len(items) {
			t.Fatalf("got %d results, want %d", len(batch.GetSpaces()), len(items))
		}
		for i, space := range batch.GetSpaces() {
			if space.GetSpaceId() != items[i].GetSpaceId() || space.GetType() != items[i].GetType() || space.GetStatus() != parkingv1.SpaceStatus_SPACE_STATUS_AVAILABLE {
				t.Fatalf("unexpected batch result at index %d: %v", i, space)
			}
		}
	}
}
