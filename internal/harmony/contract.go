package harmony

// Contract constants for the MyHarmony cloud services, validated against congruity's
// harmony.wsdl (https://github.com/congruity/congruity, GPL — facts mined, no code copied)
// and the owner's own decompiled MartiniWeb client. SOAP contract namespace is the stock
// WCF http://tempuri.org/. Auth is the martiniweb LIP login + Security.svc JSON sign-in
// cookie flow (see auth.go), NOT the legacy SOAP AuthenticationService.Login.

const (
	SvcsHost  = "https://svcs.myharmony.com"
	SetupHost = "https://setup.myharmony.com"

	// TempuriNS is the stock WCF SOAP contract namespace; SOAPActions hang off it.
	TempuriNS = "http://tempuri.org/"
)

// Service endpoint paths (exact platform paths from the WSDL), relative to the svcs host.
// They are joined to Config.BaseURL at call time (see Client.url) so a test can point the
// whole client at an httptest server without touching the live service.
const (
	EndpointActivityManager = "/ActivityPlatform/ActivityManager.svc"
	EndpointDeviceManager   = "/HarmonyPlatform/DeviceManager.svc"
	EndpointButtonMapping   = "/UserButtonMappingPlatform/UserButtonMappingManager.svc"
	EndpointCompileManager  = "/SyncPlatform/CompileManager.svc"
	EndpointRemoteManager   = "/RemotePlatform/RemoteManager.svc"
	EndpointAccountManager  = "/HarmonyPlatform/AccountManager.svc"
	// UserAccountDirector hosts SimpleGetActivities (account-scoped). Confirmed from the
	// congruity harmony.wsdl; the read flow is account-scoped, bootstrapped via GetMyHousehold.
	EndpointUserAccountDirector = "/UserAccountDirectorPlatform/UserAccountDirector.svc"
	EndpointAuthentication      = "/HarmonyPlatform/AuthenticationService.svc" // legacy SOAP login; unused

	// Auth (cookie sign-in — the current, working flow).
	URLMartiniLIPLogin  = SetupHost + "/martiniweb/account/ProceedWithLIPLogin?provider=hp&state=&toucheck=True"
	URLMartiniTestLogin = SetupHost + "/martiniweb/Home/TestMWLoginUser" // 401 fallback (legacy accounts)
	URLSignIn           = SvcsHost + "/CompositeSecurityServices/Security.svc/json2/signin"
)

// SOAPAction header values (what WCF dispatches on), per operation.
const (
	ActionGetButtonMaps              = TempuriNS + "IUserButtonMappingManager/GetButtonMaps"
	ActionSaveButtonMaps             = TempuriNS + "IUserButtonMappingManager/SaveButtonMaps"
	ActionUpdateDeviceModeButtonMaps = TempuriNS + "IUserButtonMappingManager/UpdateDeviceModeButtonMaps"
	// RestoreToDefaultButtonMaps(buttonMapIds) restores user button-map overrides to system default
	// — the op the MyHarmony UI's "Restore Default" invokes (recovered from the decompiled client;
	// the congruity WSDL subset omits it). The wider recovered op family (DeleteButtonMaps,
	// device-mode reset/delete, CreateButtonMaps) is documented in ~/code/harmony-decompiled/FINDINGS.md.
	ActionRestoreToDefaultButtonMaps = TempuriNS + "IUserButtonMappingManager/RestoreToDefaultButtonMaps"
	ActionGetMyHousehold             = TempuriNS + "IAccountManager/GetMyHousehold"           // bootstrap: accountId/remoteId/skinId
	ActionSimpleGetActivities        = TempuriNS + "IUserAccountDirector/SimpleGetActivities" // account-scoped activities read
	ActionGetActivities              = TempuriNS + "IActivityManager/GetActivities"
	ActionSaveActivities             = TempuriNS + "IActivityManager/SaveActivities"
	ActionGetCommands                = TempuriNS + "IDeviceManager/GetCommands"
	ActionGetMyDevices               = TempuriNS + "IDeviceManager/GetMyDevices" // the account's own devices
	ActionGetDevices                 = TempuriNS + "IDeviceManager/GetDevices"   // global catalog; unused
	ActionUpdateMyData               = TempuriNS + "IDeviceManager/UpdateMyData"
	ActionStartCompile               = TempuriNS + "ICompileManager/StartCompile"           // takes just RemoteId
	ActionStartCompileLocale         = TempuriNS + "ICompileManager/StartCompileWithLocale" // extra args unknown; unused
	ActionIsUserConfigChanged        = TempuriNS + "ICompileManager/IsUserConfigChanged"
	ActionIsRemoteSyncRequired       = TempuriNS + "ICompileManager/IsRemoteSyncRequired"
	ActionSetRemoteSyncRequired      = TempuriNS + "IRemoteManager/SetRemoteSyncRequired"
	ActionGetSyncStatus              = TempuriNS + "IRemoteManager/GetSyncStatus"
	ActionRegisterSuccessSync        = TempuriNS + "IRemoteManager/RegisterSuccessfulSync"
)

// DataContract namespaces for the DTO payloads (from the WSDL ns* prefixes; match the
// decompiled DataContract attributes).
const (
	DCActivity          = "http://schemas.datacontract.org/2004/07/Logitech.Harmony.Services.DataContract.Activity"
	DCButtonMapping     = "http://schemas.datacontract.org/2004/07/Logitech.Harmony.Services.DataContract.ButtonMapping"
	DCUserButtonMapping = "http://schemas.datacontract.org/2004/07/Logitech.Harmony.Services.DataContract.UserButtonMapping"
	DCAccount           = "http://schemas.datacontract.org/2004/07/Logitech.Harmony.Services.DataContract.Account"
	DCDevice            = "http://schemas.datacontract.org/2004/07/Logitech.Harmony.Services.DataContract.Device"
	// DCCommon is the namespace of the shared Id wrapper's members (IsPersisted, Value),
	// confirmed live in the GetMyHousehold response. Every entity id is an Id{Value} here.
	DCCommon        = "http://schemas.datacontract.org/2004/07/Logitech.Harmony.Services.Common.Contracts.Data"
	NSArrays        = "http://schemas.microsoft.com/2003/10/Serialization/Arrays"
	NSSerialization = "http://schemas.microsoft.com/2003/10/Serialization/"

	// DCRemoteID is the DataContract namespace of the RemoteId ID-wrapper type carried by
	// the CompileManager / RemoteManager operations. Best-derived from the WSDL ns family;
	// the exact suffix is one of the byte-level unknowns flagged in the design spec §7
	// ("validate against the live service at PoC time"). Only the namespace URI and the
	// member local-name matter on the wire — the XML prefix WCF assigns is irrelevant.
	DCRemoteID = "http://schemas.datacontract.org/2004/07/Logitech.Harmony.Services.DataContract.Account"
)
