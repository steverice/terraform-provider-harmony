// Package harmony is a minimal client for the MyHarmony cloud authoring services
// (WCF/SOAP + martiniweb cookie auth), recovered statically from the owner's own
// MyHarmony client. The gate is two-level: AllowLive enables the non-destructive read
// ops (and auth), AllowWrites additionally enables the mutating ops — so the provider
// cannot touch a precious, un-rebuildable hub without explicit opt-in plus a backup.
package harmony

import (
	"errors"
	"net/http"
	"net/http/cookiejar"
	"time"
)

// DefaultBaseURL is the MyHarmony services host.
const DefaultBaseURL = "https://svcs.myharmony.com"

// ErrLiveGated is returned by every networked method while live calls are disabled. The live
// gate covers reads too; it is the outermost gate, enforced in soapCall.
var ErrLiveGated = errors.New(
	"harmony: live MyHarmony calls are disabled — set allow_live=true (or HARMONY_ALLOW_LIVE=1) to enable the non-destructive read ops",
)

// ErrWritesGated is returned by the mutating ops when live calls are enabled but writes are
// not. Reads run with AllowLive alone; a write additionally requires AllowWrites + a backup.
var ErrWritesGated = errors.New(
	"harmony: writes are disabled — set allow_writes=true (or HARMONY_ALLOW_WRITES=1) and take a config backup (see runbooks/pre-apply-backup.md) first",
)

// Config configures the client. Credentials are never logged.
type Config struct {
	Email    string
	Password string
	RemoteID string
	HubIP    string
	BaseURL  string
	// AllowLive enables the non-destructive read ops (and auth) — the outer gate (soapCall).
	AllowLive bool
	// AllowWrites additionally enables the mutating ops (Save*, compile/sync). Requires
	// AllowLive too; without it the writes refuse with ErrWritesGated before any network call.
	AllowWrites bool
	// SyncPollInterval is the delay between IsRemoteSyncRequired polls while waiting for the hub
	// to pull a compiled config. Defaults to defaultSyncPollInterval if zero.
	SyncPollInterval time.Duration
	// Locale is the localeId passed to StartCompileWithLocale (the bare StartCompile overload
	// faults; the client uses the locale-aware one). Defaults to defaultLocale ("en-US") if empty.
	Locale string
}

// Client talks to the MyHarmony authoring services.
type Client struct {
	cfg      Config
	http     *http.Client
	hh       *Household // memoized GetMyHousehold bootstrap (accountId/remoteId/skinId/surfaceId)
	loggedIn bool       // set once Login succeeds; gates the lazy auto-login in soapCall
}

// ensureLogin logs in once (lazily) before a SOAP call needs an authenticated session. It is a
// no-op once logged in, or when no credentials are configured (unit tests drive soapCall against
// an httptest server with no creds and no real session).
func (c *Client) ensureLogin() error {
	if c.loggedIn || c.cfg.Email == "" {
		return nil
	}
	return c.Login()
}

// NewClient builds a client with a cookie jar for the forms-auth session.
func NewClient(cfg Config) *Client {
	if cfg.BaseURL == "" {
		cfg.BaseURL = DefaultBaseURL
	}
	if cfg.SyncPollInterval == 0 {
		cfg.SyncPollInterval = defaultSyncPollInterval
	}
	if cfg.Locale == "" {
		cfg.Locale = defaultLocale
	}
	jar, _ := cookiejar.New(nil)
	return &Client{cfg: cfg, http: &http.Client{Jar: jar}}
}

// RemoteID returns the configured hub remote id.
func (c *Client) RemoteID() string { return c.cfg.RemoteID }

// url joins a service endpoint path to the configured base host. Endpoints are stored as
// paths (see contract.go) so tests can retarget the whole client via Config.BaseURL.
func (c *Client) url(path string) string { return c.cfg.BaseURL + path }

