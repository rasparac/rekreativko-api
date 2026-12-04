package config

import (
	"testing"
	"time"

	"github.com/kelseyhightower/envconfig"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_config_Load(t *testing.T) {
	t.Run("should load config from environment variables", func(t *testing.T) {
		// Set environment variables for testing
		t.Setenv("SERVICE_NAME", "test-service")
		t.Setenv("SERVICE_VERSION", "v2.0.0")
		t.Setenv("SERVICE_ENVIRONMENT", "production")
		t.Setenv("HOST", "localhost")
		t.Setenv("PORT", "8080")
		t.Setenv("POSTGRES_HOST", "localhost")
		t.Setenv("POSTGRES_PORT", "5432")
		t.Setenv("POSTGRES_USER", "postgres")
		t.Setenv("POSTGRES_PASSWORD", "postgres")
		t.Setenv("POSTGRES_DB", "test-db")
		t.Setenv("POSTGRES_SSLMODE", "disable")
		t.Setenv("POSTGRES_MAX_OPEN_CONN", "25")
		t.Setenv("POSTGRES_MAX_IDLE_CONN", "25")
		t.Setenv("POSTGRES_CONN_MAX_LIFETIME", "5m")
		t.Setenv("REDIS_HOST", "localhost")
		t.Setenv("REDIS_PORT", "6379")
		t.Setenv("REDIS_PASSWORD", "")
		t.Setenv("REDIS_DB", "0")
		t.Setenv("REDIS_MAX_RETRIES", "3")
		t.Setenv("REDIS_POOL_SIZE", "10")
		t.Setenv("REDIS_POOL_TIMEOUT", "4s")
		t.Setenv("JWT_SECRET", "secret")
		t.Setenv("JWT_ACCESS_TOKEN_DURATION", "15m")
		t.Setenv("JWT_REFRESH_TOKEN_DURATION", "360h")
		t.Setenv("GATEWAY_API_KEY", "test-gateway-key")
		t.Setenv("GATEWAY_API_KEYS", "test-gateway-key")
		t.Setenv("OUTBOX_SCHEMAS", "activity")

		cfg, err := Load()
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}

		if cfg.Service.Name != "test-service" {
			t.Errorf("expected service name 'test-service', got %s", cfg.Service.Name)
		}
		if cfg.Service.Version != "v2.0.0" {
			t.Errorf("expected service version 'v2.0.0', got %s", cfg.Service.Version)
		}
		if cfg.Service.Environment != "production" {
			t.Errorf("expected service environment 'production', got %s", cfg.Service.Environment)
		}
		if cfg.Service.GatewayKey != "test-gateway-key" {
			t.Errorf("expected gateway key 'test-gateway-key', got %s", cfg.Service.GatewayKey)
		}
		if cfg.Server.Host != "localhost" {
			t.Errorf("expected server host 'localhost', got %s", cfg.Server.Host)
		}
		if cfg.Server.Port != "8080" {
			t.Errorf("expected server port '8080', got %s", cfg.Server.Port)
		}
		if cfg.Postgres.Host != "localhost" {
			t.Errorf("expected postgres host 'localhost', got %s", cfg.Postgres.Host)
		}
		if cfg.Postgres.Port != "5432" {
			t.Errorf("expected postgres port '5432', got %s", cfg.Postgres.Port)
		}
		if cfg.Postgres.User != "postgres" {
			t.Errorf("expected postgres user 'postgres', got %s", cfg.Postgres.User)
		}
		if cfg.Postgres.Pass != "postgres" {
			t.Errorf("expected postgres password 'postgres', got %s", cfg.Postgres.Pass)
		}
		if cfg.Postgres.Database != "test-db" {
			t.Errorf("expected postgres database 'test-db', got %s", cfg.Postgres.Database)
		}
		if cfg.Postgres.SSLMode != "disable" {
			t.Errorf("expected postgres ssl mode 'disable', got %s", cfg.Postgres.SSLMode)
		}
		if cfg.Postgres.MaxOpenConn != 25 {
			t.Errorf("expected postgres max open connections '25', got %d", cfg.Postgres.MaxOpenConn)
		}
		if cfg.Postgres.MaxIdleConn != 25 {
			t.Errorf("expected postgres max idle connections '25', got %d", cfg.Postgres.MaxIdleConn)
		}
		if cfg.Postgres.ConnMaxlifeTime != 5*time.Minute {
			t.Errorf("expected postgres connection max life time '5m', got %v", cfg.Postgres.ConnMaxlifeTime)
		}
	})
}

func TestIdentityServiceConfig_GetErasureContexts(t *testing.T) {
	cfg := IdentityServiceConfig{ErasureContexts: " activity, ,notifications,activity ,"}

	got := cfg.GetErasureContexts()

	want := []string{"activity", "notifications"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("GetErasureContexts() = %v, want %v", got, want)
	}
}

