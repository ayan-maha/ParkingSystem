package executor

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"
	"github.com/ayan-maha/ParkingSystem/internal/sm"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"
)

func cmd(t *testing.T, text string) *parkingv1.Command {
	t.Helper()

	c := &parkingv1.Command{}

	if err := prototext.Unmarshal([]byte(text), c); err != nil {
		t.Fatal(err)
	}

	return c
}

func start(t *testing.T) *Executor {
	t.Helper()

	ctx, cancel := context.WithCancel(context.Background())

	e := New(sm.NewState())

	go e.Run(ctx)

	t.Cleanup(func() {
		cancel()
		<-e.stopped
	})

	return e
}

func submit(
	t *testing.T,
	e *Executor,
	c *parkingv1.Command,
) *parkingv1.Result {

	t.Helper()

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)

	defer cancel()

	result, err := e.Submit(ctx, c)

	if err != nil {
		t.Fatalf("Submit: %v", err)
	}

	return result
}

func TestSameAsExecute(t *testing.T) {

	commands := []string{
		`edit_space {
			space_id: "P01"
			create { type: SPACE_TYPE_REGULAR }
		}`,
		`edit_space {
			space_id: "P02"
			create { type: SPACE_TYPE_REGULAR }
		}`,
		`edit_space {
			space_id: "P15"
			create { type: SPACE_TYPE_ACCESSIBLE }
		}`,
		`list_spaces {}`,
		`get_space {
			space_id: "P01"
		}`,
		`create_reservations {
			creation_time { seconds: 1800000000 }

			reservations {
				license_plate: "1111111"
				space_id: "P01"
			}
		}`,
		`create_reservations {
			creation_time { seconds: 1800000000 }

			reservations {
				license_plate: "2222222"
				space_id: "P02"
			}

			reservations {
				license_plate: "3333333"
				space_id: "P01"
			}
		}`,
		`get_reservation {
			reservation_id: "R0001"
		}`,
		`get_parking_stats {}`,
		`cancel_reservation {
			reservation_id: "R0001"
		}`,
		`get_reservation {
			reservation_id: "R0001"
		}`,
		`create_reservations {
			creation_time { seconds: 1800000000 }

			reservations {
				license_plate: "4444444"
			}
		}`,
		`expire_reservations {
			cutoff_time { seconds: 1800001800 }
		}`,
		`get_parking_stats {}`,
		`list_spaces {}`,
	}

	e := start(t)
	reference := sm.NewState()

	for _, text := range commands {

		actual := submit(t, e, cmd(t, text))

		expected := sm.Execute(
			reference,
			cmd(t, text),
		)

		if !proto.Equal(actual, expected) {
			t.Fatalf(
				"command:\n%s\ngot: %v\nwant: %v",
				text, actual, expected,
			)
		}
	}
}

// Parking equivalent of the instructor's concurrent
// increments test: concurrent writes must lose no updates.
func TestConcurrentSpaceCreation(t *testing.T) {

	e := start(t)

	const n = 200

	commands := make([]*parkingv1.Command, n)

	for i := range commands {
		commands[i] = cmd(t, fmt.Sprintf(`
			edit_space {
				space_id: "P%d"
				create { type: SPACE_TYPE_REGULAR }
			}
		`, i+1))
	}

	var wg sync.WaitGroup

	for _, command := range commands {

		wg.Add(1)

		go func(c *parkingv1.Command) {

			defer wg.Done()

			ctx, cancel := context.WithTimeout(
				context.Background(),
				5*time.Second,
			)

			defer cancel()

			result, err := e.Submit(ctx, c)

			if err != nil ||
				result.GetCode() !=
					parkingv1.ResultCode_RESULT_CODE_OK {
				t.Errorf("Submit: %v %v", result, err)
			}

		}(command)
	}

	wg.Wait()

	result := submit(
		t, e, cmd(t, `get_parking_stats {}`),
	)

	stats := result.GetGetParkingStats().GetStats()

	if stats.GetTotalSpaces() != n {
		t.Fatalf(
			"total spaces=%d, want %d",
			stats.GetTotalSpaces(), n,
		)
	}

	if stats.GetAvailableSpaces() != n {
		t.Fatal("incorrect available space count")
	}
}

