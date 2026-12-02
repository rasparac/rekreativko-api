package application

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/rasparac/rekreativko-api/activity/internal/domain"
	"github.com/rasparac/rekreativko-api/activity/internal/metrics"
	"github.com/rasparac/rekreativko-api/shared/domainerror"
	"github.com/rasparac/rekreativko-api/shared/domainevent"
	"github.com/rasparac/rekreativko-api/shared/logger"
	"github.com/rasparac/rekreativko-api/shared/store/postgres"
	"github.com/rasparac/rekreativko-api/shared/telemetry"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// groupCapacityLockNamespace namespaces the Postgres advisory locks taken by
// lockGroupCapacity, distinct from sessionCapacityLockNamespace since they
// lock different resources (activity groups vs. sessions).
const groupCapacityLockNamespace = 78234

// MemberService handles business logic for members
type MemberService struct {
	logger      *logger.Logger
	txManager   *postgres.TransactionManager
	memberRepo  MemberRepository
	groupRepo   ActivityGroupRepository
	accounts    inactiveAccountChecker
	eventWriter domainevent.EventWriter
	tracer      trace.Tracer
	metrics     *metrics.Metrics
}

// NewMemberService creates a new member service
func NewMemberService(
	logger *logger.Logger,
	txManager *postgres.TransactionManager,
	memberRepo MemberRepository,
	groupRepo ActivityGroupRepository,
	accounts inactiveAccountChecker,
	eventWriter domainevent.EventWriter,
	metrics *metrics.Metrics,
) *MemberService {
	return &MemberService{
		logger:      logger.WithName("activity.member_service"),
		txManager:   txManager,
		memberRepo:  memberRepo,
		groupRepo:   groupRepo,
		accounts:    accounts,
		eventWriter: eventWriter,
		tracer:      telemetry.Tracer(telemetry.TracerActivityService),
		metrics:     metrics,
	}
}

// lockGroupCapacity takes a transaction-scoped Postgres advisory lock keyed
// on activityGroupID, serializing concurrent capacity checks/writes for the
// same group (mirrors AttendeeService.lockSessionCapacity). The lock is
// released automatically on transaction commit/rollback, so it must be
// called from within s.txManager.WithTransaction.
func (s *MemberService) lockGroupCapacity(ctx context.Context, activityGroupID uuid.UUID) error {
	return lockGroupCapacity(ctx, s.txManager, activityGroupID)
}

// lockGroupCapacity serialises everything that counts or changes a group's confirmed members against its limit: join
// requests, approvals and a change of the limit itself. Held until the transaction ends.
func lockGroupCapacity(ctx context.Context, txManager *postgres.TransactionManager, activityGroupID uuid.UUID) error {
	_, err := txManager.Querier(ctx).Exec(
		ctx,
		"SELECT pg_advisory_xact_lock($1, hashtext($2))",
		groupCapacityLockNamespace,
		activityGroupID.String(),
	)
	if err != nil {
		return fmt.Errorf("failed to acquire group capacity lock: %w", err)
	}
	return nil
}

