package main

import "math"

const AnomalyThreshold = 2.0
const Epsilon = 1e-9

type AnomalyScore struct {
	Z       float64 `json:"z"`
	Defined bool    `json:"defined"`
	Anomaly bool    `json:"anomaly"`
}

type AnalyticsResult struct {
	Metric     Metric       `json:"metric"`
	AvgCPU     float64      `json:"avg_cpu"`
	AvgRPS     float64      `json:"avg_rps"`
	StdCPU     float64      `json:"std_cpu"`
	StdRPS     float64      `json:"std_rps"`
	CPUScore   AnomalyScore `json:"cpu_score"`
	RPSScore   AnomalyScore `json:"rps_score"`
	WindowSize int          `json:"window_size"`
	Instance   string       `json:"instance"`
}

func (w *SlidingWindow) StdDev() (float64, float64) {
	if w.count == 0 {
		return 0, 0
	}

	avgCPU := w.AverageCPU()
	avgRPS := w.AverageRPS()

	var varianceCPU float64
	var varianceRPS float64

	for i := 0; i < w.count; i++ {
		diffCPU := w.data[i].CPU - avgCPU
		diffRPS := w.data[i].RPS - avgRPS

		varianceCPU += diffCPU * diffCPU
		varianceRPS += diffRPS * diffRPS
	}

	varianceCPU /= float64(w.count)
	varianceRPS /= float64(w.count)

	return math.Sqrt(varianceCPU),
		math.Sqrt(varianceRPS)
}

func calculateZScore(
	value float64,
	mean float64,
	stdDev float64,
) AnomalyScore {

	if stdDev <= Epsilon {
		return AnomalyScore{
			Z:       0,
			Defined: false,
			Anomaly: math.Abs(value-mean) > Epsilon,
		}
	}

	z := (value - mean) / stdDev

	return AnomalyScore{
		Z:       z,
		Defined: true,
		Anomaly: math.Abs(z) > AnomalyThreshold,
	}
}
