package config

import (
	"fmt"
	"net/netip"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Addr        string // address the HTTP server listens on, e.g. ":8080"
	Env         string // "dev" or "prod"
	DatabaseURL string // postgres connection string (DSN)
	DBMaxConns  int32  // ceiling of this process's connection pool
	UploadsDir  string // directory for uploaded product images

	// E8. PublicURL is the ORIGIN THE BROWSER USES (the Vite dev server, or
	// nginx in prod) — it goes into emailed links and OAuth redirect URIs,
	// both of which a visitor's browser must be able to open. The API's own
	// address would be wrong in both places.
	PublicURL string
	// SMTP relay for outgoing mail; empty = messages land in the log
	// instead (mail.LogSink). Dev normally points at Mailpit.
	SMTPAddr     string
	SMTPUsername string
	SMTPPassword string
	MailFrom     string
	// The relay's quota for any 24 hours (decision #114): Resend's free
	// plan, 100. Mail a stranger can trigger gets a share of it, so order
	// mail keeps the rest. 0 = count nothing (a relay with no quota).
	MailDailyLimit int
	// Google OAuth client (decision #5) — created by hand in the Google
	// Cloud console; both empty = the whole flow answers 404 and the login
	// page's button explains itself.
	GoogleClientID     string
	GoogleClientSecret string
	// Decision #110: where a bank transfer goes — the family's account,
	// deployment data like MB_MAIL_FROM. All empty = the order page and the
	// confirmation mail promise the details by email instead of printing
	// blanks.
	BankRecipient string
	BankName      string
	BankAccount   string // a local account number, or an IBAN abroad

	// The address ranges our own reverse proxies connect from, as a comma-
	// separated list of CIDR ranges. Only they may tell the API a visitor's
	// real address. Empty = nobody may, which is right for dev, where the
	// browser's proxy is Vite on this same machine.
	TrustedProxies []netip.Prefix
}

func Load() (Config, error) {
	cfg := Config{
		Addr:        getEnv("MB_ADDR", ":8080"),
		Env:         getEnv("MB_ENV", "dev"),
		DatabaseURL: os.Getenv("MB_DATABASE_URL"),
		UploadsDir:  getEnv("MB_UPLOADS_DIR", "uploads"),

		PublicURL:          getEnv("MB_PUBLIC_URL", "http://localhost:5173"),
		SMTPAddr:           os.Getenv("MB_SMTP_ADDR"),
		SMTPUsername:       os.Getenv("MB_SMTP_USERNAME"),
		SMTPPassword:       os.Getenv("MB_SMTP_PASSWORD"),
		MailFrom:           getEnv("MB_MAIL_FROM", "Mountain Breath <hive@mountain-breath.local>"),
		GoogleClientID:     os.Getenv("MB_GOOGLE_CLIENT_ID"),
		GoogleClientSecret: os.Getenv("MB_GOOGLE_CLIENT_SECRET"),
		BankRecipient:      os.Getenv("MB_BANK_RECIPIENT"),
		BankName:           os.Getenv("MB_BANK_NAME"),
		BankAccount:        os.Getenv("MB_BANK_ACCOUNT"),
	}
	// No default for the DSN: it contains credentials, which never belong
	// in source code. Fail loudly instead (same idea as compose's ${VAR:?}).
	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("MB_DATABASE_URL is not set (dev: put it in backend/.env)")
	}
	// Our number, not the machine's. pgx would otherwise take the larger of 4
	// and the CPU count, so the same image opened a different number of
	// connections on every computer. The sum is what matters: processes ×
	// this must stay below Postgres's max_connections (100 by default),
	// with room left for migrations, backups and a person with psql.
	maxConns, err := strconv.ParseInt(getEnv("MB_DB_MAX_CONNS", "10"), 10, 32)
	if err != nil || maxConns < 1 {
		return Config{}, fmt.Errorf("MB_DB_MAX_CONNS must be a whole number of at least 1, got %q",
			os.Getenv("MB_DB_MAX_CONNS"))
	}
	cfg.DBMaxConns = int32(maxConns)
	// Default on: the shop's only relay has a quota, and a forgotten
	// variable must not quietly turn the protection off.
	mailLimit, err := strconv.Atoi(getEnv("MB_MAIL_DAILY_LIMIT", "100"))
	if err != nil || mailLimit < 0 {
		return Config{}, fmt.Errorf("MB_MAIL_DAILY_LIMIT must be a whole number, 0 for no limit, got %q",
			os.Getenv("MB_MAIL_DAILY_LIMIT"))
	}
	cfg.MailDailyLimit = mailLimit
	// A typo here must stop the process. Skipping the bad entry would leave
	// the limiter quietly counting every visitor as one.
	proxies, err := parsePrefixes(os.Getenv("MB_TRUSTED_PROXIES"))
	if err != nil {
		return Config{}, fmt.Errorf("MB_TRUSTED_PROXIES: %w", err)
	}
	cfg.TrustedProxies = proxies
	return cfg, nil
}

// parsePrefixes reads "10.0.0.0/8, 172.16.0.0/12" into address ranges.
func parsePrefixes(list string) ([]netip.Prefix, error) {
	var prefixes []netip.Prefix
	for _, item := range strings.Split(list, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue // unset variable, or a trailing comma
		}
		p, err := netip.ParsePrefix(item)
		if err != nil {
			return nil, err
		}
		prefixes = append(prefixes, p)
	}
	return prefixes, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
