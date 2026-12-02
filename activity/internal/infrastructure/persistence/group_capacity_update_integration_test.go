//go:build integration

package persistence_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/rasparac/rekreativko-api/activity/internal/application"
	"github.com/rasparac/rekreativko-api/activity/internal/domain"
	"github.com/rasparac/rekreativko-api/activity/internal/infrastructure/persistence"
	"github.com/rasparac/rekreativko-api/shared/domainerror"
	"github.com/rasparac/rekreativko-api/shared/domainevent"
	testutil "github.com/rasparac/rekreativko-api/shared/testing"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Saving a group counts the confirmed members under the same lock the joins use, so the limit can never be set below
// the people already in, a raised limit is enforced by the very next join, and a limit left out removes it.
func TestActivityGroupService_UpdateActivityGroup_Capacity(t *testing.T) {
	db := setupCapacityRaceTestDB(t)
	txManager := db.CreateTransactionManager()
	logger := testutil.CreateLogger()

	groupRepo := persistence.NewActivityGroupRepository(txManager, logger)
	memberRepo := persistence.NewMemberRepository(txManager, logger)
	eventWriter := domainevent.MustNewEventWriter(txManager, logger, "activity")
	memberSvc := application.NewMemberService(logger, txManager, memberRepo, groupRepo, persistence.NewAccountStateManager(txManager), eventWriter, testMetrics())
	// the sessions it cancels with a group are not part of saving a group
	groupSvc := application.NewActivityGroupService(logger, txManager, groupRepo, memberRepo, nil, eventWriter, testMetrics())

	ctx := context.Background()
	title, err := domain.NewTitle("Capacity Change Test Group")
	require.NoError(t, err)
	location, err := domain.NewActivityGroupLocation("Belgrade", "RS")
	require.NoError(t, err)
	two, err := domain.NewCapacity(2)
	require.NoError(t, err)
	group, err := domain.NewActivityGroup(uuid.New(), title, "", domain.ActivityTypeRunning, location,
		domain.DifficultyLevelBeginner, domain.ActivityGroupVisibilityPublic, "UTC", &two)
	require.NoError(t, err)
	require.NoError(t, group.Activate(group.CreatorID()))
	require.NoError(t, groupRepo.CreateActivityGroup(ctx, group))
	creator := group.CreatorID()

	join := func(userID uuid.UUID) error {
		if _, err := memberSvc.RequestToJoinGroup(ctx, application.RequestToJoinGroupParams{ActivityGroupID: group.ID(), UserID: userID}); err != nil {
			return err
		}
		return memberSvc.ApproveMember(ctx, application.ApproveMemberParams{
			ActivityGroupID: group.ID(), RequesterID: creator, RequesterRole: "creator", UserID: userID,
		})
	}
	// save is the whole update, as the app's form sends it: every field every time
	save := func(requester uuid.UUID, groupTitle string, capacity *int) error {
		return groupSvc.UpdateActivityGroup(ctx, group.ID(), application.UpdateActivityGroupParams{
			RequesterID: requester, Title: groupTitle, Description: "", ActivityType: "running", DifficultyLevel: "beginner",
			LocationCity: "Belgrade", LocationCountry: "RS", Timezone: "UTC", DefaultCapacity: capacity,
		})
	}
	stored := func() *domain.ActivityGroup {
		t.Helper()
		g, err := groupRepo.GetActivityGroupByID(ctx, group.ID())
		require.NoError(t, err)
		return g
	}
	storedLimit := func() int {
		t.Helper()
		g := stored()
		require.NotNil(t, g.DefaultCapacity(), "the group has a limit")
		return g.DefaultCapacity().Capacity()
	}
	code := func(err error) string { return domainerror.GetAppError(err).Code }

	require.NoError(t, join(uuid.New()))
	require.NoError(t, join(uuid.New()))
	assert.Equal(t, "activity_group_full", code(join(uuid.New())), "the group is full at 2")

	t.Run("below the confirmed members is refused, and nothing in the save is applied, the title included", func(t *testing.T) {
		err := save(creator, "A New Title", intPtr(1))

		require.Error(t, err)
		assert.Equal(t, "capacity_below_members", code(err))
		assert.Equal(t, 2, storedLimit())
		assert.Equal(t, "Capacity Change Test Group", stored().Title().Value(), "all or nothing")
	})

	t.Run("only the creator", func(t *testing.T) {
		err := save(uuid.New(), "Not Yours", intPtr(50))

		require.Error(t, err)
		assert.Equal(t, "unauthorized", code(err))
		assert.Equal(t, 2, storedLimit())
	})

	t.Run("an invalid number", func(t *testing.T) {
		for _, n := range []int{0, -3, 1001} {
			err := save(creator, "Whatever", intPtr(n))
			require.Error(t, err, "%d", n)
			assert.Equal(t, "invalid_capacity", code(err), "%d", n)
		}
		assert.Equal(t, 2, storedLimit())
	})

	t.Run("exactly the member count is allowed, and the rest of the save applies with it", func(t *testing.T) {
		require.NoError(t, save(creator, "Renamed Group", intPtr(2)))

		assert.Equal(t, 2, storedLimit())
		assert.Equal(t, "Renamed Group", stored().Title().Value())
	})

	t.Run("a raised limit is enforced by the next join", func(t *testing.T) {
		require.NoError(t, save(creator, "Renamed Group", intPtr(3)))
		assert.Equal(t, 3, storedLimit())

		require.NoError(t, join(uuid.New()), "the third member fits now")
		assert.Equal(t, "activity_group_full", code(join(uuid.New())), "and the fourth does not")
	})

	t.Run("then it cannot drop below the three who are in", func(t *testing.T) {
		assert.Equal(t, "capacity_below_members", code(save(creator, "Renamed Group", intPtr(2))))
		assert.Equal(t, 3, storedLimit())
	})

	t.Run("a save without a limit removes it, and then anyone can join", func(t *testing.T) {
		require.NoError(t, save(creator, "Renamed Group", nil))

		assert.Nil(t, stored().DefaultCapacity(), "the update replaces the group: a client that leaves it out clears it")
		require.NoError(t, join(uuid.New()))
		require.NoError(t, join(uuid.New()))
	})
}

