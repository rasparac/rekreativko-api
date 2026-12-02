package application

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/rasparac/rekreativko-api/activity/internal/domain"
	"github.com/rasparac/rekreativko-api/activity/internal/metrics"
	"github.com/rasparac/rekreativko-api/shared/domainevent"
	"github.com/rasparac/rekreativko-api/shared/logger"
	"github.com/rasparac/rekreativko-api/shared/store/postgres"
	"github.com/rasparac/rekreativko-api/shared/telemetry"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// groupSessions cancels or deletes a group's sessions when the group itself
// is cancelled or deleted - implemented by SessionService.
type groupSessions interface {
	CancelGroupSessions(ctx context.Context, activityGroupID, cancelledBy uuid.UUID, reason string) (int, error)
	DeleteGroupSessions(ctx context.Context, activityGroupID, deletedBy uuid.UUID) (int, error)
}

// ActivityGroupService handles business logic for activity groups
type ActivityGroupService struct {
	logger      *logger.Logger
	txManager   *postgres.TransactionManager
	groupRepo   ActivityGroupRepository
	memberRepo  MemberRepository
	sessions    groupSessions
	eventWriter domainevent.EventWriter
	tracer      trace.Tracer
	metrics     *metrics.Metrics
}

// NewActivityGroupService creates a new activity group service
func NewActivityGroupService(
	logger *logger.Logger,
	txManager *postgres.TransactionManager,
	groupRepo ActivityGroupRepository,
	memberRepo MemberRepository,
	sessions groupSessions,
	eventWriter domainevent.EventWriter,
	metrics *metrics.Metrics,
) *ActivityGroupService {
	return &ActivityGroupService{
		logger:      logger.WithName("activity.activity_group_service"),
		txManager:   txManager,
		groupRepo:   groupRepo,
		memberRepo:  memberRepo,
		sessions:    sessions,
		eventWriter: eventWriter,
		tracer:      telemetry.Tracer(telemetry.TracerActivityService),
		metrics:     metrics,
	}
}

