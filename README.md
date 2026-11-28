# Smart Parking System

Distributed Systems Course 236351 - Technion, Fall 2026/27

## Overview

Smart Parking provides parking space management, individual and
group reservations, reservation cancellation, and parking statistics.

The public interface uses REST and JSON. Internal communication
uses gRPC and Protocol Buffers. The REST layer contains no
application state.

The API was revised following Part I feedback in preparation
for the Part II state machine.

## Architecture

```text
Client (curl / Swagger)
         |
      REST/JSON
         |
OpenAPI validation and generated REST routing
         |
Handwritten HTTP handlers
         |
    gRPC / Protobuf
         |
ParkingService
```

The current gRPC implementation returns dummy responses.
Real state, atomic execution, expiration and concurrency control
will be implemented in Part II.

## Service semantics

- Parking spaces are REGULAR or ACCESSIBLE.
- Space identifiers consist of P followed by digits.
- Parking spaces are AVAILABLE or RESERVED.
- Accessible spaces require an accessible parking permit.
- Each vehicle may have at most one active reservation.
- Reservations expire after 30 minutes.
- Reserved spaces cannot be deleted or have their type changed.
- PUT creates a missing space or updates an existing space.
- Automatic allocation prefers the lowest-numbered available
  regular space.
- Permit holders may use an accessible space if no regular
  space is available.
- Numeric identifier ties are resolved using the full identifier.
- Group reservations are atomic: all succeed or none succeed.

These are the intended service semantics. The current dummy
implementation does not persist or modify shared parking state.

## REST-to-gRPC mapping

| Method | REST path | gRPC operation | Success |
|---|---|---|---|
| GET | /v1/spaces | ListSpaces | 200 |
| GET | /v1/spaces/{spaceId} | GetSpace | 200 |
| POST | /v1/spaces | EditSpace | 201 |
| PUT | /v1/spaces/{spaceId} | EditSpace | 200 / 201 |
| DELETE | /v1/spaces/{spaceId} | EditSpace | 204 |
| POST | /v1/reservations | CreateReservations | 201 |
| POST | /v1/reservations/groups | CreateReservations | 201 |
| GET | /v1/reservations/{reservationId} | GetReservation | 200 |
| DELETE | /v1/reservations/{reservationId} | CancelReservation | 204 |
| GET | /v1/parking/stats | GetParkingStats | 200 |

The external REST API contains ten operations served by seven RPCs.

## RPC design

Every RPC has its own request and response message.

- ListSpaces uses server streaming and a final fin flag.
- GetSpace uses a unary request and response.
- EditSpace uses a protobuf oneof for create, put and delete.
- CreateReservations accepts repeated ReservationInput messages.
- Individual reservations contain one input.
- Group reservations contain multiple inputs in one unary RPC.
- Reservation times use google.protobuf.Timestamp.
- Application errors use standard gRPC status codes.

The REST layer rejects incomplete streams with HTTP 503.

## Group reservations

Example:

```json
{
  "reservations": [
    {
      "licensePlate": "1111111",
      "hasAccessiblePermit": false,
      "spaceId": "P01"
    },
    {
      "licensePlate": "2222222",
      "hasAccessiblePermit": true,
      "spaceId": "P15"
    }
  ]
}
```

Send this body to POST /v1/reservations/groups.

A group must contain at least two vehicles. Duplicate plates
and duplicate explicitly requested spaces are rejected.

Successful results preserve input order. Each reservation
receives its own identifier and can be cancelled individually.
No persistent group resource is created.

In Part II, the complete group will execute as one atomic
state machine command.

## Error mapping

| gRPC status | HTTP status |
|---|---|
| InvalidArgument | 400 |
| PermissionDenied | 403 |
| NotFound | 404 |
| AlreadyExists | 409 |
| FailedPrecondition | 409 |
| Unimplemented | 501 |
| Unavailable | 503 |
| Other failures | 500 |

HTTP application errors use application/problem+json.

Expected application errors are documented in parking.proto
and openapi.yaml.

## Prerequisites

- Go 1.26 or later
- Protocol Buffers compiler (protoc)
- Standard protobuf include files
- GNU Make
- Bash and curl

On Ubuntu/WSL:

```bash
sudo apt install protobuf-compiler libprotobuf-dev
```

## Build and test

```bash
make setup
make build
make test
make test-race
```

The generated files are recreated from the OpenAPI and protobuf
definitions. Do not edit generated files manually.

## Run

Start the primary server:

```bash
make run
```

In another terminal:

```bash
make run2
```

| Node | REST | gRPC | Target |
|---|---|---|---|
| n1 | 8080 | 50051 | localhost:50051 |
| n2 | 8081 | 50052 | localhost:50051 |

Swagger UI: http://localhost:8080/docs

Swagger Editor: http://localhost:8080/editor

OpenAPI specification: http://localhost:8080/openapi.yaml

## Verification

```bash
make demo
make check
```

make demo expects both default-port servers to be running.

make check builds the application, starts two temporary server
processes, runs HTTP checks, verifies forwarding, and stops
the processes.

## Project structure

```text
api/                    OpenAPI contract and generator config
proto/parking/v1/       Protobuf definitions
internal/httpapi/       REST handlers and validation
internal/grpcsvc/       gRPC service implementation
internal/apidocs/       Embedded API documentation
cmd/server/             Server startup and configuration
etc/                    Demo, verification and submission scripts
docs/                   Design and report documents
gen/                    Generated code
bin/                    Compiled server
```

## Current limitations

The current implementation demonstrates the revised REST and
gRPC interfaces using dummy responses.

Real reservation state, deterministic expiration, snapshot
handling, atomic rollback and the command executor remain
Part II implementation tasks.

Replication and consensus belong to Part III.