// The mobile app once reported that activating a group wiped its capacity. Activation reads the group, activates it and
// writes the whole row back, so it only keeps the limit if the read loads it: pin that down.
func TestActivityGroupService_Activate_KeepsTheCapacity(t *testing.T) {
	db := setupCapacityRaceTestDB(t)
	txManager := db.CreateTransactionManager()
	logger := testutil.CreateLogger()

	groupRepo := persistence.NewActivityGroupRepository(txManager, logger)
	memberRepo := persistence.NewMemberRepository(txManager, logger)
	eventWriter := domainevent.MustNewEventWriter(txManager, logger, "activity")
	groupSvc := application.NewActivityGroupService(logger, txManager, groupRepo, memberRepo, nil, eventWriter, testMetrics())

	ctx := context.Background()
	created, err := groupSvc.CreateActivityGroup(ctx, application.CreateActivityGroupParams{
		CreatorID: uuid.New(), Title: "Draft With A Limit", ActivityType: "running", DifficultyLevel: "beginner",
		Visibility: "public", LocationCity: "Belgrade", LocationCountry: "RS", Timezone: "UTC", DefaultCapacity: intPtr(12),
	})
	require.NoError(t, err)
	require.Equal(t, domain.ActivityGroupStatusDraft, created.Status(), "a new group is a draft until activated")

	require.NoError(t, groupSvc.ActivateActivityGroup(ctx, created.ID(), created.CreatorID()))

	stored, err := groupRepo.GetActivityGroupByID(ctx, created.ID())
	require.NoError(t, err)
	assert.Equal(t, domain.ActivityGroupStatusActive, stored.Status())
	require.NotNil(t, stored.DefaultCapacity(), "activation must not wipe the member limit")
	assert.Equal(t, 12, stored.DefaultCapacity().Capacity())
}
