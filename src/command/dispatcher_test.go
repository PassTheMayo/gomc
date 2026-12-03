package command

import (
	"bytes"
	"strings"
	"testing"

	"main/src/packet"
	"main/src/text"
)

type testSource struct {
	level        int
	quiet        bool
	silentAdmins bool
	replies      []text.Component
}

func (s *testSource) Name() text.Component     { return text.Text("Tester") }
func (s *testSource) PermissionLevel() int     { return s.level }
func (s *testSource) Reply(msg text.Component) { s.replies = append(s.replies, msg) }
func (s *testSource) AcceptsSuccess() bool     { return !s.quiet }
func (s *testSource) InformsAdmins() bool      { return !s.silentAdmins }

func newDispatcher(ran *[]string) *Dispatcher {
	d := &Dispatcher{}
	d.Register(Literal("pregen",
		Integer("radius", 1, 100).Executes(func(ctx *Context) {
			*ran = append(*ran, "radius")

			if ctx.Int("radius") != 7 {
				panic("unexpected radius")
			}
		}),
		Literal("cancel").Executes(func(*Context) { *ran = append(*ran, "cancel") }),
	), LevelOwners)
	d.Register(Literal("hello").Executes(func(*Context) { *ran = append(*ran, "hello") }), LevelAll)

	return d
}

func TestExecute(t *testing.T) {
	var ran []string
	d := newDispatcher(&ran)
	op := &testSource{level: LevelOwners}

	d.Execute(op, "pregen 7")
	d.Execute(op, "pregen cancel")
	d.Execute(op, "hello")

	if len(ran) != 3 || ran[0] != "radius" || ran[1] != "cancel" || ran[2] != "hello" || len(op.replies) != 0 {
		t.Fatalf("ran %v with replies %v", ran, op.replies)
	}

	errors := map[string]string{
		"":            "command.unknown.command",
		"nope":        "command.unknown.command",
		"pregen":      "command.unknown.command",
		"pregen abc":  "parsing.int.invalid",
		"pregen 0":    "argument.integer.low",
		"pregen 101":  "argument.integer.big",
		"pregen 7 8":  "command.unknown.argument",
		"hello there": "command.unknown.argument",
	}

	for line, key := range errors {
		src := &testSource{level: LevelOwners}
		d.Execute(src, line)

		if len(src.replies) != 1 || src.replies[0].Translate != key || src.replies[0].Color != text.Red {
			t.Errorf("%q replied %+v, want %s", line, src.replies, key)
		}
	}

	if len(ran) != 3 {
		t.Fatalf("invalid commands must not run, ran %v", ran)
	}
}

func TestRestricted(t *testing.T) {
	var ran []string
	d := newDispatcher(&ran)
	player := &testSource{}

	d.Execute(player, "pregen 7")

	if len(ran) != 0 || len(player.replies) != 1 || player.replies[0].Translate != "command.unknown.command" {
		t.Fatalf("a restricted command ran for a non-operator: ran %v, replies %+v", ran, player.replies)
	}

	tree := d.Tree(player)

	if len(tree.Nodes) != 2 || tree.Nodes[1].Name != "hello" {
		t.Fatalf("non-operators must only see unrestricted commands, got %+v", tree.Nodes)
	}
}

func TestTree(t *testing.T) {
	var ran []string
	tree := newDispatcher(&ran).Tree(&testSource{level: LevelOwners})

	root := tree.Nodes[tree.Root]
	pregen := tree.Nodes[root.Children[0]]
	radius := tree.Nodes[pregen.Children[0]]
	cancel := tree.Nodes[pregen.Children[1]]

	if root.Type != packet.NodeRoot || len(root.Children) != 2 {
		t.Fatalf("unexpected root %+v", root)
	}

	if pregen.Name != "pregen" || !pregen.Restricted || pregen.Executable {
		t.Fatalf("unexpected pregen node %+v", pregen)
	}

	if radius.Type != packet.NodeArgument || radius.Parser != packet.ParserInteger || !bytes.Equal(radius.Properties, packet.IntegerProperties(1, 100)) || !radius.Executable {
		t.Fatalf("unexpected radius node %+v", radius)
	}

	if cancel.Type != packet.NodeLiteral || cancel.Name != "cancel" || !cancel.Executable || cancel.Restricted {
		t.Fatalf("unexpected cancel node %+v", cancel)
	}

	// The tree must survive the network round trip.
	if _, err := packet.PlayClientbound.Decode(packet.PlayClientbound.ID(tree), packet.Encode(tree)); err != nil {
		t.Fatal(err)
	}
}

