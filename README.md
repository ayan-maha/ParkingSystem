# Smart Parking System - Part II

## Overview

Smart Parking System is a parking management service
implemented in Go using REST, gRPC and Protocol Buffers.

Part II implements a deterministic state machine with
a single-goroutine command executor, atomic group
reservations, snapshot restoration and concurrent
request handling.

## Features

- Create, retrieve, filter, update and delete parking spaces.
- Support regular and accessible parking spaces.
- Manual and automatic parking space allocation.
- Individual and atomic group reservations.
- One active reservation per vehicle and parking space.
- Automatic reservation expiration after 30 minutes.
- Deterministic reservation identifiers.
- Parking statistics derived from the current state.
- Snapshot restoration from protobuf text-format files.
- REST forwarding between server processes.
- Concurrent request processing through a command queue.

## Architecture

REST client
    -> HTTP handler and OpenAPI validation
    -> gRPC client
    -> ParkingService
    -> RPC-to-command converter
    -> Buffered command queue
    -> Single executor goroutine
    -> Deterministic state machine
    -> Application result

The HTTP and gRPC layers do not modify application state
directly. All application state changes are performed
through the state machine's Execute function.

The executor processes commands sequentially and
exclusively owns the mutable application state.

## Prerequisites

- Go 1.26 or newer
- Protocol Buffers compiler (protoc)
- Protocol Buffers development headers
- GNU Make
- Bash
- curl
- Python 3
- zip and unzip

On Ubuntu:

    sudo apt install protobuf-compiler libprotobuf-dev \
        make curl python3 zip unzip

Install the code generators if needed:

    make setup

## Build and testing

Generate REST and protobuf code:

    make gen

Build the application and run tests:

    make build

Run all automated tests:

    make test

Run tests with race detection:

    make test-race

Run the complete automated verification, including
two-server forwarding and snapshot startup:

    make check

## Running the system

Start the first server:

    make run

In another terminal, start the forwarding server:

    make run2

The first server provides REST on port 8080 and gRPC
on port 50051.

The second server provides REST on port 8081 and gRPC
on port 50052. Its REST handlers forward requests to
the first server's gRPC service.

Both REST endpoints therefore operate on the same
application state when forwarding is configured.

This is forwarding, not distributed state replication.

## Demonstration

With both servers running and an initially empty
parking state:

    make demo

The demonstration verifies actual state changes,
cross-server visibility, reservation conflicts,
atomic group operations, cancellation and statistics.

Alternatively, make check builds the system, starts
temporary server processes, performs the demonstration
and cleans up the processes automatically.

## REST API

All application endpoints use the /v1 prefix.

| Method | Endpoint | Operation |
|--------|----------|-----------|
| GET | /v1/spaces | List and filter spaces |
| GET | /v1/spaces/{spaceId} | Get a space |
| POST | /v1/spaces | Create a space |
| PUT | /v1/spaces/{spaceId} | Create or update a space |
| DELETE | /v1/spaces/{spaceId} | Delete a space |
| POST | /v1/reservations | Create a reservation |
| POST | /v1/reservations/groups | Create an atomic group |
| GET | /v1/reservations/{reservationId} | Get a reservation |
| DELETE | /v1/reservations/{reservationId} | Cancel a reservation |
| GET | /v1/parking/stats | Get parking statistics |

Interactive API documentation:

    http://localhost:8080/docs

OpenAPI specification:

    http://localhost:8080/openapi.yaml

## Usage examples

Create a parking space:

    curl -X POST http://localhost:8080/v1/spaces \
      -H "Content-Type: application/json" \
      -d '{"spaceId":"P01","type":"REGULAR"}'

Reserve a parking space:

    curl -X POST http://localhost:8080/v1/reservations \
      -H "Content-Type: application/json" \
      -d '{"licensePlate":"1234567","hasAccessiblePermit":false,"spaceId":"P01"}'

Retrieve parking statistics:

    curl http://localhost:8080/v1/parking/stats

Cancel the first reservation in a fresh system:

    curl -X DELETE http://localhost:8080/v1/reservations/R0001

## Application rules

Parking space identifiers consist of an uppercase P
followed by one or more digits.

Parking spaces are either REGULAR or ACCESSIBLE.
Their availability is derived from active reservations.

Accessible parking spaces require an accessible parking
permit.

Automatic allocation selects the available regular
space with the lowest numerical identifier. Accessible
spaces are a fallback for vehicles with a permit.

Equal numerical identifiers are ordered by their full
identifier as a deterministic tie-break.

A reserved space cannot be deleted or changed to a
different type.

Reservations expire after 30 minutes and may also be
cancelled explicitly.

