package userlist

import (
	"time"

	"main/src/uuid"
)

// UserBan bans a player, by UUID, from joining. It is an entry of
// banned-players.json.
type UserBan struct {
	UUID uuid.UUID `json:"uuid"`
	Name string    `json:"name"`
	Ban
}

// Key implements Entry.
func (b UserBan) Key() string {
	return b.UUID.String()
}

func (b UserBan) valid() bool {
	return b.UUID != uuid.UUID{} && b.Name != ""
}

func (b UserBan) normalized(now time.Time) Entry {
	b.Ban = b.normalizedBan(now)

	return b
}
