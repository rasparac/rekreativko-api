package application

import (
	"errors"

	"github.com/rasparac/rekreativko-api/activity/internal/domain"
	"github.com/rasparac/rekreativko-api/shared/domainerror"

	"github.com/jackc/pgx/v5"
)

// MapErrToAppError maps domain errors to application errors
func MapErrToAppError(err error) *domainerror.AppError {
	if err == nil {
		return nil
	}

	// Session Template errors
	switch {
	case errors.Is(err, domain.ErrSessionTemplateNotFound):
		return domainerror.NotFound("session_template_not_found", "Session template not found", err)
	case errors.Is(err, domain.ErrSessionTemplateNotActive):
		return domainerror.ValidationError("session_template_not_active", "Session template is not active", err)
	case errors.Is(err, domain.ErrSessionTemplateDeleted):
		return domainerror.NotFound("session_template_deleted", "Session template has been deleted", err)
	case errors.Is(err, domain.ErrSessionTemplateTitleRequired):
		return domainerror.ValidationError("title_required", "Session template title is required", err)
	case errors.Is(err, domain.ErrSessionTemplateLocationRequired):
		return domainerror.ValidationError("location_required", "Session template location is required", err)
	case errors.Is(err, domain.ErrInvalidDefaultCapacity):
		return domainerror.ValidationError("invalid_capacity", "Default capacity must be greater than 0", err)
	case errors.Is(err, domain.ErrInvalidRecurrenceFrequency):
		return domainerror.ValidationError("invalid_recurrence_frequency", "Invalid recurrence frequency", err)
	case errors.Is(err, domain.ErrSessionTemplateNotRecurring):
		return domainerror.ValidationError("session_template_not_recurring", "Session template is not recurring", err)
	}

	// Input shared by groups, sessions and templates
	switch {
	case errors.Is(err, domain.ErrInvalidActivityType):
		return domainerror.ValidationError("invalid_activity_type", "Invalid activity type", err)
	case errors.Is(err, domain.ErrInvalidDifficultyLevel):
		return domainerror.ValidationError("invalid_difficulty_level", "Invalid difficulty level", err)
	case errors.Is(err, domain.ErrTitleRequired):
		return domainerror.ValidationError("title_required", "Title is required", err)
	case errors.Is(err, domain.ErrTitleTooLong):
		return domainerror.ValidationError("title_too_long", "Title cannot exceed 100 characters", err)
	case errors.Is(err, domain.ErrInvalidCapacity):
		return domainerror.ValidationError("invalid_capacity", "Capacity must be between 1 and 1000", err)
	case errors.Is(err, domain.ErrLocationCityRequired):
		return domainerror.ValidationError("city_required", "Location city is required", err)
	case errors.Is(err, domain.ErrLocationCountryRequired):
		return domainerror.ValidationError("country_required", "Location country is required", err)
	case errors.Is(err, domain.ErrLocationLatitudeInvalid):
		return domainerror.ValidationError("invalid_latitude", "Latitude must be between -90 and 90", err)
	case errors.Is(err, domain.ErrLocationLongitudeInvalid):
		return domainerror.ValidationError("invalid_longitude", "Longitude must be between -180 and 180", err)
	case errors.Is(err, domain.ErrInvalidScheduleTime):
		return domainerror.ValidationError("invalid_schedule", "Start time must be before end time", err)
	case errors.Is(err, domain.ErrInvalidMemberRole):
		return domainerror.ValidationError("invalid_member_role", "Invalid member role", err)
	}

	// Recurrence errors
	switch {
	case errors.Is(err, domain.ErrInvalidRecurrenceRule):
		return domainerror.ValidationError("invalid_recurrence_rule", "Invalid recurrence rule", err)
	case errors.Is(err, domain.ErrRecurrenceRuleMissingInterval):
		return domainerror.ValidationError("missing_interval", "Interval must be specified for recurring activity", err)
	case errors.Is(err, domain.ErrRecurrenceRuleMissingTimeOfDay):
		return domainerror.ValidationError("missing_time_of_day", "Time of day must be specified for recurring activity", err)
	case errors.Is(err, domain.ErrRecurrenceRuleMissingDayOfWeek):
		return domainerror.ValidationError("missing_day_of_week", "Day of week must be specified for weekly recurrence", err)
	case errors.Is(err, domain.ErrRecurrenceRuleInvalidDayOfWeek):
		return domainerror.ValidationError("invalid_day_of_week", "Day of week must be between 0 (Sunday) and 6 (Saturday)", err)
	case errors.Is(err, domain.ErrRecurrenceRuleInvalidDayOfMonth):
		return domainerror.ValidationError("invalid_day_of_month", "Day of month must be between 1 and 31", err)
	case errors.Is(err, domain.ErrRecurrenceRuleMissingDayOfMonth):
		return domainerror.ValidationError("missing_day_of_month", "Day of month must be specified for monthly recurrence", err)
	case errors.Is(err, domain.ErrRecurrenceEndDateInPast):
		return domainerror.ValidationError("end_date_in_past", "Recurrence end date cannot be in the past", err)
	case errors.Is(err, domain.ErrInvalidTimeOfDayHour):
		return domainerror.ValidationError("invalid_hour", "Invalid time of day hour, must be between 0 and 23", err)
	case errors.Is(err, domain.ErrInvalidTimeOfDayMinute):
		return domainerror.ValidationError("invalid_minute", "Invalid time of day minute, must be between 0 and 59", err)
	case errors.Is(err, domain.ErrSessionLocationLatitudeInvalid):
		return domainerror.ValidationError("invalid_latitude", "Latitude must be between -90 and 90", err)
	case errors.Is(err, domain.ErrSessionLocationLongitudeInvalid):
		return domainerror.ValidationError("invalid_longitude", "Longitude must be between -180 and 180", err)
	case errors.Is(err, domain.ErrInvalidDiscoveryRadius):
		return domainerror.ValidationError("invalid_radius", "Discovery radius must be greater than 0", err)
	}

	if errors.Is(err, domain.ErrAccountDeleted) {
		return domainerror.Conflict("account_deleted", "This account has been deleted", err)
	}

	// Session errors
	switch {
	case errors.Is(err, domain.ErrSessionNotFound):
		return domainerror.NotFound("session_not_found", "Session not found", err)
	case errors.Is(err, domain.ErrSessionCanceled):
		return domainerror.Conflict("session_canceled", "Session is canceled", err)
	case errors.Is(err, domain.ErrSessionCompleted):
		return domainerror.Conflict("session_completed", "Session is completed", err)
	case errors.Is(err, domain.ErrSessionAlreadyStarted):
		return domainerror.Conflict("session_already_started", "Session has already started", err)
	case errors.Is(err, domain.ErrSessionNotStarted):
		return domainerror.Conflict("session_not_started", "Session has not started yet", err)
	case errors.Is(err, domain.ErrSessionNotScheduled):
		return domainerror.Conflict("session_not_scheduled", "Session is not scheduled", err)
	case errors.Is(err, domain.ErrSessionNotOpen):
		return domainerror.Forbidden("session_not_open", "Session is not open for regular members yet", err)
	case errors.Is(err, domain.ErrSessionStartTimeInPast):
		return domainerror.ValidationError("start_time_in_past", "Session start time cannot be in the past", err)
	case errors.Is(err, domain.ErrInvalidSessionCapacity):
		return domainerror.ValidationError("invalid_capacity", "Session capacity must be a positive integer or nil for unlimited", err)
	case errors.Is(err, domain.ErrSessionLocationCityRequired):
		return domainerror.ValidationError("city_required", "Session location city is required", err)
	case errors.Is(err, domain.ErrSessionLocationCountryRequired):
		return domainerror.ValidationError("country_required", "Session location country is required", err)
	case errors.Is(err, domain.ErrInvalidSessionVisibility):
		return domainerror.ValidationError("invalid_visibility", "Session visibility must be public or private", err)
	case errors.Is(err, domain.ErrSessionFull):
		return domainerror.Conflict("session_full", "Session has reached its capacity", err)
	case errors.Is(err, domain.ErrSessionNotExpiredYet):
		return domainerror.Conflict("session_not_expired_yet", "Session has not ended yet", err)
	}

	// Team errors
	switch {
	case errors.Is(err, domain.ErrTeamsNotSupported):
		return domainerror.ValidationError("teams_not_supported", "Teams are only supported for team sports (basketball, football, volleyball)", err)
	case errors.Is(err, domain.ErrInvalidTeamCount):
		return domainerror.ValidationError("invalid_team_count", "Team count must be between 2 and 8", err)
	case errors.Is(err, domain.ErrInvalidMinPlayersPerTeam):
		return domainerror.ValidationError("invalid_min_players_per_team", "Minimum players per team must be a positive integer", err)
	case errors.Is(err, domain.ErrInvalidTeamColors):
		return domainerror.ValidationError("invalid_team_colors", "Team colors must be #RRGGBB hex values, one per team", err)
	case errors.Is(err, domain.ErrSessionHasNoTeams):
		return domainerror.Conflict("session_has_no_teams", "Session is not split into teams", err)
	case errors.Is(err, domain.ErrTeamNotFound):
		return domainerror.NotFound("team_not_found", "Team not found", err)
	case errors.Is(err, domain.ErrNotEnoughPlayers):
		return domainerror.Conflict("not_enough_players", "Not enough people are going for these teams", err)
	}

	// Team voting errors - the typed ones carry details for the client
	var tie *domain.TieError
	if errors.As(err, &tie) {
		return domainerror.Conflict("tie_requires_winner", "Voting is tied; pick the winner from the tied options", err).
			WithDetails(map[string]any{
				"tied_proposal_ids": tie.ProposalIDs,
				"keep_current_tied": tie.KeepCurrentTied,
			})
	}
	var duplicate *domain.DuplicateProposalError
	if errors.As(err, &duplicate) {
		return domainerror.Conflict("duplicate_proposal", "A proposal with the same teams is already in this round; vote for it instead", err).
			WithDetails(map[string]any{"proposal_id": duplicate.ProposalID})
	}
	var division *domain.InvalidDivisionError
	if errors.As(err, &division) {
		details := map[string]any{"reason": string(division.Problem)}
		if len(division.UserIDs) > 0 {
			details["user_ids"] = division.UserIDs
		}
		return domainerror.ValidationError("invalid_division", "The proposal is not a valid division: "+string(division.Problem), err).
			WithDetails(details)
	}
	switch {
	// the bare sentinels, should one ever come without its typed error
	case errors.Is(err, domain.ErrTieRequiresWinner):
		return domainerror.Conflict("tie_requires_winner", "Voting is tied; pick the winner from the tied options", err)
	case errors.Is(err, domain.ErrDuplicateProposal):
		return domainerror.Conflict("duplicate_proposal", "A proposal with the same teams is already in this round; vote for it instead", err)
	case errors.Is(err, domain.ErrInvalidDivision):
		return domainerror.ValidationError("invalid_division", "The proposal is not a valid division", err)
	case errors.Is(err, domain.ErrVotingNotOpen):
		return domainerror.Conflict("voting_closed", "Voting is not open", err)
	case errors.Is(err, domain.ErrVotingOpen):
		return domainerror.Conflict("voting_open", "Team voting is open for this session", err)
	case errors.Is(err, domain.ErrProposalNotFound):
		return domainerror.NotFound("proposal_not_found", "Proposal not found in this voting round", err)
	case errors.Is(err, domain.ErrRoundProposalLimit):
		return domainerror.Conflict("round_proposal_limit", "This round has reached its limit of proposals; vote for one of them instead", err).
			WithDetails(map[string]any{"limit": domain.MaxProposalsPerRound})
	case errors.Is(err, domain.ErrAuthorProposalLimit):
		return domainerror.Conflict("author_proposal_limit", "You have reached your limit of proposals in this round; withdraw one to add another", err).
			WithDetails(map[string]any{"limit": domain.MaxProposalsPerAuthor})
	case errors.Is(err, domain.ErrKeepCurrentNotAvailable):
		return domainerror.ValidationError("keep_current_not_available", "Keep current teams is only an option when the session has teams", err)
	case errors.Is(err, domain.ErrInvalidWinner):
		return domainerror.ValidationError("invalid_winner", "The winner must be one of the options with the most votes", err)
	}

	// Team draft errors
	switch {
	case errors.Is(err, domain.ErrInvalidPickOrder):
		return domainerror.ValidationError("invalid_pick_order", "Pick order must be snake or alternate", err)
	case errors.Is(err, domain.ErrInvalidDraftCaptains):
		return domainerror.ValidationError("invalid_captains", "A draft needs two different captains, each from their own team or the pool", err)
	case errors.Is(err, domain.ErrDraftCaptainNotConfirmed):
		return domainerror.ValidationError("invalid_captains", "Draft captains must be going", err)
	case errors.Is(err, domain.ErrDraftAlreadyActive):
		return domainerror.Conflict("draft_already_active", "A team draft is running for this session", err)
	case errors.Is(err, domain.ErrNotProposalAuthor):
		return domainerror.Forbidden("not_proposal_author", "Only the author can withdraw a proposal", err)
	case errors.Is(err, domain.ErrTeamsDrafted):
		return domainerror.Conflict("teams_drafted", "The current teams were picked in a captain draft; reset the teams to propose new ones", err)
	case errors.Is(err, domain.ErrDraftNotActive):
		return domainerror.Conflict("draft_not_active", "No team draft is running for this session", err)
	case errors.Is(err, domain.ErrDraftNotFound):
		return domainerror.NotFound("draft_not_found", "This session has no team draft", err)
	case errors.Is(err, domain.ErrNotDraftCaptain):
		return domainerror.Forbidden("not_draft_captain", "Only a draft captain can pick players", err)
	case errors.Is(err, domain.ErrNotYourTurn):
		return domainerror.Conflict("not_your_turn", "It is not your turn to pick", err)
	case errors.Is(err, domain.ErrPlayerNotAvailable):
		return domainerror.Conflict("player_not_available", "Player is not available to pick", err)
	}

	// Attendee errors
	switch {
	case errors.Is(err, domain.ErrAttendeeNotFound):
		return domainerror.NotFound("attendee_not_found", "Attendee not found", err)
	case errors.Is(err, domain.ErrAttendeeNotGroupMember):
		return domainerror.Forbidden("attendee_not_group_member", "You must be a member of this activity group", err)
	case errors.Is(err, domain.ErrAttendeeAlreadyAttending):
		return domainerror.Conflict("attendee_already_attending", "Already attending this session", err)
	case errors.Is(err, domain.ErrAttendeeNotGoing):
		return domainerror.Conflict("attendee_not_going", "Attendee is not marked as going to this session", err)
	case errors.Is(err, domain.ErrAttendeeCannotPromote):
		return domainerror.Conflict("no_pending_attendees", "No pending attendees to promote to confirmed status", err)
	case errors.Is(err, domain.ErrInvalidAttendeeTransition):
		return domainerror.ValidationError("invalid_attendee_transition", "Invalid attendee status transition", err)
	case errors.Is(err, domain.ErrInvalidAttendeeStatus):
		return domainerror.ValidationError("invalid_attendee_status", "Invalid attendee status", err)
	case errors.Is(err, domain.ErrInvalidSessionTimeframe):
		return domainerror.ValidationError("invalid_session_timeframe", "when must be upcoming, past or all", err)
	case errors.Is(err, domain.ErrAttendeeNotAwaitingApproval):
		return domainerror.Conflict("attendee_not_awaiting_approval", "Attendee is not awaiting approval", err)
	case errors.Is(err, domain.ErrCannotRemoveCreator):
		return domainerror.Conflict("cannot_remove_creator", "Cannot remove the creator from the activity", err)
	}

	// Member errors
	switch {
	case errors.Is(err, domain.ErrMemberNotFound):
		return domainerror.NotFound("member_not_found", "Member not found", err)
	case errors.Is(err, domain.ErrMemberAlreadyAdmin):
		return domainerror.Conflict("member_already_admin", "Member is already an admin", err)
	case errors.Is(err, domain.ErrMemberNotAdmin):
		return domainerror.Conflict("member_not_admin", "Member is not an admin", err)
	case errors.Is(err, domain.ErrCreatorCannotLeave):
		return domainerror.Conflict("creator_cannot_leave", "Creator cannot leave their own activity", err)
	case errors.Is(err, domain.ErrNotConfirmed):
		return domainerror.Conflict("member_not_confirmed", "Member is not confirmed", err)
	case errors.Is(err, domain.ErrNotPendingStatus):
		return domainerror.Conflict("member_not_pending", "Member status is not pending", err)
	case errors.Is(err, domain.ErrCannotDemoteCreator):
		return domainerror.Conflict("cannot_demote_creator", "Cannot demote the creator to a regular member", err)
	case errors.Is(err, domain.ErrMemberAlreadyPriority):
		return domainerror.Conflict("member_already_priority", "Member is already a priority member", err)
	case errors.Is(err, domain.ErrMemberNotPriority):
		return domainerror.Conflict("member_not_priority", "Member is not a priority member", err)
	case errors.Is(err, domain.ErrInsufficientRole):
		return domainerror.Forbidden("insufficient_role", "Your role cannot manage this group", err)
	}

	// Database errors
	if errors.Is(err, pgx.ErrNoRows) {
		return domainerror.NotFound("not_found", "Resource not found", err)
	}

	// Activity Group errors (in case they're relevant)
	switch {
	case errors.Is(err, domain.ErrActivityGroupNotFound):
		return domainerror.NotFound("activity_group_not_found", "Activity group not found", err)
	case errors.Is(err, domain.ErrActivityGroupDeleted):
		return domainerror.NotFound("activity_group_deleted", "Activity group has been deleted", err)
	case errors.Is(err, domain.ErrActivityGroupNotActive):
		return domainerror.Conflict("activity_group_not_active", "Activity group is not active", err)
	case errors.Is(err, domain.ErrActivityGroupNotDraft):
		return domainerror.Conflict("activity_group_not_draft", "Activity group is already published", err)
	case errors.Is(err, domain.ErrActivityGroupCancelled):
		return domainerror.Conflict("activity_group_cancelled", "Activity group is cancelled", err)
	case errors.Is(err, domain.ErrActivityGroupInvalidVisibility):
		return domainerror.ValidationError("invalid_visibility", "Activity group visibility must be public or private", err)
	case errors.Is(err, domain.ErrActivityGroupNotJoinable):
		return domainerror.Forbidden("activity_group_not_joinable", "This activity group is not open for join requests", err)
	case errors.Is(err, domain.ErrActivityGroupFull):
		return domainerror.Conflict("activity_group_full", "Activity group has reached its member capacity", err)
	case errors.Is(err, domain.ErrCapacityBelowMembers):
		return domainerror.Conflict("capacity_below_members", "Capacity cannot be lower than the number of confirmed members", err)
	case errors.Is(err, domain.ErrAlreadyParticipating):
		return domainerror.Conflict("already_participating", "You already have a pending request or membership in this activity group", err)
	case errors.Is(err, domain.ErrRemovedFromGroup):
		return domainerror.Forbidden("removed_from_group", "You were removed from this activity group and can't ask to join again", err)
	case errors.Is(err, domain.ErrUnauthorized):
		// A signed-in caller who may not do this is 403, never 401: the mobile app answers any 401 by refreshing the
		// token and, failing that, logging the user out. 401 is only for a token the gateway refuses. The code stays
		// "unauthorized" because the app maps it to its own messages (session invites).
		return domainerror.Forbidden("unauthorized", "You are not allowed to perform this action", err)
	}

	// Invite errors
	switch {
	case errors.Is(err, domain.ErrInviteNotFound):
		return domainerror.NotFound("invite_not_found", "Invite not found", err)
	case errors.Is(err, domain.ErrUserAlreadyMember):
		return domainerror.Conflict("user_already_member", "User is already a member of this activity group", err)
	case errors.Is(err, domain.ErrAlreadyInvited):
		return domainerror.Conflict("already_invited", "User has already been invited to this activity group", err)
	case errors.Is(err, domain.ErrInviteAlreadyProcessed):
		return domainerror.Conflict("invite_already_processed", "Invite has already been accepted or declined", err)
	case errors.Is(err, domain.ErrInviteHasNotExpiredYet):
		return domainerror.Conflict("invite_not_expired_yet", "Invite has not expired yet", err)
	case errors.Is(err, domain.ErrInviteLinkAlreadyUsed):
		return domainerror.Conflict("invite_link_already_used", "Invite link has already been used", err)
	case errors.Is(err, domain.ErrInviteLinkHasNotExpiredYet):
		return domainerror.Conflict("invite_link_not_expired_yet", "Invite link has not expired yet", err)
	case errors.Is(err, domain.ErrInviteLinkExpired):
		return domainerror.Conflict("invite_link_expired", "Invite link has expired", err)
	case errors.Is(err, domain.ErrInviteLinkRevoked):
		return domainerror.Conflict("invite_link_revoked", "Invite link has been revoked", err)
	case errors.Is(err, domain.ErrInviteExpired):
		return domainerror.Conflict("invite_expired", "Invite has expired", err)
	case errors.Is(err, domain.ErrCannotInviteCreator):
		return domainerror.ValidationError("cannot_invite_self", "Cannot invite yourself", err)
	case errors.Is(err, domain.ErrSessionNotStandalone):
		return domainerror.ValidationError("session_not_standalone", "Invites are only supported for standalone sessions; group sessions are joined through the group", err)
	}

	// Moderation (reports and blocks)
	switch {
	case errors.Is(err, domain.ErrInvalidReportTarget):
		return domainerror.ValidationError("invalid_report_target", "Report target must be user, group or session", err)
	case errors.Is(err, domain.ErrInvalidReportReason):
		return domainerror.ValidationError("invalid_report_reason", "Invalid report reason", err)
	case errors.Is(err, domain.ErrReportNoteTooLong):
		return domainerror.ValidationError("report_note_too_long", "Report note is too long", err)
	case errors.Is(err, domain.ErrCannotReportYourself):
		return domainerror.ValidationError("cannot_report_self", "You cannot report yourself", err)
	case errors.Is(err, domain.ErrCannotBlockYourself):
		return domainerror.ValidationError("cannot_block_self", "You cannot block yourself", err)
	case errors.Is(err, domain.ErrAccountBlocked):
		return domainerror.Forbidden("account_blocked", "This account can't be invited", err)
	}

	// Default to internal error with wrapped error for debugging
	return domainerror.InternalWithErr(err)
}
