// Package gamerule provides vanilla's game rules, the settings of a world
// that operators change with /gamerule, like keep_inventory.
package gamerule

import (
	"strconv"
	"strings"
)

// Type is the kind of value a game rule holds.
type Type int

// Game rule types.
const (
	Bool Type = iota
	Int
)

// Rule is a game rule. Values of boolean rules are 1 for true and 0 for
// false, which is also what vanilla's commands report for them.
type Rule struct {
	// Name is the rule's identifier without the minecraft namespace.
	Name    string
	Type    Type
	Default int32

	index int
}

// all holds every rule in registry order.
var all []*Rule

func boolRule(name string, def bool) *Rule {
	return register(name, Bool, FromBool(def))
}

func intRule(name string, def int32) *Rule {
	return register(name, Int, def)
}

func register(name string, t Type, def int32) *Rule {
	r := &Rule{Name: name, Type: t, Default: def, index: len(all)}
	all = append(all, r)

	return r
}

// The game rules of 26.3, in the order of vanilla's GameRules class.
// max_minecart_speed is left out: it needs the minecart_improvements
// experiment, which the server never enables.
var (
	AdvanceTime                      = boolRule("advance_time", true)
	AdvanceWeather                   = boolRule("advance_weather", true)
	AllowEnteringNetherUsingPortals  = boolRule("allow_entering_nether_using_portals", true)
	BlockDrops                       = boolRule("block_drops", true)
	BlockExplosionDropDecay          = boolRule("block_explosion_drop_decay", true)
	CommandBlocksWork                = boolRule("command_blocks_work", true)
	CommandBlockOutput               = boolRule("command_block_output", true)
	DrowningDamage                   = boolRule("drowning_damage", true)
	ElytraMovementCheck              = boolRule("elytra_movement_check", true)
	EnderPearlsVanishOnDeath         = boolRule("ender_pearls_vanish_on_death", true)
	EntityDrops                      = boolRule("entity_drops", true)
	FallDamage                       = boolRule("fall_damage", true)
	FireDamage                       = boolRule("fire_damage", true)
	FireSpreadRadiusAroundPlayer     = intRule("fire_spread_radius_around_player", 128)
	ForgiveDeadPlayers               = boolRule("forgive_dead_players", true)
	FreezeDamage                     = boolRule("freeze_damage", true)
	GlobalSoundEvents                = boolRule("global_sound_events", true)
	ImmediateRespawn                 = boolRule("immediate_respawn", false)
	KeepInventory                    = boolRule("keep_inventory", false)
	LavaSourceConversion             = boolRule("lava_source_conversion", false)
	LimitedCrafting                  = boolRule("limited_crafting", false)
	LocatorBar                       = boolRule("locator_bar", true)
	LogAdminCommands                 = boolRule("log_admin_commands", true)
	MaxBlockModifications            = intRule("max_block_modifications", 32768)
	MaxCommandForks                  = intRule("max_command_forks", 65536)
	MaxCommandSequenceLength         = intRule("max_command_sequence_length", 65536)
	MaxEntityCramming                = intRule("max_entity_cramming", 24)
	MaxSnowAccumulationHeight        = intRule("max_snow_accumulation_height", 1)
	MobDrops                         = boolRule("mob_drops", true)
	MobExplosionDropDecay            = boolRule("mob_explosion_drop_decay", true)
	MobGriefing                      = boolRule("mob_griefing", true)
	NaturalHealthRegeneration        = boolRule("natural_health_regeneration", true)
	PlayerMovementCheck              = boolRule("player_movement_check", true)
	PlayersNetherPortalCreativeDelay = intRule("players_nether_portal_creative_delay", 0)
	PlayersNetherPortalDefaultDelay  = intRule("players_nether_portal_default_delay", 80)
	PlayersSleepingPercentage        = intRule("players_sleeping_percentage", 100)
	ProjectilesCanBreakBlocks        = boolRule("projectiles_can_break_blocks", true)
	PvP                              = boolRule("pvp", true)
	Raids                            = boolRule("raids", true)
	RandomTickSpeed                  = intRule("random_tick_speed", 3)
	ReducedDebugInfo                 = boolRule("reduced_debug_info", false)
	RespawnRadius                    = intRule("respawn_radius", 10)
	SendCommandFeedback              = boolRule("send_command_feedback", true)
	ShowAdvancementMessages          = boolRule("show_advancement_messages", true)
	ShowDeathMessages                = boolRule("show_death_messages", true)
	SpawnerBlocksWork                = boolRule("spawner_blocks_work", true)
	SpawnMobs                        = boolRule("spawn_mobs", true)
	SpawnMonsters                    = boolRule("spawn_monsters", true)
	SpawnPatrols                     = boolRule("spawn_patrols", true)
	SpawnPhantoms                    = boolRule("spawn_phantoms", true)
	SpawnWanderingTraders            = boolRule("spawn_wandering_traders", true)
	SpawnWardens                     = boolRule("spawn_wardens", true)
	SpectatorsGenerateChunks         = boolRule("spectators_generate_chunks", true)
	SpreadVines                      = boolRule("spread_vines", true)
	TNTExplodes                      = boolRule("tnt_explodes", true)
	TNTExplosionDropDecay            = boolRule("tnt_explosion_drop_decay", false)
	UniversalAnger                   = boolRule("universal_anger", false)
	WaterSourceConversion            = boolRule("water_source_conversion", true)
)

// All returns every game rule in registry order.
func All() []*Rule {
	return all
}

// ByName returns the rule with an identifier, with or without the minecraft
// namespace.
func ByName(id string) (*Rule, bool) {
	name := strings.TrimPrefix(id, "minecraft:")

	for _, r := range all {
		if r.Name == name {
			return r, true
		}
	}

	return nil, false
}

// ID returns the rule's namespaced identifier.
func (r *Rule) ID() string {
	return "minecraft:" + r.Name
}

// Format returns a value of the rule as vanilla writes it: true or false for
// boolean rules and a whole number for integer rules.
func (r *Rule) Format(v int32) string {
	if r.Type == Bool {
		return strconv.FormatBool(v != 0)
	}

	return strconv.FormatInt(int64(v), 10)
}

// Parse reads a value of the rule written like Format writes it, like
// vanilla's GameRule.deserialize. Integer rules take any whole number, as
// vanilla's do.
func (r *Rule) Parse(s string) (int32, bool) {
	if r.Type == Bool {
		switch s {
		case "true":
			return 1, true
		case "false":
			return 0, true
		}

		return 0, false
	}

	v, err := strconv.ParseInt(s, 10, 32)

	return int32(v), err == nil
}

// FromBool returns the value of a boolean rule that is v.
func FromBool(v bool) int32 {
	if v {
		return 1
	}

	return 0
}
