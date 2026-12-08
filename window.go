package main

const WindowSize = 50

type SlidingWindow struct {
	data   [WindowSize]Metric
	next   int
	count  int
	sumCPU float64
	sumRPS float64
}

func NewSlidingWindow() *SlidingWindow {
	return &SlidingWindow{}
}

func (w *SlidingWindow) Add(metric Metric) {
	if w.IsFull() {
		old := w.data[w.next]

		w.sumCPU -= old.CPU
		w.sumRPS -= old.RPS
	}

	w.data[w.next] = metric

	w.sumCPU += metric.CPU
	w.sumRPS += metric.RPS

	w.next = (w.next + 1) % WindowSize

	if w.count < WindowSize {
		w.count++
	}
}

func (w *SlidingWindow) Len() int {
	return w.count
}

func (w *SlidingWindow) IsFull() bool {
	return w.count == WindowSize
}

func (w *SlidingWindow) AverageCPU() float64 {
	if w.count == 0 {
		return 0
	}

	return w.sumCPU / float64(w.count)
}

func (w *SlidingWindow) AverageRPS() float64 {
	if w.count == 0 {
		return 0
	}

	return w.sumRPS / float64(w.count)
}
