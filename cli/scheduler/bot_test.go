/*
 * ChatCLI - Scheduler: bot and recall tests
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package scheduler

import (
	"context"
	"strings"
	"testing"
)

func TestBotSpecJobInput(t *testing.T) {
	zero := 0
	in, err := BotSpec{
		Name: "pr-digest", Instructions: "  list the open pull requests  ", When: "0 9 * * 1-5",
		Tools: FlexStrings{"mcp:github"}, Deliver: FlexStrings{"telegram"}, DeliverOn: "change",
	}.JobInput()
	if err != nil {
		t.Fatal(err)
	}
	if in.Name != "pr-digest" || in.Do != "agent: list the open pull requests" || in.Recall != DefaultBotRecall || !in.KeepGoing {
		t.Fatalf("got %+v", in)
	}
	job, err := buildJobFromInput(&in, Owner{Kind: OwnerUser, ID: "tester"})
	if err != nil {
		t.Fatal(err)
	}
	if job.Action.Type != ActionAgentTask || job.Recall != DefaultBotRecall || job.Delivery.On != DeliverOnChange ||
		strings.Join(job.Action.PayloadStringSlice(PayloadTools), ",") != "mcp:github" {
		t.Fatalf("a bot is an agent job with its grants, delivery and memory, got %+v", job)
	}
	if IsBot(job) {
		t.Fatal("the bot tag comes from the trusted context only, never from the input")
	}
	none, err := BotSpec{Name: "quiet", Instructions: "x", When: "every 1h", Recall: &zero}.JobInput()
	if err != nil || none.Recall != 0 {
		t.Fatalf("an explicit 0 turns the memory off, got %+v, %v", none, err)
	}

	for name, bad := range map[string]BotSpec{
		"no name":             {Instructions: "x", When: "every 1h"},
		"a name with spaces":  {Name: "my bot", Instructions: "x", When: "every 1h"},
		"no instructions":     {Name: "b", When: "every 1h"},
		"no schedule":         {Name: "b", Instructions: "x"},
		"a one-off schedule":  {Name: "b", Instructions: "x", When: "+5m"},
		"an unreadable one":   {Name: "b", Instructions: "x", When: "whenever"},
		"too much to recall":  {Name: "b", Instructions: "x", When: "every 1h", Recall: ptrInt(MaxRecall + 1)},
		"a negative recall":   {Name: "b", Instructions: "x", When: "every 1h", Recall: ptrInt(-1)},
		"an unknown delivery": {Name: "b", Instructions: "x", When: "every 1h", Deliver: FlexStrings{"telegram"}, DeliverOn: "never"},
	} {
		in, err := bad.JobInput()
		if err == nil {
			_, err = buildJobFromInput(&in, Owner{Kind: OwnerUser, ID: "tester"})
		}
		if err == nil {
			t.Errorf("%s must be refused", name)
		}
	}
}

func ptrInt(n int) *int { return &n }

func TestTrustedTagsOfTwoLayersAreMerged(t *testing.T) {
	ctx := WithTrustedJobTags(context.Background(), map[string]string{BotTag: "1", "not-reserved": "x"})
	ctx = WithTrustedJobTags(ctx, map[string]string{ReservedTagPrefix + "proc_owner": "s1"})
	ctx = WithTrustedJobTags(ctx, nil)
	got := trustedTagsFrom(ctx)
	if len(got) != 2 || got[BotTag] != "1" || got[ReservedTagPrefix+"proc_owner"] != "s1" {
		t.Fatalf("both layers must keep their tag and nothing else gets in, got %v", got)
	}
}

// A bot run is shown its previous results, oldest first, bounded by Recall.
func TestRecurringJobRecallsItsPreviousResults(t *testing.T) {
	act := &scriptedAct{script: []ActionResult{{Output: "first"}, {Output: "second"}, {Output: "third"}, {Output: "fourth"}}}
	s := newDeliveryScheduler(t, NewNoopBridge(), act)
	owner := Owner{Kind: OwnerUser, ID: "tester"}
	in, err := BotSpec{Name: "watch", Instructions: "report", When: "every 20ms", Recall: ptrInt(2)}.JobInput()
	if err != nil {
		t.Fatal(err)
	}
	ctx := WithTrustedJobTags(context.Background(), map[string]string{BotTag: "1"})
	job, err := buildJobFromInput(&in, owner)
	if err != nil {
		t.Fatal(err)
	}
	applyTrustedTags(ctx, job)
	queued, err := s.Enqueue(ctx, job)
	if err != nil || !IsBot(queued) {
		t.Fatalf("enqueue: %+v, %v", queued, err)
	}
	until(t, "four runs", func() bool { return act.count() >= 4 })
	if err := s.Cancel(queued.ID, "done", owner); err != nil {
		t.Fatal(err)
	}
	act.mu.Lock()
	defer act.mu.Unlock()
	texts := func(notes []RecallNote) string {
		var out []string
		for _, n := range notes {
			out = append(out, n.Text)
		}
		return strings.Join(out, ",")
	}
	if len(act.recall[0]) != 0 {
		t.Errorf("the first run has nothing to remember, got %v", act.recall[0])
	}
	if got := texts(act.recall[1]); got != "first" {
		t.Errorf("the second run remembers the first, got %q", got)
	}
	if got := texts(act.recall[3]); got != "second,third" {
		t.Errorf("the fourth run remembers the last two, oldest first, got %q", got)
	}
	shown, err := s.Query(queued.ID)
	if err != nil || !strings.Contains(RenderShow(shown), "2") {
		t.Errorf("/jobs show must say what the job remembers: %v", err)
	}
	// The memory is a job setting like any other: an edit changes it.
	if _, _, err := applyPatch(shown, &JobPatch{Recall: ptrInt(MaxRecall + 1)}); err == nil {
		t.Error("an edit cannot ask for more than the limit")
	}
	if _, _, err := applyPatch(shown, &JobPatch{Recall: ptrInt(0)}); err != nil || shown.Recall != 0 {
		t.Errorf("an edit turns the memory off, got %d, %v", shown.Recall, err)
	}
}
