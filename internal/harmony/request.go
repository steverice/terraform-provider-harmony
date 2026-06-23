package harmony

import (
	"encoding/xml"
	"fmt"
	"strings"
)

// remoteIDRequest is the SOAP body for a RemoteId-wrapped scalar operation. XMLName carries
// the operation element (set per call, in the tempuri.org namespace); RemoteID is the
// <remoteId> parameter wrapping the hub's <Id>.
type remoteIDRequest struct {
	XMLName  xml.Name
	RemoteID remoteIDValue `xml:"remoteId"`
}

// remoteIDValue is the RemoteId ID-wrapper DataContract. Its <Id> member sits in the
// DCRemoteID namespace (byte-level value flagged for PoC validation; see contract.go).
type remoteIDValue struct {
	ID string `xml:"http://schemas.datacontract.org/2004/07/Logitech.Harmony.Services.DataContract.Account Id"`
}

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

// stringList serializes a WCF List<string> parameter: each item is a <string> in the
// Microsoft serialization Arrays namespace.
type stringList struct {
	Items []string `xml:"http://schemas.microsoft.com/2003/10/Serialization/Arrays string"`
}

// getButtonMapsRequest is the SOAP body for UserButtonMappingManager.GetButtonMaps. The full
// op takes (deviceIds, activityIds, remoteSkinId, accountId, surfaceId); v1 filters by
// activity only and lets the session/defaults cover the rest. The omitted parameters and the
// exact parameter element names are flagged for live validation at PoC time (design spec §7).
type getButtonMapsRequest struct {
	XMLName     xml.Name
	ActivityIDs stringList `xml:"activityIds"`
}

// buildGetButtonMapsRequest builds the GetButtonMaps body filtered to a single activity.
func buildGetButtonMapsRequest(activityID string) (string, error) {
	req := getButtonMapsRequest{
		XMLName:     xml.Name{Space: TempuriNS, Local: "GetButtonMaps"},
		ActivityIDs: stringList{Items: []string{activityID}},
	}
	out, err := xml.Marshal(req)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// setRemoteSyncRequest is the SOAP body for SetRemoteSyncRequired(remoteId, syncRequired).
// Operation parameters serialize in signature order (not alphabetical), so RemoteID precedes
// Required. The <syncRequired> parameter element name is best-derived and flagged for live
// validation at PoC time (design spec §7).
type setRemoteSyncRequest struct {
	XMLName  xml.Name
	RemoteID remoteIDValue `xml:"remoteId"`
	Required bool          `xml:"syncRequired"`
}

// buildSetRemoteSyncRequest builds the body for RemoteManager.SetRemoteSyncRequired: flip
// the hub's server-side sync-required flag so the hub pulls the freshly compiled config.
func buildSetRemoteSyncRequest(remoteID string, required bool) (string, error) {
	req := setRemoteSyncRequest{
		XMLName:  xml.Name{Space: TempuriNS, Local: "SetRemoteSyncRequired"},
		RemoteID: remoteIDValue{ID: remoteID},
		Required: required,
	}
	out, err := xml.Marshal(req)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// buildRemoteIDRequest builds the body fragment for the RemoteId-wrapped scalar ops
// (IsRemoteSyncRequired, IsUserConfigChanged, GetSyncStatus, StartCompile, ...). The op
// argument is the WCF operation name; remoteID is the hub's remote id.
func buildRemoteIDRequest(op, remoteID string) (string, error) {
	req := remoteIDRequest{
		XMLName:  xml.Name{Space: TempuriNS, Local: op},
		RemoteID: remoteIDValue{ID: remoteID},
	}
	out, err := xml.Marshal(req)
	if err != nil {
		return "", err
	}
	return string(out), nil
}
