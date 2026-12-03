package userlist

import "time"

// IPBan bans an address from joining. It is an entry of banned-ips.json.
type IPBan struct {
	IP string `json:"ip"`
	Ban
}

// Key implements Entry.
func (b IPBan) Key() string {
	return b.IP
}

func (b IPBan) valid() bool {
	return b.IP != ""
}

func (b IPBan) normalized(now time.Time) Entry {
	b.Ban = b.normalizedBan(now)

	return b
}
