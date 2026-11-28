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
	"github.com/ayan-maha/ParkingSystem/internal/grpcsvc"
	"github.com/ayan-maha/ParkingSystem/internal/httpapi"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

// Exercise the generated REST layer, validation, and real gRPC streams together.
func TestParkingAPI(t *testing.T) {
	lis := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer()
	parkingv1.RegisterParkingServiceServer(server, grpcsvc.NewParking("n1"))
	go func() { _ = server.Serve(lis) }()
	t.Cleanup(func() { server.Stop(); _ = lis.Close() })
	conn, err := grpc.NewClient("passthrough:///parking", grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return lis.Dial() }))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	handler := httpapi.NewHTTPHandler(parkingv1.NewParkingServiceClient(conn), http.NewServeMux())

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
		{"forwarded reservation", "POST", "/v1/reservations", `{"licensePlate":"123","hasAccessiblePermit":false}`, 201, `"R1001-n1"`},
		{"permit required field", "POST", "/v1/reservations", `{"licensePlate":"123"}`, 400, ""},
		{"empty plate", "POST", "/v1/reservations", `{"licensePlate":"","hasAccessiblePermit":false}`, 400, ""},
		{"permit forbidden", "POST", "/v1/reservations", `{"licensePlate":"123","hasAccessiblePermit":false,"spaceId":"P15"}`, 403, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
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
				CreatedAt           time.Time
				ExpiresAt           time.Time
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

		for _, r := range result.Reservations {
			if r.CreatedAt.IsZero() ||
				r.ExpiresAt.Sub(r.CreatedAt) != 30*time.Minute {
				t.Fatalf("invalid reservation timestamps: %v", r)
			}
		}
	})

	t.Run("old batch route removed", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/v1/spaces/batch", strings.NewReader(`{"spaces":[{"spaceId":"P30","type":"REGULAR"}]}`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status %d, want 405: %s", w.Code, w.Body.String())
		}
	})

	t.Run("unsupported method", func(t *testing.T) {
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