// CreateActivityGroup creates a new activity group
func (s *ActivityGroupService) CreateActivityGroup(
	ctx context.Context,
	params CreateActivityGroupParams,
) (*domain.ActivityGroup, error) {
	ctx, span := s.tracer.Start(
		ctx,
		"activity.service.CreateActivityGroup",
	)
	defer span.End()

	log := s.logger.WithValues(
		"method", "CreateActivityGroup",
		"creator_id", params.CreatorID,
	)

	span.SetAttributes(
		attribute.String("creator_id", params.CreatorID.String()),
		attribute.String("activity_type", params.ActivityType),
	)

	// Parse and validate parameters
	title, err := domain.NewTitle(params.Title)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		log.Error(ctx, "invalid title", "error", err)
		return nil, MapErrToAppError(err)
	}

	location, err := domain.NewActivityGroupLocation(params.LocationCity, params.LocationCountry)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		log.Error(ctx, "invalid location", "error", err)
		return nil, MapErrToAppError(err)
	}

	activityType := domain.ActivityType(params.ActivityType)
	if !activityType.IsValid() {
		err := fmt.Errorf("%w: %s", domain.ErrInvalidActivityType, params.ActivityType)
		span.SetStatus(codes.Error, err.Error())
		log.Error(ctx, "invalid activity type", "error", err)
		return nil, MapErrToAppError(err)
	}

	difficultyLevel := domain.DifficultyLevel(params.DifficultyLevel)
	if !difficultyLevel.IsValid() {
		err := fmt.Errorf("%w: %s", domain.ErrInvalidDifficultyLevel, params.DifficultyLevel)
		span.SetStatus(codes.Error, err.Error())
		log.Error(ctx, "invalid difficulty level", "error", err)
		return nil, MapErrToAppError(err)
	}

	visibility := domain.ActivityGroupVisibility(params.Visibility)
	if !visibility.IsValid() {
		err := fmt.Errorf("%w: %s", domain.ErrActivityGroupInvalidVisibility, params.Visibility)
		span.SetStatus(codes.Error, err.Error())
		log.Error(ctx, "invalid visibility", "error", err)
		return nil, MapErrToAppError(err)
	}

	// Build capacity if provided
	var capacity *domain.Capacity
	if params.DefaultCapacity != nil {
		cap, err := domain.NewCapacity(*params.DefaultCapacity)
		if err != nil {
			span.SetStatus(codes.Error, err.Error())
			log.Error(ctx, "invalid capacity", "error", err)
			return nil, MapErrToAppError(err)
		}
		capacity = &cap
	}

	var group *domain.ActivityGroup
	err = s.txManager.WithTransaction(ctx, func(tCtx context.Context) error {
		// Create the domain object
		group, err = domain.NewActivityGroup(
			params.CreatorID,
			title,
			params.Description,
			activityType,
			location,
			difficultyLevel,
			visibility,
			params.Timezone,
			capacity,
		)
		if err != nil {
			return fmt.Errorf("create activity group domain object: %w", err)
		}

		// Persist to database
		err = s.groupRepo.CreateActivityGroup(tCtx, group)
		if err != nil {
			return fmt.Errorf("persist activity group: %w", err)
		}

		// Add the creator as a confirmed member so they can immediately
		// manage the group (invite others, etc.) without a separate join step
		creatorMember := domain.NewCreatorMember(group.ID(), params.CreatorID)
		if err := s.memberRepo.CreateMember(tCtx, creatorMember); err != nil {
			return fmt.Errorf("persist creator membership: %w", err)
		}

		// Publish domain events
		err = s.eventWriter.InsertEvents(tCtx, group.Events()...)

		if err != nil {
			return fmt.Errorf("insert domain events: %w", err)
		}

		group.ClearEvents()

		return nil
	})
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		log.Error(ctx, "failed to create activity group", "error", err)
		return nil, mapToAppErr(err)
	}

	span.SetStatus(codes.Ok, "activity group created")
	log.Debug(ctx, "activity group created", "group_id", group.ID())

	return group, nil
}

// GetActivityGroup retrieves an activity group by ID
func (s *ActivityGroupService) GetActivityGroup(
	ctx context.Context,
	groupID uuid.UUID,
	requesterID uuid.UUID,
) (*domain.ActivityGroup, error) {
	ctx, span := s.tracer.Start(
		ctx,
		"activity.service.GetActivityGroup",
	)
	defer span.End()

	log := s.logger.WithValues(
		"method", "GetActivityGroup",
		"group_id", groupID,
	)

	span.SetAttributes(attribute.String("group_id", groupID.String()))

	group, err := visibleGroup(ctx, s.groupRepo, s.memberRepo, groupID, requesterID)
	if errors.Is(err, domain.ErrActivityGroupNotFound) {
		span.SetStatus(codes.Error, "not visible to requester")
		log.Debug(ctx, "private group not visible to requester", "requester_id", requesterID)
		return nil, MapErrToAppError(err)
	}
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		log.Error(ctx, "failed to get activity group", "error", err)
		return nil, mapToAppErr(err)
	}

	span.SetStatus(codes.Ok, "activity group found")
	log.Debug(ctx, "activity group found")

	return group, nil
}

