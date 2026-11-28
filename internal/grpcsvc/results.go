package grpcsvc

import (
	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Convert an application-level result into a gRPC error.
// The state machine itself does not depend on gRPC.
func resultError(result *parkingv1.Result) error {
	if result == nil {
		return status.Error(
			codes.Internal,
			"missing state machine result",
		)
	}

	var code codes.Code

	switch result.GetCode() {

	case parkingv1.ResultCode_RESULT_CODE_OK:
		return nil

	case parkingv1.ResultCode_RESULT_CODE_INVALID_ARGUMENT:
		code = codes.InvalidArgument

	case parkingv1.ResultCode_RESULT_CODE_NOT_FOUND:
		code = codes.NotFound

	case parkingv1.ResultCode_RESULT_CODE_ALREADY_EXISTS:
		code = codes.AlreadyExists

	case parkingv1.ResultCode_RESULT_CODE_FAILED_PRECONDITION:
		code = codes.FailedPrecondition

	case parkingv1.ResultCode_RESULT_CODE_PERMISSION_DENIED:
		code = codes.PermissionDenied

	case parkingv1.ResultCode_RESULT_CODE_INTERNAL:
		code = codes.Internal

	default:
		return status.Error(
			codes.Internal,
			"unknown state machine result code",
		)
	}

	return status.Error(code, result.GetMessage())
}
