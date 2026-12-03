package server

import (
	"slices"
	"testing"

	"main/src/food"
	"main/src/item"
	"main/src/packet"
	"main/src/registry"
	"main/src/uuid"
	"main/src/world"
)

var damageTypes = registry.MustGet(registry.DamageType)

// joinLoaded joins a player, waits for the chunks around it and reports that
// its client finished loading, so it can be hurt at once.
func joinLoaded(t *testing.T, addr, name string) (*testClient, int32) {
	t.Helper()

	c := dial(t, addr)
	id := c.login(name).EntityID
	waitFor[*packet.PlayerPosition](c, nil)
	c.waitForNearbyChunks()
	c.send(&packet.PlayerLoaded{})

	return c, id
}

// watch joins a player named Bob that watches another player, and waits for
// that player to appear. It doesn't wait for chunks, which would skip the
// player's spawn.
func watch(t *testing.T, addr string, watched int32) *testClient {
	t.Helper()

	c := dial(t, addr)
	c.login("Bob")
	waitFor[*packet.AddEntity](c, func(p *packet.AddEntity) bool { return p.EntityID == watched })

	return c
}

// switchGameMode changes the client's game mode with /gamemode and waits for
// the change.
func (c *testClient) switchGameMode(mode int32) {
	c.t.Helper()

	c.send(&packet.ChatCommand{Command: "gamemode " + packet.GameModeNames[mode]})
	waitFor[*packet.GameEvent](c, func(p *packet.GameEvent) bool {
		return p.Event == packet.GameEventChangeGameMode && p.Value == float32(mode)
	})
}

// fallOnto lifts the client height blocks above a spot on the ground and
// drops it back onto it.
func (c *testClient) fallOnto(ground [3]float64, height float64) {
	c.send(&packet.MovePlayerPos{X: ground[0], Y: ground[1] + height, Z: ground[2]})
	c.send(&packet.MovePlayerPos{X: ground[0], Y: ground[1], Z: ground[2], MoveFlags: packet.MoveFlags{OnGround: true}})
}

// isEntityEvent matches an entity event of an entity.
func isEntityEvent(id int32, event int8) func(*packet.EntityEvent) bool {
	return func(p *packet.EntityEvent) bool { return p.EntityID == id && p.Event == event }
}

func TestFallDamage(t *testing.T) {
	dir := t.TempDir()
	conf := testConfig(dir)
	conf.GameMode = "survival"
	srv, addr := startServer(t, conf)

	a, alice := joinLoaded(t, addr, "Alice")
	b := watch(t, addr, alice)

	// Falling three blocks is safe; falling ten costs seven health.
	a.fallOnto(a.pos, 3)
	a.fallOnto(a.pos, 10)

	if event := waitFor[*packet.DamageEvent](a, nil); event.EntityID != alice || event.DamageType != damageTypes.MustID("minecraft:fall") {
		t.Fatalf("damage event %+v", event)
	}

	if health := waitFor[*packet.SetHealth](a, func(p *packet.SetHealth) bool { return p.Health != maxHealth }); health.Health != 13 || health.Food != food.MaxLevel {
		t.Fatalf("health after falling: %+v", health)
	}

	// Bob hears Alice land, sees her flinch and hears her get hurt, and
	// others' clients see her health.
	waitFor[*packet.Sound](b, func(p *packet.Sound) bool { return p.Name == "minecraft:entity.player.big_fall" })
	waitFor[*packet.DamageEvent](b, func(p *packet.DamageEvent) bool { return p.EntityID == alice })
	waitFor[*packet.Sound](b, func(p *packet.Sound) bool { return p.Name == "minecraft:entity.player.hurt" })
	waitFor[*packet.SetEntityData](b, func(p *packet.SetEntityData) bool {
		return p.EntityID == alice && slices.ContainsFunc(p.Values, func(v packet.EntityDataValue) bool { return v.Index == packet.DataHealth && v.Float < maxHealth })
	})

	// Her health and hunger are saved as they are when she leaves. Hungry,
	// she doesn't heal meanwhile.
	p := srv.playerByName("Alice")
	p.mu.Lock()
	p.food = food.Data{Level: 10}
	p.mu.Unlock()

	a.conn.Close()
	b.conn.Close()
	stopWhenEmpty(t, srv)

	saved, _, err := srv.store.LoadPlayer(uuid.OfflinePlayer("Alice"))

	if err != nil || saved.Vitals == nil || saved.Vitals.Health >= maxHealth || saved.Vitals.Food.Level != 10 {
		t.Fatalf("saved vitals %+v, %v", saved.Vitals, err)
	}

	_, addr2 := startServer(t, conf)
	c := dial(t, addr2)
	c.login("Alice")

	if health := waitFor[*packet.SetHealth](c, nil); health.Health != saved.Vitals.Health || health.Food != 10 {
		t.Fatalf("restored %+v, want health %v and food 10", health, saved.Vitals.Health)
	}
}