// Many vehicles compete for the same parking space.
// Exactly one reservation must succeed.
func TestConcurrentDoubleBooking(t *testing.T) {

	e := start(t)

	created := submit(t, e, cmd(t, `
		edit_space {
			space_id: "P01"
			create { type: SPACE_TYPE_REGULAR }
		}
	`))

	if created.GetCode() !=
		parkingv1.ResultCode_RESULT_CODE_OK {
		t.Fatal(created)
	}

	const n = 100

	commands := make([]*parkingv1.Command, n)

	for i := range commands {
		commands[i] = cmd(t, fmt.Sprintf(`
			create_reservations {
				creation_time {
					seconds: 1800000000
				}

				reservations {
					license_plate: "CAR%d"
					space_id: "P01"
				}
			}
		`, i+1))
	}

	var wg sync.WaitGroup

	codes := make(chan parkingv1.ResultCode, n)

	for _, command := range commands {

		wg.Add(1)

		go func(c *parkingv1.Command) {

			defer wg.Done()

			ctx, cancel := context.WithTimeout(
				context.Background(),
				5*time.Second,
			)

			defer cancel()

			result, err := e.Submit(ctx, c)

			if err != nil {
				t.Errorf("Submit: %v", err)
				return
			}

			codes <- result.GetCode()

		}(command)
	}

	wg.Wait()
	close(codes)

	successes := 0
	conflicts := 0

	for code := range codes {

		switch code {

		case parkingv1.ResultCode_RESULT_CODE_OK:
			successes++

		case parkingv1.ResultCode_RESULT_CODE_FAILED_PRECONDITION:
			conflicts++

		default:
			t.Errorf("unexpected result code: %v", code)
		}
	}

	if successes != 1 || conflicts != n-1 {
		t.Fatalf(
			"successes=%d conflicts=%d, want 1 and %d",
			successes, conflicts, n-1,
		)
	}

	result := submit(
		t, e, cmd(t, `get_parking_stats {}`),
	)

	stats := result.GetGetParkingStats().GetStats()

	if stats.GetReservedSpaces() != 1 ||
		stats.GetAvailableSpaces() != 0 {
		t.Fatal("incorrect state after concurrent reservations")
	}
}

func TestTimeout(t *testing.T) {

	// Run is deliberately not started.
	e := New(sm.NewState())

	ctx, cancel := context.WithTimeout(
		context.Background(),
		50*time.Millisecond,
	)

	defer cancel()

	_, err := e.Submit(
		ctx,
		cmd(t, `list_spaces {}`),
	)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf(
			"got %v, want context.DeadlineExceeded",
			err,
		)
	}
}

func TestFullQueueTimeout(t *testing.T) {

	e := New(sm.NewState())

	command := cmd(t, `list_spaces {}`)

	// Fill the queue without starting Run.
	for i := 0; i < QueueLen; i++ {

		err := e.enqueue(
			context.Background(),
			newRequest(command),
		)

		if err != nil {
			t.Fatal(err)
		}
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		50*time.Millisecond,
	)

	defer cancel()

	_, err := e.Submit(ctx, command)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf(
			"got %v, want context.DeadlineExceeded",
			err,
		)
	}
}

func TestStoppedExecutor(t *testing.T) {

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	e := New(sm.NewState())

	go e.Run(ctx)

	cancel()

	select {
	case <-e.stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("executor did not stop")
	}

	_, err := e.Submit(
		context.Background(),
		cmd(t, `list_spaces {}`),
	)

	if !errors.Is(err, ErrStopped) {
		t.Fatalf("got %v, want ErrStopped", err)
	}
}

func TestAbandonedReplyDoesNotBlock(t *testing.T) {

	e := New(sm.NewState())

	// Queue a command before starting the executor.
	ctx, cancel := context.WithTimeout(
		context.Background(),
		50*time.Millisecond,
	)

	_, err := e.Submit(ctx, cmd(t, `
		edit_space {
			space_id: "P01"
			create { type: SPACE_TYPE_REGULAR }
		}
	`))

	cancel()

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("unexpected error: %v", err)
	}

	// The original caller has stopped waiting.
	// Its queued command must not block the executor.
	runCtx, stop := context.WithCancel(
		context.Background(),
	)

	go e.Run(runCtx)

	t.Cleanup(func() {
		stop()
		<-e.stopped
	})

	result := submit(t, e, cmd(t, `
		get_space {
			space_id: "P01"
		}
	`))

	if result.GetCode() !=
		parkingv1.ResultCode_RESULT_CODE_OK {
		t.Fatal("executor blocked or queued command was lost")
	}
}
