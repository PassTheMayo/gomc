// Package damage describes how entities get hurt: the vanilla damage types,
// the sources that deal them and the history that tells what killed an
// entity.
package damage

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"

	"main/src/registry"
)

// types.json holds every vanilla damage type's message ID, food exhaustion,
// difficulty scaling and the kind of death message and hurt sound it has,
// from the vanilla data pack.
//
//go:embed types.json
var typesJSON []byte

// Scaling says when a damage type deals more damage on harder difficulties.
type Scaling uint8

// Difficulty scalings.
const (
	ScalingNever Scaling = iota
	ScalingWhenCausedByLivingNonPlayer
	ScalingAlways
)

var scalings = map[string]Scaling{
	"never":                            ScalingNever,
	"when_caused_by_living_non_player": ScalingWhenCausedByLivingNonPlayer,
	"always":                           ScalingAlways,
}

// DeathMessage says how deaths by a damage type are announced.
type DeathMessage uint8

// Death message kinds.
const (
	DeathMessageDefault DeathMessage = iota
	DeathMessageFallVariants
	DeathMessageIntentionalGameDesign
)

var deathMessages = map[string]DeathMessage{
	"":                        DeathMessageDefault,
	"default":                 DeathMessageDefault,
	"fall_variants":           DeathMessageFallVariants,
	"intentional_game_design": DeathMessageIntentionalGameDesign,
}

// Damage type tags the server checks.
const (
	TagBypassesInvulnerability   = "minecraft:bypasses_invulnerability"
	TagBypassesCooldown          = "minecraft:bypasses_cooldown"
	TagBypassesArmor             = "minecraft:bypasses_armor"
	TagBypassesEffects           = "minecraft:bypasses_effects"
	TagBypassesEnchantments      = "minecraft:bypasses_enchantments"
	TagIsFall                    = "minecraft:is_fall"
	TagIsFire                    = "minecraft:is_fire"
	TagIsDrowning                = "minecraft:is_drowning"
	TagIsFreezing                = "minecraft:is_freezing"
	TagAlwaysMostSignificantFall = "minecraft:always_most_significant_fall"
	TagNoImpact                  = "minecraft:no_impact"
	TagNoKnockback               = "minecraft:no_knockback"
)

// Type is an entry of the minecraft:damage_type registry.
type Type struct {
	Name         string
	ID           int32
	MessageID    string
	Exhaustion   float32
	Scaling      Scaling
	DeathMessage DeathMessage

	// Effects names the family of hurt sounds the damage plays: hurt,
	// thorns, drowning, burning, poking or freezing.
	Effects string
}

var types = loadTypes()

// Vanilla damage types the server deals.
var (
	Cramming     = mustType("minecraft:cramming")
	Fall         = mustType("minecraft:fall")
	OutOfWorld   = mustType("minecraft:out_of_world")
	PlayerAttack = mustType("minecraft:player_attack")
	Stalagmite   = mustType("minecraft:stalagmite")
	Starve       = mustType("minecraft:starve")
)

func loadTypes() map[string]*Type {
	var raw map[string]struct {
		MessageID    string  `json:"message_id"`
		Exhaustion   float32 `json:"exhaustion"`
		Scaling      string  `json:"scaling"`
		DeathMessage string  `json:"death_message_type"`
		Effects      string  `json:"effects"`
	}

	if err := json.Unmarshal(typesJSON, &raw); err != nil {
		panic(fmt.Errorf("damage: decoding types.json: %w", err))
	}

	reg := registry.MustGet(registry.DamageType)
	out := make(map[string]*Type, len(raw))

	for name, r := range raw {
		scaling, ok := scalings[r.Scaling]
		deathMessage, known := deathMessages[r.DeathMessage]

		if !ok || !known {
			panic(fmt.Errorf("damage: %s has unknown scaling %q or death message type %q", name, r.Scaling, r.DeathMessage))
		}

		effects := r.Effects

		if effects == "" {
			effects = "hurt"
		}

		out[name] = &Type{
			Name:         name,
			ID:           reg.MustID(name),
			MessageID:    r.MessageID,
			Exhaustion:   r.Exhaustion,
			Scaling:      scaling,
			DeathMessage: deathMessage,
			Effects:      effects,
		}
	}

	return out
}

func mustType(name string) *Type {
	t, ok := ByName(name)

	if !ok {
		panic("damage: unknown damage type " + name)
	}

	return t
}

// ByName returns the damage type with a namespaced name, such as
// minecraft:fall.
func ByName(name string) (*Type, bool) {
	t, ok := types[name]

	return t, ok
}

// Is reports whether the type is in a damage type tag.
func (t *Type) Is(tag string) bool {
	entries, ok := registry.TagEntries(registry.DamageType, tag)

	return ok && slices.Contains(entries, t.ID)
}