// requireWrites is the write gate, checked at the top of every mutating op before any network
// call. A write needs both gates: ErrLiveGated if not even live, else ErrWritesGated if live
// but writes are not enabled.
func (c *Client) requireWrites() error {
	if !c.cfg.AllowLive {
		return ErrLiveGated
	}
	if !c.cfg.AllowWrites {
		return ErrWritesGated
	}
	return nil
}

// ---- DTOs (subset; mirror the cloud DataContract authoring shape) ----

// Activity mirrors ActivityManager.Activity (editable subset).
type Activity struct {
	ID    string
	Name  string
	Order int
	Roles []ActivityRole
}

// ActivityRole mirrors AbstractActivityRole; Type is the subtype discriminator
// (DisplayActivityRole, VolumeActivityRole, PowerInputActivityRole, ...).
type ActivityRole struct {
	Type          string
	DeviceID      string
	SelectedInput string
	PowerOnOrder  *int
	PowerOffOrder *int
}

// Device mirrors DeviceManager.Device (read-only in v1).
type Device struct {
	ID           string
	Manufacturer string
	Model        string
	Commands     []string
}

// ButtonMap mirrors AbstractButtonMap (ActivityButtonMap / DeviceButtonMap).
type ButtonMap struct {
	ID          string // ButtonMapIdentifier (e.g. "device_46091040"); nil on a saved user override
	ButtonMapID string // persisted ButtonMapId of a user override (the id Restore-to-default keys on)
	ActivityID  string
	DeviceID    string
	SurfaceID   string
	Buttons     []RemoteButton
}

// RemoteButton mirrors AbstractRemoteButton's primary-press binding (v1 scope).
type RemoteButton struct {
	Group  string // FunctionGroupType
	Name   string
	Action ButtonAction
}

// ButtonAction mirrors AbstractButtonAction; Type is the subtype discriminator
// (ButtonCommandAction, ButtonSequenceAction, ButtonDelayAction, ...).
type ButtonAction struct {
	Type     string
	DeviceID string
	Command  string
}

// ---- Authoring operations ----

// Login (the martiniweb LIP + Security.svc cookie sign-in flow) is implemented in auth.go.
// The read ops (GetActivities, GetMyDevices, GetButtonMaps) live in read_ops.go; the
// compile/sync ops in sync_ops.go. The Save* writes below remain stubbed pending the PoC
// (a live read grounds their exact wire shape) — but their write gate is already wired.

// SaveActivities writes activities (ActivityManager.SaveActivities).
func (c *Client) SaveActivities(_ []Activity) error {
	if err := c.requireWrites(); err != nil {
		return err
	}
	return errors.New("harmony: SaveActivities not yet implemented")
}

// SaveButtonMaps writes button maps (UserButtonMappingManager.SaveButtonMaps).
func (c *Client) SaveButtonMaps(_ []ButtonMap) error {
	if err := c.requireWrites(); err != nil {
		return err
	}
	return errors.New("harmony: SaveButtonMaps not yet implemented")
}

// IsRemoteSyncRequired is the server-side dirty flag that guards compile/push. The live
// call is gated inside soapCall (refuses unless AllowLive), returning ErrLiveGated.
func (c *Client) IsRemoteSyncRequired() (bool, error) {
	return c.remoteIDBoolOp(EndpointCompileManager, ActionIsRemoteSyncRequired, "IsRemoteSyncRequired")
}

// remoteIDBoolOp runs a RemoteId-wrapped operation that returns a boolean (the compile/sync
// dirty-flag guards): build the remoteId request, POST it, and parse the <*Result> as bool.
func (c *Client) remoteIDBoolOp(endpoint, action, op string) (bool, error) {
	rid, err := c.remoteID()
	if err != nil {
		return false, err
	}
	body, err := buildRemoteIDRequest(op, rid)
	if err != nil {
		return false, err
	}
	resp, err := c.soapCall(endpoint, action, body)
	if err != nil {
		return false, err
	}
	res, err := extractResult(resp)
	if err != nil {
		return false, err
	}
	return res == "true", nil
}
