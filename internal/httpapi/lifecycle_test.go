package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ayan-maha/ParkingSystem/internal/sm"
)

// Send a request through the complete REST -> gRPC ->
// executor -> state machine pipeline.
func request(
	handler http.Handler,
	method string,
	path string,
	body string,
) *httptest.ResponseRecorder {

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)

	defer cancel()

	req := httptest.NewRequest(
		method,
		path,
		strings.NewReader(body),
	).WithContext(ctx)

	req.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	return w
}

func expectHTTP(
	t *testing.T,
	handler http.Handler,
	method string,
	path string,
	body string,
	expectedStatus int,
	expectedContent string,
) *httptest.ResponseRecorder {

	t.Helper()

	w := request(handler, method, path, body)

	if w.Code != expectedStatus {
		t.Fatalf(
			"%s %s: status=%d, want %d: %s",
			method, path,
			w.Code, expectedStatus,
			w.Body.String(),
		)
	}

	if !strings.Contains(w.Body.String(), expectedContent) {
		t.Fatalf(
			"%s %s: missing %q: %s",
			method, path,
			expectedContent,
			w.Body.String(),
		)
	}

	return w
}

func TestRESTLifecycle(t *testing.T) {

	h := newParkingHandler(t, sm.NewState())

	// Initially empty.
	expectHTTP(t, h,
		"GET", "/v1/spaces", "",
		200, `[]`,
	)

	// Create a real parking space.
	expectHTTP(t, h,
		"POST", "/v1/spaces",
		`{"spaceId":"P01","type":"REGULAR"}`,
		201, `"AVAILABLE"`,
	)

	// Verify that it is stored.
	expectHTTP(t, h,
		"GET", "/v1/spaces/P01", "",
		200, `"P01"`,
	)

	// Create a real reservation.
	w := expectHTTP(t, h,
		"POST", "/v1/reservations",
		`{
			"licensePlate":"1234567",
			"hasAccessiblePermit":false,
			"spaceId":"P01"
		}`,
		201, `"R0001"`,
	)

	var reservation struct {
		ReservationId string
		SpaceId       string
		LicensePlate  string
		CreatedAt     time.Time
		ExpiresAt     time.Time
	}

	if err := json.Unmarshal(
		w.Body.Bytes(), &reservation,
	); err != nil {
		t.Fatal(err)
	}

	if reservation.ReservationId != "R0001" ||
		reservation.SpaceId != "P01" ||
		reservation.LicensePlate != "1234567" ||
		reservation.CreatedAt.IsZero() ||
		reservation.ExpiresAt.Sub(reservation.CreatedAt) !=
			30*time.Minute {
		t.Fatal("incorrect reservation response")
	}

	expectHTTP(t, h,
		"GET", "/v1/reservations/R0001", "",
		200, `"1234567"`,
	)

	expectHTTP(t, h,
		"GET", "/v1/spaces/P01", "",
		200, `"RESERVED"`,
	)

	// Double booking must fail.
	expectHTTP(t, h,
		"POST", "/v1/reservations",
		`{
			"licensePlate":"7654321",
			"hasAccessiblePermit":false,
			"spaceId":"P01"
		}`,
		409, "",
	)

	// Check actual statistics.
	w = expectHTTP(t, h,
		"GET", "/v1/parking/stats", "",
		200, "",
	)

	var stats struct {
		TotalSpaces      int
		AvailableSpaces  int
		ReservedSpaces   int
		RegularSpaces    int
		AccessibleSpaces int
	}

	if err := json.Unmarshal(
		w.Body.Bytes(), &stats,
	); err != nil {
		t.Fatal(err)
	}

	if stats.TotalSpaces != 1 ||
		stats.AvailableSpaces != 0 ||
		stats.ReservedSpaces != 1 ||
		stats.RegularSpaces != 1 ||
		stats.AccessibleSpaces != 0 {
		t.Fatalf("incorrect statistics: %+v", stats)
	}

	// A reserved space cannot be deleted.
	expectHTTP(t, h,
		"DELETE", "/v1/spaces/P01", "",
		409, "",
	)

	// Release the space.
	expectHTTP(t, h,
		"DELETE", "/v1/reservations/R0001", "",
		204, "",
	)

	expectHTTP(t, h,
		"GET", "/v1/reservations/R0001", "",
		404, "",
	)

	expectHTTP(t, h,
		"GET", "/v1/spaces/P01", "",
		200, `"AVAILABLE"`,
	)

	// Reserve again. The identifier must not be reused.
	expectHTTP(t, h,
		"POST", "/v1/reservations",
		`{
			"licensePlate":"7654321",
			"hasAccessiblePermit":false,
			"spaceId":"P01"
		}`,
		201, `"R0002"`,
	)

	expectHTTP(t, h,
		"DELETE", "/v1/reservations/R0002", "",
		204, "",
	)

	// Space deletion must now succeed.
	expectHTTP(t, h,
		"DELETE", "/v1/spaces/P01", "",
		204, "",
	)

	expectHTTP(t, h,
		"GET", "/v1/spaces/P01", "",
		404, "",
	)

	expectHTTP(t, h,
		"GET", "/v1/spaces", "",
		200, `[]`,
	)
}

