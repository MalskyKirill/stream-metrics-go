package main

import (
	"math"
	"math/rand"
	"testing"
)

func TestStdDev(t *testing.T) {
	window := NewSlidingWindow()

	for i := 0; i < WindowSize; i++ {
		if i%2 == 0 {
			window.Add(Metric{
				CPU: 40,
				RPS: 400,
			})
		} else {
			window.Add(Metric{
				CPU: 60,
				RPS: 600,
			})
		}
	}

	stdCPU, stdRPS := window.StdDev()

	assertClose(t, stdCPU, 10)
	assertClose(t, stdRPS, 100)
}

func TestCalculateZScore(t *testing.T) {
	tests := []struct {
		name    string
		value   float64
		mean    float64
		stdDev  float64
		wantZ   float64
		defined bool
		anomaly bool
	}{
		{"normal", 600, 500, 100, 1, true, false},
		{"average", 500, 500, 100, 0, true, false},
		{"upper boundary", 700, 500, 100, 2, true, false},
		{"lower boundary", 300, 500, 100, -2, true, false},
		{"high anomaly", 1500, 500, 100, 10, true, true},
		{"low anomaly", 100, 500, 100, -4, true, true},
		{"zero deviation", 500, 500, 0, 0, false, false},
		{"zero deviation anomaly", 600, 500, 0, 0, false, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := calculateZScore(
				tt.value,
				tt.mean,
				tt.stdDev,
			)

			assertClose(t, result.Z, tt.wantZ)

			if result.Defined != tt.defined {
				t.Errorf(
					"defined: got %t, want %t",
					result.Defined,
					tt.defined,
				)
			}

			if result.Anomaly != tt.anomaly {
				t.Errorf(
					"anomaly: got %t, want %t",
					result.Anomaly,
					tt.anomaly,
				)
			}
		})
	}
}

func TestSyntheticAnalytics(t *testing.T) {
	rng := rand.New(rand.NewSource(42))

	window := NewSlidingWindow()

	normalMetric := func() Metric {
		return Metric{
			CPU: 50 + 4*rng.NormFloat64(),
			RPS: 500 + 40*rng.NormFloat64(),
		}
	}

	// Warmup
	for i := 0; i < WindowSize; i++ {
		window.Add(normalMetric())
	}

	const total = 1000

	var tp, tn, fp, fn int
	var cpuHits, rpsHits int

	var cpuErrorSum, rpsErrorSum float64
	var cpuCount, rpsCount int

	for i := 1; i <= total; i++ {
		metric := normalMetric()

		expectedAnomaly := i%20 == 0

		if expectedAnomaly {
			if i%40 == 0 {
				metric.CPU = 85
				metric.RPS = 900
			} else {
				metric.CPU = 15
				metric.RPS = 100
			}
		}

		avgCPU := window.AverageCPU()
		avgRPS := window.AverageRPS()

		stdCPU, stdRPS := window.StdDev()

		cpuScore := calculateZScore(
			metric.CPU,
			avgCPU,
			stdCPU,
		)

		rpsScore := calculateZScore(
			metric.RPS,
			avgRPS,
			stdRPS,
		)

		detected := cpuScore.Anomaly ||
			rpsScore.Anomaly

		switch {
		case expectedAnomaly && detected:
			tp++

		case !expectedAnomaly && !detected:
			tn++

		case !expectedAnomaly && detected:
			fp++

		case expectedAnomaly && !detected:
			fn++
		}

		// Forecast accuracy with 20% tolerance
		if math.Abs(avgCPU-metric.CPU) <=
			0.2*metric.CPU {
			cpuHits++
		}

		if math.Abs(avgRPS-metric.RPS) <=
			0.2*metric.RPS {
			rpsHits++
		}

		// Absolute percentage errors
		if metric.CPU != 0 {
			cpuErrorSum += math.Abs(
				(metric.CPU - avgCPU) / metric.CPU,
			)
			cpuCount++
		}

		if metric.RPS != 0 {
			rpsErrorSum += math.Abs(
				(metric.RPS - avgRPS) / metric.RPS,
			)
			rpsCount++
		}

		window.Add(metric)
	}

	accuracy := float64(tp+tn) / float64(total)
	falsePositiveRate := float64(fp) / float64(fp+tn)
	recall := float64(tp) / float64(tp+fn)

	cpuAccuracy := float64(cpuHits) / float64(total)
	rpsAccuracy := float64(rpsHits) / float64(total)

	// MAPE is undefined for zero actual values
	if cpuCount == 0 || rpsCount == 0 {
		t.Fatal("no valid observations for MAPE")
	}

	cpuMAPE := cpuErrorSum / float64(cpuCount) * 100
	rpsMAPE := rpsErrorSum / float64(rpsCount) * 100

	t.Logf("Total events: %d", total)
	t.Logf("TP=%d TN=%d FP=%d FN=%d", tp, tn, fp, fn)

	t.Logf("Accuracy: %.2f%%", accuracy*100)
	t.Logf("False positive rate: %.2f%%", falsePositiveRate*100)
	t.Logf("Recall: %.2f%%", recall*100)

	t.Logf("CPU forecast accuracy: %.2f%%", cpuAccuracy*100)
	t.Logf("RPS forecast accuracy: %.2f%%", rpsAccuracy*100)

	t.Logf("CPU MAPE: %.2f%%", cpuMAPE)
	t.Logf("RPS MAPE: %.2f%%", rpsMAPE)

	t.Logf(
		"MAPE observations: CPU=%d, RPS=%d",
		cpuCount,
		rpsCount,
	)

	if accuracy <= 0.70 {
		t.Errorf("accuracy must exceed 70%%")
	}

	if falsePositiveRate >= 0.10 {
		t.Errorf("false positive rate must be below 10%%")
	}

	if recall <= 0.70 {
		t.Errorf("recall must exceed 70%%")
	}

	if cpuAccuracy <= 0.70 || rpsAccuracy <= 0.70 {
		t.Errorf("forecast accuracy must exceed 70%%")
	}

	if math.IsNaN(cpuMAPE) || math.IsInf(cpuMAPE, 0) ||
		cpuMAPE >= 30 {
		t.Errorf(
			"CPU MAPE must be below 30%%, got %.2f%%",
			cpuMAPE,
		)
	}

	if math.IsNaN(rpsMAPE) || math.IsInf(rpsMAPE, 0) ||
		rpsMAPE >= 30 {
		t.Errorf(
			"RPS MAPE must be below 30%%, got %.2f%%",
			rpsMAPE,
		)
	}
}
