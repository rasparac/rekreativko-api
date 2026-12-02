package http

import (
	"context"
	"net/http"

	"github.com/google/uuid"
	"github.com/rasparac/rekreativko-api/activity/internal/application"
	"github.com/rasparac/rekreativko-api/activity/internal/domain"
	"github.com/rasparac/rekreativko-api/activity/internal/interfaces/live"
	"github.com/rasparac/rekreativko-api/shared/logger"
	"github.com/rasparac/rekreativko-api/shared/middleware"
)

type (
	// sessionTemplateService defines the interface for session template operations
	sessionTemplateService interface {
		CreateSessionTemplate(ctx context.Context, params application.CreateSessionTemplateParams) (*domain.SessionTemplate, error)
		GetSessionTemplate(ctx context.Context, templateID, requesterID uuid.UUID) (*domain.SessionTemplate, error)
		UpdateSessionTemplate(ctx context.Context, templateID uuid.UUID, params application.UpdateSessionTemplateParams) error
		ActivateSessionTemplate(ctx context.Context, templateID uuid.UUID, requesterID uuid.UUID) error
		DeactivateSessionTemplate(ctx context.Context, templateID uuid.UUID, requesterID uuid.UUID) error
		DeleteSessionTemplate(ctx context.Context, templateID uuid.UUID, requesterID uuid.UUID) error
		ListSessionTemplates(ctx context.Context, params application.ListSessionTemplatesParams) ([]*domain.SessionTemplate, error)
	}

	// activityGroupService defines the interface for activity group operations
	activityGroupService interface {
		CreateActivityGroup(ctx context.Context, params application.CreateActivityGroupParams) (*domain.ActivityGroup, error)
		GetActivityGroup(ctx context.Context, groupID uuid.UUID, requesterID uuid.UUID) (*domain.ActivityGroup, error)
		UpdateActivityGroup(ctx context.Context, groupID uuid.UUID, params application.UpdateActivityGroupParams) error
		UpdateActivityGroupCapacity(ctx context.Context, groupID uuid.UUID, requesterID uuid.UUID, capacity int) error
		ActivateActivityGroup(ctx context.Context, groupID uuid.UUID, requesterID uuid.UUID) error
		CancelActivityGroup(ctx context.Context, groupID uuid.UUID, requesterID uuid.UUID, reason string) error
		DeleteActivityGroup(ctx context.Context, groupID uuid.UUID, requesterID uuid.UUID) error
		ListActivityGroups(ctx context.Context, params application.ListActivityGroupsParams) ([]*domain.ActivityGroup, string, error)
		DiscoverActivityGroups(ctx context.Context, params application.DiscoverActivityGroupsParams) ([]*domain.ActivityGroup, string, error)
	}

	// sessionService defines the interface for session operations
	sessionService interface {
		CreateSession(ctx context.Context, params application.CreateSessionParams) (*domain.Session, error)
		GetSession(ctx context.Context, sessionID uuid.UUID, requesterID uuid.UUID) (*domain.Session, error)
		EnsureSessionVisible(ctx context.Context, sessionID uuid.UUID, requesterID uuid.UUID) error
		UpdateSession(ctx context.Context, sessionID uuid.UUID, params application.UpdateSessionParams) error
		StartSession(ctx context.Context, sessionID uuid.UUID, requesterID uuid.UUID, requesterRole string) error
		CompleteSession(ctx context.Context, sessionID uuid.UUID, requesterID uuid.UUID, requesterRole string) error
		CancelSession(ctx context.Context, sessionID uuid.UUID, requesterID uuid.UUID, requesterRole string, reason string) error
		SetSessionVisibility(ctx context.Context, sessionID uuid.UUID, requesterID uuid.UUID, requesterRole string, visibility string) error
		ListSessions(ctx context.Context, params application.ListSessionsParams, requesterID uuid.UUID) ([]*domain.Session, string, map[uuid.UUID]domain.AttendeeStatus, error)
		DiscoverSessions(ctx context.Context, params application.DiscoverSessionsParams, requesterID uuid.UUID) ([]application.SessionWithDistance, string, map[uuid.UUID]domain.AttendeeStatus, error)
		ListTeamMembers(ctx context.Context, sessionID uuid.UUID) (map[uuid.UUID][]uuid.UUID, error)
		CreateTeams(ctx context.Context, params application.CreateTeamsParams) (*domain.Session, error)
		ResetTeams(ctx context.Context, params application.ResetTeamsParams) error
	}

	// memberService defines the interface for member operations
	memberService interface {
		InviteMember(ctx context.Context, params application.InviteMemberParams) (*domain.Member, error)
		RequestToJoinGroup(ctx context.Context, params application.RequestToJoinGroupParams) (*domain.Member, error)
		RemoveMember(ctx context.Context, params application.RemoveMemberParams) error
		PromoteMember(ctx context.Context, params application.UpdateMemberRoleParams) error
		DemoteMember(ctx context.Context, params application.UpdateMemberRoleParams) error
		ApproveMember(ctx context.Context, params application.ApproveMemberParams) error
		RejectMember(ctx context.Context, params application.RejectMemberParams) error
		LeaveMember(ctx context.Context, activityGroupID uuid.UUID, userID uuid.UUID) error
		GetMember(ctx context.Context, activityGroupID, userID, requesterID uuid.UUID) (*domain.Member, error)
		ListMembers(ctx context.Context, params application.ListMembersParams) ([]*domain.Member, string, error)
	}

	// attendeeService defines the interface for attendee/RSVP operations
	attendeeService interface {
		CreateRSVP(ctx context.Context, params application.CreateRSVPParams) (*domain.Attendee, error)
		UpdateRSVP(ctx context.Context, params application.UpdateRSVPParams) (*domain.Attendee, error)
		CancelRSVP(ctx context.Context, sessionID uuid.UUID, userID uuid.UUID) error
		GetRSVP(ctx context.Context, sessionID uuid.UUID, userID uuid.UUID) (*domain.Attendee, error)
		ListRSVPs(ctx context.Context, params application.ListRSVPsParams) ([]*domain.Attendee, error)
		ApproveAttendee(ctx context.Context, params application.ApproveAttendeeParams) error
		RejectAttendee(ctx context.Context, params application.RejectAttendeeParams) error
		RemoveAttendee(ctx context.Context, params application.RemoveAttendeeParams) error
		AssignAttendeeTeam(ctx context.Context, params application.AssignAttendeeTeamParams) (*domain.Attendee, error)
		UnassignAttendeeTeam(ctx context.Context, params application.UnassignAttendeeTeamParams) (*domain.Attendee, error)
	}

	// inviteService defines the interface for group invite operations
	inviteService interface {
		SendInvite(ctx context.Context, params application.SendInviteParams) (*domain.GroupInvite, error)
		AcceptInvite(ctx context.Context, inviteID uuid.UUID, userID uuid.UUID) (*domain.Member, error)
		DeclineInvite(ctx context.Context, inviteID uuid.UUID, userID uuid.UUID) error
		ListMyInvites(ctx context.Context, userID uuid.UUID) ([]*domain.GroupInvite, error)
	}

	// sessionInviteService defines the interface for standalone session invite operations
	sessionInviteService interface {
		SendInvite(ctx context.Context, params application.SendSessionInviteParams) (*domain.SessionInvite, error)
		AcceptInvite(ctx context.Context, inviteID uuid.UUID, userID uuid.UUID) (*domain.Attendee, error)
		DeclineInvite(ctx context.Context, inviteID uuid.UUID, userID uuid.UUID) error
		ListMyInvites(ctx context.Context, userID uuid.UUID) ([]*domain.SessionInvite, error)
	}

	// teamDraftService defines the interface for captain draft operations
	teamDraftService interface {
		StartDraft(ctx context.Context, params application.StartDraftParams) (*application.TeamDraftState, error)
		Pick(ctx context.Context, params application.DraftPickParams) (*application.TeamDraftState, error)
		CancelDraft(ctx context.Context, params application.CancelDraftParams) (*application.TeamDraftState, error)
		GetDraft(ctx context.Context, sessionID uuid.UUID) (*application.TeamDraftState, error)
	}

	// teamVotingService defines the interface for team proposal/voting operations
	teamVotingService interface {
		Propose(ctx context.Context, params application.ProposeTeamsParams) (*application.TeamVotingState, error)
		Vote(ctx context.Context, params application.CastVoteParams) (*application.TeamVotingState, error)
		RetractVote(ctx context.Context, params application.RetractVoteParams) (*application.TeamVotingState, error)
		WithdrawProposal(ctx context.Context, params application.WithdrawProposalParams) (*application.TeamVotingState, error)
		Close(ctx context.Context, params application.CloseVotingParams) (*application.TeamVotingState, error)
		GetVoting(ctx context.Context, sessionID uuid.UUID) (*application.TeamVotingState, error)
	}

	// teamFormationQuery builds a session's team-formation snapshot
	teamFormationQuery interface {
		Snapshot(ctx context.Context, sessionID uuid.UUID) (*application.TeamFormationSnapshot, error)
	}

	// liveHub feeds the team-formation event stream
	liveHub interface {
		Connect(ctx context.Context, sessionID, viewerID uuid.UUID) (*live.Client, error)
		Disconnect(client *live.Client)
	}

	// requestDecoder reads a request body into a DTO and checks its validate tags (api.Decoder)
	requestDecoder interface {
		Decode(r *http.Request, body any) error
	}

	// Handler handles HTTP requests for the activity module
	Handler struct {
		sessionTemplateService sessionTemplateService
		activityGroupService   activityGroupService
		sessionService         sessionService
		memberService          memberService
		attendeeService        attendeeService
		inviteService          inviteService
		sessionInviteService   sessionInviteService
		teamDraftService       teamDraftService
		teamVotingService      teamVotingService
		teamFormation          teamFormationQuery
		live                   liveHub
		decoder                requestDecoder
		logger                 *logger.Logger
	}
)

