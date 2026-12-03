package enchantment

import (
	"math/rand/v2"

	"main/src/attribute"
	"main/src/damage"
	"main/src/item"
	"main/src/loot"
)

// Hit describes damage an enchanted item's effects react to, like vanilla's
// enchanted damage context: the type of the entity hurt, the damage source
// and the source of random rolls.
type Hit struct {
	Target int32
	Source damage.Source
	Rand   *rand.Rand
}

// ModifyDamage returns damage dealt with tool raised by its enchantments,
// like sharpness, as vanilla's EnchantmentHelper.modifyDamage.
func ModifyDamage(tool item.Stack, hit Hit, value float32) float32 {
	return hit.modify(componentDamage, tool, value)
}

// ModifyKnockback returns the knockback of a hit with tool raised by its
// enchantments, like knockback.
func ModifyKnockback(tool item.Stack, hit Hit, value float32) float32 {
	return hit.modify(componentKnockback, tool, value)
}

// ModifyArmorEffectiveness returns how much of the damage of a hit with tool
// armor stops, lowered by its enchantments, like breach.
func ModifyArmorEffectiveness(tool item.Stack, hit Hit, value float32) float32 {
	return hit.modify(componentArmorEffectiveness, tool, value)
}

// DamageProtection returns how well the enchantments of what an entity wears
// and holds protect it from a hit, like protection and feather falling, as
// vanilla's EnchantmentHelper.getDamageProtection. equipment returns the
// stack in each of the entity's slots; only enchantments working in their
// slot count.
func DamageProtection(equipment func(item.EquipmentSlot) item.Stack, slots []item.EquipmentSlot, hit Hit) float32 {
	var protection float32

	for _, slot := range slots {
		stack := equipment(slot)

		for _, e := range stack.Enchantments() {
			if ench, ok := ByID(e.ID); ok && ench.matchingSlot(slot) {
				ctx := &loot.Context{This: &loot.Entity{Type: hit.Target}, Damage: &hit.Source, EnchantmentLevel: e.Level, Rand: hit.Rand}
				protection = ench.apply(componentDamageProtection, ctx, protection)
			}
		}
	}

	return protection
}

// ProcessDurabilityChange returns how much durability an item loses of what
// it would, after its enchantments, like unbreaking, as vanilla's
// EnchantmentHelper.processDurabilityChange.
func ProcessDurabilityChange(stack item.Stack, amount int32, r *rand.Rand) int32 {
	return int32(applyToItem(componentItemDamage, stack, float32(amount), r))
}

// ModifyBlockExperience returns the experience a block broken with a tool
// drops, after the tool's enchantments, like silk touch, as vanilla's
// EnchantmentHelper.processBlockExperience.
func ModifyBlockExperience(tool item.Stack, xp int32, r *rand.Rand) int32 {
	return int32(applyToItem(componentBlockExperience, tool, float32(xp), r))
}

// RepairsWithExperience reports whether a stack in a slot has an
// enchantment that repairs it with experience, like mending.
func RepairsWithExperience(stack item.Stack, slot item.EquipmentSlot) bool {
	for _, e := range stack.Enchantments() {
		if ench, ok := ByID(e.ID); ok && ench.matchingSlot(slot) && len(ench.values[componentRepairWithXP]) > 0 {
			return true
		}
	}

	return false
}

// RepairWithExperience returns how much durability of a stack experience
// points repair, after its enchantments, like mending, as vanilla's
// EnchantmentHelper.modifyDurabilityToRepairFromXp.
func RepairWithExperience(stack item.Stack, xp int32, r *rand.Rand) int32 {
	return max(0, int32(applyToItem(componentRepairWithXP, stack, float32(xp), r)))
}

// applyToItem applies the effects of one component of every enchantment on
// a stack to a value, with the stack as the tool they test, like vanilla's
// modifyItemFilteredCount.
func applyToItem(component string, stack item.Stack, value float32, r *rand.Rand) float32 {
	for _, e := range stack.Enchantments() {
		if ench, ok := ByID(e.ID); ok {
			value = ench.apply(component, &loot.Context{Tool: stack, EnchantmentLevel: e.Level, Rand: r}, value)
		}
	}

	return value
}

// ForEachModifier calls fn with the attribute modifiers the enchantments of
// a stack in a slot give the entity wearing or holding it, like efficiency's
// mining speed for a tool in the main hand.
func ForEachModifier(stack item.Stack, slot item.EquipmentSlot, fn func(*attribute.Attribute, attribute.Modifier)) {
	for _, e := range stack.Enchantments() {
		ench, ok := ByID(e.ID)

		if !ok || !ench.matchingSlot(slot) {
			continue
		}

		for _, a := range ench.attributes {
			fn(a.attribute, attribute.Modifier{ID: a.id + "/" + slot.Name(), Amount: float64(a.amount.Value(e.Level)), Operation: a.operation})
		}
	}
}

// modify applies the effects of one component of every enchantment on tool
// to a value, as an enchanted item hitting the hit's target.
func (h Hit) modify(component string, tool item.Stack, value float32) float32 {
	for _, e := range tool.Enchantments() {
		if ench, ok := ByID(e.ID); ok {
			ctx := &loot.Context{This: &loot.Entity{Type: h.Target}, Damage: &h.Source, EnchantmentLevel: e.Level, Rand: h.Rand}
			value = ench.apply(component, ctx, value)
		}
	}

	return value
}

// apply applies the enchantment's effects of a component whose requirements
// pass to a value.
func (e *Enchantment) apply(component string, ctx *loot.Context, value float32) float32 {
	for _, c := range e.values[component] {
		if c.requirements.Test(ctx) {
			value = c.effect.apply(ctx.EnchantmentLevel, ctx.Rand, value)
		}
	}

	return value
}
