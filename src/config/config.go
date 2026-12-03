package config

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

// New returns a configuration with the vanilla defaults of the settings
// older configuration files may lack.
func New() *Config {
	c := &Config{
		Difficulty:            "easy",
		SpawnProtection:       16,
		MaxTickTime:           60000,
		OpPermissionLevel:     4,
		BroadcastConsoleToOps: true,
	}

	c.Query.Port = 25565
	c.Rcon.Port = 25575
	c.Rcon.BroadcastToOps = true

	return c
}

type Config struct {
	Host                    string            `yaml:"host"`
	Port                    uint16            `yaml:"port"`
	Motd                    string            `yaml:"motd"`
	MaxPlayers              int               `yaml:"max_players"`
	OnlineMode              bool              `yaml:"online_mode"`
	PreventProxyConnections bool              `yaml:"prevent_proxy_connections"`
	AcceptsTransfers        bool              `yaml:"accepts_transfers"`
	CompressionThreshold    int               `yaml:"compression_threshold"`
	RateLimit               int               `yaml:"rate_limit"`
	ViewDistance            int               `yaml:"view_distance"`
	SimulationDistance      int               `yaml:"simulation_distance"`
	GameMode                string            `yaml:"game_mode"`
	ForceGameMode           bool              `yaml:"force_game_mode"`
	Difficulty              string            `yaml:"difficulty"`
	Hardcore                bool              `yaml:"hardcore"`
	PlayerIdleTimeout       int               `yaml:"player_idle_timeout"`
	SpawnProtection         int               `yaml:"spawn_protection"`
	MaxTickTime             int64             `yaml:"max_tick_time"`
	WhiteList               bool              `yaml:"white_list"`
	EnforceWhitelist        bool              `yaml:"enforce_whitelist"`
	Operators               []Operator        `yaml:"operators"`
	OpPermissionLevel       int               `yaml:"op_permission_level"`
	BroadcastConsoleToOps   bool              `yaml:"broadcast_console_to_ops"`
	ServerLinks             []ServerLink      `yaml:"server_links"`
	ReportDetails           map[string]string `yaml:"report_details"`
	Query                   struct {
		Enabled bool   `yaml:"enabled"`
		Port    uint16 `yaml:"port"`
	} `yaml:"query"`
	Rcon struct {
		Enabled        bool   `yaml:"enabled"`
		Port           uint16 `yaml:"port"`
		Password       string `yaml:"password"`
		BroadcastToOps bool   `yaml:"broadcast_to_ops"`
	} `yaml:"rcon"`
	Velocity struct {
		Enabled bool   `yaml:"enabled"`
		Secret  string `yaml:"secret"`
	} `yaml:"velocity"`
	World struct {
		Directory string `yaml:"directory"`
		Seed      int64  `yaml:"seed"`
		Generator string `yaml:"generator"`
	} `yaml:"world"`

	// file is where the configuration was read from, which Persist updates.
	file string
}

// Operator is a player who may use operator commands up to permission
// level Level, from 1 to 4, or the server's op_permission_level when Level
// is 0. In the file, an operator with that level can be written as just its
// name.
type Operator struct {
	Name  string `yaml:"name"`
	Level int    `yaml:"level"`
}

// UnmarshalYAML reads an operator written as a name or as a mapping.
func (o *Operator) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode {
		*o = Operator{Name: node.Value}
		return nil
	}

	type fields Operator

	return node.Decode((*fields)(o))
}

// ServerLink is a link shown in the pause menu. Label is a built-in link type,
// such as website or report_bug, or text shown as it is.
type ServerLink struct {
	Label string `yaml:"label"`
	URL   string `yaml:"url"`
}

func (c *Config) ReadFile(file string) error {
	data, err := os.ReadFile(file)

	if err != nil {
		return err
	}

	if err = yaml.Unmarshal(data, c); err != nil {
		return err
	}

	c.file = file
	c.readEnvVars()

	return nil
}

// persistMu keeps commands that save settings at the same time from
// overwriting each other's changes.
var persistMu sync.Mutex

// FilePath returns the path of a file kept beside the configuration file,
// like the lists vanilla keeps beside server.properties, or "" for a
// configuration that wasn't read from a file.
func (c *Config) FilePath(name string) string {
	if c.file == "" {
		return ""
	}

	return filepath.Join(filepath.Dir(c.file), name)
}