// InviteMember invites a user to join an activity group
func (s *MemberService) InviteMember(
	ctx context.Context,
	params InviteMemberParams,
) (*domain.Member, error) {
	ctx, span := s.tracer.Start(
		ctx,
		"activity.service.InviteMember",
	)
	defer span.End()

	log := s.logger.WithValues(
		"method", "InviteMember",
		"activity_group_id", params.ActivityGroupID,
		"requester_id", params.RequesterID,
		"user_id", params.UserID,
	)

	span.SetAttributes(
		attribute.String("activity_group_id", params.ActivityGroupID.String()),
		attribute.String("requester_id", params.RequesterID.String()),
		attribute.String("user_id", params.UserID.String()),
	)

	// Parse requester role
	requesterRole, err := parseMemberRole(params.RequesterRole)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		log.Error(ctx, "invalid requester role", "error", err)
		return nil, MapErrToAppError(err)
	}

	// Validate requester has permission to invite
	if !requesterRole.CanManageMembers() {
		span.SetStatus(codes.Error, "unauthorized")
		log.Error(ctx, "requester cannot manage members")
		return nil, MapErrToAppError(domain.ErrUnauthorized)
	}

	var member *domain.Member

	err = s.txManager.WithTransaction(ctx, func(tCtx context.Context) error {
		if err := ensureAccountActive(tCtx, s.accounts, params.UserID); err != nil {
			return err
		}

		// A new member, or someone who left, was rejected or was removed added
		// back; someone pending or confirmed is refused (user_already_member).
		member, err = addInvitedMember(tCtx, s.memberRepo, params.ActivityGroupID, params.UserID)
		if err != nil {
			return err
		}

		// Publish domain events
		err = s.eventWriter.InsertEvents(tCtx, member.Events()...)

		if err != nil {
			return fmt.Errorf("insert domain events: %w", err)
		}

		member.ClearEvents()

		return nil
	})
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		log.Error(ctx, "failed to invite member", "error", err)
		return nil, mapToAppErr(err)
	}

	span.SetStatus(codes.Ok, "member invited")
	log.Debug(ctx, "member invited", "member_id", member.ID())

	return member, nil
}

// RequestToJoinGroup lets an authenticated user self-request to join a public,
// active activity group. Creates a pending Member - an admin/creator still has
// to approve it via ApproveMember before it becomes a confirmed membership.
func (s *MemberService) RequestToJoinGroup(
	ctx context.Context,
	params RequestToJoinGroupParams,
) (*domain.Member, error) {
	ctx, span := s.tracer.Start(
		ctx,
		"activity.service.RequestToJoinGroup",
	)
	defer span.End()

	log := s.logger.WithValues(
		"method", "RequestToJoinGroup",
		"activity_group_id", params.ActivityGroupID,
		"user_id", params.UserID,
	)

	span.SetAttributes(
		attribute.String("activity_group_id", params.ActivityGroupID.String()),
		attribute.String("user_id", params.UserID.String()),
	)

	var member *domain.Member

	err := s.txManager.WithTransaction(ctx, func(tCtx context.Context) error {
		group, err := s.groupRepo.GetActivityGroupByID(tCtx, params.ActivityGroupID)
		if err != nil {
			return fmt.Errorf("get activity group: %w", err)
		}

		if !group.CanRequestToJoin() {
			return domain.ErrActivityGroupNotJoinable
		}

		// Someone who left or was rejected asks again on their old row (a group
		// holds one per person); anyone else with a row - pending, confirmed,
		// removed by a manager - can't ask.
		existingMember, err := s.memberRepo.GetMemberByGroupAndUser(
			tCtx,
			params.ActivityGroupID,
			params.UserID,
		)
		switch {
		case errors.Is(err, domain.ErrMemberNotFound):
			existingMember = nil
		case err != nil:
			return fmt.Errorf("get member: %w", err)
		default:
			if err := existingMember.RequireCanRejoin(); err != nil {
				return err
			}
		}

		// Enforce capacity up front so users aren't left waiting on a request
		// that can never be approved. Re-checked again at approval time, since
		// that's the moment a slot is actually consumed. Lock the group first
		// so a concurrent join request/approval can't read the same count.
		if capacity := group.DefaultCapacity(); capacity != nil {
			if err := s.lockGroupCapacity(tCtx, params.ActivityGroupID); err != nil {
				return err
			}

			confirmedCount, err := s.memberRepo.CountConfirmedMembers(tCtx, params.ActivityGroupID)
			if err != nil {
				return fmt.Errorf("count confirmed members: %w", err)
			}
			if confirmedCount >= capacity.Capacity() {
				return domain.ErrActivityGroupFull
			}
		}

		// Resolve who should be notified of this request - the group's
		// confirmed admins and creator. Fetched here (rather than left for a
		// downstream consumer to resolve) so nothing outside activity's own
		// schema ever needs to query its membership data directly.
		confirmedStatus := domain.MemberStatusConfirmed
		confirmedMembers, _, err := s.memberRepo.ListMembers(tCtx, MemberFilter{
			ActivityGroupID: &params.ActivityGroupID,
			Status:          &confirmedStatus,
		})
		if err != nil {
			return fmt.Errorf("list confirmed members: %w", err)
		}
		var managerUserIDs []uuid.UUID
		for _, m := range confirmedMembers {
			if m.Role().CanManageMembers() {
				managerUserIDs = append(managerUserIDs, m.UserID())
			}
		}

		if existingMember != nil {
			member = existingMember
			if err := member.RequestRejoin(managerUserIDs); err != nil {
				return err
			}

			if err := s.memberRepo.UpdateMember(tCtx, member); err != nil {
				return fmt.Errorf("persist member: %w", err)
			}
		} else {
			member = domain.NewJoinRequest(params.ActivityGroupID, params.UserID, managerUserIDs)

			if err := s.memberRepo.CreateMember(tCtx, member); err != nil {
				return fmt.Errorf("persist member: %w", err)
			}
		}

		if err := s.eventWriter.InsertEvents(tCtx, member.Events()...); err != nil {
			return fmt.Errorf("insert domain events: %w", err)
		}
		member.ClearEvents()

		return nil
	})
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		log.Error(ctx, "failed to request to join group", "error", err)
		return nil, mapToAppErr(err)
	}

	span.SetStatus(codes.Ok, "join request created")
	log.Debug(ctx, "join request created", "member_id", member.ID())

	return member, nil
}