// UpdateActivityGroup updates an existing activity group
func (s *ActivityGroupService) UpdateActivityGroup(
	ctx context.Context,
	groupID uuid.UUID,
	params UpdateActivityGroupParams,
) error {
	ctx, span := s.tracer.Start(
		ctx,
		"activity.service.UpdateActivityGroup",
	)
	defer span.End()

	log := s.logger.WithValues(
		"method", "UpdateActivityGroup",
		"group_id", groupID,
		"requester_id", params.RequesterID,
	)

	span.SetAttributes(
		attribute.String("group_id", groupID.String()),
		attribute.String("requester_id", params.RequesterID.String()),
	)

	// Parse and validate parameters
	title, err := domain.NewTitle(params.Title)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		log.Error(ctx, "invalid title", "error", err)
		return MapErrToAppError(err)
	}

	location, err := domain.NewActivityGroupLocation(params.LocationCity, params.LocationCountry)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		log.Error(ctx, "invalid location", "error", err)
		return MapErrToAppError(err)
	}

	activityType := domain.ActivityType(params.ActivityType)
	if !activityType.IsValid() {
		err := fmt.Errorf("%w: %s", domain.ErrInvalidActivityType, params.ActivityType)
		span.SetStatus(codes.Error, err.Error())
		log.Error(ctx, "invalid activity type", "error", err)
		return MapErrToAppError(err)
	}

	difficultyLevel := domain.DifficultyLevel(params.DifficultyLevel)
	if !difficultyLevel.IsValid() {
		err := fmt.Errorf("%w: %s", domain.ErrInvalidDifficultyLevel, params.DifficultyLevel)
		span.SetStatus(codes.Error, err.Error())
		log.Error(ctx, "invalid difficulty level", "error", err)
		return MapErrToAppError(err)
	}

	err = s.txManager.WithTransaction(ctx, func(tCtx context.Context) error {
		// Fetch existing group
		group, err := s.groupRepo.GetActivityGroupByID(tCtx, groupID)
		if err != nil {
			return fmt.Errorf("get activity group: %w", err)
		}

		// Update the domain object
		err = group.Update(
			params.RequesterID,
			title,
			params.Description,
			activityType,
			location,
			difficultyLevel,
			params.Timezone,
		)
		if err != nil {
			return fmt.Errorf("update activity group: %w", err)
		}

		// Persist changes
		err = s.groupRepo.UpdateActivityGroup(tCtx, group)
		if err != nil {
			return fmt.Errorf("persist activity group updates: %w", err)
		}

		// Publish domain events
		err = s.eventWriter.InsertEvents(tCtx, group.Events()...)

		if err != nil {
			return fmt.Errorf("insert domain events: %w", err)
		}

		group.ClearEvents()

		return nil
	})
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		log.Error(ctx, "failed to update activity group", "error", err)
		return mapToAppErr(err)
	}

	span.SetStatus(codes.Ok, "activity group updated")
	log.Debug(ctx, "activity group updated")

	return nil
}

// UpdateActivityGroupCapacity changes a group's member limit. It takes the group's capacity lock before it counts the
// confirmed members, so a join approved at the same moment is either counted here or refused by the new limit, never
// both missed.
func (s *ActivityGroupService) UpdateActivityGroupCapacity(
	ctx context.Context,
	groupID uuid.UUID,
	requesterID uuid.UUID,
	capacity int,
) error {
	ctx, span := s.tracer.Start(
		ctx,
		"activity.service.UpdateActivityGroupCapacity",
	)
	defer span.End()

	log := s.logger.WithValues(
		"method", "UpdateActivityGroupCapacity",
		"group_id", groupID,
		"requester_id", requesterID,
	)

	span.SetAttributes(
		attribute.String("group_id", groupID.String()),
		attribute.String("requester_id", requesterID.String()),
		attribute.Int("capacity", capacity),
	)

	newCapacity, err := domain.NewCapacity(capacity)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		log.Error(ctx, "invalid capacity", "error", err)
		return MapErrToAppError(err)
	}

	err = s.txManager.WithTransaction(ctx, func(tCtx context.Context) error {
		// Lock first: only a read made after the lock sees every approval committed before it.
		if err := lockGroupCapacity(tCtx, s.txManager, groupID); err != nil {
			return err
		}

		group, err := s.groupRepo.GetActivityGroupByID(tCtx, groupID)
		if err != nil {
			return fmt.Errorf("get activity group: %w", err)
		}

		confirmedCount, err := s.memberRepo.CountConfirmedMembers(tCtx, groupID)
		if err != nil {
			return fmt.Errorf("count confirmed members: %w", err)
		}

		if err := group.SetCapacity(requesterID, newCapacity, confirmedCount); err != nil {
			return fmt.Errorf("set activity group capacity: %w", err)
		}

		if err := s.groupRepo.UpdateActivityGroup(tCtx, group); err != nil {
			return fmt.Errorf("persist activity group capacity: %w", err)
		}

		if err := s.eventWriter.InsertEvents(tCtx, group.Events()...); err != nil {
			return fmt.Errorf("insert domain events: %w", err)
		}

		group.ClearEvents()

		return nil
	})
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		log.Error(ctx, "failed to update activity group capacity", "error", err)
		return mapToAppErr(err)
	}

	span.SetStatus(codes.Ok, "activity group capacity updated")
	log.Debug(ctx, "activity group capacity updated")

	return nil
}

