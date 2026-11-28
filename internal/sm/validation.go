package sm

import (
	"strings"

	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// validNumericID validates a prefix followed by ASCII digits.
func validNumericID(id string, prefix byte) bool {
	if len(id) < 2 || id[0] != prefix {
		return false
	}

	for i := 1; i < len(id); i++ {
		if id[i] < '0' || id[i] > '9' {
			return false
		}
	}

	return true
}

func validSpaceID(id string) bool {
	return validNumericID(id, 'P')
}

func validReservationID(id string) bool {
	return validNumericID(id, 'R')
}

func validSpaceType(t parkingv1.SpaceType) bool {
	return t == parkingv1.SpaceType_SPACE_TYPE_REGULAR ||
		t == parkingv1.SpaceType_SPACE_TYPE_ACCESSIBLE
}

func validSpaceStatus(s parkingv1.SpaceStatus) bool {
	return s == parkingv1.SpaceStatus_SPACE_STATUS_AVAILABLE ||
		s == parkingv1.SpaceStatus_SPACE_STATUS_RESERVED
}

func validLicensePlate(plate string) bool {
	return strings.TrimSpace(plate) != ""
}

func validTimestamp(ts *timestamppb.Timestamp) bool {
	return ts != nil && ts.CheckValid() == nil
}

// failed returns a deterministic application-level failure.
// The state machine does not return gRPC or Go errors.
func failed(
	code parkingv1.ResultCode,
	message string,
) *parkingv1.Result {

	return &parkingv1.Result{
		Code:    code,
		Message: message,
	}
}

func invalid(message string) *parkingv1.Result {
	return failed(
		parkingv1.ResultCode_RESULT_CODE_INVALID_ARGUMENT,
		message,
	)
}

func notFound(message string) *parkingv1.Result {
	return failed(
		parkingv1.ResultCode_RESULT_CODE_NOT_FOUND,
		message,
	)
}

func alreadyExists(message string) *parkingv1.Result {
	return failed(
		parkingv1.ResultCode_RESULT_CODE_ALREADY_EXISTS,
		message,
	)
}

func failedPrecondition(message string) *parkingv1.Result {
	return failed(
		parkingv1.ResultCode_RESULT_CODE_FAILED_PRECONDITION,
		message,
	)
}

func permissionDenied(message string) *parkingv1.Result {
	return failed(
		parkingv1.ResultCode_RESULT_CODE_PERMISSION_DENIED,
		message,
	)
}

func internalFailure(message string) *parkingv1.Result {
	return failed(
		parkingv1.ResultCode_RESULT_CODE_INTERNAL,
		message,
	)
}