// RemoveMember removes a member from an activity group
func (s *MemberService) RemoveMember(
	ctx context.Context,
	params RemoveMemberParams,
) error {
	ctx, span := s.tracer.Start(
		ctx,
		"activity.service.RemoveMember",
	)
	defer span.End()

	log := s.logger.WithValues(
		"method", "RemoveMember",
		"activity_group_id", params.ActivityGroupID,
		"requester_id", params.RequesterID,
		"user_id", params.UserID,
	)

	span.SetAttributes(
		attribute.String("activity_group_id", params.ActivityGroupID.String()),
		attribute.String("requester_id", params.RequesterID.String()),
		attribute.String("user_id", params.UserID.String()),
	)

	// Parse requester role
	requesterRole, err := parseMemberRole(params.RequesterRole)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		log.Error(ctx, "invalid requester role", "error", err)
		return MapErrToAppError(err)
	}

	err = s.txManager.WithTransaction(ctx, func(tCtx context.Context) error {
		// Get the member to remove
		member, err := s.memberRepo.GetMemberByGroupAndUser(
			tCtx,
			params.ActivityGroupID,
			params.UserID,
		)
		if err != nil {
			return fmt.Errorf("get member: %w", err)
		}

		// Remove the member (domain validates permissions)
		err = member.Remove(params.RequesterID, requesterRole)
		if err != nil {
			return fmt.Errorf("remove member: %w", err)
		}

		// Persist changes
		err = s.memberRepo.UpdateMember(tCtx, member)
		if err != nil {
			return fmt.Errorf("persist member removal: %w", err)
		}

		// Publish domain events
		err = s.eventWriter.InsertEvents(tCtx, member.Events()...)

		if err != nil {
			return fmt.Errorf("insert domain events: %w", err)
		}

		member.ClearEvents()

		return nil
	})
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		log.Error(ctx, "failed to remove member", "error", err)
		return mapToAppErr(err)
	}

	span.SetStatus(codes.Ok, "member removed")
	log.Debug(ctx, "member removed")

	return nil
}

