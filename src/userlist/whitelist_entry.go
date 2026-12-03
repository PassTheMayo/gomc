package userlist

import (
	"time"

	"main/src/uuid"
)

// WhitelistEntry lets a player join while the whitelist is on. It is an
// entry of whitelist.json.
type WhitelistEntry struct {
	UUID uuid.UUID `json:"uuid"`
	Name string    `json:"name"`
}

// Key implements Entry.
func (e WhitelistEntry) Key() string {
	return e.UUID.String()
}

// Expired implements Entry: whitelist entries never expire.
func (e WhitelistEntry) Expired(time.Time) bool {
	return false
}

func (e WhitelistEntry) valid() bool {
	return e.UUID != uuid.UUID{} && e.Name != ""
}

func (e WhitelistEntry) normalized(time.Time) Entry {
	return e
}