// Persist saves a top-level setting a command changed to the file the
// configuration was read from, like the vanilla server rewrites
// server.properties. Only that setting's line changes, keeping any comment
// on it, and a setting missing from the file is added at its end. It does
// nothing for a configuration that wasn't read from a file.
func (c *Config) Persist(key, value string) error {
	if c.file == "" {
		return nil
	}

	persistMu.Lock()
	defer persistMu.Unlock()

	data, err := os.ReadFile(c.file)

	if err != nil {
		return err
	}

	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	replaced := false

	for i, line := range lines {
		name, rest, ok := strings.Cut(line, ":")

		if !ok || name != key {
			continue
		}

		comment := ""

		if j := strings.Index(rest, " #"); j >= 0 {
			comment = rest[j:]
		}

		lines[i] = key + ": " + value + comment
		replaced = true

		break
	}

	if !replaced {
		lines = append(lines, key+": "+value)
	}

	info, err := os.Stat(c.file)

	if err != nil {
		return err
	}

	tmp, err := os.CreateTemp(filepath.Dir(c.file), ".config-*")

	if err != nil {
		return err
	}

	defer os.Remove(tmp.Name())

	if _, err = tmp.WriteString(strings.Join(lines, "\n") + "\n"); err != nil {
		tmp.Close()
		return err
	}

	if err = tmp.Chmod(info.Mode()); err != nil {
		tmp.Close()
		return err
	}

	if err = tmp.Close(); err != nil {
		return err
	}

	return os.Rename(tmp.Name(), c.file)
}

func (c *Config) readEnvVars() {
	if v := os.Getenv("HOST"); len(v) > 0 {
		c.Host = v
	}

	if v := os.Getenv("PORT"); len(v) > 0 {
		c.Port = parsePort(v)
	}

	if v := os.Getenv("MOTD"); len(v) > 0 {
		c.Motd = v
	}

	if v := os.Getenv("MAX_PLAYERS"); len(v) > 0 {
		c.MaxPlayers = int(parseInt(v, 32))
	}

	if v := os.Getenv("ONLINE_MODE"); len(v) > 0 {
		c.OnlineMode = parseBool(v)
	}

	if v := os.Getenv("PREVENT_PROXY_CONNECTIONS"); len(v) > 0 {
		c.PreventProxyConnections = parseBool(v)
	}

	if v := os.Getenv("ACCEPTS_TRANSFERS"); len(v) > 0 {
		c.AcceptsTransfers = parseBool(v)
	}

	if v := os.Getenv("COMPRESSION_THRESHOLD"); len(v) > 0 {
		c.CompressionThreshold = int(parseInt(v, 32))
	}

	if v := os.Getenv("RATE_LIMIT"); len(v) > 0 {
		c.RateLimit = int(parseInt(v, 32))
	}

	if v := os.Getenv("VIEW_DISTANCE"); len(v) > 0 {
		c.ViewDistance = int(parseInt(v, 32))
	}

	if v := os.Getenv("SIMULATION_DISTANCE"); len(v) > 0 {
		c.SimulationDistance = int(parseInt(v, 32))
	}

	if v := os.Getenv("GAME_MODE"); len(v) > 0 {
		c.GameMode = v
	}

	if v := os.Getenv("FORCE_GAME_MODE"); len(v) > 0 {
		c.ForceGameMode = parseBool(v)
	}

	if v := os.Getenv("DIFFICULTY"); len(v) > 0 {
		c.Difficulty = v
	}

	if v := os.Getenv("HARDCORE"); len(v) > 0 {
		c.Hardcore = parseBool(v)
	}

	if v := os.Getenv("PLAYER_IDLE_TIMEOUT"); len(v) > 0 {
		c.PlayerIdleTimeout = int(parseInt(v, 32))
	}

	if v := os.Getenv("SPAWN_PROTECTION"); len(v) > 0 {
		c.SpawnProtection = int(parseInt(v, 32))
	}

	if v := os.Getenv("MAX_TICK_TIME"); len(v) > 0 {
		c.MaxTickTime = parseInt(v, 64)
	}

	if v := os.Getenv("WHITE_LIST"); len(v) > 0 {
		c.WhiteList = parseBool(v)
	}

	if v := os.Getenv("ENFORCE_WHITELIST"); len(v) > 0 {
		c.EnforceWhitelist = parseBool(v)
	}

	if v := os.Getenv("OPERATORS"); len(v) > 0 {
		c.Operators = parseOperators(v)
	}

	if v := os.Getenv("OP_PERMISSION_LEVEL"); len(v) > 0 {
		c.OpPermissionLevel = int(parseInt(v, 32))
	}

	if v := os.Getenv("BROADCAST_CONSOLE_TO_OPS"); len(v) > 0 {
		c.BroadcastConsoleToOps = parseBool(v)
	}

	if v := os.Getenv("SERVER_LINKS"); len(v) > 0 {
		c.ServerLinks = parseServerLinks(v)
	}

	if v := os.Getenv("REPORT_DETAILS"); len(v) > 0 {
		c.ReportDetails = parseReportDetails(v)
	}

	if v := os.Getenv("QUERY_ENABLED"); len(v) > 0 {
		c.Query.Enabled = parseBool(v)
	}

	if v := os.Getenv("QUERY_PORT"); len(v) > 0 {
		c.Query.Port = parsePort(v)
	}

	if v := os.Getenv("RCON_ENABLED"); len(v) > 0 {
		c.Rcon.Enabled = parseBool(v)
	}

	if v := os.Getenv("RCON_PORT"); len(v) > 0 {
		c.Rcon.Port = parsePort(v)
	}

	if v := os.Getenv("RCON_PASSWORD"); len(v) > 0 {
		c.Rcon.Password = v
	}

	if v := os.Getenv("RCON_BROADCAST_TO_OPS"); len(v) > 0 {
		c.Rcon.BroadcastToOps = parseBool(v)
	}

	if v := os.Getenv("VELOCITY_ENABLED"); len(v) > 0 {
		c.Velocity.Enabled = parseBool(v)
	}

	if v := os.Getenv("VELOCITY_SECRET"); len(v) > 0 {
		c.Velocity.Secret = v
	}

	if v := os.Getenv("WORLD_DIRECTORY"); len(v) > 0 {
		c.World.Directory = v
	}

	if v := os.Getenv("WORLD_SEED"); len(v) > 0 {
		c.World.Seed = parseInt(v, 64)
	}

	if v := os.Getenv("WORLD_GENERATOR"); len(v) > 0 {
		c.World.Generator = v
	}
}

