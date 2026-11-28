package httpapi_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"testing"

	"github.com/ayan-maha/ParkingSystem/internal/sm"
)

// Execute multiple HTTP requests concurrently.
func concurrentPosts(
	h http.Handler,
	path string,
	bodies []string,
) []int {

	results := make([]int, len(bodies))

	var wg sync.WaitGroup

	// Start all requests together.
	start := make(chan struct{})

	for i, body := range bodies {
		wg.Add(1)

		go func(i int, body string) {
			defer wg.Done()

			<-start

			w := request(h, "POST", path, body)
			results[i] = w.Code

		}(i, body)
	}

	close(start)
	wg.Wait()

	return results
}

func verifyConcurrentResults(
	t *testing.T,
	results []int,
	wantSuccess int,
	wantConflict int,
) {
	t.Helper()

	success := 0
	conflict := 0

	for _, code := range results {
		switch code {

		case http.StatusCreated:
			success++

		case http.StatusConflict:
			conflict++

		default:
			t.Errorf("unexpected HTTP status: %d", code)
		}
	}

	if success != wantSuccess ||
		conflict != wantConflict {

		t.Fatalf(
			"success=%d conflict=%d; want %d and %d",
			success, conflict,
			wantSuccess, wantConflict,
		)
	}
}

func verifyStats(
	t *testing.T,
	h http.Handler,
	total int,
	available int,
	reserved int,
) {
	t.Helper()

	w := expectHTTP(
		t, h,
		"GET", "/v1/parking/stats", "",
		200, "",
	)

	var stats struct {
		TotalSpaces     int
		AvailableSpaces int
		ReservedSpaces  int
	}

	if err := json.Unmarshal(
		w.Body.Bytes(), &stats,
	); err != nil {
		t.Fatal(err)
	}

	if stats.TotalSpaces != total ||
		stats.AvailableSpaces != available ||
		stats.ReservedSpaces != reserved {

		t.Fatalf("unexpected statistics: %+v", stats)
	}
}

// Concurrent creation must not lose any writes.
func TestConcurrentRESTSpaceCreation(t *testing.T) {

	h := newParkingHandler(t, sm.NewState())

	const n = 100

	bodies := make([]string, n)

	for i := range bodies {
		bodies[i] = fmt.Sprintf(
			`{"spaceId":"P%d","type":"REGULAR"}`,
			i+1,
		)
	}

	results := concurrentPosts(
		h, "/v1/spaces", bodies,
	)

	verifyConcurrentResults(t, results, n, 0)

	verifyStats(t, h, n, n, 0)

	w := expectHTTP(
		t, h,
		"GET", "/v1/spaces", "",
		200, "",
	)

	var spaces []struct {
		SpaceId string
	}

	if err := json.Unmarshal(
		w.Body.Bytes(), &spaces,
	); err != nil {
		t.Fatal(err)
	}

	if len(spaces) != n {
		t.Fatalf("got %d spaces, want %d", len(spaces), n)
	}

	// Verify deterministic numerical ordering.
	for i, space := range spaces {
		expected := fmt.Sprintf("P%d", i+1)

		if space.SpaceId != expected {
			t.Fatalf(
				"position %d: got %s, want %s",
				i, space.SpaceId, expected,
			)
		}
	}
}

// Multiple vehicles compete for the same parking space.
func TestConcurrentRESTDoubleBooking(t *testing.T) {

	h := newParkingHandler(t, sm.NewState())

	expectHTTP(t, h,
		"POST", "/v1/spaces",
		`{"spaceId":"P01","type":"REGULAR"}`,
		201, "",
	)

	const n = 50

	bodies := make([]string, n)

	for i := range bodies {
		bodies[i] = fmt.Sprintf(
			`{
				"licensePlate":"CAR%d",
				"hasAccessiblePermit":false,
				"spaceId":"P01"
			}`,
			i+1,
		)
	}

	results := concurrentPosts(
		h, "/v1/reservations", bodies,
	)

	verifyConcurrentResults(t, results, 1, n-1)

	verifyStats(t, h, 1, 0, 1)

	expectHTTP(t, h,
		"GET", "/v1/spaces/P01", "",
		200, `"R0001"`,
	)

	// Failed requests must not consume reservation IDs.
	expectHTTP(t, h,
		"GET", "/v1/reservations/R0002", "",
		404, "",
	)

	expectHTTP(t, h,
		"DELETE", "/v1/reservations/R0001", "",
		204, "",
	)

	expectHTTP(t, h,
		"POST", "/v1/reservations",
		`{
			"licensePlate":"NEXTCAR",
			"hasAccessiblePermit":false,
			"spaceId":"P01"
		}`,
		201, `"R0002"`,
	)
}

