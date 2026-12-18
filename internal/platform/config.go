package platform

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"net"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	AppEnv                 string
	AppBaseURL             string
	Port                   string
	DatabaseURL            string
	SessionSecret          []byte
	QuickLinkEncryptionKey []byte
	QuickLinkKeyVersion    string
	RateLimitAnonymous     int
	RateLimitAuthenticated int
	RateLimitAuthStrict    int
	RateLimitCiphertext    int
	RateLimitRedirect      int
	RateLimitAbuse         int
	LogLevel               string
	LogFormat              string
	TrustedProxyCIDRs      []string
	SMTPHost               string
	SMTPPort               int
	SMTPUsername           string
	SMTPPassword           string
	SMTPFrom               string
	SMTPTLS                bool
	AdminEmail             string
	RunMigrations          bool
	GeoIPDBPath            string
	BackupEncryptionKey    string
	MetricsEnabled         bool
	MetricsPort            string
	SentryDSN              string
	EnableE2EE             bool
	EnableCustomAliases    bool
	MaxAliasLength         int
}

func LoadConfig() (*Config, error) {
	cfg := &Config{
		AppEnv:                 getEnv("APP_ENV", "development"),
		AppBaseURL:             getEnv("APP_BASE_URL", "http://localhost:8080"),
		Port:                   getEnv("PORT", "8080"),
		DatabaseURL:            getEnv("DATABASE_URL", ""),
		QuickLinkKeyVersion:    getEnv("QUICK_LINK_KEY_VERSION", "v1"),
		RateLimitAnonymous:     getEnvRateLimit("RATE_LIMIT_ANONYMOUS", 10),
		RateLimitAuthenticated: getEnvRateLimit("RATE_LIMIT_AUTHENTICATED", 100),
		RateLimitAuthStrict:    getEnvRateLimit("RATE_LIMIT_AUTH_STRICT", 5),
		RateLimitCiphertext:    getEnvRateLimit("RATE_LIMIT_CIPHERTEXT", 30),
		RateLimitRedirect:      getEnvRateLimit("RATE_LIMIT_REDIRECT", 200),
		RateLimitAbuse:         getEnvRateLimit("RATE_LIMIT_ABUSE", 3),
		LogLevel:               getEnv("LOG_LEVEL", "info"),
		LogFormat:              getEnv("LOG_FORMAT", "text"),
		SMTPHost:               getEnv("SMTP_HOST", ""),
		SMTPPort:               getEnvInt("SMTP_PORT", 587),
		SMTPUsername:           getEnv("SMTP_USERNAME", ""),
		SMTPPassword:           getEnv("SMTP_PASSWORD", ""),
		SMTPFrom:               getEnv("SMTP_FROM", "JarLynx <noreply@jarlynx.example.com>"),
		SMTPTLS:                getEnvBool("SMTP_TLS", true),
		AdminEmail:             strings.ToLower(strings.TrimSpace(getEnv("ADMIN_EMAIL", ""))),
		RunMigrations:          getEnvBool("RUN_MIGRATIONS", false),
		GeoIPDBPath:            getEnv("GEOIP_DB_PATH", ""),
		BackupEncryptionKey:    getEnv("BACKUP_ENCRYPTION_KEY", ""),
		MetricsEnabled:         getEnvBool("METRICS_ENABLED", false),
		MetricsPort:            getEnv("METRICS_PORT", "9090"),
		SentryDSN:              getEnv("SENTRY_DSN", ""),
		EnableE2EE:             getEnvBool("ENABLE_E2EE", true),
		EnableCustomAliases:    getEnvBool("ENABLE_CUSTOM_ALIASES", false),
		MaxAliasLength:         getEnvInt("MAX_ALIAS_LENGTH", 32),
	}

	// Required secrets
	var err error
	cfg.SessionSecret, err = loadSecret("SESSION_SECRET", 32)
	if err != nil {
		return nil, err
	}

	cfg.QuickLinkEncryptionKey, err = loadSecret("QUICK_LINK_ENCRYPTION_KEY", 32)
	if err != nil {
		return nil, err
	}

	// Trusted proxy CIDRs
	if cidrs := getEnv("TRUSTED_PROXY_CIDRS", ""); cidrs != "" {
		cfg.TrustedProxyCIDRs = parseCIDRs(cidrs)
	}

	// Validate required config
	if cfg.DatabaseURL == "" {
		return nil, ErrMissingConfig("DATABASE_URL")
	}

	// SMTP es opcional: sin SMTP_HOST la app usa LogMailer (los correos
	// se omiten y se loguea el aviso). Con SMTP_HOST, el envío es real.
	// No se exige en producción porque el despliegue puede operar sin
	// correo; configúralo para habilitar verificación y recuperación.

	return cfg, nil
}