// NewHandler creates a new activity HTTP handler
func NewHandler(
	sessionTemplateService sessionTemplateService,
	activityGroupService activityGroupService,
	sessionService sessionService,
	memberService memberService,
	attendeeService attendeeService,
	inviteService inviteService,
	sessionInviteService sessionInviteService,
	teamDraftService teamDraftService,
	teamVotingService teamVotingService,
	teamFormation teamFormationQuery,
	live liveHub,
	decoder requestDecoder,
	logger *logger.Logger,
) *Handler {
	return &Handler{
		sessionTemplateService: sessionTemplateService,
		activityGroupService:   activityGroupService,
		sessionService:         sessionService,
		memberService:          memberService,
		attendeeService:        attendeeService,
		inviteService:          inviteService,
		sessionInviteService:   sessionInviteService,
		teamDraftService:       teamDraftService,
		teamVotingService:      teamVotingService,
		teamFormation:          teamFormation,
		live:                   live,
		decoder:                decoder,
		logger:                 logger.WithName("activity.http.handler"),
	}
}

// RegisterRoutes registers all HTTP routes for the activity module
func (h *Handler) RegisterRoutes(
	mux *http.ServeMux,
	middlewares *middleware.Chain,
) {
	// Activity Group routes (ordered from most specific to least specific)
	mux.Handle(
		"POST /api/v1/activity-groups",
		middlewares.ThenFunc(h.CreateActivityGroup),
	)
	mux.Handle(
		"GET /api/v1/activity-groups/discover",
		middlewares.ThenFunc(h.DiscoverActivityGroups),
	)
	mux.Handle(
		"GET /api/v1/activity-groups",
		middlewares.ThenFunc(h.ListActivityGroups),
	)
	mux.Handle(
		"GET /api/v1/activity-groups/{id}",
		middlewares.ThenFunc(h.GetActivityGroup),
	)
	mux.Handle(
		"PUT /api/v1/activity-groups/{id}",
		middlewares.ThenFunc(h.UpdateActivityGroup),
	)
	mux.Handle(
		"PATCH /api/v1/activity-groups/{id}/capacity",
		middlewares.ThenFunc(h.UpdateActivityGroupCapacity),
	)
	mux.Handle(
		"POST /api/v1/activity-groups/{id}/activate",
		middlewares.ThenFunc(h.ActivateActivityGroup),
	)
	mux.Handle(
		"DELETE /api/v1/activity-groups/{id}",
		middlewares.ThenFunc(h.DeleteActivityGroup),
	)

	// Session Template routes
	mux.Handle(
		"POST /api/v1/activity-groups/{groupId}/templates",
		middlewares.ThenFunc(h.CreateSessionTemplate),
	)
	mux.Handle(
		"GET /api/v1/activity-groups/{groupId}/templates",
		middlewares.ThenFunc(h.ListSessionTemplates),
	)
	mux.Handle(
		"GET /api/v1/templates/{id}",
		middlewares.ThenFunc(h.GetSessionTemplate),
	)
	mux.Handle(
		"PUT /api/v1/templates/{id}",
		middlewares.ThenFunc(h.UpdateSessionTemplate),
	)
	mux.Handle(
		"DELETE /api/v1/templates/{id}",
		middlewares.ThenFunc(h.DeleteSessionTemplate),
	)
	mux.Handle(
		"POST /api/v1/templates/{id}/activate",
		middlewares.ThenFunc(h.ActivateSessionTemplate),
	)
	mux.Handle(
		"POST /api/v1/templates/{id}/deactivate",
		middlewares.ThenFunc(h.DeactivateSessionTemplate),
	)

	// Session routes (ordered from most specific to least specific)
	mux.Handle(
		"POST /api/v1/sessions",
		middlewares.ThenFunc(h.CreateSession),
	)
	mux.Handle(
		"GET /api/v1/sessions",
		middlewares.ThenFunc(h.ListSessions),
	)
	mux.Handle(
		"GET /api/v1/sessions/discover",
		middlewares.ThenFunc(h.DiscoverSessions),
	)
	mux.Handle(
		"GET /api/v1/sessions/{id}",
		middlewares.ThenFunc(h.GetSession),
	)
	mux.Handle(
		"PUT /api/v1/sessions/{id}",
		middlewares.ThenFunc(h.UpdateSession),
	)
	mux.Handle(
		"POST /api/v1/sessions/{id}/start",
		middlewares.ThenFunc(h.StartSession),
	)
	mux.Handle(
		"POST /api/v1/sessions/{id}/complete",
		middlewares.ThenFunc(h.CompleteSession),
	)
	mux.Handle(
		"DELETE /api/v1/sessions/{id}",
		middlewares.ThenFunc(h.CancelSession),
	)
	mux.Handle(
		"PATCH /api/v1/sessions/{id}/visibility",
		middlewares.ThenFunc(h.SetSessionVisibility),
	)
	mux.Handle(
		"POST /api/v1/sessions/{id}/teams",
		middlewares.ThenFunc(h.CreateTeams),
	)
	mux.Handle(
		"DELETE /api/v1/sessions/{id}/teams",
		middlewares.ThenFunc(h.ResetTeams),
	)
	mux.Handle(
		"POST /api/v1/sessions/{id}/draft/picks",
		middlewares.ThenFunc(h.PickDraftPlayer),
	)
	mux.Handle(
		"POST /api/v1/sessions/{id}/draft",
		middlewares.ThenFunc(h.StartDraft),
	)
	mux.Handle(
		"GET /api/v1/sessions/{id}/draft",
		middlewares.ThenFunc(h.GetDraft),
	)
	mux.Handle(
		"DELETE /api/v1/sessions/{id}/draft",
		middlewares.ThenFunc(h.CancelDraft),
	)
	mux.Handle(
		"PUT /api/v1/sessions/{id}/proposals/vote",
		middlewares.ThenFunc(h.VoteTeams),
	)
	mux.Handle(
		"DELETE /api/v1/sessions/{id}/proposals/vote",
		middlewares.ThenFunc(h.RetractVote),
	)
	mux.Handle(
		"DELETE /api/v1/sessions/{id}/proposals/{proposalId}",
		middlewares.ThenFunc(h.WithdrawProposal),
	)
	mux.Handle(
		"POST /api/v1/sessions/{id}/proposals/close",
		middlewares.ThenFunc(h.CloseTeamVoting),
	)
	mux.Handle(
		"POST /api/v1/sessions/{id}/proposals",
		middlewares.ThenFunc(h.ProposeTeams),
	)
	mux.Handle(
		"GET /api/v1/sessions/{id}/proposals",
		middlewares.ThenFunc(h.GetTeamVoting),
	)
	mux.Handle(
		"GET /api/v1/sessions/{id}/team-formation",
		middlewares.ThenFunc(h.GetTeamFormation),
	)
	mux.Handle(
		"GET /api/v1/sessions/{id}/events",
		middlewares.ThenFunc(h.StreamTeamFormation),
	)

	// Member routes (ordered from most specific to least specific)
	mux.Handle(
		"POST /api/v1/activity-groups/{groupId}/members/{userId}/approve",
		middlewares.ThenFunc(h.ApproveMember),
	)
	mux.Handle(
		"POST /api/v1/activity-groups/{groupId}/members/{userId}/reject",
		middlewares.ThenFunc(h.RejectMember),
	)
	mux.Handle(
		"PATCH /api/v1/activity-groups/{groupId}/members/{userId}/role",
		middlewares.ThenFunc(h.UpdateMemberRole),
	)
	mux.Handle(
		"DELETE /api/v1/activity-groups/{groupId}/members/{userId}",
		middlewares.ThenFunc(h.RemoveMember),
	)
	mux.Handle(
		"GET /api/v1/activity-groups/{groupId}/members/{userId}",
		middlewares.ThenFunc(h.GetMember),
	)
	mux.Handle(
		"POST /api/v1/activity-groups/{groupId}/members",
		middlewares.ThenFunc(h.InviteMember),
	)
	mux.Handle(
		"POST /api/v1/activity-groups/{groupId}/join-requests",
		middlewares.ThenFunc(h.RequestToJoinGroup),
	)
	mux.Handle(
		"GET /api/v1/activity-groups/{groupId}/members",
		middlewares.ThenFunc(h.ListMembers),
	)
	mux.Handle(
		"POST /api/v1/activity-groups/{groupId}/leave",
		middlewares.ThenFunc(h.LeaveMember),
	)

	// Invite routes
	mux.Handle(
		"POST /api/v1/activity-groups/{groupId}/invites",
		middlewares.ThenFunc(h.SendInvite),
	)
	mux.Handle(
		"GET /api/v1/invites",
		middlewares.ThenFunc(h.ListMyInvites),
	)
	mux.Handle(
		"POST /api/v1/invites/{id}/accept",
		middlewares.ThenFunc(h.AcceptInvite),
	)
	mux.Handle(
		"POST /api/v1/invites/{id}/decline",
		middlewares.ThenFunc(h.DeclineInvite),
	)

	// Session invite routes (standalone sessions only)
	mux.Handle(
		"POST /api/v1/sessions/{sessionId}/invites",
		middlewares.ThenFunc(h.SendSessionInvite),
	)
	mux.Handle(
		"GET /api/v1/session-invites",
		middlewares.ThenFunc(h.ListMySessionInvites),
	)
	mux.Handle(
		"POST /api/v1/session-invites/{id}/accept",
		middlewares.ThenFunc(h.AcceptSessionInvite),
	)
	mux.Handle(
		"POST /api/v1/session-invites/{id}/decline",
		middlewares.ThenFunc(h.DeclineSessionInvite),
	)

	// RSVP/Attendee routes
	mux.Handle(
		"POST /api/v1/sessions/{sessionId}/rsvp",
		middlewares.ThenFunc(h.CreateRSVP),
	)
	mux.Handle(
		"PUT /api/v1/sessions/{sessionId}/rsvp",
		middlewares.ThenFunc(h.UpdateRSVP),
	)
	mux.Handle(
		"DELETE /api/v1/sessions/{sessionId}/rsvp",
		middlewares.ThenFunc(h.CancelRSVP),
	)
	mux.Handle(
		"GET /api/v1/sessions/{sessionId}/rsvp",
		middlewares.ThenFunc(h.GetRSVP),
	)
	mux.Handle(
		"GET /api/v1/sessions/{sessionId}/attendees",
		middlewares.ThenFunc(h.ListAttendees),
	)
	mux.Handle(
		"POST /api/v1/sessions/{sessionId}/rsvp/{userId}/approve",
		middlewares.ThenFunc(h.ApproveAttendee),
	)
	mux.Handle(
		"POST /api/v1/sessions/{sessionId}/rsvp/{userId}/reject",
		middlewares.ThenFunc(h.RejectAttendee),
	)
	mux.Handle(
		"DELETE /api/v1/sessions/{sessionId}/rsvp/{userId}",
		middlewares.ThenFunc(h.RemoveAttendee),
	)
	mux.Handle(
		"PUT /api/v1/sessions/{sessionId}/rsvp/{userId}/team",
		middlewares.ThenFunc(h.AssignAttendeeTeam),
	)
	mux.Handle(
		"DELETE /api/v1/sessions/{sessionId}/rsvp/{userId}/team",
		middlewares.ThenFunc(h.UnassignAttendeeTeam),
	)
}
