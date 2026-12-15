/*
 * ChatCLI - Tests for editing a job while its fire is handled
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package scheduler

import (
	"context"
	"errors"
	"testing"
)

// TestEditDuringAFireIsSafe edits a job over and over while its fires are
// handled, half of them ending in a retry. Run with -race: a field the
// dispatcher reads without the job's lock is reported here.
func TestEditDuringAFireIsSafe(t *testing.T) {
	act := &scriptedAct{script: []ActionResult{{Err: errors.New("flaky"), Transient: true}, {Output: "ok"}}}
	s := newDeliveryScheduler(t, NewNoopBridge(), act)
	id := recurringJob(t, s, `{"name":"edited","when":"every 1h","do":"agent: go","keep_going":true,"max_retries":3}`)

	stop, done := make(chan struct{}), make(chan error, 1)
	go func() {
		for i := 0; ; i++ {
			select {
			case <-stop:
				done <- nil
				return
			default:
			}
			when := []string{"every 1h", "every 2h"}[i%2]
			if _, err := s.Update(id, JobPatch{When: &when}, endTester); err != nil && !errors.Is(err, ErrJobBusy) {
				done <- err
				return
			}
		}
	}()
	for range 40 {
		s.handleJob(context.Background(), id, 0)
	}
	close(stop)
	if err := <-done; err != nil {
		t.Fatalf("edit: %v", err)
	}
	if act.count() < 2 {
		t.Fatalf("the job hardly ran: %d", act.count())
	}
}
