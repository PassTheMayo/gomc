package server

import (
	"math"
	"math/rand/v2"

	"main/src/attribute"
	"main/src/damage"
	"main/src/enchantment"
	"main/src/item"
)

// armorSlots are the equipment slots armor protects from.
var armorSlots = []item.EquipmentSlot{item.SlotFeet, item.SlotLegs, item.SlotChest, item.SlotHead}

// absorbDamage softens damage a player takes, like vanilla's
// getDamageAfterArmorAbsorb and getDamageAfterMagicAbsorb: armor and armor
// toughness soften damage that doesn't bypass armor, wearing the armor out,
// and protection enchantments soften most damage. It returns the damage left
// and the armor that wore out. The caller holds p.mu.
func (p *Player) absorbDamage(source damage.Source, amount float32, r *rand.Rand) (float32, []wear) {
	var worn []wear
	hit := enchantment.Hit{Target: playerEntityType, Source: source, Rand: r}

	if !source.Is(damage.TagBypassesArmor) {
		worn = p.hurtArmor(amount, r)
		armor := float32(math.Floor(p.attributes.Value(attribute.Armor)))
		amount = damageAfterArmor(amount, armor, float32(p.attributes.Value(attribute.ArmorToughness)), source, hit)
	}

	if source.Is(damage.TagBypassesEffects) {
		return amount, worn
	}

	if amount <= 0 {
		return 0, worn
	}

	if source.Is(damage.TagBypassesEnchantments) {
		return amount, worn
	}

	if protection := enchantment.DamageProtection(p.inventory.Equipment, item.PlayerSlots, hit); protection > 0 {
		amount *= 1 - max(0, min(protection, 20))/25
	}

	return amount, worn
}

// damageAfterArmor returns damage softened by armor like vanilla's
// CombatRules.getDamageAfterAbsorb: armor stops up to 80% of damage, less
// against harder hits unless it is tough, but always a fifth of its points.
// The attacker's weapon may make armor less effective, like a mace with
// breach.
func damageAfterArmor(amount, armor, toughness float32, source damage.Source, hit enchantment.Hit) float32 {
	effective := max(armor*0.2, min(armor-amount/(2+toughness/4), 20))
	reduction := effective / 25

	if source.Direct != nil {
		reduction = max(0, min(enchantment.ModifyArmorEffectiveness(source.Direct.Weapon, hit, reduction), 1))
	}

	return amount * (1 - reduction)
}

// hurtArmor wears out the armor that takes a hit, like vanilla's
// doHurtEquipment: a point of durability for every four points of damage, at
// least one. Armor that doesn't wear when its wearer is hurt, like elytra,
// is spared. The caller holds p.mu.
func (p *Player) hurtArmor(amount float32, r *rand.Rand) []wear {
	if amount <= 0 {
		return nil
	}

	per := int32(max(1, amount/4))
	var worn []wear

	for _, slot := range armorSlots {
		e, ok := p.inventory.Equipment(slot).Equippable()

		if !ok || !e.DamageOnHurt {
			continue
		}

		if w, ok := p.wearOut(slot, per, r); ok {
			worn = append(worn, w)
		}
	}

	return worn
}
