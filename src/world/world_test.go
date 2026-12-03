package world

import (
	"bytes"
	"io"
	"log/slog"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"main/src/block"
	"main/src/blockentity"
	"main/src/nbt"
	"main/src/packet"
	"main/src/protocol"
	"main/src/uuid"
)

func TestContainerRoundTrip(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))

	for _, distinct := range []int{1, 2, 16, 17, 200, 300, 4096} {
		values := make([]int32, BlockStates.size)

		for i := range values {
			values[i] = int32(rng.IntN(distinct)) * 7
		}

		c := ContainerFromValues(BlockStates, values)

		if !reflect.DeepEqual(c.Values(), values) {
			t.Fatalf("%d distinct values: Values() mismatch", distinct)
		}

		w := protocol.NewWriter()
		c.Encode(w)

		r := protocol.NewReader(w.Bytes())
		decoded := DecodeContainer(BlockStates, r)

		if err := r.Finish(); err != nil {
			t.Fatalf("%d distinct values: %v", distinct, err)
		}

		if !reflect.DeepEqual(decoded.Values(), values) {
			t.Fatalf("%d distinct values: network round trip mismatch", distinct)
		}
	}
}

func TestContainerBits(t *testing.T) {
	cases := map[int]int{1: 0, 2: 4, 16: 4, 17: 5, 256: 8, 257: BlockStates.globalBits}

	for n, want := range cases {
		if got := BlockStates.bitsForPalette(n); got != want {
			t.Errorf("block palette of %d uses %d bits, want %d", n, got, want)
		}
	}

	if BlockStates.globalBits != 16 {
		t.Errorf("global block palette uses %d bits, want 16 for 35723 states", BlockStates.globalBits)
	}

	if Biomes.bitsForPalette(2) != 1 || Biomes.bitsForPalette(9) != Biomes.globalBits {
		t.Error("biome palette bits do not follow the vanilla strategy")
	}
}

func TestChunkPacket(t *testing.T) {
	stone := block.MustParse("stone")
	water := block.MustParse("water")
	buf := NewChunkBuffer(ChunkPos{X: 2, Z: -3}, Overworld, 0)

	for x := range 16 {
		for z := range 16 {
			for y := Overworld.MinY; y <= 60; y++ {
				buf.SetBlock(x, y, z, stone)
			}

			buf.SetBlock(x, 61, z, water)
			buf.SetBlock(x, 62, z, water)
		}
	}

	c := buf.Build()

	if c.Block(5, 60, 5) != stone || c.Block(5, 62, 5) != water || !block.IsAir(c.Block(5, 63, 5)) {
		t.Fatal("chunk does not hold the blocks written to the buffer")
	}

	var p *packet.LevelChunkWithLight
	c.SendPacket(func(sent *packet.LevelChunkWithLight) { p = sent })

	// Section data decodes back to the same blocks.
	r := protocol.NewReader(p.Data)

	c.Read(func(sections []*Section) {
		for i := range Overworld.Sections() {
			s := DecodeSection(r)

			if !reflect.DeepEqual(s.BlockValues(), sections[i].BlockValues()) {
				t.Fatalf("section %d does not decode to the same blocks", i)
			}
		}
	})

	if err := r.Finish(); err != nil {
		t.Fatal(err)
	}

	// Both heightmaps report the top of the water: y=62 is 62+64+1 above the bottom.
	for _, h := range p.Heightmaps {
		if got := h.Data[0] & (1<<9 - 1); got != 127 {
			t.Errorf("heightmap %d reports %d for column 0, want 127", h.Type, got)
		}
	}

	light := p.Light

	// Sections fully underground are dark, sections above the water are lit.
	if !light.EmptySkyMask.Get(1) || !light.SkyMask.Get(Overworld.Sections()+1) {
		t.Error("unexpected sky light masks")
	}

	for i := range Overworld.Sections() + 2 {
		if light.SkyMask.Get(i) == light.EmptySkyMask.Get(i) {
			t.Errorf("light section %d must be either lit or empty", i)
		}

		if !light.EmptyBlockMask.Get(i) {
			t.Errorf("light section %d must have empty block light", i)
		}
	}

	_ = packet.Encode(p)
}

