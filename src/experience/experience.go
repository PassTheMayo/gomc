// Package experience implements players' experience: points that fill a bar
// towards the next level, like the experience fields of vanilla's Player.
package experience

import "math"

// maxDeathReward is the most experience a player drops when it dies.
const maxDeathReward = 100

// Data is a player's experience: its level, how full the bar towards the
// next level is, from 0 to 1, and how many points it collected since it last
// died.
type Data struct {
	Level    int32
	Progress float32
	Total    int32
}

// NeededForNextLevel returns how many points it takes to get from a level to
// the next, like vanilla's getXpNeededForNextLevel.
func NeededForNextLevel(level int32) int32 {
	switch {
	case level >= 30:
		return 112 + (level-30)*9
	case level >= 15:
		return 37 + (level-15)*5
	}

	return 7 + level*2
}

// Give adds points, which may be negative, like vanilla's
// giveExperiencePoints: they fill the bar, which wraps over into the next
// level, or empty it into the one before.
func (d *Data) Give(points int32) {
	d.Progress += float32(points) / float32(NeededForNextLevel(d.Level))
	d.Total = int32(min(max(int64(d.Total)+int64(points), 0), math.MaxInt32))

	for d.Progress < 0 {
		lost := d.Progress * float32(NeededForNextLevel(d.Level))

		if d.Level > 0 {
			d.addLevels(-1)
			d.Progress = 1 + lost/float32(NeededForNextLevel(d.Level))
		} else {
			d.addLevels(-1)
			d.Progress = 0
		}
	}

	for d.Progress >= 1 {
		d.Progress = (d.Progress - 1) * float32(NeededForNextLevel(d.Level))
		d.addLevels(1)
		d.Progress /= float32(NeededForNextLevel(d.Level))
	}
}

// addLevels adds levels, like vanilla's giveExperienceLevels: going below
// level 0 loses everything.
func (d *Data) addLevels(levels int32) {
	d.Level = int32(min(max(int64(d.Level)+int64(levels), math.MinInt32), math.MaxInt32))

	if d.Level < 0 {
		*d = Data{}
	}
}

// DeathReward returns how many points a player with this experience drops
// when it dies, like vanilla's Player.getBaseExperienceReward: seven a
// level, up to a hundred.
func (d Data) DeathReward() int32 {
	return int32(min(int64(d.Level)*7, maxDeathReward))
}
