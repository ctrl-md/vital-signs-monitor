package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port        string
	DatabaseURL string
	JWTSecret   string
	JWTTTL      time.Duration

	FrontendURL string // where the staff dashboard lives

	// Browser origins allowed to call the API (CORS). Defaults to FrontendURL.
	CORSOrigins []string

	// AllowRegistration turns POST /auth/register on or off. Turn it off on a
	// public server once your own staff accounts exist.
	AllowRegistration bool
}

// Load reads settings from the environment. If a .env file exists in the
// current folder, it is read first. Real environment variables win over .env.
func Load() (Config, error) {
	if err := loadDotEnv(".env"); err != nil {
		return Config{}, err
	}

	ttl, err := time.ParseDuration(getenv("JWT_TTL", "12h"))
	if err != nil || ttl <= 0 {
		return Config{}, errors.New("JWT_TTL must be a duration like 12h or 30m")
	}

	allowReg, err := strconv.ParseBool(getenv("ALLOW_REGISTRATION", "true"))
	if err != nil {
		return Config{}, errors.New("ALLOW_REGISTRATION must be true or false")
	}

	cfg := Config{
		Port:        getenv("PORT", "8080"),
		DatabaseURL: getenv("DATABASE_URL", "postgres://vitalwatch:vitalwatch@localhost:5432/vitalwatch?sslmode=disable"),
		JWTSecret:   os.Getenv("JWT_SECRET"),
		JWTTTL:      ttl,
		FrontendURL: strings.TrimRight(getenv("FRONTEND_URL", "http://localhost:3000"), "/"),

		AllowRegistration: allowReg,
	}
	cfg.CORSOrigins = splitList(os.Getenv("CORS_ORIGINS"))
	if len(cfg.CORSOrigins) == 0 {
		cfg.CORSOrigins = []string{cfg.FrontendURL}
	}

	if len(cfg.JWTSecret) < 32 {
		return Config{}, errors.New("JWT_SECRET must be at least 32 characters (make one with: openssl rand -hex 32)")
	}
	return cfg, nil
}

// splitList turns "a, b/ ,,c" into ["a" "b" "c"]. Trailing slashes are removed,
// because a browser origin never has one.
func splitList(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimRight(strings.TrimSpace(part), "/")
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// loadDotEnv reads KEY=VALUE lines from a file into the environment.
// A missing file is fine. Variables that are already set are left alone.
func loadDotEnv(path string) error {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	first := true
	for sc.Scan() {
		line := sc.Text()
		if first {
			line = strings.TrimPrefix(line, "\ufeff") // Windows editors add this
			first = false
		}
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")

		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.Trim(strings.TrimSpace(value), `"'`)

		if _, set := os.LookupEnv(key); !set {
			os.Setenv(key, value)
		}
	}
	return sc.Err()
}