// PromoteMember promotes a member to admin role
func (s *MemberService) PromoteMember(
	ctx context.Context,
	params UpdateMemberRoleParams,
) error {
	ctx, span := s.tracer.Start(
		ctx,
		"activity.service.PromoteMember",
	)
	defer span.End()

	log := s.logger.WithValues(
		"method", "PromoteMember",
		"activity_group_id", params.ActivityGroupID,
		"requester_id", params.RequesterID,
		"user_id", params.UserID,
	)

	span.SetAttributes(
		attribute.String("activity_group_id", params.ActivityGroupID.String()),
		attribute.String("requester_id", params.RequesterID.String()),
		attribute.String("user_id", params.UserID.String()),
	)

	// Parse requester role
	requesterRole, err := parseMemberRole(params.RequesterRole)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		log.Error(ctx, "invalid requester role", "error", err)
		return MapErrToAppError(err)
	}

	err = s.txManager.WithTransaction(ctx, func(tCtx context.Context) error {
		// Get the member to promote
		member, err := s.memberRepo.GetMemberByGroupAndUser(
			tCtx,
			params.ActivityGroupID,
			params.UserID,
		)
		if err != nil {
			return fmt.Errorf("get member: %w", err)
		}

		// Promote to admin (domain validates permissions)
		err = member.PromoteToAdmin(params.RequesterID, requesterRole)
		if err != nil {
			return fmt.Errorf("promote member: %w", err)
		}

		// Persist changes
		err = s.memberRepo.UpdateMember(tCtx, member)
		if err != nil {
			return fmt.Errorf("persist member promotion: %w", err)
		}

		// Publish domain events
		err = s.eventWriter.InsertEvents(tCtx, member.Events()...)

		if err != nil {
			return fmt.Errorf("insert domain events: %w", err)
		}

		member.ClearEvents()

		return nil
	})
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		log.Error(ctx, "failed to promote member", "error", err)
		return mapToAppErr(err)
	}

	span.SetStatus(codes.Ok, "member promoted")
	log.Debug(ctx, "member promoted to admin")

	return nil
}

// DemoteMember demotes an admin to member role
func (s *MemberService) DemoteMember(
	ctx context.Context,
	params UpdateMemberRoleParams,
) error {
	ctx, span := s.tracer.Start(
		ctx,
		"activity.service.DemoteMember",
	)
	defer span.End()

	log := s.logger.WithValues(
		"method", "DemoteMember",
		"activity_group_id", params.ActivityGroupID,
		"requester_id", params.RequesterID,
		"user_id", params.UserID,
	)

	span.SetAttributes(
		attribute.String("activity_group_id", params.ActivityGroupID.String()),
		attribute.String("requester_id", params.RequesterID.String()),
		attribute.String("user_id", params.UserID.String()),
	)

	// Parse requester role
	requesterRole, err := parseMemberRole(params.RequesterRole)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		log.Error(ctx, "invalid requester role", "error", err)
		return MapErrToAppError(err)
	}

	err = s.txManager.WithTransaction(ctx, func(tCtx context.Context) error {
		// Get the member to demote
		member, err := s.memberRepo.GetMemberByGroupAndUser(
			tCtx,
			params.ActivityGroupID,
			params.UserID,
		)
		if err != nil {
			return fmt.Errorf("get member: %w", err)
		}

		// Demote to member (domain validates permissions)
		err = member.DemoteToMember(params.RequesterID, requesterRole)
		if err != nil {
			return fmt.Errorf("demote member: %w", err)
		}

		// Persist changes
		err = s.memberRepo.UpdateMember(tCtx, member)
		if err != nil {
			return fmt.Errorf("persist member demotion: %w", err)
		}

		// Publish domain events
		err = s.eventWriter.InsertEvents(tCtx, member.Events()...)

		if err != nil {
			return fmt.Errorf("insert domain events: %w", err)
		}

		member.ClearEvents()

		return nil
	})
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		log.Error(ctx, "failed to demote member", "error", err)
		return mapToAppErr(err)
	}

	span.SetStatus(codes.Ok, "member demoted")
	log.Debug(ctx, "member demoted to member role")

	return nil
}

