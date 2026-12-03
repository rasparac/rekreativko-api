package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseAppVersion(t *testing.T) {
	valid := map[string]string{
		"1.2.3":          "1.2.3",
		"1.2":            "1.2.0",
		"1":              "1.0.0",
		"0.0.1":          "0.0.1",
		"10.20.30":       "10.20.30",
		" 1.0.0 ":        "1.0.0",
		"1.2.3-beta.1":   "1.2.3",
		"1.2.3+45":       "1.2.3",
		"1.2.3-rc.1+abc": "1.2.3",
		"01.002.0003":    "1.2.3",
	}
	for in, want := range valid {
		v, err := ParseAppVersion(in)
		require.NoError(t, err, in)
		assert.Equal(t, want, v.String(), in)
	}

	for _, in := range []string{"", "  ", "abc", "1.x", "1..2", "-1.0.0", "v1.0.0", "1.2.3.4", ".1", "1.", "1.2.3.", "9999999999.0.0", "1 .2"} {
		_, err := ParseAppVersion(in)
		assert.Error(t, err, "%q", in)
	}
}

// The comparison is numeric: as text, "1.9.0" would sort after "1.10.0" and the newer build would be turned away.
func TestAppVersion_LessIsNumeric(t *testing.T) {
	ordered := []string{"0.9.9", "1.0.0", "1.0.1", "1.9.0", "1.10.0", "2.0.0", "10.0.0"}
	for i := 0; i < len(ordered); i++ {
		for j := 0; j < len(ordered); j++ {
			a, _ := ParseAppVersion(ordered[i])
			b, _ := ParseAppVersion(ordered[j])
			assert.Equal(t, i < j, a.Less(b), "%s < %s", ordered[i], ordered[j])
		}
	}
}