func TestPostgresConfig_DirectDSN(t *testing.T) {
	cfg := PostgresConfig{
		Host:     "pgbouncer",
		Port:     "6432",
		User:     "postgres",
		Pass:     "postgres",
		Database: "rekreativko",
		SSLMode:  "disable",
	}

	if got, want := cfg.DirectDSN(), cfg.DSN(); got != want {
		t.Errorf("DirectDSN() without direct host = %q, want DSN() %q", got, want)
	}

	cfg.DirectHost = "db"
	cfg.DirectPort = "5432"

	if got, want := cfg.DirectDSN(), "postgres://postgres:postgres@db:5432/rekreativko?sslmode=disable"; got != want {
		t.Errorf("DirectDSN() = %q, want %q", got, want)
	}
	if got, want := cfg.DSN(), "postgres://postgres:postgres@pgbouncer:6432/rekreativko?sslmode=disable"; got != want {
		t.Errorf("DSN() = %q, want %q", got, want)
	}
}

func TestCORSConfig_Origins(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  []string
	}{
		{"one origin", "https://app.example.com", []string{"https://app.example.com"}},
		{"several, with spaces", " https://a.example.com , https://b.example.com", []string{"https://a.example.com", "https://b.example.com"}},
		{"wildcard", "*", []string{"*"}},
		{"empty allows none", "", nil},
		{"only separators allows none", " , ,", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CORSConfig{AllowedOrigins: tt.value}.Origins()
			if len(got) != len(tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("got %v, want %v", got, tt.want)
				}
			}
		})
	}
}

// The prod overlay says "no web client" with an empty CORS_ALLOWED_ORIGINS; envconfig must not turn that back into
// the default "*", while a variable that is not set at all keeps the development default.
func TestCORSConfig_EmptyIsNotTheDefault(t *testing.T) {
	t.Run("unset allows any origin", func(t *testing.T) {
		var c CORSConfig
		if err := envconfig.Process("", &c); err != nil {
			t.Fatal(err)
		}
		if got := c.Origins(); len(got) != 1 || got[0] != "*" {
			t.Fatalf("got %v, want [*]", got)
		}
	})
	t.Run("empty allows none", func(t *testing.T) {
		t.Setenv("CORS_ALLOWED_ORIGINS", "")
		var c CORSConfig
		if err := envconfig.Process("", &c); err != nil {
			t.Fatal(err)
		}
		if got := c.Origins(); len(got) != 0 {
			t.Fatalf("got %v, want none", got)
		}
	})
}

// MIN_APP_VERSIONS is a map in envconfig's "key:value,key:value" form; check the format the README documents is the
// one that parses, and that nothing set means no map (the check off).
func TestGatewayServiceConfig_MinAppVersions(t *testing.T) {
	t.Run("android:1.2.0,ios:1.3.0", func(t *testing.T) {
		t.Setenv("GATEWAY_API_KEYS", "k")
		t.Setenv("MIN_APP_VERSIONS", "android:1.2.0,ios:1.3.0")
		var c GatewayServiceConfig
		require.NoError(t, envconfig.Process("", &c))

		assert.Equal(t, map[string]string{"android": "1.2.0", "ios": "1.3.0"}, c.MinAppVersions)
		assert.False(t, c.AppVersionEnforce, "reporting first is the default")
	})

	t.Run("unset: the check is off", func(t *testing.T) {
		t.Setenv("GATEWAY_API_KEYS", "k")
		var c GatewayServiceConfig
		require.NoError(t, envconfig.Process("", &c))

		assert.Empty(t, c.MinAppVersions)
	})

	t.Run("enforcement is its own switch", func(t *testing.T) {
		t.Setenv("GATEWAY_API_KEYS", "k")
		t.Setenv("APP_VERSION_ENFORCE", "true")
		var c GatewayServiceConfig
		require.NoError(t, envconfig.Process("", &c))

		assert.True(t, c.AppVersionEnforce)
	})
}

// The password-changed email is off unless someone switches it on; the welcome email keeps its own default.
func TestNotificationsServiceConfig_PasswordChangedEmailIsOffByDefault(t *testing.T) {
	t.Run("unset", func(t *testing.T) {
		var c NotificationsServiceConfig
		require.NoError(t, envconfig.Process("", &c))

		assert.False(t, c.PasswordChangedEmailEnabled)
		assert.True(t, c.WelcomeEmailEnabled, "the welcome email's default is its own")
	})

	t.Run("switched on", func(t *testing.T) {
		t.Setenv("PASSWORD_CHANGED_EMAIL_ENABLED", "true")
		var c NotificationsServiceConfig
		require.NoError(t, envconfig.Process("", &c))

		assert.True(t, c.PasswordChangedEmailEnabled)
	})
}