func TestDeathAndRespawn(t *testing.T) {
	conf := testConfig(t.TempDir())
	conf.GameMode = "survival"
	conf.Operators = operators("alice")
	srv, addr := startServer(t, conf)
	stone := registry.MustGet(registry.Item).MustID("minecraft:stone")
	itemType := registry.MustGet(registry.EntityType).MustID("minecraft:item")

	a, alice := joinLoaded(t, addr, "Alice")
	b := watch(t, addr, alice)

	a.switchGameMode(packet.GameModeCreative)
	a.send(&packet.SetCreativeModeSlot{Slot: 36, Stack: item.Of(stone, 5)})
	a.switchGameMode(packet.GameModeSurvival)

	// Alice falls thirty blocks to her death and sees why on her death
	// screen. Everyone is told in chat.
	a.fallOnto(a.pos, 30)

	kill := waitFor[*packet.PlayerCombatKill](a, nil)

	if kill.PlayerID != alice || kill.Message.Translate != "death.fell.accident.generic" || kill.Message.With[0].Text != "Alice" {
		t.Fatalf("death screen %+v", kill)
	}

	isDeathMessage := func(p *packet.SystemChat) bool { return p.Content.Translate == "death.fell.accident.generic" }
	waitFor[*packet.SystemChat](a, isDeathMessage)
	waitFor[*packet.SystemChat](b, isDeathMessage)

	// Her inventory empties as her stone drops, and Bob sees her fall over.
	if content := waitFor[*packet.ContainerSetContent](a, nil); !content.Items[36].IsEmpty() {
		t.Fatalf("Alice still has %+v after dying", content.Items[36])
	}

	waitFor[*packet.EntityEvent](b, isEntityEvent(alice, packet.EntityEventDeath))
	dropped := waitFor[*packet.AddEntity](b, func(p *packet.AddEntity) bool { return p.Type == itemType }).EntityID
	data := waitFor[*packet.SetEntityData](b, func(p *packet.SetEntityData) bool { return p.EntityID == dropped })

	if !item.Equal(data.Values[0].Item, item.Of(stone, 5)) {
		t.Fatalf("Alice dropped %+v", data.Values[0].Item)
	}

	// A second later her body vanishes in a puff of smoke.
	waitFor[*packet.EntityEvent](b, isEntityEvent(alice, packet.EntityEventPoof))
	waitFor[*packet.RemoveEntities](b, func(p *packet.RemoveEntities) bool { return slices.Contains(p.EntityIDs, alice) })

	// She respawns at the world spawn, healthy and fed, and Bob sees her
	// there.
	a.send(&packet.ClientCommand{Action: packet.ClientCommandRespawn})

	respawn := waitFor[*packet.Respawn](a, nil)

	if respawn.Spawn.GameMode != packet.GameModeSurvival || respawn.Spawn.DeathLocation == nil || respawn.DataToKeep != 0 {
		t.Fatalf("respawned with %+v", respawn)
	}

	if pos := waitFor[*packet.PlayerPosition](a, nil); pos.X != srv.spawn.X || pos.Y != srv.spawn.Y || pos.Z != srv.spawn.Z {
		t.Fatalf("respawned at %v, %v, %v", pos.X, pos.Y, pos.Z)
	}

	if health := waitFor[*packet.SetHealth](a, nil); health.Health != maxHealth || health.Food != food.MaxLevel || health.Saturation != 5 {
		t.Fatalf("respawned with %+v", health)
	}

	waitFor[*packet.AddEntity](b, func(p *packet.AddEntity) bool { return p.EntityID == alice })
}

// The void kills even creative players.
func TestVoidDamage(t *testing.T) {
	_, addr := startServer(t, testConfig(t.TempDir()))
	a, alice := joinLoaded(t, addr, "Alice")
	void := damageTypes.MustID("minecraft:out_of_world")

	a.send(&packet.MovePlayerPos{X: a.pos[0], Y: float64(world.Overworld.MinY - voidDepth - 1), Z: a.pos[2]})

	if event := waitFor[*packet.DamageEvent](a, nil); event.EntityID != alice || event.DamageType != void {
		t.Fatalf("damage event %+v", event)
	}

	if kill := waitFor[*packet.PlayerCombatKill](a, nil); kill.Message.Translate != "death.attack.outOfWorld" {
		t.Fatalf("death screen %+v", kill.Message)
	}
}

// An empty food bar hurts.
func TestStarvation(t *testing.T) {
	conf := testConfig(t.TempDir())
	conf.GameMode = "survival"
	srv, addr := startServer(t, conf)
	a, _ := joinLoaded(t, addr, "Alice")

	p := srv.playerByName("Alice")
	p.mu.Lock()
	p.food = food.Data{TickTimer: 79}
	p.mu.Unlock()

	if event := waitFor[*packet.DamageEvent](a, nil); event.DamageType != damageTypes.MustID("minecraft:starve") {
		t.Fatalf("damage event %+v", event)
	}

	if health := waitFor[*packet.SetHealth](a, func(p *packet.SetHealth) bool { return p.Health < maxHealth }); health.Health != 19 || health.Food != 0 {
		t.Fatalf("health after starving: %+v", health)
	}
}