// ApproveMember approves a pending join request
func (s *MemberService) ApproveMember(
	ctx context.Context,
	params ApproveMemberParams,
) error {
	ctx, span := s.tracer.Start(
		ctx,
		"activity.service.ApproveMember",
	)
	defer span.End()

	log := s.logger.WithValues(
		"method", "ApproveMember",
		"activity_group_id", params.ActivityGroupID,
		"requester_id", params.RequesterID,
		"user_id", params.UserID,
	)

	span.SetAttributes(
		attribute.String("activity_group_id", params.ActivityGroupID.String()),
		attribute.String("requester_id", params.RequesterID.String()),
		attribute.String("user_id", params.UserID.String()),
	)

	// Parse requester role
	requesterRole, err := parseMemberRole(params.RequesterRole)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		log.Error(ctx, "invalid requester role", "error", err)
		return MapErrToAppError(err)
	}

	err = s.txManager.WithTransaction(ctx, func(tCtx context.Context) error {
		// A request made before the account was deleted stays pending, but
		// cannot be approved.
		if err := ensureAccountActive(tCtx, s.accounts, params.UserID); err != nil {
			return err
		}

		// Get the member to approve
		member, err := s.memberRepo.GetMemberByGroupAndUser(
			tCtx,
			params.ActivityGroupID,
			params.UserID,
		)
		if err != nil {
			return fmt.Errorf("get member: %w", err)
		}

		// Re-check capacity here, not just at request time - approving is the
		// moment a slot is actually consumed, and other approvals may have
		// filled the group in the meantime.
		group, err := s.groupRepo.GetActivityGroupByID(tCtx, params.ActivityGroupID)
		if err != nil {
			return fmt.Errorf("get activity group: %w", err)
		}
		if capacity := group.DefaultCapacity(); capacity != nil {
			if err := s.lockGroupCapacity(tCtx, params.ActivityGroupID); err != nil {
				return err
			}

			confirmedCount, err := s.memberRepo.CountConfirmedMembers(tCtx, params.ActivityGroupID)
			if err != nil {
				return fmt.Errorf("count confirmed members: %w", err)
			}
			if confirmedCount >= capacity.Capacity() {
				return domain.ErrActivityGroupFull
			}
		}

		// Approve the member (domain validates permissions)
		err = member.Approve(params.RequesterID, requesterRole)
		if err != nil {
			return fmt.Errorf("approve member: %w", err)
		}

		// Persist changes
		err = s.memberRepo.UpdateMember(tCtx, member)
		if err != nil {
			return fmt.Errorf("persist member approval: %w", err)
		}

		// Publish domain events
		err = s.eventWriter.InsertEvents(tCtx, member.Events()...)

		if err != nil {
			return fmt.Errorf("insert domain events: %w", err)
		}

		member.ClearEvents()

		return nil
	})
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		log.Error(ctx, "failed to approve member", "error", err)
		return mapToAppErr(err)
	}

	span.SetStatus(codes.Ok, "member approved")
	log.Debug(ctx, "member approved")

	return nil
}

