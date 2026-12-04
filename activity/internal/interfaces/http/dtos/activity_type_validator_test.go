package dtos

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/rasparac/rekreativko-api/shared/activitycatalog"
	"github.com/rasparac/rekreativko-api/shared/api"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// oneOfValues is the list a struct field's validate tag spells out as "oneof=a b c".
func oneOfValues(t *testing.T, typ reflect.Type, field string) []string {
	t.Helper()

	f, ok := typ.FieldByName(field)
	require.Truef(t, ok, "%s has no field %s", typ.Name(), field)
	for _, part := range strings.Split(f.Tag.Get("validate"), ",") {
		if values, found := strings.CutPrefix(part, "oneof="); found {
			return strings.Fields(values)
		}
	}
	t.Fatalf("%s.%s has no oneof in its validate tag", typ.Name(), field)
	return nil
}

// The request validators spell the sports out (oneof=...) and the catalog lists them too: a sport enabled in one and
// not the other is accepted by the domain but refused with a 400, or the reverse. Climbing was exactly that case.
func TestActivityTypeValidatorsListEveryTypeOfTheCatalog(t *testing.T) {
	var want []string
	for _, ty := range activitycatalog.ActivityTypes() {
		want = append(want, ty.String())
	}

	for name, typ := range map[string]reflect.Type{
		"create group":   reflect.TypeOf(CreateActivityGroupRequest{}),
		"update group":   reflect.TypeOf(UpdateActivityGroupRequest{}),
		"create session": reflect.TypeOf(CreateSessionRequest{}),
	} {
		t.Run(name, func(t *testing.T) {
			assert.ElementsMatch(t, want, oneOfValues(t, typ, "ActivityType"))
		})
	}
}

func TestUpdateActivityGroupRequest_AcceptsClimbingAndRefusesAnInventedSport(t *testing.T) {
	body := func(activityType string) string {
		return `{"title":"Boulder Night","description":"d","activity_type":"` + activityType + `","difficulty_level":"beginner",` +
			`"location_city":"Belgrade","location_country":"Serbia","timezone":"Europe/Belgrade"}`
	}
	decode := func(activityType string) error {
		var req UpdateActivityGroupRequest
		return api.MustNewDecoder().Decode(httptest.NewRequest(http.MethodPut, "/x", strings.NewReader(body(activityType))), &req)
	}

	assert.NoError(t, decode("climbing"))
	assert.Error(t, decode("chess-boxing"))
	assert.Error(t, decode("swimming"), "planned, not enabled")
}
