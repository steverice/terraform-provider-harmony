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

// Service endpoints (exact platform paths from the WSDL).
const (
	EndpointActivityManager = SvcsHost + "/ActivityPlatform/ActivityManager.svc"
	EndpointDeviceManager   = SvcsHost + "/HarmonyPlatform/DeviceManager.svc"
	EndpointButtonMapping   = SvcsHost + "/UserButtonMappingPlatform/UserButtonMappingManager.svc"
	EndpointCompileManager  = SvcsHost + "/SyncPlatform/CompileManager.svc"
	EndpointRemoteManager   = SvcsHost + "/RemotePlatform/RemoteManager.svc"
	EndpointAccountManager  = SvcsHost + "/HarmonyPlatform/AccountManager.svc"
	EndpointAuthentication  = SvcsHost + "/HarmonyPlatform/AuthenticationService.svc" // legacy SOAP login; unused

	// Auth (cookie sign-in — the current, working flow).
	URLMartiniLIPLogin  = SetupHost + "/martiniweb/account/ProceedWithLIPLogin?provider=hp&state=&toucheck=True"
	URLMartiniTestLogin = SetupHost + "/martiniweb/Home/TestMWLoginUser" // 401 fallback (legacy accounts)
	URLSignIn           = SvcsHost + "/CompositeSecurityServices/Security.svc/json2/signin"
)

// SOAPAction header values (what WCF dispatches on), per operation.
const (
	ActionGetButtonMaps         = TempuriNS + "IUserButtonMappingManager/GetButtonMaps"
	ActionSaveButtonMaps        = TempuriNS + "IUserButtonMappingManager/SaveButtonMaps"
	ActionGetActivities         = TempuriNS + "IActivityManager/GetActivities"
	ActionSaveActivities        = TempuriNS + "IActivityManager/SaveActivities"
	ActionGetCommands           = TempuriNS + "IDeviceManager/GetCommands"
	ActionGetDevices            = TempuriNS + "IDeviceManager/GetDevices"
	ActionUpdateMyData          = TempuriNS + "IDeviceManager/UpdateMyData"
	ActionStartCompileLocale    = TempuriNS + "ICompileManager/StartCompileWithLocale"
	ActionIsUserConfigChanged   = TempuriNS + "ICompileManager/IsUserConfigChanged"
	ActionIsRemoteSyncRequired  = TempuriNS + "ICompileManager/IsRemoteSyncRequired"
	ActionSetRemoteSyncRequired = TempuriNS + "IRemoteManager/SetRemoteSyncRequired"
	ActionGetSyncStatus         = TempuriNS + "IRemoteManager/GetSyncStatus"
	ActionRegisterSuccessSync   = TempuriNS + "IRemoteManager/RegisterSuccessfulSync"
)

// DataContract namespaces for the DTO payloads (from the WSDL ns* prefixes; match the
// decompiled DataContract attributes).
const (
	DCActivity          = "http://schemas.datacontract.org/2004/07/Logitech.Harmony.Services.DataContract.Activity"
	DCButtonMapping     = "http://schemas.datacontract.org/2004/07/Logitech.Harmony.Services.DataContract.ButtonMapping"
	DCUserButtonMapping = "http://schemas.datacontract.org/2004/07/Logitech.Harmony.Services.DataContract.UserButtonMapping"
	DCAccount           = "http://schemas.datacontract.org/2004/07/Logitech.Harmony.Services.DataContract.Account"
	NSArrays            = "http://schemas.microsoft.com/2003/10/Serialization/Arrays"
	NSSerialization     = "http://schemas.microsoft.com/2003/10/Serialization/"
)