func loadSecret(name string, expectedBytes int) ([]byte, error) {
	// Try file first (Docker secrets)
	filePath := "/run/secrets/" + strings.ToLower(name)
	if data, err := os.ReadFile(filePath); err == nil {
		data = []byte(strings.TrimSpace(string(data)))
		if len(data) == expectedBytes {
			return data, nil
		}
		// Try base64 decode
		if decoded, err := base64.StdEncoding.DecodeString(string(data)); err == nil && len(decoded) == expectedBytes {
			return decoded, nil
		}
		// Try hex decode
		if decoded, err := hex.DecodeString(string(data)); err == nil && len(decoded) == expectedBytes {
			return decoded, nil
		}
	}

	// Fallback to environment variable
	val := getEnv(name, "")
	if val == "" {
		// Generate random secret for development only
		if getEnv("APP_ENV", "development") == "development" {
			secret := make([]byte, expectedBytes)
			if _, err := rand.Read(secret); err != nil {
				return nil, err
			}
			return secret, nil
		}
		return nil, ErrMissingConfig(name)
	}

	// Try base64
	if decoded, err := base64.StdEncoding.DecodeString(val); err == nil && len(decoded) == expectedBytes {
		return decoded, nil
	}

	// Try hex
	if decoded, err := hex.DecodeString(val); err == nil && len(decoded) == expectedBytes {
		return decoded, nil
	}

	// Raw bytes (must be exact length)
	if len(val) == expectedBytes {
		return []byte(val), nil
	}

	return nil, ErrInvalidSecret(name, expectedBytes)
}

func getEnv(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}

// getEnvRateLimit acepta el formato "10/minute" usado en .env.example y
// compose, o un entero plano "10". La ventana siempre es de 1 minuto en el
// router (httprate), así que solo importa el número de peticiones.
func getEnvRateLimit(key string, defaultVal int) int {
	val := getEnv(key, "")
	if val == "" {
		return defaultVal
	}
	if idx := strings.IndexByte(val, '/'); idx > 0 {
		val = val[:idx]
	}
	if i, err := strconv.Atoi(strings.TrimSpace(val)); err == nil && i > 0 {
		return i
	}
	return defaultVal
}

func getEnvInt(key string, defaultVal int) int {
	if val := os.Getenv(key); val != "" {
		if i, err := strconv.Atoi(val); err == nil {
			return i
		}
	}
	return defaultVal
}

func getEnvBool(key string, defaultVal bool) bool {
	if val := os.Getenv(key); val != "" {
		return val == "true" || val == "1" || val == "yes"
	}
	return defaultVal
}

func parseCIDRs(cidrs string) []string {
	parts := strings.Split(cidrs, ",")
	result := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			if _, _, err := net.ParseCIDR(p); err == nil {
				result = append(result, p)
			}
		}
	}
	return result
}

type ConfigError struct {
	Message string
}

func (e ConfigError) Error() string {
	return e.Message
}

func ErrMissingConfig(key string) error {
	return ConfigError{Message: "missing required configuration: " + key}
}

func ErrInvalidSecret(name string, expectedBytes int) error {
	return ConfigError{Message: "invalid secret " + name + ": must be " + strconv.Itoa(expectedBytes) + " bytes (base64, hex, or raw)"}
}
