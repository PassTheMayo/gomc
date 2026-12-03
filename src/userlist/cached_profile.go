package userlist

import (
	"strings"
	"time"

	"main/src/uuid"
)

// cachedProfileLifetime is how long the name cache remembers a profile after
// it last learned it.
const cachedProfileLifetime = 30 * 24 * time.Hour

// CachedProfile remembers which UUID a name belongs to, so commands can name
// players who aren't online. It is an entry of vanilla's usercache.json,
// keyed by the name in lower case, as names are looked up ignoring case.
type CachedProfile struct {
	UUID      uuid.UUID `json:"uuid"`
	Name      string    `json:"name"`
	ExpiresOn Time      `json:"expiresOn"`
}

// NewCachedProfile returns a cache entry for a profile learned now.
func NewCachedProfile(id uuid.UUID, name string) CachedProfile {
	return CachedProfile{UUID: id, Name: name, ExpiresOn: Time{time.Now().Add(cachedProfileLifetime)}}
}

// CacheKey returns the key a name is cached under.
func CacheKey(name string) string {
	return strings.ToLower(name)
}

// Key implements Entry.
func (p CachedProfile) Key() string {
	return CacheKey(p.Name)
}

// Expired implements Entry.
func (p CachedProfile) Expired(now time.Time) bool {
	return p.ExpiresOn.Before(now)
}

// valid skips entries without an expiry, like vanilla.
func (p CachedProfile) valid() bool {
	return p.UUID != uuid.UUID{} && p.Name != "" && !p.ExpiresOn.IsZero()
}

func (p CachedProfile) normalized(time.Time) Entry {
	return p
}
