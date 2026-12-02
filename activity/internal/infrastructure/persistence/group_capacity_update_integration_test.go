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

// Changing a group's member limit counts the confirmed members under the same lock the joins use, so the limit
// can never be set below the people already in, and a raised limit is enforced by the very next join.
func TestActivityGroupService_UpdateActivityGroupCapacity(t *testing.T) {
	db := setupCapacityRaceTestDB(t)
	txManager := db.CreateTransactionManager()
	logger := testutil.CreateLogger()

	groupRepo := persistence.NewActivityGroupRepository(txManager, logger)
	memberRepo := persistence.NewMemberRepository(txManager, logger)
	eventWriter := domainevent.MustNewEventWriter(txManager, logger, "activity")
	memberSvc := application.NewMemberService(logger, txManager, memberRepo, groupRepo, persistence.NewAccountStateManager(txManager), eventWriter, testMetrics())
	// the sessions it cancels with a group are not part of changing its capacity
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
	change := func(requester uuid.UUID, capacity int) error {
		return groupSvc.UpdateActivityGroupCapacity(ctx, group.ID(), requester, capacity)
	}
	stored := func() int {
		t.Helper()
		g, err := groupRepo.GetActivityGroupByID(ctx, group.ID())
		require.NoError(t, err)
		require.NotNil(t, g.DefaultCapacity())
		return g.DefaultCapacity().Capacity()
	}
	code := func(err error) string { return domainerror.GetAppError(err).Code }

	require.NoError(t, join(uuid.New()))
	require.NoError(t, join(uuid.New()))
	assert.Equal(t, "activity_group_full", code(join(uuid.New())), "the group is full at 2")

	t.Run("below the confirmed members is refused and changes nothing", func(t *testing.T) {
		err := change(creator, 1)

		require.Error(t, err)
		assert.Equal(t, "capacity_below_members", code(err))
		assert.Equal(t, 2, stored())
	})

	t.Run("only the creator", func(t *testing.T) {
		err := change(uuid.New(), 50)

		require.Error(t, err)
		assert.Equal(t, "unauthorized", code(err))
		assert.Equal(t, 2, stored())
	})

	t.Run("an invalid number", func(t *testing.T) {
		for _, n := range []int{0, -3, 1001} {
			err := change(creator, n)
			require.Error(t, err, "%d", n)
			assert.Equal(t, "invalid_capacity", code(err), "%d", n)
		}
		assert.Equal(t, 2, stored())
	})

	t.Run("exactly the member count is allowed", func(t *testing.T) {
		require.NoError(t, change(creator, 2))
		assert.Equal(t, 2, stored())
	})

	t.Run("a raised limit is enforced by the next join", func(t *testing.T) {
		require.NoError(t, change(creator, 3))
		assert.Equal(t, 3, stored())

		require.NoError(t, join(uuid.New()), "the third member fits now")
		assert.Equal(t, "activity_group_full", code(join(uuid.New())), "and the fourth does not")
	})

	t.Run("then it cannot drop below the three who are in", func(t *testing.T) {
		assert.Equal(t, "capacity_below_members", code(change(creator, 2)))
		assert.Equal(t, 3, stored())
	})
}
