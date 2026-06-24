package harmony

import (
	"encoding/xml"
	"fmt"
	"strings"
)

// buildEmptyRequest builds a parameterless operation body (<Op xmlns="tempuri"/>). The
// session cookie established by Login scopes the read to the owner's account, so the
// no-arg read ops carry no parameters. Whether a given read in fact needs an account/remote
// id is flagged for live validation at PoC time (design spec §7).
func buildEmptyRequest(op string) (string, error) {
	out, err := xml.Marshal(struct {
		XMLName xml.Name
	}{XMLName: xml.Name{Space: TempuriNS, Local: op}})
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// XML Schema namespaces used to declare polymorphic member types on the wire.
const (
	xsiNS = "http://www.w3.org/2001/XMLSchema-instance"
	xsdNS = "http://www.w3.org/2001/XMLSchema"
)

// idValueXML renders an Id-wrapper's <Value> the way the service expects it: in the shared
// Common.Contracts.Data namespace and carrying i:type="long" (Value is a polymorphic member,
// so the type must be declared — confirmed from the live GetMyHousehold response). id is the
// numeric entity id.
func idValueXML(id string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(id))
	return fmt.Sprintf(`<Value xmlns="%s" xmlns:i="%s" xmlns:d="%s" i:type="d:long">%s</Value>`,
		DCCommon, xsiNS, xsdNS, b.String())
}

// buildGetDevicesRequest builds DeviceManager.GetDevices(deviceIds): the deviceIds parameter
// is a list of Id wrappers (one per device, from the household). The deviceIds collection and
// its DeviceId items sit in the Common.Contracts.Data namespace; each Value carries i:type.
func buildGetDevicesRequest(deviceIDs []string) (string, error) {
	var items strings.Builder
	for _, id := range deviceIDs {
		var v strings.Builder
		xml.EscapeText(&v, []byte(id))
		// Each DeviceId (an Id wrapper) sits in the Common.Contracts.Data namespace; the
		// deviceIds part accessor itself inherits tempuri (matching the working accountId call).
		// Member order is alphabetical (DataContract): IsPersisted before Value.
		items.WriteString(fmt.Sprintf(
			`<DeviceId xmlns="%s"><IsPersisted>true</IsPersisted><Value i:type="d:long">%s</Value></DeviceId>`,
			DCCommon, v.String()))
	}
	return fmt.Sprintf(`<GetDevices xmlns="%s"><deviceIds xmlns:i="%s" xmlns:d="%s">%s</deviceIds></GetDevices>`,
		TempuriNS, xsiNS, xsdNS, items.String()), nil
}

// buildSimpleGetActivitiesRequest builds the account-scoped activities read request:
// UserAccountDirector.SimpleGetActivities(accountId), accountId an Id wrapper (RPC-style).
func buildSimpleGetActivitiesRequest(accountID string) (string, error) {
	return fmt.Sprintf(`<SimpleGetActivities xmlns="%s"><accountId>%s</accountId></SimpleGetActivities>`,
		TempuriNS, idValueXML(accountID)), nil
}

// escapeXML returns s with XML special characters escaped for use in element text.
func escapeXML(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

// buildGetButtonMapsRequest builds UserButtonMappingManager.GetButtonMaps(deviceIds,
// activityIds, remoteSkinId, accountId, surfaceId) — per the WSDL's 5-part signature, all from
// the GetMyHousehold bootstrap. deviceIds is an abstractIds collection of AbstractId items,
// each an Id wrapper typed (i:type) as the concrete DeviceId; activityIds is left nil (read all
// maps for the devices); skin/surface are plain strings; accountId is an Id wrapper. Matches
// congruity's GetButtonMaps call.
func buildGetButtonMapsRequest(deviceIDs []string, skinID, accountID, surfaceID string) (string, error) {
	var ids strings.Builder
	for _, id := range deviceIDs {
		ids.WriteString(fmt.Sprintf(
			`<AbstractId xmlns="%s" i:type="x:DeviceId"><IsPersisted>true</IsPersisted><Value i:type="d:long">%s</Value></AbstractId>`,
			DCCommon, escapeXML(id)))
	}
	// activityIds must be an EMPTY collection (<activityIds/>), NOT i:nil — the service faults
	// 1000 on a nil activityIds (confirmed live). Empty = no activity filter (all maps).
	return fmt.Sprintf(`<GetButtonMaps xmlns="%s" xmlns:i="%s" xmlns:d="%s" xmlns:x="%s">`+
		`<deviceIds>%s</deviceIds>`+
		`<activityIds/>`+
		`<remoteSkinId>%s</remoteSkinId>`+
		`<accountId>%s</accountId>`+
		`<surfaceId>%s</surfaceId>`+
		`</GetButtonMaps>`,
		TempuriNS, xsiNS, xsdNS, DCCommon, ids.String(),
		escapeXML(skinID), idValueXML(accountID), escapeXML(surfaceID)), nil
}

// buildRemoteIDRequest builds the body for a RemoteId-wrapped scalar op (IsRemoteSyncRequired,
// IsUserConfigChanged, GetSyncStatus, StartCompile, ...). remoteId is a RemoteId — an AbstractId
// in the Common.Contracts.Data namespace — so it is wired exactly like the (proven) accountId
// param: <Op xmlns="tempuri"><remoteId>{Id-wrapper Value}</remoteId></Op>. The earlier <Id>-in-
// Account-namespace shape faulted 1000; the signature + namespace were recovered from the
// decompiled client (RemoteId : AbstractId, ns Common.Contracts.Data).
func buildRemoteIDRequest(op, remoteID string) (string, error) {
	return fmt.Sprintf(`<%s xmlns="%s"><remoteId>%s</remoteId></%s>`, op, TempuriNS, idValueXML(remoteID), op), nil
}

// buildSetRemoteSyncRequest builds RemoteManager.SetRemoteSyncRequired(remoteId, isRemoteSyncRequired)
// — flip the hub's server-side sync-required flag so it pulls the freshly compiled config. The bool
// parameter is named isRemoteSyncRequired (recovered from the decompiled client), in signature order.
func buildSetRemoteSyncRequest(remoteID string, required bool) (string, error) {
	return fmt.Sprintf(`<SetRemoteSyncRequired xmlns="%s"><remoteId>%s</remoteId><isRemoteSyncRequired>%t</isRemoteSyncRequired></SetRemoteSyncRequired>`,
		TempuriNS, idValueXML(remoteID), required), nil
}

// buildStartCompileWithLocaleRequest builds CompileManager.StartCompileWithLocale(remoteId, localeId)
// — the locale-aware compile the client uses (the bare StartCompile(remoteId) overload faults 1000).
// remoteId is a RemoteId Id-wrapper; localeId is a plain string (e.g. the household's "en-US").
func buildStartCompileWithLocaleRequest(remoteID, localeID string) string {
	return fmt.Sprintf(`<StartCompileWithLocale xmlns="%s"><remoteId>%s</remoteId><localeId>%s</localeId></StartCompileWithLocale>`,
		TempuriNS, idValueXML(remoteID), escapeXML(localeID))
}

// buildRegisterSuccessfulSyncRequest builds RemoteManager.RegisterSuccessfulSync(accountId, remoteId)
// — both plain string parameters (recovered from the decompiled client), NOT Id wrappers.
func buildRegisterSuccessfulSyncRequest(accountID, remoteID string) string {
	return fmt.Sprintf(`<RegisterSuccessfulSync xmlns="%s"><accountId>%s</accountId><remoteId>%s</remoteId></RegisterSuccessfulSync>`,
		TempuriNS, escapeXML(accountID), escapeXML(remoteID))
}
