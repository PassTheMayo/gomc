package text

import "testing"

func TestPlainTextTranslates(t *testing.T) {
	cases := []struct {
		c    Component
		want string
	}{
		{Translatable("commands.gamemode.success.self", Translatable("gameMode.survival")), "Set own game mode to Survival Mode"},
		{Translatable("chat.type.admin", Text("Alice"), Translatable("commands.difficulty.success", Translatable("options.difficulty.hard"))),
			"[Alice: The difficulty has been set to Hard]"},
		{Translatable("commands.tick.query.percentiles", Text("1.0"), Text("2.0"), Text("3.0"), Text("100")), "Percentiles: P50: 1.0ms P95: 2.0ms P99: 3.0ms. Sample: 100"},
		{Translatable("not.a.key", Text("x")), "not.a.key"},
		{Translatable("commands.difficulty.success"), "The difficulty has been set to %s"},
		{Text("a").Append(Translatable("gameMode.creative"), Text("b")), "aCreative Modeb"},
	}

	for _, c := range cases {
		if got := c.c.PlainText(); got != c.want {
			t.Errorf("PlainText() = %q, want %q", got, c.want)
		}
	}
}

func TestPositionalArguments(t *testing.T) {
	if got := translate("commands.gamemode.success.self", nil); got != "Set own game mode to %s" {
		t.Fatalf("a translation missing its argument became %q", got)
	}

	english()["test.positional"] = "%2$s then %1$s, 100%%"
	defer delete(english(), "test.positional")

	if got := translate("test.positional", []Component{Text("a"), Text("b")}); got != "b then a, 100%" {
		t.Fatalf("positional arguments gave %q", got)
	}
}
