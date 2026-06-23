package harmony

import "encoding/xml"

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
