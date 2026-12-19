package queue

import (
	"testing"
	"time"

	"github.com/chisaato/asu-go/internal/runner"
)

func TestApplyReplayOptionsJobTimeout(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value string
		want  time.Duration
	}{
		{name: "override", value: "25m", want: 25 * time.Minute},
		{name: "empty", value: "", want: 0},
		{name: "invalid ignored", value: "abc", want: 0},
		{name: "non-positive ignored", value: "0s", want: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var j runner.Job
			applyReplayOptions(&j, ReplayOptions{JobTimeout: tc.value})
			if j.JobTimeout != tc.want {
				t.Fatalf("got %v, want %v", j.JobTimeout, tc.want)
			}
		})
	}
}
