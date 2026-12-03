package packet

import (
	"maps"
	"slices"

	"main/src/protocol"
	"main/src/text"
)

// KeepAlive is exchanged periodically in both directions to detect dead
// connections.
type KeepAlive struct {
	ID int64
}

func (p *KeepAlive) Encode(w *protocol.Writer) { w.Long(p.ID) }
func (p *KeepAlive) Decode(r *protocol.Reader) { p.ID = r.Long() }

// Disconnect closes the connection with a reason shown to the player.
type Disconnect struct {
	Reason text.Component
}

func (p *Disconnect) Encode(w *protocol.Writer) { writeComponent(w, p.Reason) }
func (p *Disconnect) Decode(r *protocol.Reader) { p.Reason = readComponent(r) }

// CustomPayload carries plugin channel data, such as the server brand.
type CustomPayload struct {
	Channel string
	Data    []byte
}

func (p *CustomPayload) Encode(w *protocol.Writer) {
	w.String(p.Channel)
	w.Raw(p.Data)
}

func (p *CustomPayload) Decode(r *protocol.Reader) {
	p.Channel = r.String(32767)
	p.Data = r.Rest()
}

// ClientInformation reports the player's client settings. ModelCustomisation
// is a bit mask of the visible skin layers.
type ClientInformation struct {
	Locale             string
	ViewDistance       int8
	ChatVisibility     int32
	ChatColors         bool
	ModelCustomisation uint8
	MainHand           int32
	TextFiltering      bool
	AllowsListing      bool
	ParticleStatus     int32
}

func (p *ClientInformation) Encode(w *protocol.Writer) {
	w.String(p.Locale)
	w.Byte(p.ViewDistance)
	w.VarInt(p.ChatVisibility)
	w.Bool(p.ChatColors)
	w.UByte(p.ModelCustomisation)
	w.VarInt(p.MainHand)
	w.Bool(p.TextFiltering)
	w.Bool(p.AllowsListing)
	w.VarInt(p.ParticleStatus)
}

func (p *ClientInformation) Decode(r *protocol.Reader) {
	p.Locale = r.String(16)
	p.ViewDistance = r.Byte()
	p.ChatVisibility = r.VarInt()
	p.ChatColors = r.Bool()
	p.ModelCustomisation = r.UByte()
	p.MainHand = r.VarInt()
	p.TextFiltering = r.Bool()
	p.AllowsListing = r.Bool()
	p.ParticleStatus = r.VarInt()
}

// Built-in server link types, which the client labels in its own language.
const (
	LinkReportBug int32 = iota
	LinkCommunityGuidelines
	LinkSupport
	LinkStatus
	LinkFeedback
	LinkCommunity
	LinkWebsite
	LinkForums
	LinkNews
	LinkAnnouncements

	// LinkCustom marks a link labeled with its own text.
	LinkCustom int32 = -1
)

// ServerLink is a link in the pause menu. Type is a built-in link type, or
// LinkCustom to show Label instead.
type ServerLink struct {
	Type  int32
	Label text.Component
	URL   string
}

// ServerLinks sends the links shown in the pause menu.
type ServerLinks struct {
	Links []ServerLink
}

func (p *ServerLinks) Encode(w *protocol.Writer) {
	protocol.WriteList(w, p.Links, func(l ServerLink) {
		w.Bool(l.Type != LinkCustom)

		if l.Type != LinkCustom {
			w.VarInt(l.Type)
		} else {
			writeComponent(w, l.Label)
		}

		w.String(l.URL)
	})
}

func (p *ServerLinks) Decode(r *protocol.Reader) {
	p.Links = protocol.ReadList(r, r.Remaining(), func() ServerLink {
		l := ServerLink{Type: LinkCustom}

		if r.Bool() {
			l.Type = r.VarInt()
		} else {
			l.Label = readComponent(r)
		}

		l.URL = r.String(32767)

		return l
	})
}

// maxCookieSize is the largest cookie payload clients store and send back.
const maxCookieSize = 5120

// CookieResponse answers a cookie request with the cookie the client holds
// under Key, or a nil Payload when it holds none.
type CookieResponse struct {
	Key     string
	Payload []byte
}

func (p *CookieResponse) Encode(w *protocol.Writer) {
	w.String(p.Key)
	w.Bool(p.Payload != nil)

	if p.Payload != nil {
		w.ByteArray(p.Payload)
	}
}

func (p *CookieResponse) Decode(r *protocol.Reader) {
	p.Key = r.String(32767)

	if r.Bool() {
		p.Payload = r.ByteArray(maxCookieSize)
	}
}

// Limits of the details a server adds to client crash reports.
const (
	MaxReportDetails     = 32
	MaxReportDetailKey   = 128
	MaxReportDetailValue = 4096
)

// CustomReportDetails adds details to the crash reports of clients that
// crash while connected, under "Custom Server Details".
type CustomReportDetails struct {
	Details map[string]string
}

func (p *CustomReportDetails) Encode(w *protocol.Writer) {
	keys := slices.Sorted(maps.Keys(p.Details))

	protocol.WriteList(w, keys, func(k string) {
		w.String(k)
		w.String(p.Details[k])
	})
}

func (p *CustomReportDetails) Decode(r *protocol.Reader) {
	n := r.Length(MaxReportDetails)
	p.Details = make(map[string]string, n)

	for i := 0; i < n && r.Err() == nil; i++ {
		k := r.String(MaxReportDetailKey)
		p.Details[k] = r.String(MaxReportDetailValue)
	}
}

// Transfer tells the client to connect to another server, which it joins
// with the transfer intent.
type Transfer struct {
	Host string
	Port int32
}

func (p *Transfer) Encode(w *protocol.Writer) {
	w.String(p.Host)
	w.VarInt(p.Port)
}

func (p *Transfer) Decode(r *protocol.Reader) {
	p.Host = r.String(32767)
	p.Port = r.VarInt()
}
