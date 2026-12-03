package packet

import (
	"math"
	"reflect"
	"testing"

	"main/src/attribute"
	"main/src/item"
	"main/src/nbt"
	"main/src/profile"
	"main/src/protocol"
	"main/src/registry"
	"main/src/text"
	"main/src/uuid"
)

// Out-of-range difficulties wrap around and unknown game modes read as
// survival, like vanilla's codecs.
func TestDifficultyAndGameModeIDs(t *testing.T) {
	w := protocol.NewWriter()
	w.VarInt(5)

	var d ChangeDifficulty
	d.Decode(protocol.NewReader(w.Bytes()))

	var g ChangeGameMode
	g.Decode(protocol.NewReader(w.Bytes()))

	if d.Difficulty != 1 || g.GameMode != GameModeSurvival {
		t.Fatalf("decoded difficulty %d and game mode %d", d.Difficulty, g.GameMode)
	}
}

func TestRoundTrip(t *testing.T) {
	id := uuid.New()
	prof := profile.GameProfile{ID: id, Name: "Steve", Properties: []profile.Property{
		{Name: "textures", Value: "abc", Signature: "sig"},
		{Name: "other", Value: "def"},
	}}
	name := text.Text("Display").Colored(text.Red)
	steve := text.Text("Steve")
	steve.Click = &text.ClickEvent{Command: "/tell Steve "}
	steve.Hover = &text.HoverEvent{EntityType: "minecraft:player", EntityID: id, Name: text.Text("Steve")}
	steve.Insertion = "Steve"

	var mask protocol.BitSet
	mask.Set(1)
	mask.Set(25)

	// Angles are multiples of 360/256 degrees so they survive byte quantization.
	cases := map[*Table][]Packet{
		HandshakeServerbound: {
			&Intention{ProtocolVersion: 777, ServerAddress: "localhost", ServerPort: 25565, Intent: IntentLogin},
		},
		StatusServerbound: {&StatusRequest{}, &PingRequest{Payload: 42}},
		StatusClientbound: {&StatusResponse{JSON: `{"a":1}`}, &PongResponse{Payload: -42}},
		LoginServerbound: {
			&LoginHello{Name: "Steve", UUID: id},
			&EncryptionResponse{SharedSecret: []byte{1, 2, 3}, Challenge: []byte{4, 5}},
			&LoginAcknowledged{},
			&CustomQueryAnswer{TransactionID: 5, Data: []byte{1, 2}},
			&CustomQueryAnswer{TransactionID: 6, Data: []byte{}},
			&CustomQueryAnswer{TransactionID: 7},
			&CookieResponse{Key: "minecraft:ticket", Payload: []byte{9, 8}},
			&CookieResponse{Key: "minecraft:missing"},
		},
		LoginClientbound: {
			&LoginDisconnect{Reason: text.Translatable("key", text.Text("arg"))},
			&EncryptionRequest{PublicKey: []byte{9, 9}, Challenge: []byte{1, 2, 3, 4}, ShouldAuthenticate: true},
			&LoginFinished{Profile: prof, SessionID: uuid.New()},
			&LoginCompression{Threshold: 256},
			&CustomQuery{TransactionID: 5, Channel: "velocity:player_info", Data: []byte{4}},
		},
		ConfigurationServerbound: {
			&ClientInformation{Locale: "en_us", ViewDistance: 12, ChatColors: true, ModelCustomisation: 0x7F, MainHand: 1, AllowsListing: true},
			&CustomPayload{Channel: "minecraft:brand", Data: []byte{5, 'v', 'a', 'n', 'i', 'l'}},
			&FinishConfiguration{},
			&KeepAlive{ID: 7},
			&SelectKnownPacks{Packs: []KnownPack{{Namespace: "minecraft", ID: "core", Version: "26.3"}}},
			&CookieResponse{Key: "minecraft:ticket", Payload: []byte{1}},
		},
		ConfigurationClientbound: {
			&Disconnect{Reason: text.Text("bye").Colored(text.Red)},
			&RegistryData{Registry: "minecraft:dimension_type", Entries: []RegistryEntry{
				{ID: "minecraft:overworld"},
				{ID: "minecraft:custom", Data: nbt.Compound{{Name: "height", Value: nbt.Int(384)}}},
			}},
			&ServerLinks{Links: []ServerLink{
				{Type: LinkWebsite, URL: "https://example.com"},
				{Type: LinkCustom, Label: text.Text("Map"), URL: "https://example.com/map"},
			}},
			&UpdateEnabledFeatures{Features: []string{"minecraft:vanilla"}},
			&CustomReportDetails{Details: map[string]string{"Server": "Lobby", "Contact": "admin@example.com"}},
			&UpdateTags{Tags: map[string][]registry.Tag{"minecraft:fluid": {{Name: "minecraft:water", Entries: []int32{1, 2}}}}},
		},
		PlayServerbound: {
			&Attack{EntityID: 42},
			&AcceptTeleportation{TeleportID: 3, X: 1.5, Y: 64, Z: -2.5, Yaw: 90, Pitch: -45},
			&ChatCommand{Command: "pregen 10"},
			&ChatCommandSigned{
				Command: "ban Steve griefing", Timestamp: 1700000000000, Salt: 9,
				Signatures: []ArgumentSignature{{Name: "reason", Signature: make([]byte, 256)}},
				LastSeen:   LastSeenUpdate{Offset: 1, Acknowledged: [3]byte{0, 2, 0}, Checksum: 3},
			},
			&ChatCommandSigned{Command: "kick Alex"},
			&ChatSessionUpdate{SessionID: id, ExpiresAt: 1700000000000, PublicKey: []byte{1, 2, 3}, KeySignature: []byte{4, 5}},
			&ConfigurationAcknowledged{},
			&CookieResponse{Key: "minecraft:ticket"},
			&Chat{Message: "hello", Timestamp: 1700000000000, Salt: -3, LastSeen: LastSeenUpdate{Offset: 2, Acknowledged: [3]byte{1, 0, 8}, Checksum: 7}},
			&Chat{Message: "signed", Signature: make([]byte, 256)},
			&ClientCommand{Action: ClientCommandRespawn},
			&ClientCommand{Action: ClientCommandRequestGameRuleValues},
			&ChangeDifficulty{Difficulty: 3},
			&LockDifficulty{Locked: true},
			&ChangeGameMode{GameMode: GameModeSpectator},
			&DebugSubscriptionRequest{Subscriptions: []int32{DebugSubscriptionTickTime, 5}},
			&SetGameRule{Entries: []GameRuleValue{{Rule: "minecraft:keep_inventory", Value: "true"}, {Rule: "minecraft:random_tick_speed", Value: "5"}}},
			&UseItem{Hand: HandOff, Sequence: 4, Yaw: -90, Pitch: 12.5},
			&ChunkBatchReceived{DesiredChunksPerTick: 12.5},
			&MovePlayerPos{X: 1, Y: 2, Z: 3, MoveFlags: MoveFlags{OnGround: true}},
			&MovePlayerPosRot{X: 1, Y: 2, Z: 3, Yaw: 10, Pitch: 20, MoveFlags: MoveFlags{HorizontalCollision: true}},
			&MovePlayerRot{Yaw: 10, Pitch: 20, MoveFlags: MoveFlags{OnGround: true, HorizontalCollision: true}},
			&MovePlayerStatusOnly{MoveFlags: MoveFlags{OnGround: true}},
			&PlayerAbilities{Flags: AbilityFlying},
			&PlayerCommand{EntityID: 5, Action: CommandStartSprinting},
			&PlayerInput{Flags: InputSneak | 1},
			&PlayerLoaded{},
			&Punch{},
			&PlayerAction{Action: ActionStopDestroyBlock, Pos: BlockPos{X: -5, Y: -60, Z: 300}, Face: 1, Sequence: 12},
			&UseItemOn{Hand: HandOff, Pos: BlockPos{X: 1, Y: 2, Z: 3}, Face: 4, CursorX: 0.5, CursorY: 1, CursorZ: 0.25, Inside: true, Sequence: 99},
			&SetCarriedItem{Slot: 8},
			&SetCreativeModeSlot{Slot: 36, Stack: item.Stack{Count: 64, Item: 1, Components: []item.Component{{Type: 5, Data: []byte{1, 2}}}, Removed: []int32{7}}},
			&SetCreativeModeSlot{Slot: 45},
			&ContainerClick{
				StateID: 7, Slot: 36, Button: 1, Mode: ClickPickup,
				Changed: []ChangedSlot{{Slot: 36, Stack: HashedStack{Item: 1, Count: 5, Components: []HashedComponent{{Type: 3, Hash: -9}}, Removed: []int32{4}}}, {Slot: 9}},
				Carried: HashedStack{Item: 1, Count: 59},
			},
			&ContainerClose{ContainerID: 0},
			&PickItemFromBlock{Pos: BlockPos{X: -7, Y: 80, Z: 12}, IncludeData: true},
			&SignUpdate{Pos: BlockPos{X: 3, Y: -60, Z: -9}, Lines: [4]string{"Hello", "", "wörld", "!"}, Front: true},
			&SignUpdate{Pos: BlockPos{X: 3, Y: -60, Z: -9}, Lines: [4]string{"back"}},
		},
		PlayClientbound: {
			&BundleDelimiter{},
			&StartConfiguration{},
			&Transfer{Host: "example.com", Port: 25566},
			&AddEntity{EntityID: 9, UUID: id, Type: 159, X: 1.5, Y: 70, Z: -3.25, Pitch: -45, Yaw: 90, HeadYaw: 45},
			&ChunkBatchStart{},
			&BlockChangedAck{Sequence: 12},
			&BlockUpdate{Pos: BlockPos{X: 1, Y: -64, Z: -1}, State: 9},
			&BlockEntityData{Pos: BlockPos{X: 1, Y: -64, Z: -1}, Type: 7, Data: nbt.Compound{{Name: "is_waxed", Value: nbt.Byte(1)}}},
			&BlockDestruction{EntityID: 4, Pos: BlockPos{X: 1, Y: 60, Z: -1}, Stage: 7},
			&SetExperience{Progress: 0.25, Level: 31, Total: 1500},
			&SetEntityData{EntityID: 12, Values: []EntityDataValue{{Index: DataExperienceValue, Type: DataTypeInt, Int: 37}}},
			&BlockDestruction{EntityID: 4, Pos: BlockPos{X: 1, Y: 60, Z: -1}, Stage: -1},
			&OpenSignEditor{Pos: BlockPos{X: 1, Y: 70, Z: -1}, Front: true},
			&OpenSignEditor{Pos: BlockPos{X: 1, Y: 70, Z: -1}},
			&ChunkBatchFinished{BatchSize: 9},
			&ContainerSetContent{StateID: 3, Items: []item.Stack{{}, {Count: 64, Item: 1, Removed: []int32{4}}, {}}},
			&ContainerSetSlot{ContainerID: InventoryContainer, Slot: 36, Stack: item.Stack{Count: 1, Item: 2}},
			&Commands{Root: 0, Nodes: []CommandNode{
				{Type: NodeRoot, Children: []int32{1}},
				{Type: NodeLiteral, Name: "pregen", Restricted: true, Children: []int32{2, 3}},
				{Type: NodeArgument, Name: "radius", Executable: true, Parser: ParserInteger, Properties: IntegerProperties(1, math.MaxInt32)},
				{Type: NodeArgument, Name: "any", Executable: true, Parser: ParserInteger, Properties: IntegerProperties(math.MinInt32, 5)},
			}},
			&Commands{Root: 0, Nodes: []CommandNode{
				{Type: NodeRoot, Children: []int32{1}},
				{Type: NodeLiteral, Name: "gamemode", Restricted: true, Children: []int32{2}},
				{Type: NodeArgument, Name: "gamemode", Executable: true, Parser: ParserGameMode, Children: []int32{3}},
				{Type: NodeArgument, Name: "target", Executable: true, Parser: ParserEntity, Properties: []byte{EntityPlayersOnly}},
			}},
			&Commands{Root: 0, Nodes: []CommandNode{
				{Type: NodeRoot, Children: []int32{1, 4}},
				{Type: NodeLiteral, Name: "ban", Restricted: true, Children: []int32{2}},
				{Type: NodeArgument, Name: "targets", Executable: true, Parser: ParserGameProfile, Children: []int32{3}},
				{Type: NodeArgument, Name: "reason", Executable: true, Parser: ParserMessage},
				{Type: NodeLiteral, Name: "transfer", Restricted: true, Children: []int32{5}},
				{Type: NodeArgument, Name: "hostname", Executable: true, Parser: ParserString, Properties: StringProperties(StringQuotable), Children: []int32{6}},
				{Type: NodeArgument, Name: "target", Parser: ParserUUID},
			}},
			&EntityPositionSync{EntityID: 9, X: 1, Y: 2, Z: 3, Yaw: 33.3, Pitch: -12, OnGround: true},
			&ForgetLevelChunk{X: -5, Z: 12},
			&GameEvent{Event: GameEventLevelChunksLoadStart},
			&GameEvent{Event: GameEventChangeGameMode, Value: float32(GameModeSpectator)},
			&LevelChunkWithLight{
				X: 3, Z: -4,
				Heightmaps: []Heightmap{{Type: HeightmapMotionBlocking, Data: []uint64{1, 2, 3}}},
				Data:       []byte{0, 1, 2, 3},
				BlockEntities: []BlockEntity{
					{PackedXZ: 0x12, Y: 64, Type: 7},
					{PackedXZ: 0x34, Y: -10, Type: 8, Data: nbt.Append(nil, nbt.Compound{{Name: "id", Value: nbt.String("x")}})},
				},
				Light: LightData{SkyMask: mask, EmptyBlockMask: mask, SkyLight: [][]byte{make([]byte, 2048), make([]byte, 2048)}},
			},
			&Login{
				EntityID: 1, Dimensions: []string{"minecraft:overworld"}, MaxPlayers: 20, ViewDistance: 10, SimulationDistance: 8,
				ShowDeathScreen: true, OnlineMode: true,
				Spawn: SpawnInfo{
					DimensionType: 0, Dimension: "minecraft:overworld", HashedSeed: -99, GameMode: GameModeCreative, PreviousGameMode: -1,
					DeathLocation: &GlobalPos{Dimension: "minecraft:overworld", X: 1, Y: -2, Z: 3}, SeaLevel: 63,
				},
			},
			&MoveEntityPos{EntityID: 9, DX: -4096, DY: 1, DZ: 32767, OnGround: true},
			&MoveEntityPosRot{EntityID: 9, DX: 1, DY: -1, DZ: 0, Yaw: 45, Pitch: 90},
			&MoveEntityRot{EntityID: 9, Yaw: -90, Pitch: 45, OnGround: true},
			&PlayerAbilitiesUpdate{Flags: AbilityInvulnerable | AbilityCanFly | AbilityInstabuild, FlyingSpeed: DefaultFlyingSpeed, WalkingSpeed: DefaultWalkingSpeed},
			&PlayerInfoRemove{UUIDs: []uuid.UUID{id}},
			&SetCursorItem{Stack: item.Stack{Count: 3, Item: 2}},
			&SetEntityMotion{EntityID: 9, VX: 1, VY: -1},
			&SetEntityData{EntityID: 9, Values: []EntityDataValue{{Index: DataItem, Type: DataTypeItemStack, Item: item.Stack{Count: 2, Item: 5}}}},
			&TakeItemEntity{ItemID: 9, CollectorID: 1, Amount: 64},
			&PlayerInfoUpdate{Actions: 0xFF &^ InfoInitializeChat, Entries: []PlayerInfoEntry{
				{Profile: prof, GameMode: 1, Listed: true, Latency: 50, DisplayName: &name, ListOrder: 2, ShowHat: true},
			}},
			&PlayerPosition{TeleportID: 1, X: 1, Y: 2, Z: 3, VX: 0.5, Yaw: 180, Pitch: 0, Relative: 1 << 3},
			&RemoveEntities{EntityIDs: []int32{1, 2, 3}},
			&RotateHead{EntityID: 9, HeadYaw: 90},
			&ServerData{Motd: text.Text("Hello"), Icon: []byte{0x89, 'P', 'N', 'G'}},
			&ServerData{Motd: text.Text("No icon")},
			&SetChunkCacheCenter{X: -1, Z: 7},
			&SetDefaultSpawnPosition{Spawn: GlobalPos{Dimension: "minecraft:overworld", X: 0, Y: 70, Z: 0}, Yaw: 90},
			&SetEntityData{EntityID: 9, Values: []EntityDataValue{
				{Index: DataSharedFlags, Type: DataTypeByte, Byte: FlagCrouching},
				{Index: DataPose, Type: DataTypePose, Pose: PoseCrouching},
			}},
			&SetHeldSlot{Slot: 4},
			&SwingAnimation{EntityID: 9, Hand: HandOff, Animation: item.SwingAnimation{Type: item.SwingStab, Duration: 19}},
			&SetTime{GameTime: 1000, Clocks: []ClockState{{Clock: 0, TotalTicks: 24000, Rate: 1}}},
			&SystemChat{Content: text.Translatable("multiplayer.player.joined", text.Text("Steve")).Colored(text.Yellow)},
			&PlayerChat{GlobalIndex: 3, Sender: id, Message: "hello", Timestamp: 1700000000000, ChatType: 0, Name: steve},
			&PlayerChat{Sender: id, Message: "psst", ChatType: 2, Name: steve, TargetName: &name},
			&SetHealth{Health: 7.5, Food: 18, Saturation: 2.4},
			&DamageEvent{EntityID: 9, DamageType: 10},
			&PlayerCombatKill{PlayerID: 9, Message: text.Translatable("death.attack.outOfWorld", steve)},
			&Respawn{Spawn: SpawnInfo{Dimension: "minecraft:overworld", GameMode: GameModeSurvival, PreviousGameMode: -1, SeaLevel: 63}},
			&EntityEvent{EntityID: 9, Event: EntityEventDeath},
			&EntityEvent{EntityID: 9, Event: EntityEventPermissionLevel + 4},
			&ChangeDifficultyUpdate{Difficulty: 2, Locked: true},
			&TickingState{TickRate: 2.5, Frozen: true},
			&TickingStep{Steps: 100},
			&GameRuleValues{Values: []GameRuleValue{{Rule: "minecraft:pvp", Value: "false"}}},
			&DebugSample{Sample: []int64{50000000, 1000, -1, 0}, Type: DebugSampleTickTime},
			&GameEvent{Event: GameEventImmediateRespawn, Value: 1},
			&SetEntityData{EntityID: 9, Values: []EntityDataValue{
				{Index: DataLivingFlags, Type: DataTypeByte, Byte: LivingUsingItem | LivingOffHand},
				{Index: DataHealth, Type: DataTypeFloat, Float: 19.5},
			}},
			&Sound{Name: "minecraft:entity.player.burp", Source: SoundSourcePlayers, X: 1.5, Y: 64, Z: -2.25, Volume: 0.5, Pitch: 0.95, Seed: -7},
			&Cooldown{Group: "minecraft:chorus_fruit", Ticks: 20},
			&DamageEvent{EntityID: 9, DamageType: 10, CauseID: 3, DirectID: 4, SourcePos: &[3]float64{1, 2.5, -3}},
			&Animate{EntityID: 9, Animation: AnimateCriticalHit},
			&HurtAnimation{EntityID: 9, Yaw: -45},
			&LevelParticles{Particle: 77, X: 1, Y: 64.9, Z: -2, Spread: [3]float32{-0.5, 0, 0.8}, Count: 0},
			&LevelParticles{Particle: 14, OverrideLimiter: true, X: 1, Y: 64.9, Z: -2, Spread: [3]float32{0.1, 0, 0.1}, Speed: 0.2, Count: 3},
			&SetEquipment{EntityID: 9, Slots: []Equipment{{Slot: item.SlotMainHand, Stack: item.Stack{Count: 1, Item: 5}}, {Slot: item.SlotHead}}},
			&UpdateAttributes{EntityID: 9, Attributes: []AttributeSnapshot{
				{Attribute: 1, Base: 0, Modifiers: []attribute.Modifier{{ID: "minecraft:armor.chestplate", Amount: 8}}},
				{Attribute: 5, Base: 4, Modifiers: []attribute.Modifier{{ID: "minecraft:base_attack_speed", Amount: -2.4, Operation: attribute.AddMultipliedTotal}}},
				{Attribute: 8, Base: 4.5},
			}},
		},
	}

	for table, packets := range cases {
		for _, p := range packets {
			decoded, err := table.Decode(table.ID(p), Encode(p))

			if err != nil {
				t.Errorf("%T: %v", p, err)
				continue
			}

			if !reflect.DeepEqual(decoded, p) {
				t.Errorf("%T round trip mismatch:\n got %#v\nwant %#v", p, decoded, p)
			}
		}
	}
}

