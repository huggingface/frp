package server

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/fatedier/golib/crypto"

	"github.com/fatedier/frp/pkg/config"
	"github.com/fatedier/frp/pkg/msg"
	"github.com/fatedier/frp/server/proxy"
)

// startControl starts a control on one end of a pipe. It returns the control and a
// channel of the messages that the control sends to frpc after the login response.
func startControl(t *testing.T, lifetime time.Duration) (*Control, net.Conn, <-chan msg.Message) {
	saved := maxControlLifetime
	maxControlLifetime = lifetime
	t.Cleanup(func() { maxControlLifetime = saved })

	cfg := config.GetDefaultServerConf()
	cfg.HeartbeatTimeout = 0
	server, client := net.Pipe()
	ctl := NewControl(context.Background(), nil, proxy.NewManager(), nil, nil, server, &msg.Login{}, cfg)

	msgs := make(chan msg.Message, 10)
	go func() {
		defer close(msgs)
		if _, err := msg.ReadMsg(client); err != nil { // the login response is not encrypted
			return
		}
		dec := crypto.NewReader(client, []byte(cfg.Token))
		for {
			m, err := msg.ReadMsg(dec)
			if err != nil {
				return
			}
			msgs <- m
		}
	}()
	ctl.Start()
	return ctl, client, msgs
}

func TestControlSendsKillAfterMaxLifetime(t *testing.T) {
	ctl, client, msgs := startControl(t, 50*time.Millisecond)
	defer func() {
		client.Close()
		ctl.WaitClosed()
	}()

	select {
	case m := <-msgs:
		if _, ok := m.(*msg.Kill); !ok {
			t.Fatalf("control sent %T, want *msg.Kill", m)
		}
	case <-time.After(time.Second):
		t.Fatal("control did not send msg.Kill after maxControlLifetime")
	}
}

func TestControlStopsLifetimeTimerWhenClosed(t *testing.T) {
	// The lifetime is long, so Stop returns false only if stoper stopped the timer.
	ctl, client, msgs := startControl(t, time.Minute)

	client.Close()
	ctl.WaitClosed()
	if ctl.lifetime.Stop() {
		t.Fatal("the lifetime timer still runs after the control closed")
	}
	for m := range msgs {
		t.Fatalf("control sent %T to a closed connection", m)
	}
}

func TestKillGivesUpWhenControlCloses(t *testing.T) {
	ctl := &Control{
		sendCh:   make(chan msg.Message), // nobody reads it, so the send blocks
		closing:  make(chan struct{}),
		killDone: make(chan struct{}),
	}
	go ctl.kill()

	close(ctl.closing)
	select {
	case <-ctl.killDone:
	case <-time.After(time.Second):
		t.Fatal("kill still blocks after the control closed")
	}
}
