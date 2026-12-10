package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAnalyzeRPSValidation(t *testing.T) {
	queue := make(chan Metric, 10)

	tests := []struct {
		name string
		rps  string
		want int
	}{
		{"Negative RPS", "-1", http.StatusBadRequest},
		{"Overflow first", "1e308", http.StatusBadRequest},
		{"Overflow second", "1e308", http.StatusBadRequest},
		{"Above maximum", "1000000001", http.StatusBadRequest},
		{"Normal after overflow", "500", http.StatusAccepted},
		{"Zero RPS", "0", http.StatusAccepted},
		{"Maximum RPS", "1000000000", http.StatusAccepted},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := fmt.Sprintf(
				`{"timestamp":"2026-12-09T12:00:00Z","cpu":50,"rps":%s}`,
				tt.rps,
			)

			request := httptest.NewRequest(
				http.MethodPost,
				"/analyze",
				strings.NewReader(body),
			)

			recorder := httptest.NewRecorder()

			before := len(queue)

			analyzeHandler(recorder, request, queue)

			if recorder.Code != tt.want {
				t.Fatalf(
					"expected status %d, got %d",
					tt.want, recorder.Code,
				)
			}

			expectedSize := before

			if tt.want == http.StatusAccepted {
				expectedSize++
			}

			if len(queue) != expectedSize {
				t.Fatalf(
					"expected queue size %d, got %d",
					expectedSize, len(queue),
				)
			}
		})
	}
}
