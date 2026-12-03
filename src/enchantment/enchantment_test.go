package enchantment

import (
	"math"
	"math/rand/v2"
	"testing"

	"main/src/attribute"
	"main/src/damage"
	"main/src/item"
	"main/src/registry"
)

var (
	items          = registry.MustGet(registry.Item)
	playerType     = registry.MustGet(registry.EntityType).MustID("minecraft:player")
	zombieType     = registry.MustGet(registry.EntityType).MustID("minecraft:zombie")
	enchantmentIDs = registry.MustGet(registry.DataComponentType).MustID("minecraft:enchantments")
)

// enchanted returns a stack of an item with enchantments, as name and level
// pairs.
func enchanted(name string, levels ...any) item.Stack {
	data := []byte{byte(len(levels) / 2)}

	for i := 0; i < len(levels); i += 2 {
		data = append(data, byte(item.Enchantment(levels[i].(string))), byte(levels[i+1].(int)))
	}

	return item.Stack{Count: 1, Item: items.MustID(name), Components: []item.Component{{Type: enchantmentIDs, Data: data}}}
}

// Every enchantment's effects decode, so new effect or condition types fail
// here instead of being ignored.
func TestEveryEnchantmentDecodes(t *testing.T) {
	if len(byID()) != len(registry.MustGet(registry.Enchantment).Entries) {
		t.Fatal("not every enchantment loaded")
	}
}

func TestDamage(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	hit := func(target int32) Hit { return Hit{Target: target, Source: damage.Of(damage.PlayerAttack), Rand: r} }
	sharp := enchanted("minecraft:diamond_sword", "minecraft:sharpness", 5)
	smite := enchanted("minecraft:diamond_sword", "minecraft:smite", 2)

	if got := ModifyDamage(sharp, hit(playerType), 7); got != 10 {
		t.Errorf("sharpness V adds %v to 7, want 3", got-7)
	}

	if got := ModifyDamage(smite, hit(playerType), 7); got != 7 {
		t.Errorf("smite hurts players more: %v", got)
	}

	if got := ModifyDamage(smite, hit(zombieType), 7); got != 12 {
		t.Errorf("smite II adds %v against zombies, want 5", got-7)
	}

	if got := ModifyKnockback(enchanted("minecraft:stick", "minecraft:knockback", 2), hit(playerType), 0); got != 2 {
		t.Errorf("knockback II gives %v", got)
	}

	if got := ModifyArmorEffectiveness(enchanted("minecraft:mace", "minecraft:breach", 4), hit(playerType), 0.5); math.Abs(float64(got)+0.1) > 1e-6 {
		t.Errorf("breach IV lowers armor effectiveness 0.5 to %v, want -0.1", got)
	}
}

func TestDamageProtection(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	worn := map[item.EquipmentSlot]item.Stack{
		item.SlotChest:    enchanted("minecraft:iron_chestplate", "minecraft:protection", 4),
		item.SlotFeet:     enchanted("minecraft:iron_boots", "minecraft:feather_falling", 4, "minecraft:protection", 1),
		item.SlotMainHand: enchanted("minecraft:diamond_sword", "minecraft:protection", 4),
	}
	equipment := func(s item.EquipmentSlot) item.Stack { return worn[s] }

	for _, c := range []struct {
		source *damage.Type
		want   float32
	}{
		{damage.PlayerAttack, 5},
		{damage.Fall, 17},
		{damage.OutOfWorld, 0},
	} {
		hit := Hit{Target: playerType, Source: damage.Of(c.source), Rand: r}

		if got := DamageProtection(equipment, item.PlayerSlots, hit); got != c.want {
			t.Errorf("protection from %s is %v, want %v", c.source.Name, got, c.want)
		}
	}
}

// Unbreaking spares tools three quarters of their wear at level III, and
// armor three tenths.
func TestUnbreaking(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))

	for _, c := range []struct {
		stack item.Stack
		want  float64
	}{
		{enchanted("minecraft:diamond_pickaxe", "minecraft:unbreaking", 3), 0.25},
		{enchanted("minecraft:diamond_chestplate", "minecraft:unbreaking", 3), 0.7},
		{enchanted("minecraft:diamond_pickaxe"), 1},
	} {
		total := 0

		for range 10000 {
			total += int(ProcessDurabilityChange(c.stack, 1, r))
		}

		if got := float64(total) / 10000; got < c.want-0.02 || got > c.want+0.02 {
			t.Errorf("%v loses %v of its wear, want %v", items.Entries[c.stack.Item], got, c.want)
		}
	}
}

// Silk touch keeps blocks from dropping experience, and mending repairs two
// points of durability for each point of experience, in any slot.
func TestExperienceEffects(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	plain := enchanted("minecraft:diamond_pickaxe", "minecraft:efficiency", 5)
	silky := enchanted("minecraft:diamond_pickaxe", "minecraft:silk_touch", 1)
	mended := enchanted("minecraft:diamond_boots", "minecraft:mending", 1)

	if got := ModifyBlockExperience(plain, 4, r); got != 4 {
		t.Errorf("efficiency changed 4 experience to %d", got)
	}

	if got := ModifyBlockExperience(silky, 4, r); got != 0 {
		t.Errorf("silk touch left %d experience", got)
	}

	if !RepairsWithExperience(mended, item.SlotFeet) || !RepairsWithExperience(mended, item.SlotMainHand) || RepairsWithExperience(plain, item.SlotMainHand) {
		t.Error("wrong items repair with experience")
	}

	if got, none := RepairWithExperience(mended, 3, r), RepairWithExperience(plain, 3, r); got != 6 || none != 3 {
		t.Errorf("3 experience repairs %d durability with mending and %d without", got, none)
	}
}

func TestAttributeModifiers(t *testing.T) {
	type mod struct {
		attribute *attribute.Attribute
		modifier  attribute.Modifier
	}

	collect := func(stack item.Stack, slot item.EquipmentSlot) []mod {
		var out []mod

		ForEachModifier(stack, slot, func(a *attribute.Attribute, m attribute.Modifier) { out = append(out, mod{a, m}) })

		return out
	}

	sword := enchanted("minecraft:diamond_sword", "minecraft:sweeping_edge", 3)

	if got := collect(sword, item.SlotMainHand); len(got) != 1 || got[0].attribute != attribute.SweepingDamageRatio ||
		got[0].modifier != (attribute.Modifier{ID: "minecraft:enchantment.sweeping_edge/mainhand", Amount: 0.75}) {
		t.Errorf("sweeping edge III gives %+v", got)
	}

	if got := collect(sword, item.SlotOffHand); len(got) != 0 {
		t.Errorf("sweeping edge works in the off hand: %+v", got)
	}

	efficiency, _ := attribute.ByName("minecraft:mining_efficiency")

	if got := collect(enchanted("minecraft:diamond_pickaxe", "minecraft:efficiency", 5), item.SlotMainHand); len(got) != 1 ||
		got[0].attribute != efficiency || got[0].modifier.Amount != 26 {
		t.Errorf("efficiency V gives %+v", got)
	}
}
