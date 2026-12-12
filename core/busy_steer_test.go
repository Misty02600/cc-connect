package core

import (
	"errors"
	"testing"
)

type failingSteerSession struct {
	*perTurnProcessSession
	failErr error
}

func (s *failingSteerSession) Send(prompt, messageID string, images []ImageAttachment, files []FileAttachment) error {
	if s.failErr != nil {
		return s.failErr
	}
	return s.perTurnProcessSession.Send(prompt, messageID, images, files)
}

func TestBusyMessageMode_SteerInjectsMidTurn(t *testing.T) {
	sess := &perTurnProcessSession{queuingAgentSession: newQueuingSession("steer-live"), perTurn: false}
	e, p, state, _ := busyPsEngine(t, sess)
	e.SetBusyMessageMode("steer")

	ok := e.trySteerBusySession(p, &Message{
		SessionKey: "test:user1",
		MessageID:  "m-steer-1",
		Content:    "also check logs",
		ReplyCtx:   "ctx",
	}, "test:user1")
	if !ok {
		t.Fatal("expected trySteerBusySession to succeed")
	}
	if calls := sess.sends(); len(calls) != 1 || calls[0] != "also check logs" {
		t.Fatalf("sends = %v, want mid-turn send", calls)
	}
	state.mu.Lock()
	n := len(state.pendingMessages)
	state.mu.Unlock()
	if n != 0 {
		t.Fatalf("pendingMessages = %d, want 0", n)
	}
	if sent := p.getSent(); len(sent) != 0 {
		t.Fatalf("unexpected queued reply notice: %v", sent)
	}
}

func TestBusyMessageMode_SteerFallsBackOnPerTurnOrError(t *testing.T) {
	t.Run("per-turn session falls back to queue", func(t *testing.T) {
		sess := &perTurnProcessSession{queuingAgentSession: newQueuingSession("steer-per-turn"), perTurn: true}
		e, p, _, _ := busyPsEngine(t, sess)
		e.SetBusyMessageMode("steer")
		if e.trySteerBusySession(p, &Message{SessionKey: "test:user1", Content: "next"}, "test:user1") {
			t.Fatal("expected per-turn session to fall back to queue")
		}
		if len(sess.sends()) != 0 {
			t.Fatalf("unexpected send on per-turn session: %v", sess.sends())
		}
	})

	t.Run("send error falls back to queue", func(t *testing.T) {
		base := &perTurnProcessSession{queuingAgentSession: newQueuingSession("steer-err"), perTurn: false}
		sess := &failingSteerSession{perTurnProcessSession: base, failErr: errors.New("waiting for permission")}
		e, p, _, _ := busyPsEngine(t, sess)
		e.SetBusyMessageMode("steer")
		if e.trySteerBusySession(p, &Message{SessionKey: "test:user1", Content: "next"}, "test:user1") {
			t.Fatal("expected send error to fall back to queue")
		}
	})
}