// RejectMember rejects a pending join request
func (s *MemberService) RejectMember(
	ctx context.Context,
	params RejectMemberParams,
) error {
	ctx, span := s.tracer.Start(
		ctx,
		"activity.service.RejectMember",
	)
	defer span.End()

	log := s.logger.WithValues(
		"method", "RejectMember",
		"activity_group_id", params.ActivityGroupID,
		"requester_id", params.RequesterID,
		"user_id", params.UserID,
	)

	span.SetAttributes(
		attribute.String("activity_group_id", params.ActivityGroupID.String()),
		attribute.String("requester_id", params.RequesterID.String()),
		attribute.String("user_id", params.UserID.String()),
	)

	// Parse requester role
	requesterRole, err := parseMemberRole(params.RequesterRole)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		log.Error(ctx, "invalid requester role", "error", err)
		return MapErrToAppError(err)
	}

	err = s.txManager.WithTransaction(ctx, func(tCtx context.Context) error {
		// Get the member to reject
		member, err := s.memberRepo.GetMemberByGroupAndUser(
			tCtx,
			params.ActivityGroupID,
			params.UserID,
		)
		if err != nil {
			return fmt.Errorf("get member: %w", err)
		}

		// Reject the member (domain validates permissions)
		err = member.Reject(params.RequesterID, requesterRole)
		if err != nil {
			return fmt.Errorf("reject member: %w", err)
		}

		// Persist changes
		err = s.memberRepo.UpdateMember(tCtx, member)
		if err != nil {
			return fmt.Errorf("persist member rejection: %w", err)
		}

		// Publish domain events
		err = s.eventWriter.InsertEvents(tCtx, member.Events()...)

		if err != nil {
			return fmt.Errorf("insert domain events: %w", err)
		}

		member.ClearEvents()

		return nil
	})
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		log.Error(ctx, "failed to reject member", "error", err)
		return mapToAppErr(err)
	}

	span.SetStatus(codes.Ok, "member rejected")
	log.Debug(ctx, "member rejected")

	return nil
}

// LeaveMember allows a member to leave an activity group
func (s *MemberService) LeaveMember(
	ctx context.Context,
	activityGroupID uuid.UUID,
	userID uuid.UUID,
) error {
	ctx, span := s.tracer.Start(
		ctx,
		"activity.service.LeaveMember",
	)
	defer span.End()

	log := s.logger.WithValues(
		"method", "LeaveMember",
		"activity_group_id", activityGroupID,
		"user_id", userID,
	)

	span.SetAttributes(
		attribute.String("activity_group_id", activityGroupID.String()),
		attribute.String("user_id", userID.String()),
	)

	err := s.txManager.WithTransaction(ctx, func(tCtx context.Context) error {
		// Get the member
		member, err := s.memberRepo.GetMemberByGroupAndUser(
			tCtx,
			activityGroupID,
			userID,
		)
		if err != nil {
			return fmt.Errorf("get member: %w", err)
		}

		// Leave the group
		err = member.Leave()
		if err != nil {
			return fmt.Errorf("leave group: %w", err)
		}

		// Persist changes
		err = s.memberRepo.UpdateMember(tCtx, member)
		if err != nil {
			return fmt.Errorf("persist member leave: %w", err)
		}

		// Publish domain events
		err = s.eventWriter.InsertEvents(tCtx, member.Events()...)

		if err != nil {
			return fmt.Errorf("insert domain events: %w", err)
		}

		member.ClearEvents()

		return nil
	})
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		log.Error(ctx, "failed to leave group", "error", err)
		return mapToAppErr(err)
	}

	span.SetStatus(codes.Ok, "member left")
	log.Debug(ctx, "member left group")

	return nil
}

// GetMember retrieves a member by activity group and user ID. Your own row is
// always yours to see; someone else's only if you may see the group, and a
// row that isn't confirmed (a join request, a rejection, a removal) only by
// the group's managers - to anyone else it is not found.
func (s *MemberService) GetMember(
	ctx context.Context,
	activityGroupID uuid.UUID,
	userID uuid.UUID,
	requesterID uuid.UUID,
) (*domain.Member, error) {
	ctx, span := s.tracer.Start(
		ctx,
		"activity.service.GetMember",
	)
	defer span.End()

	log := s.logger.WithValues(
		"method", "GetMember",
		"activity_group_id", activityGroupID,
		"user_id", userID,
	)

	span.SetAttributes(
		attribute.String("activity_group_id", activityGroupID.String()),
		attribute.String("user_id", userID.String()),
	)

	member, err := s.memberRepo.GetMemberByGroupAndUser(ctx, activityGroupID, userID)
	if err == nil && requesterID != userID {
		err = s.requireCanSeeMember(ctx, member, requesterID)
	}
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		// Not a member (or not one you may see) is the common, expected
		// outcome of viewing a group you haven't joined - not a real error.
		if !errors.Is(err, domain.ErrMemberNotFound) {
			log.Error(ctx, "failed to get member", "error", err)
		}
		return nil, mapToAppErr(err)
	}

	span.SetStatus(codes.Ok, "member found")
	log.Debug(ctx, "member found")

	return member, nil
}