// parseOperators reads comma separated names, each optionally followed by
// =level.
func parseOperators(v string) []Operator {
	var ops []Operator

	for _, entry := range strings.Split(v, ",") {
		name, level, hasLevel := strings.Cut(entry, "=")
		op := Operator{Name: strings.TrimSpace(name)}

		if hasLevel {
			op.Level = int(parseInt(strings.TrimSpace(level), 32))
		}

		ops = append(ops, op)
	}

	return ops
}

// parseServerLinks reads comma separated label=url pairs.
func parseServerLinks(v string) []ServerLink {
	var links []ServerLink

	for _, pair := range strings.Split(v, ",") {
		label, url, ok := strings.Cut(pair, "=")

		if !ok {
			panic("config: SERVER_LINKS entries must be label=url")
		}

		links = append(links, ServerLink{Label: strings.TrimSpace(label), URL: strings.TrimSpace(url)})
	}

	return links
}

// parseReportDetails reads comma separated name=value pairs.
func parseReportDetails(v string) map[string]string {
	details := make(map[string]string)

	for _, pair := range strings.Split(v, ",") {
		name, value, ok := strings.Cut(pair, "=")

		if !ok {
			panic("config: REPORT_DETAILS entries must be name=value")
		}

		details[strings.TrimSpace(name)] = strings.TrimSpace(value)
	}

	return details
}

func parsePort(v string) uint16 {
	value, err := strconv.ParseUint(v, 10, 16)

	if err != nil {
		panic(err)
	}

	return uint16(value)
}

func parseInt(v string, bitSize int) int64 {
	value, err := strconv.ParseInt(v, 10, bitSize)

	if err != nil {
		panic(err)
	}

	return value
}

func parseBool(v string) bool {
	value, err := strconv.ParseBool(v)

	if err != nil {
		panic(err)
	}

	return value
}
