package sp3import

import "testing"

func TestCountLetters(t *testing.T) {
	cases := map[string]int{
		"hello":        5,
		"abc 123":      6,
		"   ...:::":    0,
		"halo, dunia!": 9,
	}
	for in, want := range cases {
		got := countLetters(in)
		if got != want {
			t.Fatalf("countLetters(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestMinCharsConstant(t *testing.T) {
	if MinCharsForText < 5 {
		t.Fatal("threshold too lax")
	}
}