// ActivateActivityGroup activates a draft activity group
func (s *ActivityGroupService) ActivateActivityGroup(
	ctx context.Context,
	groupID uuid.UUID,
	requesterID uuid.UUID,
) error {
	ctx, span := s.tracer.Start(
		ctx,
		"activity.service.ActivateActivityGroup",
	)
	defer span.End()

	log := s.logger.WithValues(
		"method", "ActivateActivityGroup",
		"group_id", groupID,
		"requester_id", requesterID,
	)

	span.SetAttributes(
		attribute.String("group_id", groupID.String()),
		attribute.String("requester_id", requesterID.String()),
	)

	err := s.txManager.WithTransaction(ctx, func(tCtx context.Context) error {
		group, err := s.groupRepo.GetActivityGroupByID(tCtx, groupID)
		if err != nil {
			return fmt.Errorf("get activity group: %w", err)
		}

		err = group.Activate(requesterID)
		if err != nil {
			return fmt.Errorf("activate activity group: %w", err)
		}

		err = s.groupRepo.UpdateActivityGroup(tCtx, group)
		if err != nil {
			return fmt.Errorf("persist activation: %w", err)
		}

		err = s.eventWriter.InsertEvents(tCtx, group.Events()...)

		if err != nil {
			return fmt.Errorf("insert domain events: %w", err)
		}

		group.ClearEvents()

		return nil
	})
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		log.Error(ctx, "failed to activate activity group", "error", err)
		return mapToAppErr(err)
	}

	span.SetStatus(codes.Ok, "activity group activated")
	log.Debug(ctx, "activity group activated")

	return nil
}

// CancelActivityGroup cancels an activity group (soft delete)
func (s *ActivityGroupService) CancelActivityGroup(
	ctx context.Context,
	groupID uuid.UUID,
	requesterID uuid.UUID,
	reason string,
) error {
	ctx, span := s.tracer.Start(
		ctx,
		"activity.service.CancelActivityGroup",
	)
	defer span.End()

	log := s.logger.WithValues(
		"method", "CancelActivityGroup",
		"group_id", groupID,
		"requester_id", requesterID,
	)

	span.SetAttributes(
		attribute.String("group_id", groupID.String()),
		attribute.String("requester_id", requesterID.String()),
	)

	err := s.txManager.WithTransaction(ctx, func(tCtx context.Context) error {
		group, err := s.groupRepo.GetActivityGroupByID(tCtx, groupID)
		if err != nil {
			return fmt.Errorf("get activity group: %w", err)
		}

		err = group.Cancel(requesterID, reason)
		if err != nil {
			return fmt.Errorf("cancel activity group: %w", err)
		}

		err = s.groupRepo.CancelActivityGroup(tCtx, group)
		if err != nil {
			return fmt.Errorf("persist cancellation: %w", err)
		}

		// Same transaction: a cancelled group never has live sessions left.
		cancelledSessions, err := s.sessions.CancelGroupSessions(tCtx, groupID, requesterID, reason)
		if err != nil {
			return fmt.Errorf("cancel group sessions: %w", err)
		}
		log.Debug(tCtx, "cancelled group sessions", "count", cancelledSessions)

		err = s.eventWriter.InsertEvents(tCtx, group.Events()...)

		if err != nil {
			return fmt.Errorf("insert domain events: %w", err)
		}

		group.ClearEvents()

		return nil
	})
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		log.Error(ctx, "failed to cancel activity group", "error", err)
		return mapToAppErr(err)
	}

	span.SetStatus(codes.Ok, "activity group cancelled")
	log.Debug(ctx, "activity group cancelled")

	return nil
}