// requireCanSeeMember answers domain.ErrMemberNotFound when requesterID may
// not see someone else's member row.
func (s *MemberService) requireCanSeeMember(ctx context.Context, member *domain.Member, requesterID uuid.UUID) error {
	if _, err := visibleGroup(ctx, s.groupRepo, s.memberRepo, member.ActivityGroupID(), requesterID); err != nil {
		if errors.Is(err, domain.ErrActivityGroupNotFound) {
			return domain.ErrMemberNotFound
		}
		return err
	}

	if !member.IsConfirmed() && requireCanManageGroup(ctx, s.memberRepo, member.ActivityGroupID(), requesterID) != nil {
		return domain.ErrMemberNotFound
	}

	return nil
}

// ListMembers retrieves a group's members with optional filters. A group the
// requester may not see is not found; to anyone but its managers the list
// holds confirmed members only, and asking for another status is forbidden.
func (s *MemberService) ListMembers(
	ctx context.Context,
	params ListMembersParams,
) ([]*domain.Member, string, error) {
	ctx, span := s.tracer.Start(
		ctx,
		"activity.service.ListMembers",
	)
	defer span.End()

	log := s.logger.WithValues(
		"method", "ListMembers",
	)

	if params.ActivityGroupID == nil {
		err := domainerror.ValidationError("activity_group_required", "Members are listed per activity group", nil)
		span.SetStatus(codes.Error, err.Error())
		return nil, "", err
	}
	span.SetAttributes(attribute.String("activity_group_id", params.ActivityGroupID.String()))

	if _, err := visibleGroup(ctx, s.groupRepo, s.memberRepo, *params.ActivityGroupID, params.RequesterID); err != nil {
		span.SetStatus(codes.Error, err.Error())
		log.Debug(ctx, "group not visible to requester", "error", err)
		return nil, "", mapToAppErr(err)
	}

	// Convert params to repository filter
	var status *domain.MemberStatus
	if params.Status != nil {
		s := domain.MemberStatus(*params.Status)
		status = &s
	}

	// Join requests, rejections and removals are the managers' business.
	if requireCanManageGroup(ctx, s.memberRepo, *params.ActivityGroupID, params.RequesterID) != nil {
		confirmed := domain.MemberStatusConfirmed
		if status != nil && *status != confirmed {
			err := fmt.Errorf("list %s members: %w", *status, domain.ErrInsufficientRole)
			span.SetStatus(codes.Error, err.Error())
			return nil, "", mapToAppErr(err)
		}
		status = &confirmed
	}

	var role *domain.MemberRole
	if params.Role != nil {
		r := domain.MemberRole(*params.Role)
		role = &r
	}

	filter := MemberFilter{
		ActivityGroupID: params.ActivityGroupID,
		UserID:          params.UserID,
		Status:          status,
		Role:            role,
		Limit:           params.Limit,
		PageToken:       params.PageToken,
	}

	members, nextPageToken, err := s.memberRepo.ListMembers(ctx, filter)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		log.Error(ctx, "failed to list members", "error", err)
		return nil, "", mapToAppErr(err)
	}

	span.SetStatus(codes.Ok, "members listed")
	log.Debug(ctx, "members listed", "count", len(members))

	return members, nextPageToken, nil
}
