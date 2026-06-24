package harmony

import (
	"bytes"
	"encoding/xml"
	"fmt"
)

// editButtonCommand performs a byte-precise, fidelity-preserving edit of a button's command in a
// raw GetButtonMaps response: within the AbstractButtonMap whose <ButtonMapIdentifier> equals
// mapIdentifier, it finds the AbstractRemoteButton whose <ButtonKey> equals buttonKey and
// replaces its primary <ButtonAction>'s <CommandName> text with newCommand — leaving every other
// byte of the document untouched. This is the only safe way to write to the un-rebuildable config
// without modeling every field (the read DTOs are intentionally lossy). It requires exactly one
// match; zero or many is an error.
func editButtonCommand(raw []byte, mapIdentifier, buttonKey, newCommand string) ([]byte, error) {
	dec := xml.NewDecoder(bytes.NewReader(raw))

	var stack []string // local-name element stack
	var curMapIdent, curButtonKey string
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
			case "AbstractButtonMap":
				curMapIdent = ""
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
			switch top() {
			case "ButtonMapIdentifier":
				curMapIdent += string(t)
			case "ButtonKey":
				curButtonKey += string(t)
			}
		case xml.EndElement:
			name := t.Name.Local
			if name == "CommandName" && capturing {
				tentEnd = off // position just before "</CommandName>" == end of text
				capturing = false
			}
			if name == "AbstractRemoteButton" && curMapIdent == mapIdentifier && curButtonKey == buttonKey && tentStart >= 0 {
				spliceStart, spliceEnd = tentStart, tentEnd
				matches++
			}
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}

	if matches == 0 {
		return nil, fmt.Errorf("harmony: no button %q in map %q (cannot edit)", buttonKey, mapIdentifier)
	}
	if matches > 1 {
		return nil, fmt.Errorf("harmony: button %q in map %q is ambiguous (%d matches)", buttonKey, mapIdentifier, matches)
	}

	var b bytes.Buffer
	b.Write(raw[:spliceStart])
	xml.EscapeText(&b, []byte(newCommand))
	b.Write(raw[spliceEnd:])
	return b.Bytes(), nil
}
