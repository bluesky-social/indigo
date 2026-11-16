package identity

import (
	"context"
	"net"
	"net/http"
	"time"

	"github.com/bluesky-social/indigo/util/ssrf"

	"github.com/earthboundkid/versioninfo/v2"
)

const (
	DefaultPLCURL = "https://plc.directory"

	DefaultCacheCapacity         = 250_000
	DefaultCacheHitTTL           = time.Hour * 24
	DefaultCacheErrTTL           = time.Minute * 2
	DefaultCacheInvalidHandleTTL = time.Minute * 5

	DefaultHTTPTimeout = time.Second * 10
	DefaultPLCTimeout  = time.Second * 10
)

var (
	DefaultUserAgent             = "indigo-identity/" + versioninfo.Short()
	DefaultSkipHandleDNSSuffixes = []string{".bsky.social"}
)

type dirConfig struct {
	plcURL                 string
	httpClient             *http.Client
	plcClient              *http.Client
	tryAuthoritativeDNS    bool
	skipHandleDNSSuffixes  []string
	skipHandleVerification bool
	userAgent              string

	cacheCapacity         int
	cacheHitTTL           time.Duration
	cacheErrTTL           time.Duration
	cacheInvalidHandleTTL time.Duration

	httpTimeout time.Duration
	plcTimeout  time.Duration
}

func defaultConfig() *dirConfig {
	return &dirConfig{
		plcURL:                 DefaultPLCURL,
		tryAuthoritativeDNS:    false,
		skipHandleDNSSuffixes:  DefaultSkipHandleDNSSuffixes,
		skipHandleVerification: false,
		userAgent:              DefaultUserAgent,
		cacheCapacity:          DefaultCacheCapacity,
		cacheHitTTL:            DefaultCacheHitTTL,
		cacheErrTTL:            DefaultCacheErrTTL,
		cacheInvalidHandleTTL:  DefaultCacheInvalidHandleTTL,
		httpTimeout:            DefaultHTTPTimeout,
		plcTimeout:             DefaultPLCTimeout,
	}
}

// helper to ensure all values are in safe ranges
func (cfg *dirConfig) ensureValidConfig() {
	if cfg.cacheCapacity < 0 {
		cfg.cacheCapacity = 0
	}
	return
}

type Option func(*dirConfig)

func NewBaseDirectory(opts ...Option) *BaseDirectory {
	cfg := defaultConfig()
	for _, opt := range opts {
		opt(cfg)
	}
	cfg.ensureValidConfig()

	return configBaseDir(cfg)
}

func NewDirectory(opts ...Option) *CacheDirectory {
	cfg := defaultConfig()
	for _, opt := range opts {
		opt(cfg)
	}
	cfg.ensureValidConfig()

	base := configBaseDir(cfg)
	cacheDir := NewCacheDirectory(base, cfg.cacheCapacity, cfg.cacheHitTTL, cfg.cacheErrTTL, cfg.cacheInvalidHandleTTL)
	return cacheDir
}

func configBaseDir(cfg *dirConfig) *BaseDirectory {

	ssrfHTTPDialer := ssrf.PublicOnlyDialer()
	base := &BaseDirectory{
		PLCURL: cfg.plcURL,
		HTTPClient: http.Client{
			Timeout: cfg.httpTimeout,
			Transport: &http.Transport{
				Proxy:             http.ProxyFromEnvironment,
				DialContext:       ssrfHTTPDialer.DialContext,
				ForceAttemptHTTP2: true,
				MaxIdleConns:      100,
				// would want this around 100ms for services doing lots of handle resolution
				IdleConnTimeout:       time.Millisecond * 1000,
				TLSHandshakeTimeout:   10 * time.Second,
				ExpectContinueTimeout: 1 * time.Second,
			},
		},
		PLCClient: &http.Client{
			Timeout: cfg.plcTimeout,
		},
		Resolver: net.Resolver{
			Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
				d := net.Dialer{Timeout: time.Second * 3}
				return d.DialContext(ctx, network, address)
			},
		},
		TryAuthoritativeDNS:    cfg.tryAuthoritativeDNS,
		SkipDNSDomainSuffixes:  cfg.skipHandleDNSSuffixes,
		SkipHandleVerification: cfg.skipHandleVerification,
		UserAgent:              cfg.userAgent,
	}

	if cfg.httpClient != nil {
		base.HTTPClient = *cfg.httpClient
	}
	if cfg.plcClient != nil {
		base.PLCClient = cfg.plcClient
	}

	return base
}

func WithPLCURL(val string) Option {
	return func(cfg *dirConfig) {
		cfg.plcURL = val
	}
}

func WithHTTPClient(val *http.Client) Option {
	return func(cfg *dirConfig) {
		cfg.httpClient = val
	}
}

func WithPLCClient(val *http.Client) Option {
	return func(cfg *dirConfig) {
		cfg.plcClient = val
	}
}

func WithUserAgent(val string) Option {
	return func(cfg *dirConfig) {
		cfg.userAgent = val
	}
}

func WithSkipHandleVerification(val bool) Option {
	return func(cfg *dirConfig) {
		cfg.skipHandleVerification = val
	}
}

func WithTryAuthoritativeDNS(val bool) Option {
	return func(cfg *dirConfig) {
		cfg.tryAuthoritativeDNS = val
	}
}

func WithHTTPTimeout(val time.Duration) Option {
	return func(cfg *dirConfig) {
		cfg.httpTimeout = val
	}
}

func WithPLCTimeout(val time.Duration) Option {
	return func(cfg *dirConfig) {
		cfg.plcTimeout = val
	}
}
