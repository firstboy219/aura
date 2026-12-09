package tools

import "testing"

func TestCalcDoubleStarPower(t *testing.T) {
	for expr, want := range map[string]string{
		"(17**3 - 4913) / 7 + 2**10": "1024",
		"(17^3 - 4913) / 7 + 2^10":   "1024",
		"2 ** 3 ** 2":                "512", // right-associative, like ^
		"3 * 2 ** 2":                 "12",
		"2*3":                        "6",
	} {
		r, err := Calc(expr)
		if err != nil || r.Result != want {
			t.Errorf("%s = %v (%v), want %s", expr, r, err, want)
		}
	}
	if _, err := Calc("2 *** 3"); err == nil {
		t.Error("*** must stay an error")
	}
}
