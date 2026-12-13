package cache

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestMemoryCacheGetSetExpire(t *testing.T) {
	ctx := context.Background()
	m := NewMemoryCache()
	if _, err := m.Get(ctx, "a"); err == nil {
		t.Fatal("expected a miss on an empty cache")
	}
	_ = m.Set(ctx, "a", "1", time.Hour)
	if v, err := m.Get(ctx, "a"); err != nil || v != "1" {
		t.Fatalf("got %q, %v", v, err)
	}
	_ = m.Set(ctx, "b", "2", -time.Second)
	if _, err := m.Get(ctx, "b"); err == nil {
		t.Fatal("expected an expired entry to miss")
	}
}

func TestMemoryCacheIsBounded(t *testing.T) {
	ctx := context.Background()
	m := NewMemoryCache()
	m.max = 10
	for i := 0; i < 50; i++ {
		_ = m.Set(ctx, fmt.Sprint(i), "x", time.Duration(i+1)*time.Minute)
	}
	if len(m.entries) > 10 {
		t.Fatalf("cache grew to %d entries, max 10", len(m.entries))
	}
	if _, err := m.Get(ctx, "49"); err != nil {
		t.Fatal("newest entry should still be cached")
	}
}