// DeleteActivityGroup soft-deletes an activity group
func (s *ActivityGroupService) DeleteActivityGroup(
	ctx context.Context,
	groupID uuid.UUID,
	requesterID uuid.UUID,
) error {
	ctx, span := s.tracer.Start(
		ctx,
		"activity.service.DeleteActivityGroup",
	)
	defer span.End()

	log := s.logger.WithValues(
		"method", "DeleteActivityGroup",
		"group_id", groupID,
		"requester_id", requesterID,
	)

	span.SetAttributes(
		attribute.String("group_id", groupID.String()),
		attribute.String("requester_id", requesterID.String()),
	)

	err := s.txManager.WithTransaction(ctx, func(tCtx context.Context) error {
		group, err := s.groupRepo.GetActivityGroupByID(tCtx, groupID)
		if err != nil {
			return fmt.Errorf("get activity group: %w", err)
		}

		err = group.Delete(requesterID)
		if err != nil {
			return fmt.Errorf("delete activity group: %w", err)
		}

		err = s.groupRepo.DeleteActivityGroup(tCtx, group)
		if err != nil {
			return fmt.Errorf("persist deletion: %w", err)
		}

		// Same transaction: live sessions are cancelled (attendees notified),
		// then every session of the group is deleted with it.
		deletedSessions, err := s.sessions.DeleteGroupSessions(tCtx, groupID, requesterID)
		if err != nil {
			return fmt.Errorf("delete group sessions: %w", err)
		}
		log.Debug(tCtx, "deleted group sessions", "count", deletedSessions)

		err = s.eventWriter.InsertEvents(tCtx, group.Events()...)

		if err != nil {
			return fmt.Errorf("insert domain events: %w", err)
		}

		group.ClearEvents()

		return nil
	})
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		log.Error(ctx, "failed to delete activity group", "error", err)
		return mapToAppErr(err)
	}

	span.SetStatus(codes.Ok, "activity group deleted")
	log.Debug(ctx, "activity group deleted")

	return nil
}

// ListActivityGroups retrieves activity groups with optional filters
func (s *ActivityGroupService) ListActivityGroups(
	ctx context.Context,
	params ListActivityGroupsParams,
) ([]*domain.ActivityGroup, string, error) {
	ctx, span := s.tracer.Start(
		ctx,
		"activity.service.ListActivityGroups",
	)
	defer span.End()

	log := s.logger.WithValues(
		"method", "ListActivityGroups",
	)

	if params.CreatorID != nil {
		span.SetAttributes(attribute.String("creator_id", params.CreatorID.String()))
	}

	// Convert params to repository filter
	var status domain.ActivityGroupStatus
	if params.Status != nil {
		status = domain.ActivityGroupStatus(*params.Status)
	}

	filter := ActivityGroupFilter{
		CreatorID:   uuid.Nil,
		Status:      status,
		Title:       "",
		RequesterID: params.RequesterID,
		Limit:       params.Limit,
		PageToken:   params.PageToken,
	}

	if params.CreatorID != nil {
		filter.CreatorID = *params.CreatorID
	}

	// Browsing someone else's profile (?member_id=<not you> or
	// ?creator_id=<not you>) is a harder cap than RequesterID's general
	// scoping below: only their public groups show up here, even if you'd
	// otherwise be able to see one of their private groups by being a
	// confirmed member of it yourself. That broader access still works via
	// direct fetch or browsing your own membership list - this only keeps
	// the profile screen from being a shortcut to a private group you'd
	// otherwise have to go find yourself. Mirrors the same cap ListSessions
	// applies for AttendeeID/CreatedByID.
	viewingSomeoneElsesMemberships := params.MemberID != nil && *params.MemberID != params.RequesterID
	viewingSomeoneElsesCreations := params.CreatorID != nil && *params.CreatorID != params.RequesterID

	if params.MemberID != nil {
		filter.MemberID = *params.MemberID

		// Non-"confirmed" statuses (pending, rejected, left, removed) are
		// only honored for your own account - a pending join request is
		// private, never surfaced on someone else's profile view, even
		// though pending rows can only ever exist on a public group anyway
		// (self-serve join requests require the group be public+active).
		if len(params.MemberStatus) > 0 && !viewingSomeoneElsesMemberships {
			filter.MemberStatuses = make([]domain.MemberStatus, len(params.MemberStatus))
			for i, st := range params.MemberStatus {
				filter.MemberStatuses[i] = domain.MemberStatus(st)
			}
		} else {
			filter.MemberStatuses = []domain.MemberStatus{domain.MemberStatusConfirmed}
		}
	}

	if params.Title != nil {
		filter.Title = *params.Title
	}

	if params.ActivityType != nil {
		filter.ActivityType = domain.ActivityType(*params.ActivityType)
	}

	if params.DifficultyLevel != nil {
		filter.DifficultyLevel = domain.DifficultyLevel(*params.DifficultyLevel)
	}

	if viewingSomeoneElsesMemberships || viewingSomeoneElsesCreations {
		filter.Visibility = domain.ActivityGroupVisibilityPublic
	}

	groups, nextPageToken, err := s.groupRepo.ListActivityGroups(ctx, filter)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		log.Error(ctx, "failed to list activity groups", "error", err)
		return nil, "", mapToAppErr(err)
	}

	span.SetStatus(codes.Ok, "activity groups listed")
	log.Debug(ctx, "activity groups listed", "count", len(groups))

	return groups, nextPageToken, nil
}

