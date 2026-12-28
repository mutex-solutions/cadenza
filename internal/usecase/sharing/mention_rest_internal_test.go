package sharing

import (
	"testing"
	"time"
)

func TestALongQueueOfMentionsIsReadLessOften(t *testing.T) {
	for took, want := range map[time.Duration]time.Duration{0: time.Second, 50 * time.Millisecond: time.Second,
		time.Second: 10 * time.Second, time.Hour: time.Minute} {
		if got := mentionRest(took); got != want {
			t.Errorf("after %v: %v, want %v", took, got, want)
		}
	}
}