// restArgument takes every remaining word, like a message argument.
type restArgument struct{}

func (restArgument) Parse(r *Reader) (any, *text.Component) {
	var words []string

	for !r.AtEnd() {
		words = append(words, r.ReadWord())
	}

	return strings.Join(words, " "), nil
}

func (restArgument) Parser() (int32, []byte) { return 5, nil }

// New argument types plug in without changes to the dispatcher.
func TestCustomArgument(t *testing.T) {
	var got any
	d := &Dispatcher{}
	d.Register(Literal("say", Arg("message", restArgument{}).Executes(func(ctx *Context) { got = ctx.values["message"] })), LevelAll)

	d.Execute(&testSource{}, "say  hello   there world")

	if got != "hello there world" {
		t.Fatalf("message parsed as %q", got)
	}
}

func TestGameModeAndPlayersArguments(t *testing.T) {
	var mode int32
	var target string
	d := &Dispatcher{}
	d.Register(Literal("gamemode", GameMode("gamemode", Players("target").Executes(func(ctx *Context) {
		mode, target = ctx.GameMode("gamemode"), ctx.String("target")
	}))), LevelGamemasters)

	op := &testSource{level: LevelOwners}
	d.Execute(op, "gamemode spectator Alice")

	if mode != packet.GameModeSpectator || target != "Alice" || len(op.replies) != 0 {
		t.Fatalf("parsed mode %d and target %q with replies %+v", mode, target, op.replies)
	}

	errors := map[string]string{
		"gamemode flying Alice": "argument.gamemode.invalid",
		"gamemode creative @a":  "argument.entity.selector.not_allowed",
	}

	for line, key := range errors {
		src := &testSource{level: LevelOwners}
		d.Execute(src, line)

		if len(src.replies) != 1 || src.replies[0].Translate != key {
			t.Errorf("%q replied %+v, want %s", line, src.replies, key)
		}
	}

	tree := d.Tree(op)
	gameMode := tree.Nodes[tree.Nodes[tree.Nodes[tree.Root].Children[0]].Children[0]]
	players := tree.Nodes[gameMode.Children[0]]

	if gameMode.Parser != packet.ParserGameMode || players.Parser != packet.ParserEntity || !bytes.Equal(players.Properties, []byte{packet.EntityPlayersOnly}) {
		t.Fatalf("unexpected argument nodes %+v and %+v", gameMode, players)
	}
}

// Sources see commands up to their permission level.
func TestPermissionLevels(t *testing.T) {
	d := &Dispatcher{}

	for level, name := range []string{"all", "moderators", "gamemasters", "admins", "owners"} {
		d.Register(Literal(name).Executes(func(*Context) {}), level)
	}

	tree := d.Tree(&testSource{level: LevelGamemasters})
	root := tree.Nodes[tree.Root]

	if len(root.Children) != 3 {
		t.Fatalf("a gamemaster sees %d commands, want 3", len(root.Children))
	}

	for i, child := range root.Children {
		if node := tree.Nodes[child]; node.Restricted != (i > LevelAll) {
			t.Errorf("%s restricted = %v", node.Name, node.Restricted)
		}
	}

	src := &testSource{level: LevelGamemasters}
	d.Execute(src, "admins")

	if len(src.replies) != 1 || src.replies[0].Translate != "command.unknown.command" {
		t.Fatalf("a gamemaster ran an admin command: %+v", src.replies)
	}
}

