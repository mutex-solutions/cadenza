package account

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// However many emails meet a mail server that is away, only so many wait for
// another try, and nothing is kept once they are done.
func TestOnlySoManyEmailsWaitForAnotherTry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var l MailLine
		var sending sync.WaitGroup
		var mu sync.Mutex
		tries := 0
		for i := range mailPausing + 44 {
			turn := l.Join(fmt.Sprintf("made-up-%d@example.com", i))
			sending.Go(func() {
				_ = turn.Send(context.Background(), func() error {
					mu.Lock()
					defer mu.Unlock()
					tries++
					return ErrTryLater
				}, func() (bool, error) { return false, nil })
			})
		}
		synctest.Wait()
		waiting := func() (pausing, lanes int) {
			l.mu.Lock()
			defer l.mu.Unlock()
			return l.pausing, len(l.lanes)
		}
		if pausing, lanes := waiting(); pausing != mailPausing || lanes != mailPausing {
			t.Errorf("%d wait for another try at %d addresses, want %d", pausing, lanes, mailPausing)
		}
		began := time.Now()
		sending.Wait()
		if took := time.Since(began); took > mailKeeps || tries != 44+mailPausing*(len(mailPauses)+1) {
			t.Errorf("%d tries in %v", tries, took)
		}
		if pausing, lanes := waiting(); pausing != 0 || lanes != 0 {
			t.Errorf("%d waits and %d addresses are kept", pausing, lanes)
		}
	})
}