func TestParseMinAppVersions(t *testing.T) {
	t.Run("known platforms and valid versions", func(t *testing.T) {
		got, err := ParseMinAppVersions(map[string]string{"Android": "1.2.0", " ios ": "1.3"})
		require.NoError(t, err)
		assert.Equal(t, "1.2.0", got["android"].String(), "the platform is lowercased and trimmed")
		assert.Equal(t, "1.3.0", got["ios"].String())
	})

	t.Run("none at all is fine: the check is off", func(t *testing.T) {
		got, err := ParseMinAppVersions(nil)
		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("a typo stops the start instead of silently turning a platform off", func(t *testing.T) {
		_, err := ParseMinAppVersions(map[string]string{"androd": "1.0.0"})
		assert.ErrorContains(t, err, "unknown platform")

		_, err = ParseMinAppVersions(map[string]string{"android": "one"})
		assert.ErrorContains(t, err, "android")
	})
}

type versionResult struct {
	code    int
	body    string
	reached bool
	rejects [][2]string
}

func serveVersion(t *testing.T, minimums map[string]string, enforce bool, headers map[string]string) versionResult {
	t.Helper()

	parsed, err := ParseMinAppVersions(minimums)
	require.NoError(t, err)

	var res versionResult
	onReject := func(platform, reason string) { res.rejects = append(res.rejects, [2]string{platform, reason}) }
	h := RequireMinAppVersion(parsed, enforce, onReject)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		res.reached = true
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/anything", nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	res.code, res.body = rec.Code, rec.Body.String()
	return res
}

func TestRequireMinAppVersion_Enforced(t *testing.T) {
	min := map[string]string{"android": "1.2.0", "ios": "2.0.0"}

	tests := []struct {
		name       string
		headers    map[string]string
		wantStatus int
		wantReason string // "" = let through
	}{
		{"older than the minimum", map[string]string{AppPlatformHeader: "android", AppVersionHeader: "1.1.9"}, http.StatusUpgradeRequired, AppVersionTooOld},
		{"older by a major version", map[string]string{AppPlatformHeader: "ios", AppVersionHeader: "1.99.99"}, http.StatusUpgradeRequired, AppVersionTooOld},
		{"exactly the minimum", map[string]string{AppPlatformHeader: "android", AppVersionHeader: "1.2.0"}, http.StatusNoContent, ""},
		{"newer", map[string]string{AppPlatformHeader: "android", AppVersionHeader: "1.10.0"}, http.StatusNoContent, ""},
		{"a pre-release of a new enough version", map[string]string{AppPlatformHeader: "android", AppVersionHeader: "1.2.0-beta.3"}, http.StatusNoContent, ""},
		{"the platform name is case-insensitive", map[string]string{AppPlatformHeader: "Android", AppVersionHeader: "1.0.0"}, http.StatusUpgradeRequired, AppVersionTooOld},
		{"a known platform without a version: a build older than the headers", map[string]string{AppPlatformHeader: "android"}, http.StatusUpgradeRequired, AppVersionMissing},
		{"a version nobody can read", map[string]string{AppPlatformHeader: "ios", AppVersionHeader: "banana"}, http.StatusUpgradeRequired, AppVersionInvalid},
		// not judged: nothing says this is the app, or nobody set a minimum for its platform
		{"no platform at all (curl, a tool)", map[string]string{AppVersionHeader: "0.0.1"}, http.StatusNoContent, ""},
		{"no headers", nil, http.StatusNoContent, ""},
		{"a platform without a minimum", map[string]string{AppPlatformHeader: "web", AppVersionHeader: "0.0.1"}, http.StatusNoContent, ""},
		{"an unknown platform", map[string]string{AppPlatformHeader: "toaster", AppVersionHeader: "0.0.1"}, http.StatusNoContent, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := serveVersion(t, min, true, tt.headers)

			assert.Equal(t, tt.wantStatus, res.code, res.body)
			assert.Equal(t, tt.wantReason == "", res.reached, "a refused request never reaches the next handler")
			if tt.wantReason == "" {
				assert.Empty(t, res.rejects, "and a request let through is not counted as a rejection")
				return
			}
			require.Len(t, res.rejects, 1)
			assert.Equal(t, tt.wantReason, res.rejects[0][1])
		})
	}
}

// The app turns any 426 into its update screen; the body tells it, and a person reading a log, what is needed.
func TestRequireMinAppVersion_TheRefusalSaysWhatIsNeeded(t *testing.T) {
	res := serveVersion(t, map[string]string{"android": "1.2.0"}, true, map[string]string{AppPlatformHeader: "android", AppVersionHeader: "1.0.0"})

	require.Equal(t, http.StatusUpgradeRequired, res.code)
	var body struct {
		Status string `json:"status"`
		Error  struct {
			Code    string         `json:"code"`
			Details map[string]any `json:"details"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal([]byte(res.body), &body), res.body)
	assert.Equal(t, "error", body.Status)
	assert.Equal(t, AppUpdateRequiredCode, body.Error.Code)
	assert.Equal(t, "1.2.0", body.Error.Details["minimum_version"])
	assert.Equal(t, "android", body.Error.Details["platform"])
}

// Not enforcing yet: the request goes through and the rejection is only counted, to see who would be turned away.
func TestRequireMinAppVersion_ReportOnly(t *testing.T) {
	res := serveVersion(t, map[string]string{"android": "1.2.0"}, false, map[string]string{AppPlatformHeader: "android", AppVersionHeader: "1.0.0"})

	assert.Equal(t, http.StatusNoContent, res.code)
	assert.True(t, res.reached)
	assert.Equal(t, [][2]string{{"android", AppVersionTooOld}}, res.rejects)
}

// With nothing configured the middleware is the next handler itself: no cost, no behaviour, no matter the headers.
func TestRequireMinAppVersion_NoMinimumsIsOff(t *testing.T) {
	res := serveVersion(t, nil, true, map[string]string{AppPlatformHeader: "android", AppVersionHeader: "0.0.1"})

	assert.Equal(t, http.StatusNoContent, res.code)
	assert.True(t, res.reached)
	assert.Empty(t, res.rejects)
}

// The platform handed to onReject is a metric label: it can only ever be one of the configured platforms, however
// many different values callers send.
func TestRequireMinAppVersion_OnlyConfiguredPlatformsAreEverReported(t *testing.T) {
	min := map[string]string{"android": "1.2.0"}
	seen := map[string]struct{}{}
	parsed, err := ParseMinAppVersions(min)
	require.NoError(t, err)
	h := RequireMinAppVersion(parsed, true, func(platform, _ string) { seen[platform] = struct{}{} })(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))

	for _, platform := range []string{"android", "ANDROID", "ios", "web", "x1", "x2", "x3", "", "<script>"} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set(AppPlatformHeader, platform)
		req.Header.Set(AppVersionHeader, "0.1.0")
		h.ServeHTTP(httptest.NewRecorder(), req)
	}

	assert.Equal(t, map[string]struct{}{"android": {}}, seen)
}
