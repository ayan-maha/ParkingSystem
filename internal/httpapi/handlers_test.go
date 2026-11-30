package httpapi_test

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"
	"github.com/ayan-maha/ParkingSystem/internal/executor"
	"github.com/ayan-maha/ParkingSystem/internal/grpcsvc"
	"github.com/ayan-maha/ParkingSystem/internal/httpapi"
	"github.com/ayan-maha/ParkingSystem/internal/sm"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

// Exercise the generated REST layer, validation, and real gRPC streams together.
// Create an independent HTTP handler connected to real parking state.
func newParkingHandler(t *testing.T, state *parkingv1.State) http.Handler {
	t.Helper()

	ctx, cancel := context.WithCancel(context.Background())

	e := executor.New(state)
	go e.Run(ctx)

	t.Cleanup(func() {
		cancel()
		<-e.Done()
	})

	lis := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer()
	parkingv1.RegisterParkingServiceServer(server, grpcsvc.NewParking("n1", e))
	go func() { _ = server.Serve(lis) }()
	t.Cleanup(func() { server.Stop(); _ = lis.Close() })
	conn, err := grpc.NewClient("passthrough:///parking", grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return lis.Dial() }))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return httpapi.NewHTTPHandler(
		parkingv1.NewParkingServiceClient(conn),
		http.NewServeMux(),
	)
}

// Create the initial state expected by the HTTP validation tests.
func parkingFixture() *parkingv1.State {

	state := sm.NewState()

	regular := parkingv1.SpaceType_SPACE_TYPE_REGULAR
	accessible := parkingv1.SpaceType_SPACE_TYPE_ACCESSIBLE

	state.Spaces["P01"] = &parkingv1.StoredSpace{
		SpaceId: "P01",
		Type:    regular,
	}

	state.Spaces["P02"] = &parkingv1.StoredSpace{
		SpaceId: "P02",
		Type:    regular,
	}

	state.Spaces["P15"] = &parkingv1.StoredSpace{
		SpaceId: "P15",
		Type:    accessible,
	}

	state.Reservations["R0001"] = &parkingv1.StoredReservation{
		ReservationId: "R0001",
		SpaceId:       "P02",
		LicensePlate:  "9999999",
	}

	state.LastReservationNumber = 1

	return state
}

