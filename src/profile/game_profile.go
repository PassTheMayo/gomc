// Package profile describes player identities.
package profile

import "main/src/uuid"

// GameProfile identifies a player.
type GameProfile struct {
	ID         uuid.UUID
	Name       string
	Properties []Property
}
