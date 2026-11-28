// Part II, Step 4 — Single server with a command queue.
// Adapted from the instructor-provided executor skeleton.

package executor

import (
	"context"
	"errors"

	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"
	"github.com/ayan-maha/ParkingSystem/internal/sm"
)

// QueueLen is the maximum number of waiting commands.
const QueueLen = 1024

// ErrStopped is returned when the executor has stopped.
var ErrStopped = errors.New("executor stopped")

// TODO 1 — Request and buffered reply channel.

type request struct {
	cmd    *parkingv1.Command
	before *parkingv1.Command
	reply  chan *parkingv1.Result
}

func newRequest(cmd *parkingv1.Command) request {
	return request{
		cmd:   cmd,
		reply: make(chan *parkingv1.Result, 1),
	}
}

// TODO 2 — Executor fields.

type Executor struct {
	state   *parkingv1.State
	applied int64
	queue   chan request
	stopped chan struct{}
}

// TODO 3 — Initialize the executor.

func New(state *parkingv1.State) *Executor {
	e := &Executor{state: state}

	e.queue = make(chan request, QueueLen)
	e.stopped = make(chan struct{})

	return e
}

// TODO 4 — Submit, enqueue and await.

// Submit enqueues a command and waits for its result.
//
// After successful enqueueing, cancellation does not
// guarantee that the command will not execute.
func (e *Executor) Submit(
	ctx context.Context,
	cmd *parkingv1.Command,
) (*parkingv1.Result, error) {

	r := newRequest(cmd)

	if err := e.enqueue(ctx, r); err != nil {
		return nil, err
	}

	return e.await(ctx, r)
}

// SubmitWithExpiration executes an expiration command immediately
// before the requested operation, without queue interleaving.
func (e *Executor) SubmitWithExpiration(
	ctx context.Context,
	expiration *parkingv1.Command,
	cmd *parkingv1.Command,
) (*parkingv1.Result, error) {
	r := newRequest(cmd)
	r.before = expiration

	if err := e.enqueue(ctx, r); err != nil {
		return nil, err
	}

	return e.await(ctx, r)
}

// TODO 4a — Enqueue with cancellation and shutdown.
func (e *Executor) enqueue(
	ctx context.Context,
	r request,
) error {

	// Reject requests that are already cancelled or
	// submitted after the executor has stopped.
	if err := ctx.Err(); err != nil {
		return err
	}

	select {
	case <-e.stopped:
		return ErrStopped
	default:
	}

	select {
	case e.queue <- r:
		return nil

	case <-ctx.Done():
		return ctx.Err()

	case <-e.stopped:
		return ErrStopped
	}
}

// TODO 4b — Wait for the command result.
func (e *Executor) await(
	ctx context.Context,
	r request,
) (*parkingv1.Result, error) {

	select {
	case result := <-r.reply:
		return result, nil

	case <-ctx.Done():
		return nil, ctx.Err()

	case <-e.stopped:
		// Prefer a completed result if one is available.
		select {
		case result := <-r.reply:
			return result, nil
		default:
			return nil, ErrStopped
		}
	}
}

// TODO 5 — Single executor goroutine.

// Run executes commands sequentially.
// It must be called exactly once, in its own goroutine.
func (e *Executor) Run(ctx context.Context) {

	// TODO 5a.
	defer close(e.stopped)

	for {
		r, ok := e.next(ctx)

		if !ok {
			return
		}

		e.execute(r)
	}
}

// TODO 5b — Receive the next queued command.
func (e *Executor) next(
	ctx context.Context,
) (request, bool) {

	if ctx.Err() != nil {
		return request{}, false
	}

	select {
	case r := <-e.queue:
		return r, true

	case <-ctx.Done():
		return request{}, false
	}
}

// TODO 5c — Execute and return the result.
func (e *Executor) execute(r request) {

	if r.before != nil {
		result := sm.Execute(e.state, r.before)
		e.applied++

		if result.GetCode() != parkingv1.ResultCode_RESULT_CODE_OK {
			r.reply <- result
			return
		}
	}

	result := sm.Execute(e.state, r.cmd)
	e.applied++

	r.reply <- result
}

// Done is closed when the executor has stopped.
func (e *Executor) Done() <-chan struct{} {
	return e.stopped
}
