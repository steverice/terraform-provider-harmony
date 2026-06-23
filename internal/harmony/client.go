// Package harmony is a minimal client for the MyHarmony cloud authoring services
// (WCF/SOAP + ASP.NET forms auth), recovered statically from the owner's own
// MyHarmony client. Every networked method is gated behind Config.AllowLive so the
// provider cannot touch the hub without explicit opt-in plus a config backup.
package harmony

import (
	"errors"
	"net/http"
	"net/http/cookiejar"
)

// DefaultBaseURL is the MyHarmony services host.
const DefaultBaseURL = "https://svcs.myharmony.com"

// ErrLiveGated is returned by every networked method while live calls are disabled.
var ErrLiveGated = errors.New(
	"harmony: live MyHarmony calls are disabled — set allow_writes=true (or HARMONY_ALLOW_WRITES=1) and take a config backup (MyHarmony export + Concordance) first",
)

// Config configures the client. Credentials are never logged.
type Config struct {
	Email     string
	Password  string
	RemoteID  string
	HubIP     string
	BaseURL   string
	AllowLive bool
}

// Client talks to the MyHarmony authoring services.
type Client struct {
	cfg  Config
	http *http.Client
}

// NewClient builds a client with a cookie jar for the forms-auth session.
func NewClient(cfg Config) *Client {
	if cfg.BaseURL == "" {
		cfg.BaseURL = DefaultBaseURL
	}
	jar, _ := cookiejar.New(nil)
	return &Client{cfg: cfg, http: &http.Client{Jar: jar}}
}

// RemoteID returns the configured hub remote id.
func (c *Client) RemoteID() string { return c.cfg.RemoteID }

// url joins a service endpoint path to the configured base host. Endpoints are stored as
// paths (see contract.go) so tests can retarget the whole client via Config.BaseURL.
func (c *Client) url(path string) string { return c.cfg.BaseURL + path }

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
	ID         string
	ActivityID string
	DeviceID   string
	SurfaceID  string
	Buttons    []RemoteButton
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

// ---- Authoring operations (gated stubs) ----
// Real SOAP wiring lands with the PoC; until then each refuses unless AllowLive.

// Login (the martiniweb LIP + Security.svc cookie sign-in flow) is implemented in auth.go.

// GetActivities reads activities (ActivityManager.GetActivities).
func (c *Client) GetActivities() ([]Activity, error) {
	if !c.cfg.AllowLive {
		return nil, ErrLiveGated
	}
	return nil, errors.New("harmony: GetActivities not yet implemented")
}

// SaveActivities writes activities (ActivityManager.SaveActivities).
func (c *Client) SaveActivities(_ []Activity) error {
	if !c.cfg.AllowLive {
		return ErrLiveGated
	}
	return errors.New("harmony: SaveActivities not yet implemented")
}

// GetMyDevices reads the account's devices (DeviceManager.GetMyDevices).
func (c *Client) GetMyDevices() ([]Device, error) {
	if !c.cfg.AllowLive {
		return nil, ErrLiveGated
	}
	return nil, errors.New("harmony: GetMyDevices not yet implemented")
}

// GetButtonMaps reads button maps for an activity (UserButtonMappingManager.GetButtonMaps).
func (c *Client) GetButtonMaps(_ string) ([]ButtonMap, error) {
	if !c.cfg.AllowLive {
		return nil, ErrLiveGated
	}
	return nil, errors.New("harmony: GetButtonMaps not yet implemented")
}

// SaveButtonMaps writes button maps (UserButtonMappingManager.SaveButtonMaps).
func (c *Client) SaveButtonMaps(_ []ButtonMap) error {
	if !c.cfg.AllowLive {
		return ErrLiveGated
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
	body, err := buildRemoteIDRequest(op, c.cfg.RemoteID)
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

// StartCompileAndSync runs StartCompile -> SetRemoteSyncRequired -> poll GetSyncStatus
// -> RegisterSuccessfulSync. Callers should guard on IsRemoteSyncRequired first.
func (c *Client) StartCompileAndSync() error {
	if !c.cfg.AllowLive {
		return ErrLiveGated
	}
	return errors.New("harmony: compile/sync not yet implemented")
}
