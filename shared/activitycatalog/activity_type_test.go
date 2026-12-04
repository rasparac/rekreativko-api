package activitycatalog

import (
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestActivityType_Volleyball_IsValid(t *testing.T) {
	assert.True(t, ActivityTypeVolleyball.IsValid())
}

func TestActivityType_IsTeamSport(t *testing.T) {
	for _, teamSport := range []ActivityType{ActivityTypeBasketball, ActivityTypeFootball, ActivityTypeVolleyball} {
		assert.Truef(t, teamSport.IsTeamSport(), "%s should be a team sport", teamSport)
	}

	for _, other := range []ActivityType{ActivityTypeRunning, ActivityTypeTennis, ActivityTypeGym, ActivityTypeOther, "unknown"} {
		assert.Falsef(t, other.IsTeamSport(), "%s should not be a team sport", other)
	}
}

func TestActivityType_Climbing(t *testing.T) {
	assert.True(t, ActivityTypeClimbing.IsValid())
	assert.Equal(t, "climbing", ActivityTypeClimbing.String())
	assert.False(t, ActivityTypeClimbing.IsTeamSport(), "climbing is not a team-vs-team sport: no teams")
}

// The types still commented out in the catalog are not offered.
func TestActivityType_PlannedTypesAreNotOfferedYet(t *testing.T) {
	for _, planned := range []ActivityType{"walking", "jogging", "dancing", "skiing", "swimming", "yoga", "weightlifting"} {
		assert.Falsef(t, planned.IsValid(), "%s is planned, not enabled", planned)
	}
}

func TestActivityTypes(t *testing.T) {
	types := ActivityTypes()

	require.NotEmpty(t, types)
	assert.True(t, sort.SliceIsSorted(types, func(i, j int) bool { return types[i] < types[j] }), "alphabetical, so a test or a doc gets a stable list")
	assert.Contains(t, types, ActivityTypeClimbing)
	assert.Contains(t, types, ActivityTypeOther)
	for _, ty := range types {
		assert.Truef(t, ty.IsValid(), "%s is listed and must be valid", ty)
	}
}
