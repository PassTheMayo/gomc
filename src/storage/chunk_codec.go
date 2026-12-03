package storage

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"math/bits"

	"main/src/block"
	"main/src/nbt"
	"main/src/protocol"
	"main/src/registry"
	"main/src/world"
)

// Chunks are stored zlib compressed as:
//
//	version u8, section count VarInt, then per section the block states and
//	the biomes, each as a palette of names followed by packed indices, since
//	version 2 the scheduled ticks: a count, then for each whether it is a
//	fluid tick, the name of its block or fluid, its position, the delay it
//	still has to wait and its priority, and since version 3 the block
//	entities: a count, then for each its type, its position and its data as
//	network NBT.
//
// Storing names instead of numeric IDs keeps worlds readable after an update
// renumbers block states or biomes.
const chunkFormatVersion = 3

// maxSavedTicks and maxSavedBlockEntities bound the scheduled ticks and
// block entities read from a stored chunk.
const (
	maxSavedTicks         = 1 << 20
	maxSavedBlockEntities = 1 << 20
)

var biomes = registry.MustGet(registry.Biome)

func encodeChunk(c *world.Chunk) ([]byte, error) {
	w := protocol.NewWriter()
	w.UByte(chunkFormatVersion)

	c.Read(func(sections []*world.Section) {
		w.VarInt(int32(len(sections)))

		for _, s := range sections {
			encodeValues(w, s.BlockValues(), func(v int32) string { return block.StateID(v).String() })
			encodeValues(w, s.BiomeValues(), func(v int32) string { return biomes.Entries[v] })
		}
	})

	ticks := c.SavedTicks()
	w.VarInt(int32(len(ticks)))

	for _, t := range ticks {
		w.Bool(t.Fluid)
		w.String(t.Type)
		w.VarInt(int32(t.X))
		w.VarInt(int32(t.Y))
		w.VarInt(int32(t.Z))
		w.VarLong(t.Delay)
		w.Byte(t.Priority)
	}

	entities := c.SavedBlockEntities()
	w.VarInt(int32(len(entities)))

	for _, e := range entities {
		w.String(e.Type)
		w.VarInt(int32(e.X))
		w.VarInt(int32(e.Y))
		w.VarInt(int32(e.Z))
		w.Raw(nbt.Append(nil, e.Data))
	}

	var buf bytes.Buffer
	zw := zlib.NewWriter(&buf)

	if _, err := zw.Write(w.Bytes()); err != nil {
		return nil, err
	}

	if err := zw.Close(); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

// encodeValues writes the distinct values as names, then each value as a
// palette index packed into longs.
func encodeValues(w *protocol.Writer, values []int32, name func(int32) string) {
	var palette []int32
	index := make(map[int32]uint64)

	for _, v := range values {
		if _, ok := index[v]; !ok {
			index[v] = uint64(len(palette))
			palette = append(palette, v)
		}
	}

	w.VarInt(int32(len(palette)))

	for _, v := range palette {
		w.String(name(v))
	}

	width := bits.Len(uint(len(palette) - 1))
	w.UByte(uint8(width))

	if width == 0 {
		return
	}

	perLong := 64 / width
	data := make([]uint64, (len(values)+perLong-1)/perLong)

	for i, v := range values {
		data[i/perLong] |= index[v] << ((i % perLong) * width)
	}

	w.LongArray(data)
}

func decodeChunk(data []byte, pos world.ChunkPos, dim world.Dimension) (*world.Chunk, error) {
	zr, err := zlib.NewReader(bytes.NewReader(data))

	if err != nil {
		return nil, err
	}

	raw, err := io.ReadAll(zr)

	if err != nil {
		return nil, err
	}

	r := protocol.NewReader(raw)

	version := r.UByte()

	if version < 1 || version > chunkFormatVersion {
		return nil, fmt.Errorf("storage: unsupported chunk format version %d", version)
	}

	n := int(r.VarInt())

	if n != dim.Sections() {
		return nil, fmt.Errorf("storage: chunk has %d sections, dimension has %d", n, dim.Sections())
	}

	sections := make([]*world.Section, n)

	for i := range sections {
		blocks := decodeValues(r, 4096, func(name string) (int32, error) {
			s, err := block.Parse(name)
			return int32(s), err
		})
		biomeIDs := decodeValues(r, 64, func(name string) (int32, error) {
			id, ok := biomes.ID(name)

			if !ok {
				return 0, fmt.Errorf("storage: unknown biome %q", name)
			}

			return id, nil
		})

		if err = r.Err(); err != nil {
			return nil, err
		}

		sections[i] = world.NewSection(blocks, biomeIDs)
	}

	var ticks []world.SavedTick

	if version >= 2 {
		ticks = make([]world.SavedTick, r.Length(maxSavedTicks))

		for i := range ticks {
			ticks[i] = world.SavedTick{
				Fluid: r.Bool(), Type: r.String(32767),
				X: int(r.VarInt()), Y: int(r.VarInt()), Z: int(r.VarInt()),
				Delay: r.VarLong(), Priority: r.Byte(),
			}
		}
	}

	var entities []world.SavedBlockEntity

	if version >= 3 {
		entities = make([]world.SavedBlockEntity, r.Length(maxSavedBlockEntities))

		for i := range entities {
			entities[i] = world.SavedBlockEntity{Type: r.String(32767), X: int(r.VarInt()), Y: int(r.VarInt()), Z: int(r.VarInt())}
			entities[i].Data = readCompound(r)
		}
	}

	if err = r.Finish(); err != nil {
		return nil, err
	}

	c := world.NewChunk(pos, dim, sections)
	c.RestoreTicks(ticks)
	c.RestoreBlockEntities(entities)

	return c, nil
}

// readCompound reads a compound tag in its network form.
func readCompound(r *protocol.Reader) nbt.Compound {
	tag, n, err := nbt.Decode(r.Unread())

	if err != nil {
		r.Fail(err)
		return nil
	}

	r.Skip(n)

	c, ok := tag.(nbt.Compound)

	if !ok {
		r.Fail(errNotCompound)
	}

	return c
}

var (
	errBadPaletteIndex = errors.New("storage: palette index out of range")
	errNotCompound     = errors.New("storage: block entity data is not a compound")
)

func decodeValues(r *protocol.Reader, size int, parse func(string) (int32, error)) []int32 {
	palette := make([]int32, r.Length(size))

	for i := range palette {
		v, err := parse(r.String(32767))

		if err != nil {
			r.Fail(err)
			return nil
		}

		palette[i] = v
	}

	width := int(r.UByte())
	values := make([]int32, size)

	if r.Err() != nil || len(palette) == 0 {
		r.Fail(errBadPaletteIndex)
		return nil
	}

	if width == 0 {
		for i := range values {
			values[i] = palette[0]
		}

		return values
	}

	if width > 32 {
		r.Fail(fmt.Errorf("storage: invalid palette width %d", width))
		return nil
	}

	perLong := 64 / width
	data := r.LongArray((size + perLong - 1) / perLong)
	mask := uint64(1)<<width - 1

	for i := range values {
		if i/perLong >= len(data) {
			r.Fail(errBadPaletteIndex)
			return nil
		}

		idx := data[i/perLong] >> ((i % perLong) * width) & mask

		if idx >= uint64(len(palette)) {
			r.Fail(errBadPaletteIndex)
			return nil
		}

		values[i] = palette[idx]
	}

	return values
}