// Successes reach the source only if it accepts them, and operators only
// when the command informs them; failures always reach the source.
func TestFeedback(t *testing.T) {
	var informed []string

	d := &Dispatcher{Inform: func(src Source, msg text.Component) { informed = append(informed, msg.Text) }}
	d.Register(Literal("do",
		Literal("loud").Executes(func(ctx *Context) { ctx.Success(text.Text("loud"), true) }),
		Literal("private").Executes(func(ctx *Context) { ctx.Success(text.Text("private"), false) }),
		Literal("fail").Executes(func(ctx *Context) { ctx.Fail(text.Text("fail")) }),
	), LevelAll)

	src := &testSource{}
	d.Execute(src, "do loud")
	d.Execute(src, "do private")

	if len(src.replies) != 2 || len(informed) != 1 || informed[0] != "loud" {
		t.Fatalf("replies %+v, informed %v", src.replies, informed)
	}

	quiet := &testSource{quiet: true, silentAdmins: true}
	d.Execute(quiet, "do loud")
	d.Execute(quiet, "do fail")

	if len(quiet.replies) != 1 || quiet.replies[0].Text != "fail" || quiet.replies[0].Color != text.Red || len(informed) != 1 {
		t.Fatalf("quiet source got %+v, informed %v", quiet.replies, informed)
	}
}

func TestBoolFloatAndTimeArguments(t *testing.T) {
	var values []any

	d := &Dispatcher{}
	d.Register(Literal("set",
		Literal("bool", Bool("value").Executes(func(ctx *Context) { values = append(values, ctx.Bool("value")) })),
		Literal("float", Float("value", 1, 10000).Executes(func(ctx *Context) { values = append(values, ctx.Float("value")) })),
		Literal("time", Time("value", 1).Executes(func(ctx *Context) { values = append(values, ctx.Int("value")) })),
	), LevelAll)

	src := &testSource{}

	for _, line := range []string{"set bool true", "set bool false", "set float 2.5", "set time 20", "set time 2s", "set time 1d", "set time 0.5t"} {
		d.Execute(src, line)
	}

	want := []any{true, false, float32(2.5), int32(20), int32(40), int32(24000), int32(1)}

	if len(src.replies) != 0 || len(values) != len(want) {
		t.Fatalf("got %v with replies %+v", values, src.replies)
	}

	for i := range want {
		if values[i] != want[i] {
			t.Errorf("value %d = %v, want %v", i, values[i], want[i])
		}
	}

	errors := map[string]string{
		"set bool yes":     "parsing.bool.invalid",
		"set float abc":    "parsing.float.invalid",
		"set float 0.5":    "argument.float.low",
		"set float 20000":  "argument.float.big",
		"set float 0x1p3":  "parsing.float.invalid",
		"set time 5m":      "argument.time.invalid_unit",
		"set time 0":       "argument.time.tick_count_too_low",
		"set time s":       "parsing.float.expected",
		"set time 1.2.3":   "parsing.float.invalid",
		"set float 1e3":    "parsing.float.invalid",
		"set float -0.0.1": "parsing.float.invalid",
	}

	for line, key := range errors {
		src := &testSource{}
		d.Execute(src, line)

		if len(src.replies) != 1 || src.replies[0].Translate != key {
			t.Errorf("%q replied %+v, want %s", line, src.replies, key)
		}
	}

	low := &testSource{}
	d.Execute(low, "set float 0.5")

	if args := low.replies[0].With; args[0].Text != "1.0" || args[1].Text != "0.5" {
		t.Fatalf("argument.float.low arguments %+v", args)
	}

	tree := d.Tree(src)
	set := tree.Nodes[tree.Nodes[tree.Root].Children[0]]

	parsers := map[string]int32{"bool": packet.ParserBool, "float": packet.ParserFloat, "time": packet.ParserTime}

	for _, child := range set.Children {
		literal := tree.Nodes[child]

		if arg := tree.Nodes[literal.Children[0]]; arg.Parser != parsers[literal.Name] {
			t.Errorf("%s argument uses parser %d", literal.Name, arg.Parser)
		}
	}

	if _, err := packet.PlayClientbound.Decode(packet.PlayClientbound.ID(tree), packet.Encode(tree)); err != nil {
		t.Fatal(err)
	}
}

