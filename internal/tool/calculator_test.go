package tool

import (
	"strings"
	"testing"
)

func TestCalculate(t *testing.T) {
	for expr, want := range map[string]float64{"123 * 456": 56088, "56088 / 3": 18696, "-2 * (3 + 1.5)": -9, "2+3*4": 14, "1/2": 0.5} {
		if got, err := calculate(expr); err != nil || got != want {
			t.Errorf("%s = %v, %v, want %v", expr, got, err, want)
		}
	}
}
func TestInvalidExpression(t *testing.T) {
	for _, expr := range []string{"", "1/(1-1)", "1+", "1//2", "1/*2*/", "run()", "2(3)", "*2", "0x10", strings.Repeat("9", 513), strings.Repeat("9", 160) + "*" + strings.Repeat("9", 160)} {
		if _, err := calculate(expr); err == nil {
			t.Errorf("accepted %q", expr)
		}
	}
}
