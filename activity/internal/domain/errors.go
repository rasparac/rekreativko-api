package domain

import "errors"

// Activity domain errors.
var (
	ErrActivityGroupNotFound          = errors.New("activity group not found")
	ErrActivityGroupNotDraft          = errors.New("activity group is not in draft status")
	ErrActivityGroupCancelled         = errors.New("activity group is cancelled")
	ErrActivityGroupDeleted           = errors.New("activity group is deleted")
	ErrActivityGroupNotActive         = errors.New("activity group is not active")
	ErrActivityGroupFull              = errors.New("activity group is full")
	ErrCapacityBelowMembers           = errors.New("capacity is below the number of confirmed members")
	ErrActivityGroupNotJoinable       = errors.New("activity group is not open for join requests")
	ErrInvalidScheduleTime            = errors.New("start time must be before end time")
	ErrActivityGroupInvalidVisibility = errors.New("activity group visibility must be public or private")
	ErrUnauthorized                   = errors.New("unauthorized to perform this action")
)

// Input errors shared by groups, sessions and templates; wrap them with the
// rejected value (fmt.Errorf("%w: %s", ErrInvalidActivityType, v)).
var (
	ErrInvalidActivityType      = errors.New("invalid activity type")
	ErrInvalidDifficultyLevel   = errors.New("invalid difficulty level")
	ErrTitleRequired            = errors.New("title cannot be empty")
	ErrTitleTooLong             = errors.New("title cannot exceed 100 characters")
	ErrInvalidCapacity          = errors.New("capacity must be between 1 and 1000")
	ErrLocationCityRequired     = errors.New("location city is required")
	ErrLocationCountryRequired  = errors.New("location country is required")
	ErrLocationLatitudeInvalid  = errors.New("location latitude must be between -90 and 90")
	ErrLocationLongitudeInvalid = errors.New("location longitude must be between -180 and 180")
)

// Account errors
var (
	// ErrAccountDeleted: the account a request targets (an invitee, a pending
	// member or attendee) was deleted or erased in identity.
	ErrAccountDeleted = errors.New("account has been deleted")
)

// Member errors
var (
	ErrMemberNotFound        = errors.New("member not found")
	ErrMemberAlreadyAdmin    = errors.New("member is already an admin")
	ErrMemberNotAdmin        = errors.New("member is not an admin")
	ErrAlreadyParticipating  = errors.New("user is already participating in this activity")
	ErrRemovedFromGroup      = errors.New("a manager removed this user from the activity group")
	ErrCreatorCannotLeave    = errors.New("creator cannot leave their own activity")
	ErrNotConfirmed          = errors.New("member is not confirmed")
	ErrNotPendingStatus      = errors.New("member status is not pending")
	ErrCannotRemoveCreator   = errors.New("cannot remove the creator from the activity")
	ErrCannotDemoteCreator   = errors.New("cannot demote the creator to a regular member")
	ErrMemberAlreadyPriority = errors.New("member is already a priority member")
	ErrMemberNotPriority     = errors.New("member is not a priority member")
	ErrInsufficientRole      = errors.New("member role cannot manage this group")
	ErrInvalidMemberRole     = errors.New("invalid member role")
)

// Invite errors
var (
	ErrInviteNotFound         = errors.New("invite not found")
	ErrInviteExpired          = errors.New("invite has expired")
	ErrInviteHasNotExpiredYet = errors.New("invite has not expired yet")
	ErrInviteAlreadyProcessed = errors.New("invite has already been processed")
	ErrAlreadyInvited         = errors.New("user has already been invited to this activity")
	ErrCannotInviteCreator    = errors.New("cannot invite the creator of the activity")
	ErrUserAlreadyMember      = errors.New("user is already a member of this activity group")
)

// Session errors
var (
	ErrSessionNotFound                 = errors.New("session not found")
	ErrSessionNotScheduled             = errors.New("session is not scheduled")
	ErrSessionNotStarted               = errors.New("session has not started yet")
	ErrSessionCanceled                 = errors.New("session is canceled")
	ErrSessionCompleted                = errors.New("session is completed")
	ErrSessionNotExpiredYet            = errors.New("session has not expired yet")
	ErrSessionAlreadyStarted           = errors.New("session has already started")
	ErrInvalidSessionCapacity          = errors.New("session capacity must be a positive integer or nil for unlimited")
	ErrSessionStartTimeInPast          = errors.New("session start time cannot be in the past")
	ErrSessionLocationCityRequired     = errors.New("session location city is required")
	ErrSessionLocationCountryRequired  = errors.New("session location country is required")
	ErrSessionLocationLatitudeInvalid  = errors.New("session location latitude must be between -90 and 90")
	ErrSessionLocationLongitudeInvalid = errors.New("session location longitude must be between -180 and 180")
	ErrInvalidSessionVisibility        = errors.New("session visibility must be public or private")
	ErrSessionFull                     = errors.New("session has reached its capacity")
	ErrInvalidDiscoveryRadius          = errors.New("discovery radius must be greater than 0")
	ErrSessionNotOpen                  = errors.New("session is not open for regular members yet")
	ErrSessionNotStandalone            = errors.New("invites are only supported for standalone sessions")
)

// Attendee errors
var (
	ErrAttendeeNotFound            = errors.New("attendee not found")
	ErrAttendeeNotGroupMember      = errors.New("attendee is not a member of the activity group")
	ErrAttendeeAlreadyAttending    = errors.New("attendee is already attending this session")
	ErrAttendeeNotGoing            = errors.New("attendee is not marked as going to this session")
	ErrAttendeeCannotPromote       = errors.New("no pending attendees to promote to confirmed status")
	ErrInvalidAttendeeTransition   = errors.New("invalid attendee status transition")
	ErrInvalidAttendeeStatus       = errors.New("invalid attendee status")
	ErrInvalidSessionTimeframe     = errors.New("invalid session timeframe")
	ErrAttendeeNotAwaitingApproval = errors.New("attendee is not awaiting approval")
)

