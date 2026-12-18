package config

import (
	"net/netip"
	"slices"
	"strings"
	"testing"
)

func TestLoad_TrustedProxies(t *testing.T) {
	tests := []struct {
		name, value string
		want        []netip.Prefix
	}{
		{"unset trusts nobody", "", nil},
		{"one range", "172.16.0.0/12", []netip.Prefix{netip.MustParsePrefix("172.16.0.0/12")}},
		{"spaces and a trailing comma", " 10.0.0.0/8 , fd00::/8, ", []netip.Prefix{
			netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("fd00::/8"),
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("MB_DATABASE_URL", "postgres://unused")
			t.Setenv("MB_TRUSTED_PROXIES", tt.value)
			cfg, err := Load()
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(cfg.TrustedProxies, tt.want) {
				t.Errorf("TrustedProxies = %v, want %v", cfg.TrustedProxies, tt.want)
			}
		})
	}
}

func TestLoad_DBMaxConns(t *testing.T) {
	t.Setenv("MB_DATABASE_URL", "postgres://unused")

	for value, want := range map[string]int32{"": 10, "4": 4} {
		t.Setenv("MB_DB_MAX_CONNS", value)
		cfg, err := Load()
		if err != nil {
			t.Fatalf("%q: %v", value, err)
		}
		if cfg.DBMaxConns != want {
			t.Errorf("%q gives %d, want %d", value, cfg.DBMaxConns, want)
		}
	}
	// 3000000000 does not fit the int32 pgx takes. Converted blindly it
	// would wrap to a negative number, as a narrowing cast does in C++.
	for _, value := range []string{"0", "-1", "ten", "3000000000"} {
		t.Setenv("MB_DB_MAX_CONNS", value)
		if _, err := Load(); err == nil || !strings.Contains(err.Error(), "MB_DB_MAX_CONNS") {
			t.Errorf("%q: err = %v, want one naming MB_DB_MAX_CONNS", value, err)
		}
	}
}

// Unset means the free plan's 100, not "no limit": forgetting the variable
// must not switch the protection off. Only an explicit 0 does.
func TestLoad_MailDailyLimit(t *testing.T) {
	t.Setenv("MB_DATABASE_URL", "postgres://unused")

	for value, want := range map[string]int{"": 100, "0": 0, "3000": 3000} {
		t.Setenv("MB_MAIL_DAILY_LIMIT", value)
		cfg, err := Load()
		if err != nil {
			t.Fatalf("%q: %v", value, err)
		}
		if cfg.MailDailyLimit != want {
			t.Errorf("%q gives %d, want %d", value, cfg.MailDailyLimit, want)
		}
	}
	for _, value := range []string{"-1", "a hundred"} {
		t.Setenv("MB_MAIL_DAILY_LIMIT", value)
		if _, err := Load(); err == nil || !strings.Contains(err.Error(), "MB_MAIL_DAILY_LIMIT") {
			t.Errorf("%q: err = %v, want one naming MB_MAIL_DAILY_LIMIT", value, err)
		}
	}
}

// A bare address is the likely typo. It must stop the process and name the
// variable, not be skipped: a skipped range fails silently in production.
func TestLoad_TrustedProxiesTypoIsAnError(t *testing.T) {
	t.Setenv("MB_DATABASE_URL", "postgres://unused")
	t.Setenv("MB_TRUSTED_PROXIES", "172.16.0.0/12,10.0.0.1")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "MB_TRUSTED_PROXIES") {
		t.Errorf("err = %v, want one naming MB_TRUSTED_PROXIES", err)
	}
}
