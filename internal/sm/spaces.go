package sm

import (
	parkingv1 "github.com/ayan-maha/ParkingSystem/gen/parking/v1"
)

// executeListSpaces returns all matching parking spaces
// in deterministic numerical identifier order.
func executeListSpaces(
	state *parkingv1.State,
	cmd *parkingv1.ListSpacesCommand,
) *parkingv1.Result {

	if cmd == nil {
		return invalid("list spaces command is required")
	}

	if cmd.Type != nil && !validSpaceType(cmd.GetType()) {
		return invalid("invalid parking space type filter")
	}

	if cmd.Status != nil && !validSpaceStatus(cmd.GetStatus()) {
		return invalid("invalid parking space status filter")
	}

	spaces := make([]*parkingv1.ParkingSpace, 0)

	for _, id := range sortedSpaceIDs(state) {
		stored := state.Spaces[id]

		if cmd.Type != nil &&
			stored.GetType() != cmd.GetType() {
			continue
		}

		space := spaceView(state, stored)

		if cmd.Status != nil &&
			space.GetStatus() != cmd.GetStatus() {
			continue
		}

		spaces = append(spaces, space)
	}

	return &parkingv1.Result{
		Code: parkingv1.ResultCode_RESULT_CODE_OK,
		Value: &parkingv1.Result_ListSpaces{
			ListSpaces: &parkingv1.ListSpacesResult{
				Spaces: spaces,
			},
		},
	}
}

// executeGetSpace retrieves one parking space.
func executeGetSpace(
	state *parkingv1.State,
	cmd *parkingv1.GetSpaceCommand,
) *parkingv1.Result {

	if cmd == nil || !validSpaceID(cmd.GetSpaceId()) {
		return invalid("invalid parking space ID")
	}

	space, exists := state.Spaces[cmd.GetSpaceId()]

	if !exists {
		return notFound("parking space not found")
	}

	return &parkingv1.Result{
		Code: parkingv1.ResultCode_RESULT_CODE_OK,
		Value: &parkingv1.Result_GetSpace{
			GetSpace: &parkingv1.GetSpaceResult{
				Space: spaceView(state, space),
			},
		},
	}
}

// executeEditSpace dispatches one space modification.
// Validation is completed before any state mutation.
func executeEditSpace(
	state *parkingv1.State,
	cmd *parkingv1.EditSpaceCommand,
) *parkingv1.Result {

	if cmd == nil || !validSpaceID(cmd.GetSpaceId()) {
		return invalid("invalid parking space ID")
	}

	id := cmd.GetSpaceId()

	switch action := cmd.GetAction().(type) {

	case *parkingv1.EditSpaceCommand_Create:
		if action == nil || action.Create == nil {
			return invalid("create action is required")
		}

		return createSpace(
			state,
			id,
			action.Create.GetType(),
		)

	case *parkingv1.EditSpaceCommand_Put:
		if action == nil || action.Put == nil {
			return invalid("put action is required")
		}

		return putSpace(
			state,
			id,
			action.Put.GetType(),
		)

	case *parkingv1.EditSpaceCommand_Delete:
		if action == nil || action.Delete == nil {
			return invalid("delete action is required")
		}

		return deleteSpace(state, id)

	default:
		return invalid("space action is required")
	}
}

// createSpace creates a new parking space.
func createSpace(
	state *parkingv1.State,
	id string,
	typ parkingv1.SpaceType,
) *parkingv1.Result {

	if !validSpaceType(typ) {
		return invalid("invalid parking space type")
	}

	if _, exists := state.Spaces[id]; exists {
		return alreadyExists("parking space already exists")
	}

	space := &parkingv1.StoredSpace{
		SpaceId: id,
		Type:    typ,
	}

	if state.Spaces == nil {
		state.Spaces = make(map[string]*parkingv1.StoredSpace)
	}

	state.Spaces[id] = space

	return editSpaceSuccess(
		spaceView(state, space),
		true,
	)
}

// putSpace creates a missing space or updates
// an existing space's configuration.
func putSpace(
	state *parkingv1.State,
	id string,
	typ parkingv1.SpaceType,
) *parkingv1.Result {

	if !validSpaceType(typ) {
		return invalid("invalid parking space type")
	}

	space, exists := state.Spaces[id]

	if !exists {
		return createSpace(state, id, typ)
	}

	if space.GetType() != typ &&
		reservationForSpace(state, id) != nil {

		return failedPrecondition(
			"cannot change the type of a reserved space",
		)
	}

	space.Type = typ

	return editSpaceSuccess(
		spaceView(state, space),
		false,
	)
}

// deleteSpace removes an existing available space.
func deleteSpace(
	state *parkingv1.State,
	id string,
) *parkingv1.Result {

	if _, exists := state.Spaces[id]; !exists {
		return notFound("parking space not found")
	}

	if reservationForSpace(state, id) != nil {
		return failedPrecondition(
			"cannot delete a reserved parking space",
		)
	}

	delete(state.Spaces, id)

	return editSpaceSuccess(nil, false)
}

// editSpaceSuccess constructs a successful result.
func editSpaceSuccess(
	space *parkingv1.ParkingSpace,
	created bool,
) *parkingv1.Result {

	return &parkingv1.Result{
		Code: parkingv1.ResultCode_RESULT_CODE_OK,
		Value: &parkingv1.Result_EditSpace{
			EditSpace: &parkingv1.EditSpaceResult{
				Space:   space,
				Created: created,
			},
		},
	}
}
