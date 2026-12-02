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

// changingCapacity is the part of activityGroupService the capacity endpoint uses; any other method panics (the
// embedded interface is nil).
type changingCapacity struct {
	activityGroupService

	calls                  int
	gotGroup, gotRequester uuid.UUID
	gotCapacity            int
	err                    error
}

func (c *changingCapacity) UpdateActivityGroupCapacity(_ context.Context, groupID, requesterID uuid.UUID, capacity int) error {
	c.calls++
	c.gotGroup, c.gotRequester, c.gotCapacity = groupID, requesterID, capacity
	return c.err
}

func patchCapacity(t *testing.T, svc *changingCapacity, groupPath, body string, requester uuid.UUID) *httptest.ResponseRecorder {
	t.Helper()

	h := &Handler{activityGroupService: svc, decoder: api.MustNewDecoder(), logger: logger.New("error", "json")}

	mux := http.NewServeMux()
	mux.HandleFunc("PATCH /api/v1/activity-groups/{id}/capacity", func(w http.ResponseWriter, r *http.Request) {
		h.UpdateActivityGroupCapacity(w, r.WithContext(authcontext.WithAccountID(r.Context(), requester)))
	})

	req := httptest.NewRequest(http.MethodPatch, "/api/v1/activity-groups/"+groupPath+"/capacity", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestUpdateActivityGroupCapacity_PassesTheGroupTheRequesterAndTheNumber(t *testing.T) {
	svc := &changingCapacity{}
	groupID, requester := uuid.New(), uuid.New()

	rec := patchCapacity(t, svc, groupID.String(), `{"default_capacity": 30}`, requester)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, 1, svc.calls)
	assert.Equal(t, groupID, svc.gotGroup)
	assert.Equal(t, requester, svc.gotRequester, "the account comes from the gateway's identity, never from the body")
	assert.Equal(t, 30, svc.gotCapacity)
}

// A missing field must not become "0" or "no limit": nothing reaches the service.
func TestUpdateActivityGroupCapacity_ABadRequestNeverReachesTheService(t *testing.T) {
	tests := []struct {
		name  string
		path  string
		body  string
		field string
	}{
		{"zero", uuid.NewString(), `{"default_capacity": 0}`, ""},
		{"missing", uuid.NewString(), `{}`, ""},
		{"negative", uuid.NewString(), `{"default_capacity": -5}`, ""},
		{"above 1000", uuid.NewString(), `{"default_capacity": 1001}`, ""},
		{"not a number", uuid.NewString(), `{"default_capacity": "many"}`, ""},
		{"an unknown field (the session's name for it)", uuid.NewString(), `{"capacity": 10}`, ""},
		{"not JSON", uuid.NewString(), `ten`, ""},
		{"a group id that is not a UUID", "not-a-uuid", `{"default_capacity": 10}`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &changingCapacity{}

			rec := patchCapacity(t, svc, tt.path, tt.body, uuid.New())

			assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
			assert.Zero(t, svc.calls)
		})
	}
}

// The use case's errors keep their meaning on the wire: a request that conflicts with the group's members is a 409
// with its own code, a stranger is refused (401, like the group's other creator-only actions).
func TestUpdateActivityGroupCapacity_ServiceErrorsKeepTheirStatus(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{"below the confirmed members", fmt.Errorf("set capacity: %w", domain.ErrCapacityBelowMembers), http.StatusConflict, "capacity_below_members"},
		// 401, as for every unauthorized action of this service (the creator-only PUT of the group included)
		{"not the creator", fmt.Errorf("set capacity: %w", domain.ErrUnauthorized), http.StatusUnauthorized, "unauthorized"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &changingCapacity{err: application.MapErrToAppError(tt.err)}

			rec := patchCapacity(t, svc, uuid.NewString(), `{"default_capacity": 5}`, uuid.New())

			assert.Equal(t, tt.wantStatus, rec.Code, rec.Body.String())
			if tt.wantCode != "" {
				assert.Contains(t, rec.Body.String(), tt.wantCode)
			}
		})
	}
}
