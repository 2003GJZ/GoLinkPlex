package transport

import (
	"testing"
	"time"
)

func TestSlidingWindowExpandsTowardEstimatedBDP(t *testing.T) {
	t.Parallel()

	window := NewSlidingWindow(SlidingWindowConfig{
		MinSize:     4,
		MaxSize:     256,
		InitialSize: 8,
		MTUBytes:    1200,
	})

	size := window.UpdateRTT(40*time.Millisecond, 3_000_000)
	if size <= 8 {
		t.Fatalf("UpdateRTT() size = %d, want > 8", size)
	}
	if window.SmoothedRTT() != 40*time.Millisecond {
		t.Fatalf("SmoothedRTT() = %s, want %s", window.SmoothedRTT(), 40*time.Millisecond)
	}
}

func TestSlidingWindowShrinksOnPersistentLatencySpike(t *testing.T) {
	t.Parallel()

	window := NewSlidingWindow(SlidingWindowConfig{
		MinSize:     4,
		MaxSize:     256,
		InitialSize: 64,
		MTUBytes:    1200,
	})

	window.UpdateRTT(20*time.Millisecond, 2_400_000)
	size := window.UpdateRTT(120*time.Millisecond, 600_000)
	if size >= 64 {
		t.Fatalf("UpdateRTT() size = %d, want < 64", size)
	}
}

func TestSlidingWindowRespectsBounds(t *testing.T) {
	t.Parallel()

	window := NewSlidingWindow(SlidingWindowConfig{
		MinSize:     4,
		MaxSize:     10,
		InitialSize: 6,
		MTUBytes:    1200,
	})

	if size := window.UpdateRTT(10*time.Millisecond, 100_000_000); size > 10 {
		t.Fatalf("UpdateRTT() size = %d, want <= 10", size)
	}
}

func TestNewSlidingWindowAppliesDefaultsAndClamp(t *testing.T) {
	t.Parallel()

	window := NewSlidingWindow(SlidingWindowConfig{})
	if window.Size() != 1 {
		t.Fatalf("Size() = %d, want 1", window.Size())
	}

	window = NewSlidingWindow(SlidingWindowConfig{
		MinSize:     5,
		MaxSize:     4,
		InitialSize: 99,
	})
	if window.Size() != 5 {
		t.Fatalf("Size() = %d, want 5", window.Size())
	}
}

func TestSlidingWindowIgnoresNonPositiveSample(t *testing.T) {
	t.Parallel()

	window := NewSlidingWindow(SlidingWindowConfig{
		MinSize:     2,
		MaxSize:     8,
		InitialSize: 4,
	})

	if size := window.UpdateRTT(0, 1_000_000); size != 4 {
		t.Fatalf("UpdateRTT() size = %d, want 4", size)
	}
	if window.SmoothedRTT() != 0 {
		t.Fatalf("SmoothedRTT() = %s, want 0", window.SmoothedRTT())
	}
}
