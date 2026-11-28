package httpapi_test

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"
	"github.com/ayan-maha/ParkingSystem/internal/httpapi"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

type incompleteStreamServer struct {
	parkingv1.UnimplementedParkingServiceServer
}

func (s *incompleteStreamServer) ListSpaces(
	req *parkingv1.ListSpacesRequest,
	stream parkingv1.ParkingService_ListSpacesServer,
) error {
	// Send a parking space but deliberately omit fin.
	return stream.Send(&parkingv1.ListSpacesResponse{
		Space: &parkingv1.ParkingSpace{
			SpaceId: "P01",
			Type:    parkingv1.SpaceType_SPACE_TYPE_REGULAR,
			Status:  parkingv1.SpaceStatus_SPACE_STATUS_AVAILABLE,
		},
	})
}

func TestIncompleteStream(t *testing.T) {
	lis := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer()

	parkingv1.RegisterParkingServiceServer(
		server, &incompleteStreamServer{},
	)

	go func() { _ = server.Serve(lis) }()

	t.Cleanup(func() {
		server.Stop()
		_ = lis.Close()
	})

	conn, err := grpc.NewClient(
		"passthrough:///parking",
		grpc.WithTransportCredentials(
			insecure.NewCredentials(),
		),
		grpc.WithContextDialer(
			func(context.Context, string) (net.Conn, error) {
				return lis.Dial()
			},
		),
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	handler := httpapi.NewHTTPHandler(
		parkingv1.NewParkingServiceClient(conn),
		http.NewServeMux(),
	)

	ctx, cancel := context.WithTimeout(
		context.Background(), 5*time.Second,
	)
	defer cancel()

	req := httptest.NewRequest(
		http.MethodGet, "/v1/spaces", nil,
	).WithContext(ctx)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf(
			"status %d, want 503: %s",
			w.Code, w.Body.String(),
		)
	}
}