type memoryStorage struct {
	saved map[ChunkPos]*Chunk
}

func (m *memoryStorage) LoadChunk(pos ChunkPos, _ Dimension) (*Chunk, error) {
	return m.saved[pos], nil
}

func (m *memoryStorage) SaveChunk(c *Chunk) error {
	m.saved[c.Pos] = c
	return nil
}

func (m *memoryStorage) HasChunk(pos ChunkPos) (bool, error) {
	_, ok := m.saved[pos]
	return ok, nil
}

type stoneGenerator struct{}

func (stoneGenerator) Generate(buf *ChunkBuffer) {
	for x := range 16 {
		for z := range 16 {
			buf.SetBlock(x, 0, z, block.MustParse("stone"))
		}
	}
}

func (stoneGenerator) Spawn() (int, int)   { return 0, 0 }
func (stoneGenerator) DefaultBiome() int32 { return 0 }

func TestWorldLifecycle(t *testing.T) {
	store := &memoryStorage{saved: make(map[ChunkPos]*Chunk)}
	w := New(Overworld, stoneGenerator{}, store, slog.New(slog.NewTextHandler(io.Discard, nil)))
	pos := ChunkPos{X: 1, Z: 1}

	a := w.Acquire(pos)
	b := w.Acquire(pos)

	if a != b {
		t.Fatal("acquiring a loaded chunk must return the same chunk")
	}

	w.Release(pos)
	w.UnloadIdle(0)

	if w.LoadedChunks() != 1 {
		t.Fatal("a referenced chunk must stay loaded")
	}

	w.Release(pos)
	w.UnloadIdle(0)

	if w.LoadedChunks() != 0 || store.saved[pos] != a {
		t.Fatal("an idle chunk must be saved and unloaded")
	}

	if w.Acquire(pos) != a {
		t.Fatal("a saved chunk must be loaded from storage")
	}
}

func TestPregenerate(t *testing.T) {
	store := &memoryStorage{saved: make(map[ChunkPos]*Chunk)}
	w := New(Overworld, stoneGenerator{}, store, slog.New(slog.NewTextHandler(io.Discard, nil)))
	pos := ChunkPos{X: 4, Z: -2}

	generated, err := w.Pregenerate(pos)

	if err != nil || !generated || store.saved[pos] == nil {
		t.Fatalf("Pregenerate = %v, %v; saved %v", generated, err, store.saved[pos] != nil)
	}

	if w.LoadedChunks() != 0 {
		t.Fatal("a pregenerated chunk must not stay loaded")
	}

	if generated, _ = w.Pregenerate(pos); generated {
		t.Fatal("a saved chunk must not be generated again")
	}

	viewed := ChunkPos{X: 9, Z: 9}
	w.Acquire(viewed)

	if generated, _ = w.Pregenerate(viewed); generated || store.saved[viewed] != nil {
		t.Fatal("a loaded chunk is saved when it unloads, not by pregeneration")
	}
}