func TestTextArguments(t *testing.T) {
	var got []string
	d := &Dispatcher{}
	d.Register(Literal("ban",
		GameProfile("targets",
			Message("reason").Executes(func(ctx *Context) { got = append(got, ctx.String("targets"), ctx.String("reason")) }),
		).Executes(func(ctx *Context) { got = append(got, ctx.String("targets")) }),
	), LevelAdmins)
	d.Register(Literal("transfer",
		String("hostname", Word("label").Executes(func(ctx *Context) { got = append(got, ctx.String("hostname"), ctx.String("label")) })),
	), LevelAdmins)

	op := &testSource{level: LevelOwners}

	d.Execute(op, "ban Steve")
	d.Execute(op, "ban Steve  breaking  the rules ")
	d.Execute(op, `transfer "my \"server\" \\" lobby`)
	d.Execute(op, "transfer 'single quoted' x")
	d.Execute(op, "transfer example.com:25566 y")

	want := []string{"Steve", "Steve", "breaking  the rules ", `my "server" \`, "lobby", "single quoted", "x", "example.com:25566", "y"}

	if strings.Join(got, "|") != strings.Join(want, "|") || len(op.replies) != 0 {
		t.Fatalf("read %q with replies %+v, want %q", got, op.replies, want)
	}

	for line, key := range map[string]string{
		`transfer "unclosed`:     "parsing.quote.expected.end",
		`transfer "bad\x" label`: "parsing.quote.escape",
		"ban @a":                 "argument.entity.selector.not_allowed",
		`transfer "a" b c`:       "command.unknown.argument",
	} {
		src := &testSource{level: LevelOwners}
		d.Execute(src, line)

		if len(src.replies) != 1 || src.replies[0].Translate != key {
			t.Errorf("%q replied %+v, want %s", line, src.replies, key)
		}
	}

	tree := d.Tree(op)

	for _, n := range tree.Nodes {
		switch n.Name {
		case "targets":
			if n.Parser != packet.ParserGameProfile {
				t.Errorf("targets uses parser %d", n.Parser)
			}
		case "reason":
			if n.Parser != packet.ParserMessage || !n.Executable {
				t.Errorf("reason is %+v", n)
			}
		case "hostname":
			if n.Parser != packet.ParserString || !bytes.Equal(n.Properties, packet.StringProperties(packet.StringQuotable)) {
				t.Errorf("hostname is %+v", n)
			}
		case "label":
			if n.Parser != packet.ParserString || !bytes.Equal(n.Properties, packet.StringProperties(packet.StringWord)) {
				t.Errorf("label is %+v", n)
			}
		}
	}
}

func TestUUIDAndPlayerArguments(t *testing.T) {
	var got []string
	d := &Dispatcher{}
	d.Register(Literal("debugconfig",
		Literal("config", Player("target").Executes(func(ctx *Context) { got = append(got, ctx.String("target")) })),
		Literal("unconfig", UUID("target").Executes(func(ctx *Context) { got = append(got, ctx.UUID("target").String()) })),
	), LevelAdmins)

	op := &testSource{level: LevelOwners}

	d.Execute(op, "debugconfig config Alex")
	d.Execute(op, "debugconfig unconfig 853c80ef-3c37-49fd-aa49-938b674adae6")
	d.Execute(op, "debugconfig unconfig nonsense")

	if strings.Join(got, "|") != "Alex|853c80ef-3c37-49fd-aa49-938b674adae6" ||
		len(op.replies) != 1 || op.replies[0].Translate != "argument.uuid.invalid" {
		t.Fatalf("read %q with replies %+v", got, op.replies)
	}

	for _, n := range d.Tree(op).Nodes {
		if n.Name == "target" && n.Parser == packet.ParserEntity && !bytes.Equal(n.Properties, []byte{packet.EntitySingle | packet.EntityPlayersOnly}) {
			t.Errorf("a single player target has flags %v", n.Properties)
		}
	}
}
