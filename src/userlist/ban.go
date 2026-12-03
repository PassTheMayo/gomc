package userlist

import (
	"time"

	"main/src/text"
)

// unknownSource is the source of bans whose file doesn't name one.
const unknownSource = "(Unknown)"

// Ban records when, by whom and why something was banned, and when the ban
// ends, if it does. An empty Reason gives the default reason.
type Ban struct {
	Created Time   `json:"created"`
	Source  string `json:"source"`
	Expires Time   `json:"expires"`
	Reason  string `json:"reason,omitempty"`
}

// NewBan returns a ban made now by source that never ends.
func NewBan(source, reason string) Ban {
	return Ban{Created: Time{time.Now()}, Source: source, Reason: reason}
}

// Expired reports whether the ban has ended.
func (b Ban) Expired(now time.Time) bool {
	return !b.Expires.IsZero() && b.Expires.Before(now)
}

// ReasonMessage returns the reason shown to the banned player and in the
// ban list, like vanilla's getReasonMessage.
func (b Ban) ReasonMessage() text.Component {
	if b.Reason == "" {
		return text.Translatable("multiplayer.disconnect.banned.reason.default")
	}

	return text.Text(b.Reason)
}

// normalizedBan fills in what a file left out, like vanilla does: bans made
// at an unknown time count from now, by an unknown source.
func (b Ban) normalizedBan(now time.Time) Ban {
	if b.Created.IsZero() {
		b.Created = Time{now}
	}

	if b.Source == "" {
		b.Source = unknownSource
	}

	return b
}