func TestSetBlock(t *testing.T) {
	store := &memoryStorage{saved: make(map[ChunkPos]*Chunk)}
	w := New(Overworld, stoneGenerator{}, store, slog.New(slog.NewTextHandler(io.Discard, nil)))
	stone, chest := block.MustParse("stone"), block.MustParse("chest")

	if w.SetBlock(-3, 1, 17, stone) {
		t.Fatal("blocks of unloaded chunks cannot change")
	}

	pos := ChunkPos{X: -1, Z: 1}
	c := w.Acquire(pos)

	var before *packet.LevelChunkWithLight
	c.SendPacket(func(p *packet.LevelChunkWithLight) { before = p })

	// Fill a section with many different states to force the palette to grow.
	for i := range 300 {
		w.SetBlock(-16+i%16, 100+i/256, 16+i/16%16, block.StateID(1+i))
	}

	var changes []block.StateID
	w.BlockChanged = func(x, y, z int, s block.StateID) {
		if x != -3 || y != 1 || z != 17 {
			t.Errorf("change reported at %d %d %d", x, y, z)
		}

		changes = append(changes, s)
	}

	w.SetBlock(-3, 1, 17, chest)
	w.SetBlock(-3, 1, 17, chest)

	if got, _ := w.Block(-3, 1, 17); got != chest || len(changes) != 1 || changes[0] != chest {
		t.Fatalf("block is %s with changes %v", got, changes)
	}

	if got, _ := w.Block(-16+299%16, 101, 16+299/16%16); got != block.StateID(300) {
		t.Fatalf("palette growth lost a block: %s", got)
	}

	var after *packet.LevelChunkWithLight
	c.SendPacket(func(p *packet.LevelChunkWithLight) { after = p })

	isChest := func(be packet.BlockEntity) bool {
		return be.PackedXZ == 13<<4|1 && be.Y == 1 && be.Type == blockEntityTypes.MustID("minecraft:chest")
	}

	if after == before || !slices.ContainsFunc(after.BlockEntities, isChest) {
		t.Fatalf("changed chunk packet has block entities %+v", after.BlockEntities)
	}

	// Edited chunks are saved even though they were loaded from storage.
	if err := w.Save(); err != nil || store.saved[pos] == nil {
		t.Fatalf("edited chunk was not saved: %v", err)
	}

	store.saved[pos] = nil

	if err := w.Save(); err != nil || store.saved[pos] != nil {
		t.Fatal("an unchanged chunk must not be saved again")
	}
}

// everywhere lets every loaded chunk tick.
func everywhere(ChunkPos) bool { return true }

func TestScheduledTicks(t *testing.T) {
	store := &memoryStorage{saved: make(map[ChunkPos]*Chunk)}
	w := New(Overworld, stoneGenerator{}, store, slog.New(slog.NewTextHandler(io.Discard, nil)))
	now := int64(100)
	w.Clock = func() int64 { return now }

	w.ScheduleTick(1, 1, 1, false, "minecraft:sand", 2, 0)

	if w.HasScheduledTick(1, 1, 1, false, "minecraft:sand") {
		t.Fatal("a tick was scheduled in an unloaded chunk")
	}

	pos := ChunkPos{}
	w.Acquire(pos)

	w.ScheduleTick(1, 1, 1, false, "minecraft:sand", 2, 0)
	w.ScheduleTick(1, 1, 1, false, "minecraft:sand", 1, 0)
	w.ScheduleTick(2, 1, 1, false, "minecraft:oak_button", 2, 0)
	w.ScheduleTick(3, 1, 1, false, "minecraft:repeater", 2, -1)
	w.ScheduleTick(1, 1, 1, true, "minecraft:water", 5, 0)

	if !w.HasScheduledTick(1, 1, 1, false, "minecraft:sand") || w.HasScheduledTick(1, 1, 1, false, "minecraft:gravel") {
		t.Fatal("HasScheduledTick doesn't tell the sand tick apart")
	}

	now++

	if due := w.DueTicks(everywhere); len(due) != 0 {
		t.Fatalf("%d ticks ran early", len(due))
	}

	now++

	// Ticks of chunks that don't tick wait, however late.
	if due := w.DueTicks(func(ChunkPos) bool { return false }); len(due) != 0 {
		t.Fatalf("%d ticks ran in a chunk that doesn't tick", len(due))
	}

	due := w.DueTicks(everywhere)

	// The repeater has the higher priority; the others run in order, and the
	// second tick for the sand was a duplicate.
	if len(due) != 3 || due[0].Type != "minecraft:repeater" || due[1].Type != "minecraft:sand" || due[2].Type != "minecraft:oak_button" {
		t.Fatalf("due ticks: %+v", due)
	}

	if w.HasScheduledTick(1, 1, 1, false, "minecraft:sand") || !w.HasScheduledTick(1, 1, 1, true, "minecraft:water") {
		t.Fatal("a tick that ran is still scheduled, or the fluid tick is gone")
	}

	// A waiting tick is stored with the time it has left and makes its chunk
	// worth saving.
	c := w.loaded(pos)

	if saved := c.SavedTicks(); len(saved) != 1 || saved[0].Delay != 3 || !saved[0].Fluid {
		t.Fatalf("saved ticks: %+v", saved)
	}

	if err := w.Save(); err != nil || store.saved[pos] == nil {
		t.Fatalf("a chunk with scheduled ticks was not saved: %v", err)
	}

	// Time stands still for the ticks of an unloaded chunk.
	restored := NewChunk(pos, Overworld, nil)
	restored.RestoreTicks(c.SavedTicks())
	store.saved[pos] = restored
	w.Release(pos)
	w.UnloadIdle(0)
	now += 1000
	w.Acquire(pos)

	if len(w.DueTicks(everywhere)) != 0 {
		t.Fatal("a stored tick ran as soon as its chunk loaded")
	}

	now += 3

	if due = w.DueTicks(everywhere); len(due) != 1 || due[0].Type != "minecraft:water" {
		t.Fatalf("stored tick after its delay: %+v", due)
	}
}

