package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"main/src/profile"
	"main/src/uuid"
)

// DefaultProfilesURL is Mojang's API for looking players up by name.
const DefaultProfilesURL = "https://api.mojang.com/users/profiles/minecraft/"

// ErrProfileNotFound is returned when no account has a name.
var ErrProfileNotFound = errors.New("auth: no account has that name")

// ProfileRepository looks accounts up by name, like vanilla's profile
// repository does for players who aren't online.
type ProfileRepository struct {
	BaseURL string
	HTTP    *http.Client
}

// NewProfileRepository returns a repository using Mojang's API.
func NewProfileRepository() *ProfileRepository {
	return &ProfileRepository{BaseURL: DefaultProfilesURL, HTTP: &http.Client{Timeout: 10 * time.Second}}
}

// FindByName returns the UUID and name, as the account spells it, of the
// account with a name, ignoring case.
func (r *ProfileRepository) FindByName(ctx context.Context, name string) (profile.GameProfile, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.BaseURL+url.PathEscape(strings.ToLower(name)), nil)

	if err != nil {
		return profile.GameProfile{}, err
	}

	res, err := r.HTTP.Do(req)

	if err != nil {
		return profile.GameProfile{}, err
	}

	defer res.Body.Close()

	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusNoContent, http.StatusNotFound:
		return profile.GameProfile{}, ErrProfileNotFound
	default:
		return profile.GameProfile{}, fmt.Errorf("auth: profile lookup returned %s", res.Status)
	}

	var body struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}

	if err = json.NewDecoder(res.Body).Decode(&body); err != nil {
		return profile.GameProfile{}, err
	}

	id, err := uuid.Parse(body.ID)

	if err != nil {
		return profile.GameProfile{}, err
	}

	return profile.GameProfile{ID: id, Name: body.Name}, nil
}