A vehicle and a parking space may each have at most
one active reservation.

## Atomic group reservations

A REST group reservation contains at least two
reservation inputs. The gRPC creation operation
supports one or more inputs.

Individual and group reservations use the same
state machine command.

Inputs are processed in their original order against
a temporary working state. Later inputs observe
allocations made by earlier inputs.

The working state is committed only when every input
succeeds. On failure, no partial reservation is stored
and the reservation ID counter remains unchanged.

Each successful reservation receives an independent
identifier and may be cancelled individually.

## State machine

The state machine definitions are in:

    proto/parking/v1/sm.proto

State contains:

- A map of parking spaces.
- A map of active reservations.
- The last allocated reservation number.

Reservations reference their associated parking spaces.
Space availability and parking statistics are derived
rather than maintained as redundant stored values.

The state machine supports eight command variants:

- ListSpaces
- GetSpace
- EditSpace
- CreateReservations
- GetReservation
- CancelReservation
- GetParkingStats
- ExpireReservations

Execute receives a State and a Command and returns
a Result. Application failures are represented using
protobuf result codes.

## Determinism

The state machine does not read the system clock,
perform file or network I/O, launch goroutines or
generate random identifiers.

Timestamps are supplied in commands by the service
layer. Reservation identifiers are generated from a
counter stored in State.

Map-derived results and allocation candidates are
ordered deterministically.

Expiration is performed using an explicit cutoff
timestamp supplied in an expiration command.

The service submits expiration commands before
requests and periodically while the server is running.

## Snapshots

A Snapshot contains the complete State and the number
of applied commands.

The server starts with empty state by default.

To restore a snapshot:

    ./bin/server -snapshot /path/to/snapshot.textproto

Example snapshot:

    applied: 0
    state {
        spaces {
            key: "P01"
            value {
                space_id: "P01"
                type: SPACE_TYPE_REGULAR
            }
        }
    }

Snapshot validation rejects inconsistent data,
invalid timestamps, duplicate reservations, invalid
identifiers and invalid reservation counters.

Snapshot restoration preserves the reservation
identifier counter and applied-command count.

Snapshot loading is performed outside the
deterministic state machine.

## Concurrency

The executor uses a buffered command queue with
capacity 1024 and a single execution goroutine.

Each submitted request has a reply channel with
capacity one. Context cancellation and executor
shutdown are handled without blocking the executor.

A request that times out after being enqueued may
still execute. Clients must not assume that a timeout
means that no application state was changed.

## Error handling

Application result codes are translated into gRPC
status codes and then into HTTP responses.

| gRPC status | HTTP status |
|-------------|-------------|
| InvalidArgument | 400 |
| PermissionDenied | 403 |
| NotFound | 404 |
| AlreadyExists | 409 |
| FailedPrecondition | 409 |
| Unavailable | 503 |
| Internal | 500 |

HTTP application errors use Problem Details responses.

ListSpaces uses server streaming. Successful streams
always terminate with a message containing fin=true,
including streams with no matching spaces.

## Testing

The test suite covers:

- State initialization and snapshot independence.
- Space creation, retrieval, filtering and editing.
- Individual and group reservation operations.
- Atomic rollback and reservation counter preservation.
- Timestamp validation and expiration boundaries.
- Deterministic allocation and replay.
- Snapshot serialization and restoration.
- Executor cancellation and shutdown.
- Concurrent operations and double-booking prevention.
- Real gRPC integration and streaming.
- REST validation and error translation.
- End-to-end reservation lifecycles.
- Concurrent REST operations.
- Automatic expiration without incoming requests.
- Two-server forwarding and shared-state visibility.
- Snapshot CLI startup and invalid snapshot rejection.

## Project structure

    api/                 OpenAPI definition
    proto/parking/v1/    Service and state machine protobufs
    cmd/server/          Server entry point
    internal/apidocs/    API documentation support
    internal/httpapi/    REST handlers and validation
    internal/grpcsvc/    gRPC service and command converters
    internal/sm/         Deterministic state machine
    internal/executor/   Command queue and executor
    etc/                 Demonstration and verification scripts
    docs/                Design and report documentation
    gen/                 Generated source code
    bin/                 Compiled executable

## Current scope and limitations

Part II implements a single authoritative state
machine. REST forwarding is supported, but consensus
and replicated state machines are outside this part.

Application state is maintained in memory. Restarting
without a snapshot initializes an empty parking lot.

Atomic group execution uses a working state copy,
favoring correctness and simplicity over memory
efficiency for very large parking lots.

Request timestamps are sampled before queue submission,
so heavy queuing may introduce timing differences
between submission and actual execution.