func TestRESTAtomicGroup(t *testing.T) {

	h := newParkingHandler(t, sm.NewState())

	expectHTTP(t, h,
		"POST", "/v1/spaces",
		`{"spaceId":"P01","type":"REGULAR"}`,
		201, "",
	)

	expectHTTP(t, h,
		"POST", "/v1/spaces",
		`{"spaceId":"P15","type":"ACCESSIBLE"}`,
		201, "",
	)

	// The first reservation can succeed, but the second
	// fails because an accessible permit is required.
	expectHTTP(t, h,
		"POST", "/v1/reservations/groups",
		`{
			"reservations":[
				{
					"licensePlate":"1111111",
					"hasAccessiblePermit":false,
					"spaceId":"P01"
				},
				{
					"licensePlate":"2222222",
					"hasAccessiblePermit":false,
					"spaceId":"P15"
				}
			]
		}`,
		403, "",
	)

	// Neither parking space may be reserved.
	expectHTTP(t, h,
		"GET", "/v1/spaces/P01", "",
		200, `"AVAILABLE"`,
	)

	expectHTTP(t, h,
		"GET", "/v1/spaces/P15", "",
		200, `"AVAILABLE"`,
	)

	expectHTTP(t, h,
		"GET", "/v1/reservations/R0001", "",
		404, "",
	)

	expectHTTP(t, h,
		"GET", "/v1/spaces?status=RESERVED", "",
		200, `[]`,
	)

	// Retry with a valid permit.
	w := expectHTTP(t, h,
		"POST", "/v1/reservations/groups",
		`{
			"reservations":[
				{
					"licensePlate":"1111111",
					"hasAccessiblePermit":false,
					"spaceId":"P01"
				},
				{
					"licensePlate":"2222222",
					"hasAccessiblePermit":true,
					"spaceId":"P15"
				}
			]
		}`,
		201, "",
	)

	var group struct {
		Reservations []struct {
			ReservationId string
			SpaceId       string
		}
	}

	if err := json.Unmarshal(
		w.Body.Bytes(), &group,
	); err != nil {
		t.Fatal(err)
	}

	if len(group.Reservations) != 2 {
		t.Fatal("incorrect group size")
	}

	if group.Reservations[0].ReservationId != "R0001" ||
		group.Reservations[0].SpaceId != "P01" ||
		group.Reservations[1].ReservationId != "R0002" ||
		group.Reservations[1].SpaceId != "P15" {
		t.Fatal("incorrect allocation, ordering, or reservation counter")
	}

	expectHTTP(t, h,
		"GET", "/v1/spaces/P01", "",
		200, `"RESERVED"`,
	)

	expectHTTP(t, h,
		"GET", "/v1/spaces/P15", "",
		200, `"RESERVED"`,
	)

	// Individual cancellation must not affect other
	// reservations created in the same group.
	expectHTTP(t, h,
		"DELETE", "/v1/reservations/R0001", "",
		204, "",
	)

	expectHTTP(t, h,
		"GET", "/v1/spaces/P01", "",
		200, `"AVAILABLE"`,
	)

	expectHTTP(t, h,
		"GET", "/v1/spaces/P15", "",
		200, `"RESERVED"`,
	)

	expectHTTP(t, h,
		"GET", "/v1/reservations/R0002", "",
		200, `"P15"`,
	)
}