func TestParkingAPI(t *testing.T) {

	cases := []struct {
		name, method, path, body string
		status                   int
		contains                 string
	}{
		{"list stream", "GET", "/v1/spaces", "", 200, `"P15"`},
		{"filter stream", "GET", "/v1/spaces?type=ACCESSIBLE", "", 200, `"P15"`},
		{"empty stream", "GET", "/v1/spaces?type=ACCESSIBLE&status=RESERVED", "", 200, `[]`},
		{"invalid filter", "GET", "/v1/spaces?type=INVALID", "", 400, ""},
		{"invalid status", "GET", "/v1/spaces?status=INVALID", "", 400, ""},
		{"missing space", "GET", "/v1/spaces/P99999", "", 404, ""},
		{"create", "POST", "/v1/spaces", `{"spaceId":"P25","type":"REGULAR"}`, 201, `"P25"`},
		{"create conflict", "POST", "/v1/spaces", `{"spaceId":"P02","type":"REGULAR"}`, 409, ""},
		{"create invalid enum", "POST", "/v1/spaces", `{"spaceId":"P25","type":"INVALID"}`, 400, ""},
		{"create missing type", "POST", "/v1/spaces", `{"spaceId":"P25"}`, 400, ""},
		{"invalid space path", "GET", "/v1/spaces/ABC", "", 400, ""},
		{"invalid create id", "POST", "/v1/spaces", `{"spaceId":"ABC","type":"REGULAR"}`, 400, ""},
		{"invalid reservation space id", "POST", "/v1/reservations", `{"licensePlate":"123","hasAccessiblePermit":false,"spaceId":"ABC"}`, 400, ""},
		{"create empty id", "POST", "/v1/spaces", `{"spaceId":"","type":"REGULAR"}`, 400, ""},
		{"null body", "POST", "/v1/spaces", `null`, 400, ""},
		{"missing body", "POST", "/v1/spaces", "", 400, ""},
		{"malformed body", "POST", "/v1/spaces", `{`, 400, ""},
		{"group success", "POST", "/v1/reservations/groups", `{"reservations":[{"licensePlate":"111","hasAccessiblePermit":false,"spaceId":"P01"},{"licensePlate":"222","hasAccessiblePermit":true,"spaceId":"P15"}]}`, 201, `"reservations"`},
		{"one-item group", "POST", "/v1/reservations/groups", `{"reservations":[{"licensePlate":"111","hasAccessiblePermit":false}]}`, 400, ""},
		{"empty group", "POST", "/v1/reservations/groups", `{"reservations":[]}`, 400, ""},
		{"missing group body", "POST", "/v1/reservations/groups", "", 400, ""},
		{"null group item", "POST", "/v1/reservations/groups", `{"reservations":[{"licensePlate":"111","hasAccessiblePermit":false},null]}`, 400, ""},
		{"invalid group space ID", "POST", "/v1/reservations/groups", `{"reservations":[{"licensePlate":"111","hasAccessiblePermit":false,"spaceId":"P01"},{"licensePlate":"222","hasAccessiblePermit":false,"spaceId":"ABC"}]}`, 400, ""},
		{"duplicate group plate", "POST", "/v1/reservations/groups", `{"reservations":[{"licensePlate":"111","hasAccessiblePermit":false,"spaceId":"P01"},{"licensePlate":"111","hasAccessiblePermit":true,"spaceId":"P15"}]}`, 400, ""},
		{"duplicate group space", "POST", "/v1/reservations/groups", `{"reservations":[{"licensePlate":"111","hasAccessiblePermit":false,"spaceId":"P01"},{"licensePlate":"222","hasAccessiblePermit":false,"spaceId":"P01"}]}`, 400, ""},
		{"group permit forbidden", "POST", "/v1/reservations/groups", `{"reservations":[{"licensePlate":"111","hasAccessiblePermit":false,"spaceId":"P01"},{"licensePlate":"222","hasAccessiblePermit":false,"spaceId":"P15"}]}`, 403, ""},
		{"group missing space", "POST", "/v1/reservations/groups", `{"reservations":[{"licensePlate":"111","hasAccessiblePermit":false,"spaceId":"P01"},{"licensePlate":"222","hasAccessiblePermit":false,"spaceId":"P99999"}]}`, 404, ""},
		{"group reserved space", "POST", "/v1/reservations/groups", `{"reservations":[{"licensePlate":"111","hasAccessiblePermit":false,"spaceId":"P01"},{"licensePlate":"222","hasAccessiblePermit":false,"spaceId":"P02"}]}`, 409, ""},
		{"group insufficient capacity", "POST", "/v1/reservations/groups", `{"reservations":[{"licensePlate":"111","hasAccessiblePermit":false},{"licensePlate":"222","hasAccessiblePermit":false}]}`, 409, ""},
		{"put invalid enum", "PUT", "/v1/spaces/P01", `{"type":"INVALID"}`, 400, ""},
		{"put missing type", "PUT", "/v1/spaces/P01", `{}`, 400, ""},
		{"put success", "PUT", "/v1/spaces/P01", `{"type":"ACCESSIBLE"}`, 200, `"ACCESSIBLE"`},
		{"put creates", "PUT", "/v1/spaces/P99", `{"type":"REGULAR"}`, 201, `"P99"`},
		{"put reserved unchanged", "PUT", "/v1/spaces/P02", `{"type":"REGULAR"}`, 200, `"RESERVED"`},
		{"put reserved conflict", "PUT", "/v1/spaces/P02", `{"type":"ACCESSIBLE"}`, 409, ""},
		{"delete", "DELETE", "/v1/spaces/P01", "", 204, ""},
		{"automatic reservation", "POST", "/v1/reservations", `{"licensePlate":"123","hasAccessiblePermit":false}`, 201, `"R0002"`},
		{"permit required field", "POST", "/v1/reservations", `{"licensePlate":"123"}`, 400, ""},
		{"empty plate", "POST", "/v1/reservations", `{"licensePlate":"","hasAccessiblePermit":false}`, 400, ""},
		{"permit forbidden", "POST", "/v1/reservations", `{"licensePlate":"123","hasAccessiblePermit":false,"spaceId":"P15"}`, 403, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handler := newParkingHandler(t, parkingFixture())

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)).WithContext(ctx)
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			if w.Code != tc.status {
				t.Fatalf("status %d, want %d: %s", w.Code, tc.status, w.Body.String())
			}
			if !strings.Contains(w.Body.String(), tc.contains) {
				t.Fatalf("response missing %q: %s", tc.contains, w.Body.String())
			}
			if tc.status >= 400 {
				var problem struct {
					Title  string
					Status int
					Detail string
				}
				if err := json.Unmarshal(w.Body.Bytes(), &problem); err != nil {
					t.Fatal(err)
				}
				if w.Header().Get("Content-Type") != "application/problem+json" || problem.Status != tc.status || problem.Title == "" || problem.Detail == "" {
					t.Fatalf("invalid Problem Details response: %s", w.Body.String())
				}
			}
		})
	}

	t.Run("group response order", func(t *testing.T) {
		handler := newParkingHandler(t, parkingFixture())

		req := httptest.NewRequest(
			http.MethodPost,
			"/v1/reservations/groups",
			strings.NewReader(`{"reservations":[{"licensePlate":"111","hasAccessiblePermit":true,"spaceId":"P15"},{"licensePlate":"222","hasAccessiblePermit":false,"spaceId":"P01"}]}`),
		)

		req.Header.Set("Content-Type", "application/json")

		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)

		if w.Code != http.StatusCreated {
			t.Fatalf("unexpected status: %d %s", w.Code, w.Body.String())
		}

		var result struct {
			Reservations []struct {
				ReservationId       string
				SpaceId             string
				LicensePlate        string
				HasAccessiblePermit bool
			}
		}

		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}

		if len(result.Reservations) != 2 {
			t.Fatalf("expected two reservations: %s", w.Body.String())
		}

		first := result.Reservations[0]
		second := result.Reservations[1]

		if first.SpaceId != "P15" ||
			second.SpaceId != "P01" ||
			first.LicensePlate != "111" ||
			second.LicensePlate != "222" ||
			!first.HasAccessiblePermit ||
			second.HasAccessiblePermit {
			t.Fatalf("unexpected reservation order or contents: %s", w.Body.String())
		}

		if first.ReservationId == "" ||
			second.ReservationId == "" ||
			first.ReservationId == second.ReservationId {
			t.Fatal("expected distinct reservation IDs")
		}

		// Verify the public reservation representation.
		var raw struct {
			Reservations []map[string]json.RawMessage
		}

		if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil {
			t.Fatal(err)
		}

		for _, r := range raw.Reservations {
			if len(r) != 4 {
				t.Fatalf("unexpected reservation fields: %v", r)
			}

			for _, field := range []string{
				"reservationId",
				"spaceId",
				"licensePlate",
				"hasAccessiblePermit",
			} {
				if _, exists := r[field]; !exists {
					t.Fatalf("missing reservation field: %s", field)
				}
			}
		}

	})

	t.Run("old batch route removed", func(t *testing.T) {
		handler := newParkingHandler(t, parkingFixture())

		req := httptest.NewRequest(http.MethodPost, "/v1/spaces/batch", strings.NewReader(`{"spaces":[{"spaceId":"P30","type":"REGULAR"}]}`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status %d, want 405: %s", w.Code, w.Body.String())
		}
	})

	t.Run("unsupported method", func(t *testing.T) {
		handler := newParkingHandler(t, parkingFixture())

		req := httptest.NewRequest(http.MethodPatch, "/v1/spaces/P01", strings.NewReader(`{"type":"REGULAR"}`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status %d, want 405: %s", w.Code, w.Body.String())
		}
		allowed := w.Header().Get("Allow")
		if strings.Contains(allowed, http.MethodPatch) || !strings.Contains(allowed, http.MethodPut) {
			t.Fatalf("unexpected allowed methods: %q", allowed)
		}
	})
}
