package engine

import (
	"testing"

	"aura.local/core/internal/config"
)

func TestSameRoutes(t *testing.T) {
	a := []config.ModelRoute{{Provider: "lokal", RouteID: "lokal/qwen"}}
	b := []config.ModelRoute{{Provider: "lokal", RouteID: "lokal/qwen"}}
	c := []config.ModelRoute{{Provider: "openrouter", RouteID: "x/big"}}
	if !sameRoutes(a, b) || sameRoutes(a, c) || sameRoutes(nil, nil) || sameRoutes(a, append(b, c...)) {
		t.Fatal("sameRoutes")
	}
	if nextTier("fast") != "standard" || nextTier("standard") != "deep" || nextTier("deep") != "" {
		t.Fatal("nextTier")
	}
}
