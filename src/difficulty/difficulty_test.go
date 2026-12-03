package difficulty

import "testing"

func TestParse(t *testing.T) {
	cases := map[string]Difficulty{"peaceful": Peaceful, "easy": Easy, "normal": Normal, "hard": Hard, "0": Peaceful, "3": Hard}

	for s, want := range cases {
		if got, ok := Parse(s); !ok || got != want {
			t.Errorf("Parse(%q) = %v, %v", s, got, ok)
		}
	}

	for _, s := range []string{"", "Hard", "4", "-1", "extreme"} {
		if _, ok := Parse(s); ok {
			t.Errorf("Parse(%q) accepted", s)
		}
	}

	if Hard.Name() != "hard" || Easy.TranslationKey() != "options.difficulty.easy" {
		t.Fatal("unexpected names")
	}
}
