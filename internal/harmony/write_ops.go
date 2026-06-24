package harmony

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"regexp"
)

// editButtonCommand performs a byte-precise, fidelity-preserving edit of a button's command in a
// raw GetButtonMaps response: within the AbstractButtonMap whose <ButtonMapIdentifier> equals
// mapIdentifier, it finds the AbstractRemoteButton whose <ButtonKey> equals buttonKey and
// replaces its primary <ButtonAction>'s <CommandName> text with newCommand — leaving every other
// byte of the document untouched. This is the only safe way to write to the un-rebuildable config
// without modeling every field (the read DTOs are intentionally lossy). It requires exactly one
// match; zero or many is an error.
func editCommandInMap(inner []byte, buttonKey, newCommand string) ([]byte, error) {
	dec := xml.NewDecoder(bytes.NewReader(inner))

	var stack []string // local-name element stack
	var curButtonKey string
	var capturing bool                    // inside a target <ButtonAction>/<CommandName>
	var tentStart, tentEnd int64 = -1, -1 // byte range of the current button's command text
	var spliceStart, spliceEnd int64 = -1, -1
	matches := 0

	top := func() string {
		if len(stack) == 0 {
			return ""
		}
		return stack[len(stack)-1]
	}

	for {
		off := dec.InputOffset() // position before reading the next token
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			name := t.Name.Local
			parent := top()
			stack = append(stack, name)
			switch name {
			case "AbstractRemoteButton":
				curButtonKey = ""
				tentStart, tentEnd = -1, -1
			case "CommandName":
				if parent == "ButtonAction" {
					tentStart = dec.InputOffset() // just after "<...CommandName>"
					capturing = true
				}
			}
		case xml.CharData:
			if top() == "ButtonKey" {
				curButtonKey += string(t)
			}
		case xml.EndElement:
			name := t.Name.Local
			if name == "CommandName" && capturing {
				tentEnd = off // position just before "</CommandName>" == end of text
				capturing = false
			}
			if name == "AbstractRemoteButton" && curButtonKey == buttonKey && tentStart >= 0 {
				spliceStart, spliceEnd = tentStart, tentEnd
				matches++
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

	var b bytes.Buffer
	b.Write(inner[:spliceStart])
	xml.EscapeText(&b, []byte(newCommand))
	b.Write(inner[spliceEnd:])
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

// ButtonEdit is one button-command change to apply to a device's map.
type ButtonEdit struct {
	ButtonKey string
	Command   string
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
		if inner, err = editCommandInMap(inner, e.ButtonKey, e.Command); err != nil {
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