// Team errors
var (
	ErrTeamsNotSupported        = errors.New("teams are only supported for team sports")
	ErrInvalidTeamCount         = errors.New("team count must be between 2 and 8")
	ErrInvalidMinPlayersPerTeam = errors.New("min players per team must be a positive integer or nil for none")
	ErrInvalidTeamColors        = errors.New("team colors must be #RRGGBB hex values, one per team")
	ErrSessionHasNoTeams        = errors.New("session is not split into teams")
	ErrTeamNotFound             = errors.New("team not found")
	ErrNotEnoughPlayers         = errors.New("not enough people are going for these teams")
)

// Team draft errors
var (
	ErrInvalidPickOrder         = errors.New("pick order must be snake or alternate")
	ErrInvalidDraftCaptains     = errors.New("a draft needs two different captains, each from their own team or the pool")
	ErrDraftCaptainNotConfirmed = errors.New("draft captains must be going")
	ErrDraftAlreadyActive       = errors.New("a team draft is running for this session")
	ErrNotProposalAuthor        = errors.New("only the author can withdraw a proposal")
	ErrTeamsDrafted             = errors.New("the current teams were picked in a captain draft; reset the teams to propose new ones")
	ErrDraftNotActive           = errors.New("no team draft is running for this session")
	ErrDraftNotFound            = errors.New("team draft not found")
	ErrNotDraftCaptain          = errors.New("only a draft captain can pick players")
	ErrNotYourTurn              = errors.New("it is not your turn to pick")
	ErrPlayerNotAvailable       = errors.New("player is not available to pick")
)

// Team voting errors
var (
	ErrInvalidDivision         = errors.New("proposal must put everyone going on exactly one team, every team at or above the minimum")
	ErrVotingNotOpen           = errors.New("voting is not open")
	ErrVotingOpen              = errors.New("team voting is open for this session")
	ErrProposalNotFound        = errors.New("proposal not found")
	ErrDuplicateProposal       = errors.New("a proposal with the same teams is already in this round")
	ErrRoundProposalLimit      = errors.New("this round has reached its limit of proposals")
	ErrAuthorProposalLimit     = errors.New("you have reached your limit of proposals in this round")
	ErrKeepCurrentNotAvailable = errors.New("keep current teams is only an option when the session has teams")
	ErrTieRequiresWinner       = errors.New("voting is tied; the organizer must pick the winner")
	ErrInvalidWinner           = errors.New("the winner must be one of the options with the most votes")
)

// Recurrence errors
var (
	ErrRecurrenceRuleMissingInterval   = errors.New("interval must be specified for recurring activity")
	ErrInvalidRecurrenceRule           = errors.New("invalid recurrence rule")
	ErrRecurrenceRuleMissingTimeOfDay  = errors.New("time of day must be specified for recurring activity")
	ErrRecurrenceRuleMissingDayOfWeek  = errors.New("day of week must be specified for weekly recurrence")
	ErrRecurrenceRuleInvalidDayOfWeek  = errors.New("day of week must be between 0 (Sunday) and 6 (Saturday)")
	ErrRecurrenceRuleInvalidDayOfMonth = errors.New("day of month must be between 1 and 31")
	ErrRecurrenceRuleMissingDayOfMonth = errors.New("day of month must be specified for monthly recurrence")
	ErrRecurrenceEndDateInPast         = errors.New("recurrence end date cannot be in the past")
)

var (
	ErrInvalidTimeOfDayHour   = errors.New("invalid time of day hour, must be between 0 and 23")
	ErrInvalidTimeOfDayMinute = errors.New("invalid time of day minute, must be between 0 and 59")
)

var (
	ErrInviteLinkAlreadyUsed      = errors.New("invite link has already been used")
	ErrInviteLinkHasNotExpiredYet = errors.New("invite link has not expired yet")
	ErrInviteLinkExpired          = errors.New("invite link has expired")
	ErrInviteLinkRevoked          = errors.New("invite link has been revoked")
)

// SessionTemplate errors
var (
	ErrSessionTemplateTitleRequired    = errors.New("session template title is required")
	ErrSessionTemplateLocationRequired = errors.New("session template location is required")
	ErrInvalidRecurrenceFrequency      = errors.New("invalid recurrence frequency")
	ErrInvalidDefaultCapacity          = errors.New("default capacity must be greater than 0")
	ErrSessionTemplateNotFound         = errors.New("session template not found")
	ErrSessionTemplateNotActive        = errors.New("session template is not active")
	ErrSessionTemplateDeleted          = errors.New("session template is deleted")
	ErrSessionTemplateNotRecurring     = errors.New("session template is not recurring")
)

// Moderation errors (reports and blocks)
var (
	ErrInvalidReportTarget  = errors.New("report target must be user, group or session")
	ErrInvalidReportReason  = errors.New("invalid report reason")
	ErrReportNoteTooLong    = errors.New("report note is too long")
	ErrCannotReportYourself = errors.New("you cannot report yourself")
	ErrCannotBlockYourself  = errors.New("you cannot block yourself")
	// ErrAccountBlocked: one of the two accounts has blocked the other, so they
	// can't invite each other.
	ErrAccountBlocked = errors.New("account is blocked")
)