// TestBlockEntities checks that a block entity lasts as long as its block,
// whatever state the block takes, and that what clients see of it is sent
// with its chunk and announced when it changes.
func TestBlockEntities(t *testing.T) {
	store := &memoryStorage{saved: make(map[ChunkPos]*Chunk)}
	w := New(Overworld, stoneGenerator{}, store, slog.New(slog.NewTextHandler(io.Discard, nil)))

	var announced []nbt.Compound
	w.BlockEntityChanged = func(_, _, _ int, typ string, data nbt.Compound) {
		if typ == "minecraft:sign" {
			announced = append(announced, data)
		}
	}

	pos := ChunkPos{}
	c := w.Acquire(pos)
	defer w.Release(pos)

	if w.BlockEntity(2, 5, 3) != nil || w.SetBlockEntity(2, 5, 3, blockentity.New("minecraft:sign")) {
		t.Fatal("stone has a block entity")
	}

	w.SetBlock(2, 5, 3, block.MustParse("oak_sign[rotation=0]"))
	sign := w.BlockEntity(2, 5, 3).(blockentity.Sign)
	sign.Front = sign.Front.WithLines([4]string{"kept"})
	version := c.Version()

	if !w.SetBlockEntity(2, 5, 3, sign) || len(announced) != 1 || c.Version() == version {
		t.Fatalf("a sign change was announced %d times, version %d after %d", len(announced), c.Version(), version)
	}

	// A change only the server knows of, like who edits the sign, is
	// neither announced nor saved.
	sign.Editor = uuid.OfflinePlayer("Alice")
	version = c.Version()

	if w.SetBlockEntity(2, 5, 3, sign); len(announced) != 1 || c.Version() != version {
		t.Fatal("a change clients don't see was announced or saved")
	}

	var chunk *packet.LevelChunkWithLight
	c.SendPacket(func(p *packet.LevelChunkWithLight) { chunk = p })

	if len(chunk.BlockEntities) != 1 || !bytes.Equal(chunk.BlockEntities[0].Data, nbt.Append(nil, announced[0])) {
		t.Fatalf("chunk packet has block entities %+v", chunk.BlockEntities)
	}

	// Turning keeps the text, becoming another block loses it.
	w.SetBlock(2, 5, 3, block.MustParse("oak_sign[rotation=4]"))

	if got := w.BlockEntity(2, 5, 3).(blockentity.Sign); got.Front.Lines[0].Text != "kept" {
		t.Fatalf("a turned sign reads %+v", got.Front)
	}

	w.SetBlock(2, 5, 3, block.MustParse("birch_sign"))

	if got := w.BlockEntity(2, 5, 3).(blockentity.Sign); got.Front.HasMessage() {
		t.Fatalf("a new sign reads %+v", got.Front)
	}

	w.SetBlock(2, 5, 3, block.MustParse("stone"))

	if len(c.SavedBlockEntities()) != 0 {
		t.Fatalf("a broken sign left block entities %+v", c.SavedBlockEntities())
	}
}
