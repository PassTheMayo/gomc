package userlist

import (
	"encoding/json"
	"time"
)

// timeLayout is how vanilla's lists write times: yyyy-MM-dd HH:mm:ss Z.
const timeLayout = "2006-01-02 15:04:05 -0700"

// forever is written for bans that never expire.
const forever = "forever"

// Time is a time in a list file, in the server's time zone. The zero Time
// stands for forever, or for a time the file left out or wrote badly.
type Time struct {
	time.Time
}

// MarshalJSON implements json.Marshaler. It is defined here so the embedded
// time's own JSON form isn't used.
func (t Time) MarshalJSON() ([]byte, error) {
	if t.IsZero() {
		return json.Marshal(forever)
	}

	return json.Marshal(t.Local().Format(timeLayout))
}

// UnmarshalJSON implements json.Unmarshaler. Like vanilla, a time that
// doesn't parse reads as missing rather than failing the whole list.
func (t *Time) UnmarshalJSON(data []byte) error {
	var s string
	t.Time = time.Time{}

	if json.Unmarshal(data, &s) != nil {
		return nil
	}

	if parsed, err := time.Parse(timeLayout, s); err == nil {
		t.Time = parsed
	}

	return nil
}