// Clients length-prefix each component value; the server sends them bare.
func TestItemStackForms(t *testing.T) {
	stack := item.Stack{Count: 2, Item: 300, Components: []item.Component{{Type: 13, Data: []byte{1, 9}}}, Removed: []int32{5}}

	server := protocol.NewWriter()
	writeStack(server, stack)

	if want := []byte{2, 0xAC, 0x02, 1, 1, 13, 1, 9, 5}; !reflect.DeepEqual(server.Bytes(), want) {
		t.Errorf("server-sent stack encoded as %v, want %v", server.Bytes(), want)
	}

	client := protocol.NewWriter()
	writeDelimitedStack(client, stack)

	if want := []byte{2, 0xAC, 0x02, 1, 1, 13, 2, 1, 9, 5}; !reflect.DeepEqual(client.Bytes(), want) {
		t.Errorf("client-sent stack encoded as %v, want %v", client.Bytes(), want)
	}

	r := protocol.NewReader(server.Bytes())
	readStack(r)

	if r.Err() == nil {
		t.Error("decoding a server-sent stack with components succeeded")
	}
}

func TestUnknownPacket(t *testing.T) {
	if _, err := PlayServerbound.Decode(0x7F, nil); err == nil {
		t.Fatal("expected an error for an unknown packet")
	}
}
