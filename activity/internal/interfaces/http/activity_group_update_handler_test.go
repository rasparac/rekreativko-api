package http

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/rasparac/rekreativko-api/activity/internal/application"
	"github.com/rasparac/rekreativko-api/activity/internal/domain"
	"github.com/rasparac/rekreativko-api/shared/api"
	"github.com/rasparac/rekreativko-api/shared/authcontext"
	"github.com/rasparac/rekreativko-api/shared/logger"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// updatingGroups is the part of activityGroupService the update uses; any other method panics (the embedded
// interface is nil).
type updatingGroups struct {
	activityGroupService

	calls    int
	gotGroup uuid.UUID
	got      application.UpdateActivityGroupParams
	err      error
}

func (u *updatingGroups) UpdateActivityGroup(_ context.Context, groupID uuid.UUID, params application.UpdateActivityGroupParams) error {
	u.calls++
	u.gotGroup, u.got = groupID, params
	return u.err
}

// groupBody is a valid update body; extra is appended inside the JSON object ("" or `,"default_capacity": 30`).
func groupBody(extra string) string {
	return `{"title":"Tuesday Hoops","description":"Weekly game","activity_type":"basketball","difficulty_level":"beginner",` +
		`"location_city":"Belgrade","location_country":"Serbia","timezone":"Europe/Belgrade"` + extra + `}`
}

func putGroup(t *testing.T, svc *updatingGroups, groupPath, body string, requester uuid.UUID) *httptest.ResponseRecorder {
	t.Helper()

	h := &Handler{activityGroupService: svc, decoder: api.MustNewDecoder(), logger: logger.New("error", "json")}

	mux := http.NewServeMux()
	mux.HandleFunc("PUT /api/v1/activity-groups/{id}", func(w http.ResponseWriter, r *http.Request) {
		h.UpdateActivityGroup(w, r.WithContext(authcontext.WithAccountID(r.Context(), requester)))
	})

	req := httptest.NewRequest(http.MethodPut, "/api/v1/activity-groups/"+groupPath, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestUpdateActivityGroup_CarriesTheCapacityToTheService(t *testing.T) {
	svc := &updatingGroups{}
	groupID, requester := uuid.New(), uuid.New()

	rec := putGroup(t, svc, groupID.String(), groupBody(`,"default_capacity": 30`), requester)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, groupID, svc.gotGroup)
	assert.Equal(t, requester, svc.got.RequesterID, "the account comes from the gateway's identity, never from the body")
	require.NotNil(t, svc.got.DefaultCapacity)
	assert.Equal(t, 30, *svc.got.DefaultCapacity)
	assert.Equal(t, "Tuesday Hoops", svc.got.Title, "and the rest of the group travels with it")
}

// The update replaces the group as sent, like the create: a missing or null limit is "no limit" (the way to remove
// one), so a client has to send the current limit to keep it.
func TestUpdateActivityGroup_NoCapacityMeansNoLimit(t *testing.T) {
	for name, extra := range map[string]string{"left out": "", "null": `,"default_capacity": null`} {
		t.Run(name, func(t *testing.T) {
			svc := &updatingGroups{}

			rec := putGroup(t, svc, uuid.NewString(), groupBody(extra), uuid.New())

			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			assert.Equal(t, 1, svc.calls)
			assert.Nil(t, svc.got.DefaultCapacity)
		})
	}
}

func TestUpdateActivityGroup_ABadCapacityNeverReachesTheService(t *testing.T) {
	tests := map[string]string{
		"zero":         `,"default_capacity": 0`,
		"negative":     `,"default_capacity": -5`,
		"above 1000":   `,"default_capacity": 1001`,
		"not a number": `,"default_capacity": "many"`,
		"a fraction":   `,"default_capacity": 2.5`,
	}
	for name, extra := range tests {
		t.Run(name, func(t *testing.T) {
			svc := &updatingGroups{}

			rec := putGroup(t, svc, uuid.NewString(), groupBody(extra), uuid.New())

			assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
			assert.Zero(t, svc.calls)
		})
	}
}

func TestUpdateActivityGroup_ARequestThatConflictsWithTheMembersIsA409(t *testing.T) {
	svc := &updatingGroups{err: application.MapErrToAppError(fmt.Errorf("update: %w", domain.ErrCapacityBelowMembers))}

	rec := putGroup(t, svc, uuid.NewString(), groupBody(`,"default_capacity": 5`), uuid.New())

	assert.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "capacity_below_members")
}

func TestUpdateActivityGroup_ABadGroupIDIsNotForwarded(t *testing.T) {
	svc := &updatingGroups{}

	rec := putGroup(t, svc, "not-a-uuid", groupBody(`,"default_capacity": 5`), uuid.New())

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Zero(t, svc.calls)
}