// DiscoverActivityGroups retrieves public activity groups for discovery
func (s *ActivityGroupService) DiscoverActivityGroups(
	ctx context.Context,
	params DiscoverActivityGroupsParams,
) ([]*domain.ActivityGroup, string, error) {
	ctx, span := s.tracer.Start(
		ctx,
		"activity.service.DiscoverActivityGroups",
	)
	defer span.End()

	log := s.logger.WithValues(
		"method", "DiscoverActivityGroups",
	)

	// Convert params to repository filter
	filter := DiscoveryFilter{
		RequesterID: params.RequesterID,
		Limit:       params.Limit,
		PageToken:   params.PageToken,
	}

	if params.City != nil {
		filter.City = *params.City
		span.SetAttributes(attribute.String("city", *params.City))
	}

	if params.Country != nil {
		filter.Country = *params.Country
		span.SetAttributes(attribute.String("country", *params.Country))
	}

	for _, interest := range params.Interests {
		if interest.ActivityType != "" && !domain.ActivityType(interest.ActivityType).IsValid() {
			err := fmt.Errorf("%w: %s", domain.ErrInvalidActivityType, interest.ActivityType)
			span.SetStatus(codes.Error, err.Error())
			log.Error(ctx, "invalid activity type", "error", err)
			return nil, "", MapErrToAppError(err)
		}
		if interest.DifficultyLevel != "" && !domain.DifficultyLevel(interest.DifficultyLevel).IsValid() {
			err := fmt.Errorf("%w: %s", domain.ErrInvalidDifficultyLevel, interest.DifficultyLevel)
			span.SetStatus(codes.Error, err.Error())
			log.Error(ctx, "invalid difficulty level", "error", err)
			return nil, "", MapErrToAppError(err)
		}
		filter.Interests = append(filter.Interests, postgres.InterestPair{
			ActivityType:    interest.ActivityType,
			DifficultyLevel: interest.DifficultyLevel,
		})
	}
	span.SetAttributes(attribute.Int("interests_count", len(params.Interests)))

	groups, nextPageToken, err := s.groupRepo.DiscoverGroups(ctx, filter)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		log.Error(ctx, "failed to discover activity groups", "error", err)
		return nil, "", mapToAppErr(err)
	}

	span.SetStatus(codes.Ok, "activity groups discovered")
	log.Debug(ctx, "activity groups discovered", "count", len(groups))

	return groups, nextPageToken, nil
}
