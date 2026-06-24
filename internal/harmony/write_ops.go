package harmony

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// editButtonCommand performs a byte-precise, fidelity-preserving edit of a button's command in a
// raw GetButtonMaps response: within the AbstractButtonMap whose <ButtonMapIdentifier> equals
// mapIdentifier, it finds the AbstractRemoteButton whose <ButtonKey> equals buttonKey and
// replaces its primary <ButtonAction>'s <CommandName> text with newCommand — leaving every other
// byte of the document untouched. This is the only safe way to write to the un-rebuildable config
// without modeling every field (the read DTOs are intentionally lossy). It requires exactly one
// match; zero or many is an error.
func editCommandInMap(inner []byte, buttonKey, newCommand string) ([]byte, error) {
	return editButtonAction(inner, buttonKey, "", newCommand)
}

// editButtonAction performs byte-precise, fidelity-preserving edits of a button's primary
// ButtonAction in a raw map's inner XML: within the AbstractRemoteButton whose <ButtonKey> equals
// buttonKey, it can retarget the command (CommandName text, when newCommand != "") and/or the
// target device (the ButtonAction's direct <DeviceId>'s <Value> text, when newDevice != "") —
// leaving every other byte untouched (FunctionId, double/long-press actions, all other buttons).
// Only the PRIMARY <ButtonAction> is touched (not ButtonDoublePressAction/ButtonLongPressAction).
// Requires exactly one button match; zero or many is an error.
func editButtonAction(inner []byte, buttonKey, newDevice, newCommand string) ([]byte, error) {
	dec := xml.NewDecoder(bytes.NewReader(inner))

	var stack []string // local-name element stack
	var curButtonKey string
	// tentative text ranges for the current button's primary action (reset per button).
	var cmdStart, cmdEnd int64 = -1, -1
	var devStart, devEnd int64 = -1, -1
	var capCmd, capDev bool
	// committed ranges for the matched button.
	var cmdS, cmdE, devS, devE int64 = -1, -1, -1, -1
	matches := 0

	at := func(depth int) string { // element name `depth` levels from the top (0 = top)
		if i := len(stack) - 1 - depth; i >= 0 {
			return stack[i]
		}
		return ""
	}

	for {
		off := dec.InputOffset()
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			name := t.Name.Local
			parent := at(0)
			grand := at(1)
			stack = append(stack, name)
			switch name {
			case "AbstractRemoteButton":
				curButtonKey = ""
				cmdStart, cmdEnd, devStart, devEnd = -1, -1, -1, -1
			case "CommandName":
				if parent == "ButtonAction" {
					cmdStart, capCmd = dec.InputOffset(), true
				}
			case "Value":
				// the primary ButtonAction's direct DeviceId Value (not FunctionId, not nested actions).
				if parent == "DeviceId" && grand == "ButtonAction" {
					devStart, capDev = dec.InputOffset(), true
				}
			}
		case xml.CharData:
			if at(0) == "ButtonKey" {
				curButtonKey += string(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "CommandName":
				if capCmd {
					cmdEnd, capCmd = off, false
				}
			case "Value":
				if capDev {
					devEnd, capDev = off, false
				}
			case "AbstractRemoteButton":
				if curButtonKey == buttonKey {
					cmdS, cmdE, devS, devE = cmdStart, cmdEnd, devStart, devEnd
					matches++
				}
			}
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}

	if matches == 0 {
		return nil, fmt.Errorf("harmony: no button %q in map (cannot edit)", buttonKey)
	}
	if matches > 1 {
		return nil, fmt.Errorf("harmony: button %q is ambiguous (%d matches)", buttonKey, matches)
	}

	// Collect the requested splices, then apply them in ascending offset order.
	type splice struct {
		start, end int64
		text       string
	}
	var splices []splice
	if newCommand != "" {
		if cmdS < 0 {
			return nil, fmt.Errorf("harmony: button %q has no primary CommandName to set", buttonKey)
		}
		splices = append(splices, splice{cmdS, cmdE, newCommand})
	}
	if newDevice != "" {
		if devS < 0 {
			return nil, fmt.Errorf("harmony: button %q primary action has no target DeviceId to retarget", buttonKey)
		}
		splices = append(splices, splice{devS, devE, newDevice})
	}
	if len(splices) == 2 && splices[0].start > splices[1].start {
		splices[0], splices[1] = splices[1], splices[0]
	}

	var b bytes.Buffer
	var pos int64
	for _, s := range splices {
		b.Write(inner[pos:s.start])
		xml.EscapeText(&b, []byte(s.text))
		pos = s.end
	}
	b.Write(inner[pos:])
	return b.Bytes(), nil
}

// extractButtonMap returns the inner XML (the bytes between the open/close tags) and the
// xsi:type of the AbstractButtonMap for the given device — matched by the map's direct-child
// <DeviceId> Value (stable across saves; the ButtonMapIdentifier goes nil once a device map is
// saved as a user override). The returned content is verbatim, preserving every field.
func extractButtonMap(raw []byte, deviceID string) (inner []byte, itype string, err error) {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	var stack []string
	var curDevice, curItype string
	var innerStart int64 = -1
	var foundStart, foundEnd int64 = -1, -1
	var foundItype string
	for {
		off := dec.InputOffset()
		tok, e := dec.Token()
		if e != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			stack = append(stack, t.Name.Local)
			if t.Name.Local == "AbstractButtonMap" {
				curDevice = ""
				innerStart = dec.InputOffset() // just after the open tag
				curItype = ""
				for _, a := range t.Attr {
					if a.Name.Local == "type" && a.Name.Space == xsiNS {
						curItype = a.Value
					}
				}
			}
		case xml.CharData:
			// the map's direct <DeviceId><Value> — stack tail is AbstractButtonMap/DeviceId/Value.
			if n := len(stack); n >= 3 && stack[n-1] == "Value" && stack[n-2] == "DeviceId" && stack[n-3] == "AbstractButtonMap" {
				curDevice += string(t)
			}
		case xml.EndElement:
			if t.Name.Local == "AbstractButtonMap" && curDevice == deviceID && innerStart >= 0 {
				foundStart, foundEnd, foundItype = innerStart, off, curItype
			}
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}
	if foundStart < 0 {
		return nil, "", fmt.Errorf("harmony: button map for device %q not found", deviceID)
	}
	return raw[foundStart:foundEnd], foundItype, nil
}

// extractActivity returns the inner XML of the <Activity> whose direct-child <Id> Value equals
// activityID — verbatim, for reposting inside a SaveActivities request.
func extractActivity(raw []byte, activityID string) ([]byte, error) {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	var stack []string
	var curID string
	var innerStart, foundStart, foundEnd int64 = -1, -1, -1
	for {
		off := dec.InputOffset()
		tok, e := dec.Token()
		if e != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			stack = append(stack, t.Name.Local)
			if t.Name.Local == "Activity" {
				curID = ""
				innerStart = dec.InputOffset()
			}
		case xml.CharData:
			// the activity's direct <Id><Value> — stack tail is Activity/Id/Value.
			if n := len(stack); n >= 3 && stack[n-1] == "Value" && stack[n-2] == "Id" && stack[n-3] == "Activity" {
				curID += string(t)
			}
		case xml.EndElement:
			if t.Name.Local == "Activity" && curID == activityID && innerStart >= 0 {
				foundStart, foundEnd = innerStart, off
			}
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}
	if foundStart < 0 {
		return nil, fmt.Errorf("harmony: activity %q not found", activityID)
	}
	return raw[foundStart:foundEnd], nil
}

// editTopLevelField splices the text of a top-level element (a direct child of the activity, e.g.
// <Name> or <ActivityOrder>) in the activity's inner content, leaving every other byte untouched.
// It targets only the top-level element (parent is the fragment root), so a same-named nested
// element (e.g. SelectedInput's <Name>) is not affected. Requires exactly one match.
func editTopLevelField(inner []byte, element, newValue string) ([]byte, error) {
	dec := xml.NewDecoder(bytes.NewReader(inner))
	var stack []string
	var capturing bool
	var tentStart, spliceStart, spliceEnd int64 = -1, -1, -1
	matches := 0
	for {
		off := dec.InputOffset()
		tok, e := dec.Token()
		if e != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			topLevel := len(stack) == 0
			stack = append(stack, t.Name.Local)
			if t.Name.Local == element && topLevel {
				tentStart = dec.InputOffset()
				capturing = true
			}
		case xml.EndElement:
			if t.Name.Local == element && capturing {
				spliceStart, spliceEnd = tentStart, off
				capturing = false
				matches++
			}
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}
	if matches != 1 {
		return nil, fmt.Errorf("harmony: top-level <%s> matched %d times (want 1)", element, matches)
	}
	var b bytes.Buffer
	b.Write(inner[:spliceStart])
	xml.EscapeText(&b, []byte(newValue))
	b.Write(inner[spliceEnd:])
	return b.Bytes(), nil
}

// ActivityEdit is a set of top-level field changes for one activity (e.g. Name, ActivityOrder).
type ActivityEdit map[string]string

// RoleEdit is a change to one of an activity's roles, identified by its subtype (Type, e.g.
// DisplayActivityRole). Empty/nil fields are left unchanged: Device retargets the role's device,
// SelectedInput retargets the input (its Id), and the power orders set the on/off sequence.
type RoleEdit struct {
	Type          string
	Device        string
	SelectedInput string
	PowerOnOrder  *int
	PowerOffOrder *int
}

// editActivityRole performs byte-precise, fidelity-preserving edits of one role within an
// activity's inner XML: it finds the AbstractActivityRole whose xsi:type local name equals e.Type
// and splices the requested fields — the role's direct DeviceId Value, its SelectedInput's Id
// Value, and/or PowerOnOrder/PowerOffOrder — leaving the role's own Id, sibling roles, and every
// other byte untouched. Requires exactly one role of that type.
func editActivityRole(inner []byte, e RoleEdit) ([]byte, error) {
	dec := xml.NewDecoder(bytes.NewReader(inner))
	var stack []string
	var inRole bool
	// tentative ranges within the target role (reset when the role starts).
	var devS, devE, inS, inE, onS, onE, offS, offE int64 = -1, -1, -1, -1, -1, -1, -1, -1
	var capDev, capIn, capOn, capOff bool
	// committed ranges for the matched role.
	var fDev, fDevE, fIn, fInE, fOn, fOnE, fOff, fOffE int64 = -1, -1, -1, -1, -1, -1, -1, -1
	matches := 0

	at := func(d int) string {
		if i := len(stack) - 1 - d; i >= 0 {
			return stack[i]
		}
		return ""
	}
	for {
		off := dec.InputOffset()
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			name := t.Name.Local
			parent, grand := at(0), at(1)
			if name == "AbstractActivityRole" {
				// Match the xsi:type by attribute local name — the extracted activity fragment has
				// no xmlns:i declaration, so the prefix won't resolve to the xsi namespace.
				var itype string
				for _, a := range t.Attr {
					if a.Name.Local == "type" {
						itype = stripNSPrefix(a.Value)
					}
				}
				inRole = itype == e.Type
				if inRole {
					devS, devE, inS, inE, onS, onE, offS, offE = -1, -1, -1, -1, -1, -1, -1, -1
				}
			}
			if inRole {
				switch {
				case name == "Value" && parent == "DeviceId" && grand == "AbstractActivityRole":
					devS, capDev = dec.InputOffset(), true
				case name == "Value" && parent == "Id" && grand == "SelectedInput":
					inS, capIn = dec.InputOffset(), true
				case name == "PowerOnOrder" && parent == "AbstractActivityRole":
					onS, capOn = dec.InputOffset(), true
				case name == "PowerOffOrder" && parent == "AbstractActivityRole":
					offS, capOff = dec.InputOffset(), true
				}
			}
			stack = append(stack, name)
		case xml.EndElement:
			switch t.Name.Local {
			case "Value":
				if capDev {
					devE, capDev = off, false
				} else if capIn {
					inE, capIn = off, false
				}
			case "PowerOnOrder":
				if capOn {
					onE, capOn = off, false
				}
			case "PowerOffOrder":
				if capOff {
					offE, capOff = off, false
				}
			case "AbstractActivityRole":
				if inRole {
					fDev, fDevE, fIn, fInE, fOn, fOnE, fOff, fOffE = devS, devE, inS, inE, onS, onE, offS, offE
					matches++
					inRole = false
				}
			}
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}

	if matches == 0 {
		return nil, fmt.Errorf("harmony: activity has no %q role to edit", e.Type)
	}
	if matches > 1 {
		return nil, fmt.Errorf("harmony: role %q is ambiguous (%d matches)", e.Type, matches)
	}

	type splice struct {
		start, end int64
		text       string
	}
	var splices []splice
	add := func(s, en int64, text, field string) error {
		if s < 0 {
			return fmt.Errorf("harmony: role %q has no %s to set", e.Type, field)
		}
		splices = append(splices, splice{s, en, text})
		return nil
	}
	if e.Device != "" {
		if err := add(fDev, fDevE, e.Device, "DeviceId"); err != nil {
			return nil, err
		}
	}
	if e.SelectedInput != "" {
		if err := add(fIn, fInE, e.SelectedInput, "SelectedInput"); err != nil {
			return nil, err
		}
	}
	if e.PowerOnOrder != nil {
		if err := add(fOn, fOnE, strconv.Itoa(*e.PowerOnOrder), "PowerOnOrder"); err != nil {
			return nil, err
		}
	}
	if e.PowerOffOrder != nil {
		if err := add(fOff, fOffE, strconv.Itoa(*e.PowerOffOrder), "PowerOffOrder"); err != nil {
			return nil, err
		}
	}
	sort.Slice(splices, func(i, j int) bool { return splices[i].start < splices[j].start })

	var b bytes.Buffer
	var pos int64
	for _, s := range splices {
		b.Write(inner[pos:s.start])
		xml.EscapeText(&b, []byte(s.text))
		pos = s.end
	}
	b.Write(inner[pos:])
	return b.Bytes(), nil
}

// UpdateActivity applies top-level field edits (and optional role edits) to an existing activity
// via the full-fidelity raw round-trip: read raw SimpleGetActivities, splice each top-level field
// and each role in place, repost the single activity via SaveActivities(accountId, {activity}).
// Gated by requireWrites.
func (c *Client) UpdateActivity(activityID string, edits ActivityEdit, roles ...RoleEdit) error {
	if err := c.requireWrites(); err != nil {
		return err
	}
	raw, err := c.getActivitiesRaw()
	if err != nil {
		return err
	}
	inner, err := extractActivity(raw, activityID)
	if err != nil {
		return err
	}
	for field, val := range edits {
		if inner, err = editTopLevelField(inner, field, val); err != nil {
			return err
		}
	}
	for _, r := range roles {
		if inner, err = editActivityRole(inner, r); err != nil {
			return err
		}
	}
	h, err := c.household()
	if err != nil {
		return err
	}
	body := buildSaveActivitiesRequest(h.AccountID, inner)
	_, err = c.soapCall(EndpointActivityManager, ActionSaveActivities, body)
	return err
}

// buildSaveActivitiesRequest wraps one activity's inner content into a SaveActivities request:
// the accountId Id-wrapper + an <activities> collection with a single <Activity> (the edited map).
func buildSaveActivitiesRequest(accountID string, activityInner []byte) string {
	return fmt.Sprintf(`<SaveActivities xmlns="%s"><accountId>%s</accountId>`+
		`<activities xmlns:i="%s" xmlns:a="%s"><a:Activity>%s</a:Activity></activities></SaveActivities>`,
		TempuriNS, idValueXML(accountID), xsiNS, DCActivity, string(activityInner))
}

// ButtonEdit is one button binding change to apply to a device's map: the command, and optionally
// a different target device (cross-device retarget — empty Device means leave the target as-is).
type ButtonEdit struct {
	ButtonKey string
	Command   string
	Device    string
}

// UpdateButtonCommands applies command changes to a device's button map via the full-fidelity
// raw round-trip: fetch the raw GetButtonMaps, splice each edited button's CommandName in place
// (preserving every other field), fill the surface ids, and persist with SaveButtonMaps. This is
// the safe production write path — it never reconstructs the lossy DTO. Gated by requireWrites.
func (c *Client) UpdateButtonCommands(deviceID string, edits []ButtonEdit) error {
	if err := c.requireWrites(); err != nil {
		return err
	}
	raw, err := c.getButtonMapsRaw()
	if err != nil {
		return err
	}
	inner, itype, err := extractButtonMap(raw, deviceID)
	if err != nil {
		return err
	}
	for _, e := range edits {
		if inner, err = editButtonAction(inner, e.ButtonKey, e.Device, e.Command); err != nil {
			return err
		}
	}
	h, err := c.household()
	if err != nil {
		return err
	}
	body := buildSaveButtonMapsRequest(setSurfaceIDs(inner, h.SurfaceID), itype)
	_, err = c.soapCall(EndpointButtonMapping, ActionSaveButtonMaps, body)
	return err
}

// RestoreButtonMapsToDefault restores the given user button-map overrides to their system default
// — the op the MyHarmony UI's "Restore Default" invokes (RestoreToDefaultButtonMaps with the maps'
// ButtonMapIds), recovered from the decompiled client. Each id is the persisted ButtonMapId of a
// user override (from ButtonMap.ButtonMapID, not the ButtonMapIdentifier). Gated by requireWrites.
func (c *Client) RestoreButtonMapsToDefault(buttonMapIDs []string) error {
	if err := c.requireWrites(); err != nil {
		return err
	}
	_, err := c.soapCall(EndpointButtonMapping, ActionRestoreToDefaultButtonMaps, buildRestoreToDefaultButtonMapsRequest(buttonMapIDs))
	return err
}

// buildRestoreToDefaultButtonMapsRequest builds RestoreToDefaultButtonMaps(buttonMapIds), an
// ObservableCollection<AbstractId>: each item is an AbstractId discriminated (i:type) as the
// concrete ButtonMapId — the same polymorphic-id shape GetButtonMaps uses for deviceIds.
func buildRestoreToDefaultButtonMapsRequest(buttonMapIDs []string) string {
	var items strings.Builder
	for _, id := range buttonMapIDs {
		items.WriteString(fmt.Sprintf(
			`<AbstractId xmlns="%s" i:type="x:ButtonMapId"><IsPersisted>true</IsPersisted><Value i:type="d:long">%s</Value></AbstractId>`,
			DCCommon, escapeXML(id)))
	}
	return fmt.Sprintf(`<RestoreToDefaultButtonMaps xmlns="%s" xmlns:i="%s" xmlns:d="%s" xmlns:x="%s">`+
		`<buttonMapIds>%s</buttonMapIds></RestoreToDefaultButtonMaps>`,
		TempuriNS, xsiNS, xsdNS, DCCommon, items.String())
}

// setSurfaceIDs fills a device map's nil <ButtonMapSurfaceId>/<SurfaceId> Id-wrappers with the
// surface id, as an Id{IsPersisted,Value} matching the populated RemoteId/DeviceId form. The read
// returns these i:nil on a device map; SaveButtonMaps rejects that (fault 2001) — congruity sets
// them before saving. Operates on the extracted map inner content (a:-prefixed).
func setSurfaceIDs(inner []byte, surfaceID string) []byte {
	for _, field := range []string{"ButtonMapSurfaceId", "SurfaceId"} {
		re := regexp.MustCompile(`<a:` + field + `\b[^>]*/>`)
		repl := fmt.Sprintf(`<a:%s xmlns:b="%s"><b:IsPersisted>true</b:IsPersisted>`+
			`<b:Value i:type="d:long" xmlns:d="%s">%s</b:Value></a:%s>`,
			field, DCCommon, xsdNS, surfaceID, field)
		inner = re.ReplaceAll(inner, []byte(repl))
	}
	return inner
}

// buildSaveButtonMapsRequest wraps one button map's inner content into a SaveButtonMaps request
// — the op that PERSISTS a user button override (congruity: ButtonMaps.AbstractButtonMap = map →
// SaveButtonMaps). The ButtonMaps wrapper's member is <AbstractButtonMap> in the UserButtonMapping
// namespace, carrying the map's i:type discriminator; the inner content is the verbatim map body.
func buildSaveButtonMapsRequest(inner []byte, itype string) string {
	return fmt.Sprintf(`<SaveButtonMaps xmlns="%s">`+
		`<buttonMaps xmlns:i="%s" xmlns:a="%s">`+
		`<a:AbstractButtonMap i:type="%s">%s</a:AbstractButtonMap>`+
		`</buttonMaps></SaveButtonMaps>`,
		TempuriNS, xsiNS, DCUserButtonMapping, itype, string(inner))
}
