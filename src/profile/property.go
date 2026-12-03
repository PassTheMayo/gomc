package profile

import "main/src/protocol"

// maxProperties is how many properties a profile may have.
const maxProperties = 16

// Property is a signed profile attribute, such as the player's skin textures.
type Property struct {
	Name      string `json:"name"`
	Value     string `json:"value"`
	Signature string `json:"signature,omitempty"`
}

// WriteProperties writes profile properties as the protocol does.
func WriteProperties(w *protocol.Writer, props []Property) {
	protocol.WriteList(w, props, func(prop Property) {
		w.String(prop.Name)
		w.String(prop.Value)
		w.Bool(prop.Signature != "")

		if prop.Signature != "" {
			w.String(prop.Signature)
		}
	})
}

// ReadProperties reads profile properties as the protocol writes them.
func ReadProperties(r *protocol.Reader) []Property {
	return protocol.ReadList(r, maxProperties, func() Property {
		prop := Property{Name: r.String(64), Value: r.String(32767)}

		if r.Bool() {
			prop.Signature = r.String(1024)
		}

		return prop
	})
}
