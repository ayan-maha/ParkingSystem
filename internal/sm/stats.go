package sm

import (
	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"
)

// executeGetParkingStats derives statistics from the
// current state without modifying it.
func executeGetParkingStats(
	state *parkingv1.State,
	cmd *parkingv1.GetParkingStatsCommand,
) *parkingv1.Result {

	if cmd == nil {
		return invalid("statistics command is required")
	}

	stats := &parkingv1.ParkingStats{}

	for _, id := range sortedSpaceIDs(state) {

		space := state.Spaces[id]

		stats.TotalSpaces++

		switch space.GetType() {

		case parkingv1.SpaceType_SPACE_TYPE_REGULAR:
			stats.RegularSpaces++

		case parkingv1.SpaceType_SPACE_TYPE_ACCESSIBLE:
			stats.AccessibleSpaces++
		}

		if reservationForSpace(state, id) != nil {
			stats.ReservedSpaces++
		} else {
			stats.AvailableSpaces++
		}
	}

	return &parkingv1.Result{
		Code: parkingv1.ResultCode_RESULT_CODE_OK,
		Value: &parkingv1.Result_GetParkingStats{
			GetParkingStats: &parkingv1.GetParkingStatsResult{
				Stats: stats,
			},
		},
	}
}
