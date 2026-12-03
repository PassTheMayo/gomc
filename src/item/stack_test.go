package item

import (
	"math"
	"reflect"
	"testing"

	"main/src/attribute"
	"main/src/nbt"
	"main/src/protocol"
	"main/src/registry"
	"main/src/text"
)

func TestSameItemSameComponents(t *testing.T) {
	sword := Stack{Count: 1, Item: 5, Components: []Component{{Type: 1, Data: []byte{1}}, {Type: 2, Data: []byte{2}}}}
	reordered := Stack{Count: 3, Item: 5, Components: []Component{{Type: 2, Data: []byte{2}}, {Type: 1, Data: []byte{1}}}}

	cases := []struct {
		a, b Stack
		want bool
	}{
		{Of(5, 1), Of(5, 64), true},
		{Of(5, 1), Of(6, 1), false},
		{Of(5, 1), Stack{}, false},
		{sword, reordered, true},
		{sword, Of(5, 1), false},
		{Stack{Count: 1, Item: 5, Removed: []int32{3}}, Of(5, 1), false},
	}

	for _, c := range cases {
		if got := SameItemSameComponents(c.a, c.b); got != c.want {
			t.Errorf("SameItemSameComponents(%+v, %+v) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestIsEnchanted(t *testing.T) {
	if !(Stack{Count: 1, Components: []Component{{Type: enchantments, Data: []byte{1, 0, 1}}}}).IsEnchanted() {
		t.Error("a stack with an enchantment is not enchanted")
	}

	if (Stack{Count: 1, Components: []Component{{Type: enchantments, Data: []byte{0}}}}).IsEnchanted() {
		t.Error("a stack with an empty enchantments component is enchanted")
	}
}

func TestSwingAnimations(t *testing.T) {
	items := registry.MustGet(registry.Item)
	spear := Of(items.MustID("minecraft:iron_spear"), 1)
	custom := Stack{Count: 1, Item: 1, Components: []Component{{Type: attackAnimation, Data: []byte{byte(SwingStab), 30}}}}

	cases := []struct {
		got, want SwingAnimation
	}{
		{Of(1, 1).AttackAnimation(), DefaultSwing},
		{spear.AttackAnimation(), SwingAnimation{Type: SwingStab, Duration: 19}},
		{spear.InteractAnimation(), DefaultSwing},
		{custom.AttackAnimation(), SwingAnimation{Type: SwingStab, Duration: 30}},
		{Stack{Count: 1, Item: spear.Item, Removed: []int32{attackAnimation}}.AttackAnimation(), DefaultSwing},
	}

	for i, c := range cases {
		if c.got != c.want {
			t.Errorf("case %d: got %+v, want %+v", i, c.got, c.want)
		}
	}
}

func TestProperties(t *testing.T) {
	items := registry.MustGet(registry.Item)
	blocks := registry.MustGet(registry.Block)
	id := func(name string) int32 { return items.MustID(name) }

	if got := Of(id("minecraft:ender_pearl"), 1).MaxStackSize(); got != 16 {
		t.Errorf("ender pearls stack to %d", got)
	}

	if got := Of(id("minecraft:stone"), 1).MaxStackSize(); got != 64 {
		t.Errorf("stone stacks to %d", got)
	}

	helmet, _ := Of(id("minecraft:iron_helmet"), 1).Equippable()
	shield, _ := Of(id("minecraft:shield"), 1).Equippable()
	elytra, _ := Of(id("minecraft:elytra"), 1).Equippable()

	if helmet == nil || helmet.Slot != SlotHead || helmet.Sound != "minecraft:item.armor.equip_iron" || !helmet.Swappable {
		t.Errorf("iron helmet is worn as %+v", helmet)
	}

	if shield == nil || shield.Slot != SlotOffHand || shield.Swappable || shield.Sound != defaultEquipSound {
		t.Errorf("shield is worn as %+v", shield)
	}

	if elytra == nil || elytra.Slot != SlotChest || elytra.DamageOnHurt {
		t.Errorf("elytra is worn as %+v", elytra)
	}

	if _, ok := Of(id("minecraft:wolf_armor"), 1).Equippable(); ok {
		t.Error("players can wear wolf armor")
	}

	// A max_stack_size component overrides the default.
	custom := Stack{Count: 1, Item: id("minecraft:stone"), Components: []Component{{Type: maxStackSize, Data: []byte{99}}}}

	if custom.MaxStackSize() != 99 {
		t.Errorf("a stack size component of 99 gave %d", custom.MaxStackSize())
	}

	stone, obsidian, cobweb := blocks.MustID("minecraft:stone"), blocks.MustID("minecraft:obsidian"), blocks.MustID("minecraft:cobweb")

	cases := []struct {
		tool  string
		block int32
		want  bool
	}{
		{"minecraft:wooden_pickaxe", stone, true},
		{"minecraft:wooden_pickaxe", obsidian, false},
		{"minecraft:diamond_pickaxe", obsidian, true},
		{"minecraft:diamond_shovel", stone, false},
		{"minecraft:shears", cobweb, true},
		{"minecraft:stick", stone, false},
	}

	for _, c := range cases {
		if got := PropertiesOf(id(c.tool)).CorrectForDrops(c.block); got != c.want {
			t.Errorf("%s harvesting block %d = %v, want %v", c.tool, c.block, got, c.want)
		}
	}

	// Swords cut cobwebs fast and bamboo at once, but harvest neither by a
	// rule that only sets a speed; and they can't break blocks in creative.
	bamboo, dirt := blocks.MustID("minecraft:bamboo"), blocks.MustID("minecraft:dirt")

	speeds := []struct {
		tool  string
		block int32
		want  float32
	}{
		{"minecraft:diamond_pickaxe", stone, 8},
		{"minecraft:diamond_pickaxe", dirt, 1},
		{"minecraft:golden_shovel", dirt, 12},
		{"minecraft:iron_sword", cobweb, 15},
		{"minecraft:iron_sword", bamboo, math.MaxFloat32},
		{"minecraft:stick", stone, 1},
	}

	for _, c := range speeds {
		if got := PropertiesOf(id(c.tool)).MiningSpeed(c.block); got != c.want {
			t.Errorf("%s mines block %d at %v, want %v", c.tool, c.block, got, c.want)
		}
	}

	if PropertiesOf(id("minecraft:iron_sword")).CorrectForDrops(bamboo) {
		t.Error("a speed rule made a sword harvest bamboo")
	}

	for name, want := range map[string]bool{"minecraft:iron_sword": false, "minecraft:mace": false, "minecraft:iron_pickaxe": true, "minecraft:stick": true} {
		if got := PropertiesOf(id(name)).CanDestroyBlocksInCreative(); got != want {
			t.Errorf("%s breaks blocks in creative: %v, want %v", name, got, want)
		}
	}
}

func TestEnchantmentLevel(t *testing.T) {
	enchantments := registry.MustGet(registry.DataComponentType).MustID("minecraft:enchantments")
	fortune, silk := Enchantment("minecraft:fortune"), Enchantment("minecraft:silk_touch")
	s := Stack{Count: 1, Item: 1, Components: []Component{{Type: enchantments, Data: []byte{1, byte(fortune), 3}}}}

	if s.EnchantmentLevel(fortune) != 3 || s.EnchantmentLevel(silk) != 0 || Of(1, 1).EnchantmentLevel(fortune) != 0 {
		t.Fatalf("enchantment levels fortune=%d silk_touch=%d", s.EnchantmentLevel(fortune), s.EnchantmentLevel(silk))
	}
}

// Food and drinks get the components of vanilla's item report, with the
// consumable's defaults filled in.
func TestConsumables(t *testing.T) {
	items := registry.MustGet(registry.Item)
	bread, honey, chorus := Of(items.MustID("minecraft:bread"), 1), Of(items.MustID("minecraft:honey_bottle"), 1), Of(items.MustID("minecraft:chorus_fruit"), 1)

	if f, ok := bread.Food(); !ok || f != (Food{Nutrition: 5, Saturation: 6}) {
		t.Errorf("bread has food %+v", f)
	}

	if c, ok := bread.Consumable(); !ok || c.ConsumeTicks() != 32 || c.Animation != AnimationEat || c.Sound != "minecraft:entity.generic.eat" || !c.HasConsumeParticles {
		t.Errorf("bread has consumable %+v", c)
	}

	c, _ := honey.Consumable()
	remainder, hasRemainder := honey.UseRemainder()

	if c.ConsumeTicks() != 40 || c.Animation != AnimationDrink || c.HasConsumeParticles || !hasRemainder || items.Entries[remainder] != "minecraft:glass_bottle" {
		t.Errorf("honey bottle has consumable %+v and remainder %d", c, remainder)
	}

	if f, _ := chorus.Food(); !f.CanAlwaysEat {
		t.Error("chorus fruit can always be eaten")
	}

	if cooldown, ok := chorus.UseCooldown(); !ok || cooldown.Ticks() != 20 || cooldown.Group != "minecraft:chorus_fruit" {
		t.Errorf("chorus fruit has cooldown %+v", cooldown)
	}

	if c, _ := chorus.Consumable(); len(c.Effects) != 1 || c.Effects[0] != (ConsumeEffect{Type: EffectTeleportRandomly, Diameter: 16}) {
		t.Errorf("chorus fruit has effects %+v", c.Effects)
	}

	if _, ok := Of(items.MustID("minecraft:stone"), 1).Consumable(); ok {
		t.Error("stone is consumable")
	}
}

// A stack's own food component wins over its item's, and removing the
// components makes food inedible.
func TestChangedFood(t *testing.T) {
	bread := Of(registry.MustGet(registry.Item).MustID("minecraft:bread"), 1)
	changed := bread
	changed.Components = []Component{{Type: foodComponent, Data: []byte{2, 0x40, 0x80, 0, 0, 1}}}

	if f, ok := changed.Food(); !ok || f != (Food{Nutrition: 2, Saturation: 4, CanAlwaysEat: true}) {
		t.Errorf("changed food decoded as %+v, %v", f, ok)
	}

	removed := bread
	removed.Removed = []int32{foodComponent, consumableComponent}

	if _, ok := removed.Food(); ok {
		t.Error("removed food component still applies")
	}

	if _, ok := removed.Consumable(); ok {
		t.Error("removed consumable component still applies")
	}
}

func TestDurability(t *testing.T) {
	items := registry.MustGet(registry.Item)
	sword := Of(items.MustID("minecraft:diamond_sword"), 1)

	if !sword.IsDamageable() || sword.MaxDamage() != 1561 || sword.Damage() != 0 || sword.IsBroken() {
		t.Fatalf("new diamond sword: damageable %v, max %d, damage %d", sword.IsDamageable(), sword.MaxDamage(), sword.Damage())
	}

	worn := sword.WithDamage(100)

	if worn.Damage() != 100 || len(worn.Components) != 1 || len(sword.Components) != 0 {
		t.Fatalf("damaging a sword gave %+v and changed the original to %+v", worn, sword)
	}

	if broken := worn.WithDamage(5000); broken.Damage() != 1561 || !broken.IsBroken() {
		t.Errorf("a sword damaged past its durability has damage %d", broken.Damage())
	}

	// Repairing it completely leaves no damage component, like vanilla.
	if repaired := worn.WithDamage(0); len(repaired.Components) != 0 || !SameItemSameComponents(repaired, sword) {
		t.Errorf("repaired sword has components %+v", repaired.Components)
	}

	unbreakable := Stack{Count: 1, Item: sword.Item, Components: []Component{{Type: unbreakableComponent}}}

	if unbreakable.IsDamageable() || Of(items.MustID("minecraft:stone"), 1).IsDamageable() {
		t.Error("unbreakable swords and stone must not wear out")
	}
}

func TestAttributeModifiers(t *testing.T) {
	items := registry.MustGet(registry.Item)
	sword := Of(items.MustID("minecraft:diamond_sword"), 1)
	mods := sword.AttributeModifiers()

	if len(mods) != 2 || mods[0].Attribute != attribute.AttackDamage || mods[0].Modifier.Amount != 6 || mods[0].Slot != GroupMainHand ||
		mods[1].Attribute != attribute.AttackSpeed || float32(mods[1].Modifier.Amount) != -2.4 {
		t.Fatalf("diamond sword modifiers %+v", mods)
	}

	// A changed component replaces the defaults: one armor modifier for the
	// chest with hidden display, and one of an unknown attribute.
	w := protocol.NewWriter()
	w.VarInt(2)
	w.VarInt(attribute.Armor.ID)
	w.String("minecraft:custom")
	w.Double(3)
	w.VarInt(int32(attribute.AddMultipliedTotal))
	w.VarInt(int32(GroupChest))
	w.VarInt(1)
	w.VarInt(9999)
	w.String("minecraft:unknown")
	w.Double(1)
	w.VarInt(0)
	w.VarInt(int32(GroupAny))
	w.VarInt(0)

	custom := Stack{Count: 1, Item: sword.Item, Components: []Component{{Type: attributeModifiersComponent, Data: w.Bytes()}}}
	want := []AttributeModifier{{
		Attribute: attribute.Armor,
		Modifier:  attribute.Modifier{ID: "minecraft:custom", Amount: 3, Operation: attribute.AddMultipliedTotal},
		Slot:      GroupChest,
	}}

	if got := custom.AttributeModifiers(); !reflect.DeepEqual(got, want) {
		t.Errorf("changed modifiers %+v", got)
	}

	if got := (Stack{Count: 1, Item: sword.Item, Removed: []int32{attributeModifiersComponent}}).AttributeModifiers(); got != nil {
		t.Errorf("removed modifiers %+v", got)
	}
}

func TestSlotGroups(t *testing.T) {
	cases := []struct {
		group SlotGroup
		slot  EquipmentSlot
		want  bool
	}{
		{GroupAny, SlotFeet, true},
		{GroupHand, SlotOffHand, true},
		{GroupHand, SlotHead, false},
		{GroupArmor, SlotChest, true},
		{GroupArmor, SlotBody, true},
		{GroupArmor, SlotMainHand, false},
		{GroupMainHand, SlotMainHand, true},
		{GroupMainHand, SlotOffHand, false},
		{GroupLegs, SlotLegs, true},
		{GroupHead, SlotChest, false},
		{GroupSaddle, SlotSaddle, true},
	}

	for _, c := range cases {
		if got := c.group.Contains(c.slot); got != c.want {
			t.Errorf("group %d contains slot %s = %v, want %v", c.group, c.slot.Name(), got, c.want)
		}
	}
}

func TestRarityAndNames(t *testing.T) {
	items := registry.MustGet(registry.Item)
	enchanted := Stack{Count: 1, Item: items.MustID("minecraft:diamond_sword"), Components: []Component{{Type: enchantments, Data: []byte{1, 0, 1}}}}

	if Of(items.MustID("minecraft:stone"), 1).Rarity() != Common || Of(items.MustID("minecraft:elytra"), 1).Rarity() != Epic || enchanted.Rarity() != Rare {
		t.Error("wrong rarities for stone, elytra or an enchanted sword")
	}

	name := text.Text("Excalibur")
	named := Stack{Count: 1, Item: enchanted.Item, Components: []Component{{Type: customNameComponent, Data: nbt.Append(nil, name.NBT())}}}

	got, ok := named.NamedDisplayName()

	if !ok || got.Translate != "chat.square_brackets" || got.Color != "white" || !got.With[0].Italic || got.With[0].Extra[0].Text != "Excalibur" {
		t.Errorf("display name %+v", got)
	}

	if _, ok := Of(enchanted.Item, 1).NamedDisplayName(); ok {
		t.Error("a stack without a custom name has a named display name")
	}
}
