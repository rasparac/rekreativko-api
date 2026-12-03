package middleware

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/rasparac/rekreativko-api/shared/api"
)

const (
	// AppVersionHeader and AppPlatformHeader are what the mobile app sends on every request: its version
	// (app.config version, e.g. 1.2.0) and "android", "ios" or "web".
	AppVersionHeader  = "X-App-Version"
	AppPlatformHeader = "X-App-Platform"

	AppVersionMissing = "missing"
	AppVersionInvalid = "invalid"
	AppVersionTooOld  = "too_old"

	// AppUpdateRequiredCode is the error code of the 426 the app turns into its "update required" screen.
	AppUpdateRequiredCode = "app_update_required"
)

// appPlatforms are the platforms a minimum version can be set for. A fixed set: the platform is a metric label, and
// a label taken from whatever a caller sends is a new series for every value.
var appPlatforms = map[string]struct{}{"android": {}, "ios": {}, "web": {}}

// AppVersion is a MAJOR.MINOR.PATCH version. A missing minor or patch is 0 ("1.2" is 1.2.0) and anything after a "-"
// or "+" (pre-release, build) is ignored.
type AppVersion struct{ major, minor, patch int }

// ParseAppVersion reads "1", "1.2", "1.2.3" and "1.2.3-beta.1+45". Anything else is an error: letters in a number,
// an empty part, more than three numbers.
func ParseAppVersion(s string) (AppVersion, error) {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, "-+"); i >= 0 {
		s = s[:i]
	}
	if s == "" {
		return AppVersion{}, fmt.Errorf("empty version")
	}

	parts := strings.Split(s, ".")
	if len(parts) > 3 {
		return AppVersion{}, fmt.Errorf("version %q has more than three numbers", s)
	}

	var n [3]int
	for i, part := range parts {
		if part == "" || strings.TrimLeft(part, "0123456789") != "" || len(part) > 9 {
			return AppVersion{}, fmt.Errorf("version %q: %q is not a number", s, part)
		}
		n[i], _ = strconv.Atoi(part)
	}
	return AppVersion{n[0], n[1], n[2]}, nil
}

// Less compares the numbers, not the text: 1.9.0 is older than 1.10.0.
func (v AppVersion) Less(o AppVersion) bool {
	if v.major != o.major {
		return v.major < o.major
	}
	if v.minor != o.minor {
		return v.minor < o.minor
	}
	return v.patch < o.patch
}

func (v AppVersion) String() string {
	return fmt.Sprintf("%d.%d.%d", v.major, v.minor, v.patch)
}

// ParseMinAppVersions checks the configured minimums ({"android": "1.2.0"}): only the known platforms, only valid
// versions, so a typo stops the gateway from starting instead of silently turning the check off for a platform.
func ParseMinAppVersions(raw map[string]string) (map[string]AppVersion, error) {
	minimums := make(map[string]AppVersion, len(raw))
	for platform, version := range raw {
		platform = strings.ToLower(strings.TrimSpace(platform))
		if _, ok := appPlatforms[platform]; !ok {
			return nil, fmt.Errorf("unknown platform %q (android, ios or web)", platform)
		}
		v, err := ParseAppVersion(version)
		if err != nil {
			return nil, fmt.Errorf("minimum version of %s: %w", platform, err)
		}
		minimums[platform] = v
	}
	return minimums, nil
}

// RequireMinAppVersion turns away app builds older than the minimum for their platform, so an old build gets a clear
// "update the app" instead of failing in ways the user cannot understand when the API has moved on.
//
// The platform and version come from the headers the app sends. A request is only judged when its platform has a
// minimum: no minimums at all, another platform, or no platform header (curl, a browser tool, a build older than the
// headers) pass untouched. For a platform with a minimum, a missing or unreadable version counts as too old.
//
// With enforce false the request goes on and onReject is told what would have been refused, to see who would be
// turned away before switching enforcement on. With enforce true it is refused with 426 app_update_required, which
// carries the minimum version. onReject gets only a configured platform and one of three reasons, so it is safe as a
// metric label.
func RequireMinAppVersion(minimums map[string]AppVersion, enforce bool, onReject func(platform, reason string)) func(http.Handler) http.Handler {
	if len(minimums) == 0 {
		return func(next http.Handler) http.Handler { return next }
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			platform := strings.ToLower(strings.TrimSpace(r.Header.Get(AppPlatformHeader)))
			minimum, judged := minimums[platform]
			if !judged {
				next.ServeHTTP(w, r)
				return
			}

			reason := ""
			if given := strings.TrimSpace(r.Header.Get(AppVersionHeader)); given == "" {
				reason = AppVersionMissing
			} else if version, err := ParseAppVersion(given); err != nil {
				reason = AppVersionInvalid
			} else if version.Less(minimum) {
				reason = AppVersionTooOld
			}

			if reason == "" {
				next.ServeHTTP(w, r)
				return
			}

			if onReject != nil {
				onReject(platform, reason)
			}

			if !enforce {
				next.ServeHTTP(w, r)
				return
			}

			api.WriteError(
				w,
				http.StatusUpgradeRequired,
				AppUpdateRequiredCode,
				"this version of the app is no longer supported, please update it",
				map[string]any{"platform": platform, "minimum_version": minimum.String()},
			)
		})
	}
}
