package app

import (
	"context"
	"testing"
	"testing/synctest"
	"time"
)

func TestHealthRetainsLateFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &busyStore{write: func(context.Context) error {
			time.Sleep(healthTimeout + time.Millisecond)
			return sqliteCode(13)
		}}
		p := probing(t, store)
		p.want("still waiting", bodySlow)
		time.Sleep(healthCacheFor)
		store.becomes(late)
		p.want("full after deadline", bodyFailing)
		time.Sleep(healthCacheFor)
		store.becomes(answers)
		p.want("repaired", bodyOK)
	})
}

func TestHealthNeedsWriteAfterLatestFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &busyStore{write: fails(sqliteCode(13))}
		p := probing(t, store)
		p.want("full", bodyFailing)
		time.Sleep(time.Minute)
		store.wrote = time.Now()
		time.Sleep(time.Second)
		p.want("full again", bodyFailing)
		time.Sleep(healthCacheFor)
		store.becomes(late)
		p.want("no write since last failure", bodyFailing)
		time.Sleep(healthCacheFor)
		store.wrote = time.Now()
		p.want("new save", bodySlow)
	})
}

func TestHealthRechecksSilenceAfterRecovery(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &busyStore{write: late}
		p := probing(t, store)
		p.want("first timeout", bodySlow)
		time.Sleep(healthSilence)
		p.want("no saves", bodyFailing)
		time.Sleep(time.Second)
		store.wrote = time.Now()
		time.Sleep(2 * healthSilence)
		p.want("silent again since the save", bodyFailing)
	})
}
