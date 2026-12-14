package server

import (
	"testing"
	"time"

	"github.com/fatedier/frp/pkg/msg"
)

func runCleaner(ctl *Control) chan struct{} {
	done := make(chan struct{})
	go func() {
		ctl.cleaner()
		close(done)
	}()
	return done
}

func TestCleanerReturnsWhenControlCloses(t *testing.T) {
	ctl := &Control{sendCh: make(chan msg.Message, 1), closedCh: make(chan struct{})}
	done := runCleaner(ctl)

	close(ctl.closedCh)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("cleaner still runs after the control closed")
	}
	if len(ctl.sendCh) != 0 {
		t.Fatal("cleaner sent a message to a closed control")
	}
}

func TestCleanerKillsControlAfterMaxLifetime(t *testing.T) {
	saved := maxControlLifetime
	maxControlLifetime = 10 * time.Millisecond
	defer func() { maxControlLifetime = saved }()

	ctl := &Control{sendCh: make(chan msg.Message, 1), closedCh: make(chan struct{})}
	done := runCleaner(ctl)

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("cleaner did not return after maxControlLifetime")
	}
	select {
	case m := <-ctl.sendCh:
		if _, ok := m.(*msg.Kill); !ok {
			t.Fatalf("cleaner sent %T, want *msg.Kill", m)
		}
	default:
		t.Fatal("cleaner did not send msg.Kill")
	}
}
