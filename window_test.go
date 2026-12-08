package main

import (
	"math"
	"testing"
)

func assertClose(t *testing.T, got, want float64) {
	t.Helper()

	if math.IsNaN(got) ||
		math.IsInf(got, 0) ||
		math.Abs(got-want) > 1e-6 {

		t.Errorf("got %f, want %f", got, want)
	}
}

func TestSlidingWindowEmpty(t *testing.T) {
	window := NewSlidingWindow()

	if window.Len() != 0 {
		t.Errorf("expected empty window")
	}

	if window.IsFull() {
		t.Errorf("empty window cannot be full")
	}

	assertClose(t, window.AverageCPU(), 0)
	assertClose(t, window.AverageRPS(), 0)
}

func TestSlidingWindowFill(t *testing.T) {
	window := NewSlidingWindow()

	for i := 1; i <= WindowSize; i++ {
		window.Add(Metric{
			CPU: 50,
			RPS: 500,
		})

		if window.Len() != i {
			t.Fatalf(
				"window length: got %d, want %d",
				window.Len(),
				i,
			)
		}

		if window.IsFull() != (i == WindowSize) {
			t.Fatalf("unexpected full state at event %d", i)
		}
	}

	assertClose(t, window.AverageCPU(), 50)
	assertClose(t, window.AverageRPS(), 500)
}

func TestSlidingWindowOverwrite(t *testing.T) {
	window := NewSlidingWindow()

	for i := 1; i <= 60; i++ {
		window.Add(Metric{
			CPU: float64(i),
			RPS: float64(i * 10),
		})
	}

	if window.Len() != WindowSize {
		t.Fatalf(
			"got length %d, want %d",
			window.Len(),
			WindowSize,
		)
	}

	assertClose(t, window.AverageCPU(), 35.5)
	assertClose(t, window.AverageRPS(), 355)

	for i := 0; i < WindowSize; i++ {
		index := (window.next + i) % WindowSize

		expectedRPS := float64((i + 11) * 10)

		assertClose(
			t,
			window.data[index].RPS,
			expectedRPS,
		)
	}
}

func TestRollingAverage(t *testing.T) {
	window := NewSlidingWindow()

	window.Add(Metric{CPU: 20, RPS: 100})
	window.Add(Metric{CPU: 40, RPS: 200})
	window.Add(Metric{CPU: 60, RPS: 300})

	assertClose(t, window.AverageCPU(), 40)
	assertClose(t, window.AverageRPS(), 200)
}