// One vehicle cannot hold multiple active reservations,
// even when different spaces are requested concurrently.
func TestConcurrentRESTDuplicateVehicle(t *testing.T) {

	h := newParkingHandler(t, sm.NewState())

	const n = 20

	bodies := make([]string, n)

	for i := range bodies {

		expectHTTP(t, h,
			"POST", "/v1/spaces",
			fmt.Sprintf(
				`{"spaceId":"P%d","type":"REGULAR"}`,
				i+1,
			),
			201, "",
		)

		bodies[i] = fmt.Sprintf(
			`{
				"licensePlate":"SAMECAR",
				"hasAccessiblePermit":false,
				"spaceId":"P%d"
			}`,
			i+1,
		)
	}

	results := concurrentPosts(
		h, "/v1/reservations", bodies,
	)

	verifyConcurrentResults(t, results, 1, n-1)

	verifyStats(t, h, n, n-1, 1)

	expectHTTP(t, h,
		"GET", "/v1/reservations/R0001", "",
		200, `"SAMECAR"`,
	)

	expectHTTP(t, h,
		"GET", "/v1/reservations/R0002", "",
		404, "",
	)
}

// Two groups compete for P03.
// The losing group must leave its other space untouched.
func TestConcurrentRESTAtomicGroups(t *testing.T) {

	h := newParkingHandler(t, sm.NewState())

	for i := 1; i <= 3; i++ {

		expectHTTP(t, h,
			"POST", "/v1/spaces",
			fmt.Sprintf(
				`{"spaceId":"P%02d","type":"REGULAR"}`,
				i,
			),
			201, "",
		)
	}

	bodies := []string{
		`{
			"reservations":[
				{
					"licensePlate":"GROUPA1",
					"hasAccessiblePermit":false,
					"spaceId":"P01"
				},
				{
					"licensePlate":"GROUPA2",
					"hasAccessiblePermit":false,
					"spaceId":"P03"
				}
			]
		}`,
		`{
			"reservations":[
				{
					"licensePlate":"GROUPB1",
					"hasAccessiblePermit":false,
					"spaceId":"P02"
				},
				{
					"licensePlate":"GROUPB2",
					"hasAccessiblePermit":false,
					"spaceId":"P03"
				}
			]
		}`,
	}

	results := concurrentPosts(
		h, "/v1/reservations/groups", bodies,
	)

	verifyConcurrentResults(t, results, 1, 1)

	verifyStats(t, h, 3, 1, 2)

	// Shared space is reserved by the winning group.
	expectHTTP(t, h,
		"GET", "/v1/spaces/P03", "",
		200, `"RESERVED"`,
	)

	// Verify that the losing group's first space was not
	// partially reserved.
	if results[0] == http.StatusCreated {

		expectHTTP(t, h,
			"GET", "/v1/spaces/P01", "",
			200, `"RESERVED"`,
		)

		expectHTTP(t, h,
			"GET", "/v1/spaces/P02", "",
			200, `"AVAILABLE"`,
		)

	} else {

		expectHTTP(t, h,
			"GET", "/v1/spaces/P02", "",
			200, `"RESERVED"`,
		)

		expectHTTP(t, h,
			"GET", "/v1/spaces/P01", "",
			200, `"AVAILABLE"`,
		)
	}

	// Only the successful group may consume IDs.
	expectHTTP(t, h,
		"GET", "/v1/reservations/R0001", "",
		200, "",
	)

	expectHTTP(t, h,
		"GET", "/v1/reservations/R0002", "",
		200, "",
	)

	expectHTTP(t, h,
		"GET", "/v1/reservations/R0003", "",
		404, "",
	)
}
