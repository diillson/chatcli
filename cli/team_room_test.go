/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/diillson/chatcli/cli/agent/mail"
	"github.com/diillson/chatcli/cli/agent/runs"
	"github.com/diillson/chatcli/cli/agent/workers"
	"github.com/diillson/chatcli/cli/board"
)

func teamRoomTestSources(t *testing.T) teamRoomSources {
	t.Helper()
	return teamRoomSources{
		runs:  runs.NewRegistry(50),
		mail:  mail.NewRegistry(0),
		board: board.NewStore(filepath.Join(t.TempDir(), "board.json")),
	}
}

func eventsOfKind(room TeamRoomRPC, kind string) []TeamEventRPC {
	var out []TeamEventRPC
	for _, e := range room.Events {
		if e.Kind == kind {
			out = append(out, e)
		}
	}
	return out
}

func agentNamed(t *testing.T, room TeamRoomRPC, name string) TeamAgentRPC {
	t.Helper()
	for _, a := range room.Agents {
		if a.Name == name {
			return a
		}
	}
	t.Fatalf("agent %q not in the room: %+v", name, room.Agents)
	return TeamAgentRPC{}
}

// One snapshot shows who works on what, who asked, what was said and where
// the cards stand.
func TestTeamRoomJoinsRunsMailAndBoard(t *testing.T) {
	src := teamRoomTestSources(t)
	roster := rosterOf(workers.SetupDefaultRegistry())

	ctx, orch := src.runs.Begin(context.Background(), runs.Info{Kind: runs.KindOrchestrator, Agent: "orchestrator", Origin: "repl", Task: "ship the feature"})
	_, coder := src.runs.Begin(ctx, runs.Info{Kind: runs.KindWorker, Agent: "coder", Task: "write the handler"})
	coder.SetTurn(2, 30)
	coder.SetAction("write server.go")
	_, reviewer := src.runs.Begin(ctx, runs.Info{Kind: runs.KindWorker, Agent: "reviewer", Task: "review the handler"})
	reviewer.End(errors.New("tests fail"))

	card, err := src.board.Create("Handler", "the HTTP handler", "coder", board.ColBacklog)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := src.board.Move(card.ID, board.ColDoing, "orchestrator"); err != nil {
		t.Fatal(err)
	}
	if _, err := src.board.AddNote(card.ID, "reviewer", "FAIL: tests fail"); err != nil {
		t.Fatal(err)
	}
	if _, err := teamRoomSend(src, "coder", card.ID, "keep the old route working"); err != nil {
		t.Fatal(err)
	}

	room := buildTeamRoom(src, roster)

	c := agentNamed(t, room, "coder")
	if c.State != TeamAgentWorking || c.RunID != coder.ID() || c.Turn != 2 || c.MaxTurns != 30 || c.Action != "write server.go" {
		t.Fatalf("coder is working on its run: %+v", c)
	}
	if c.PendingMail != 1 || c.OpenCards != 1 || c.ActiveRuns != 1 {
		t.Fatalf("coder has one message waiting and one open card: %+v", c)
	}
	if r := agentNamed(t, room, "reviewer"); r.State != TeamAgentIdle || r.RunID != "" {
		t.Fatalf("a finished run leaves its agent idle: %+v", r)
	}
	if o := agentNamed(t, room, "orchestrator"); o.State != TeamAgentWorking || o.RunID != orch.ID() {
		t.Fatalf("an agent outside the catalog still shows while it works: %+v", o)
	}

	starts := eventsOfKind(room, TeamEventRunStart)
	if len(starts) != 3 {
		t.Fatalf("three runs started, got %d", len(starts))
	}
	for _, e := range starts {
		switch e.To {
		case "orchestrator":
			if e.From != "repl" {
				t.Fatalf("a run without a parent names where it came from: %+v", e)
			}
		case "coder", "reviewer":
			if e.From != "orchestrator" {
				t.Fatalf("a delegated run names the agent that asked: %+v", e)
			}
		}
	}
	ends := eventsOfKind(room, TeamEventRunEnd)
	if len(ends) != 1 || ends[0].From != "reviewer" || ends[0].Status != string(runs.StatusFailed) || ends[0].Text != "tests fail" {
		t.Fatalf("the failed run ends with its reason: %+v", ends)
	}

	mails := eventsOfKind(room, TeamEventMail)
	if len(mails) != 1 || mails[0].From != "user" || mails[0].To != "coder" || mails[0].CardID != card.ID || mails[0].Delivered {
		t.Fatalf("the message waits for the coder: %+v", mails)
	}
	if created := eventsOfKind(room, TeamEventCardNew); len(created) != 1 || created[0].Column != string(board.ColBacklog) {
		t.Fatalf("a card is created in the column it started in: %+v", created)
	}
	if moves := eventsOfKind(room, TeamEventCardMove); len(moves) != 1 || moves[0].From != "orchestrator" || moves[0].Column != string(board.ColDoing) || moves[0].Status != string(board.ColBacklog) {
		t.Fatalf("the move names who moved the card and between which columns: %+v", moves)
	}
	if notes := eventsOfKind(room, TeamEventCardNote); len(notes) != 1 || notes[0].From != "reviewer" || notes[0].CardTitle != "Handler" {
		t.Fatalf("the review verdict is on the timeline: %+v", notes)
	}

	for i := 1; i < len(room.Events); i++ {
		if room.Events[i].At.Before(room.Events[i-1].At) {
			t.Fatalf("the timeline is in time order: %v before %v", room.Events[i], room.Events[i-1])
		}
	}
	if len(room.Cards) != 1 || room.Cards[0].Column != string(board.ColDoing) || room.Cards[0].Notes != 1 {
		t.Fatalf("cards: %+v", room.Cards)
	}
	if len(room.Columns) != len(board.Columns) || room.Shared {
		t.Fatalf("columns %v shared %v", room.Columns, room.Shared)
	}

	// Once the coder reads its mail, the message is delivered.
	src.mail.Drain("coder")
	room = buildTeamRoom(src, roster)
	if mails := eventsOfKind(room, TeamEventMail); len(mails) != 1 || !mails[0].Delivered {
		t.Fatalf("a drained message is delivered: %+v", mails)
	}
	if c := agentNamed(t, room, "coder"); c.PendingMail != 0 {
		t.Fatalf("nothing waits after the drain: %+v", c)
	}
}

// Runs and mail of other processes arrive through the hub.
func TestTeamRoomShowsOtherProcesses(t *testing.T) {
	src := teamRoomTestSources(t)
	now := time.Now()
	local, err := src.mail.Send("user", "coder", "", "from this process")
	if err != nil {
		t.Fatal(err)
	}
	src.remote = func() []remoteAgentRun {
		return []remoteAgentRun{
			{Info: runs.Info{ID: "run-x-1", Kind: runs.KindWorker, Agent: "tester", Origin: "gateway", Status: runs.StatusRunning, StartedAt: now.Add(-time.Minute)}},
			{Info: runs.Info{ID: "run-x-2", Kind: runs.KindWorker, Agent: "planner", Status: runs.StatusRunning, StartedAt: now.Add(-time.Hour)}, Stale: true},
		}
	}
	src.journal = func() []squadMailEntry {
		return []squadMailEntry{
			{Message: mail.Message{ID: "msg-x-1", From: "orchestrator", To: "tester", Text: "run the suite", At: now.Add(-2 * time.Minute)}, Delivered: true},
			{Message: local}, // the hub echo of the local message: listed once
		}
	}
	src.shared = func() bool { return true }

	room := buildTeamRoom(src, nil)
	if !room.Shared {
		t.Fatal("the room reports that it sees other processes")
	}
	if a := agentNamed(t, room, "tester"); a.State != TeamAgentWorking || a.RunID != "run-x-1" {
		t.Fatalf("a run of another process makes its agent work: %+v", a)
	}
	for _, a := range room.Agents {
		if a.Name == "planner" && a.State != TeamAgentIdle {
			t.Fatalf("a run whose process went silent does not count as working: %+v", a)
		}
	}
	var remote, stale int
	for _, r := range room.Runs {
		if r.Remote {
			remote++
		}
		if r.Stale {
			stale++
		}
	}
	if remote != 2 || stale != 1 {
		t.Fatalf("remote %d stale %d in %+v", remote, stale, room.Runs)
	}
	mails := eventsOfKind(room, TeamEventMail)
	if len(mails) != 2 {
		t.Fatalf("each message is listed once, got %+v", mails)
	}
	if mails[0].ID != "msg-x-1" || !mails[0].Delivered || mails[1].ID != local.ID || mails[1].Delivered {
		t.Fatalf("the hub says which messages were read: %+v", mails)
	}
}

func TestTeamRoomSendRefusesBadInput(t *testing.T) {
	src := teamRoomTestSources(t)
	if _, err := teamRoomSend(src, " ", "", "hi"); !errors.Is(err, ErrTeamRecipient) {
		t.Fatalf("no recipient: %v", err)
	}
	if _, err := teamRoomSend(src, "coder", "", "  "); !errors.Is(err, ErrTeamText) {
		t.Fatalf("no text: %v", err)
	}
	if _, err := teamRoomSend(src, "coder", "card-404", "hi"); !errors.Is(err, ErrTeamCard) {
		t.Fatalf("unknown card: %v", err)
	}
	ev, err := teamRoomSend(src, "Coder", "", " hello ")
	if err != nil || ev.Kind != TeamEventMail || ev.From != teamRoomUser || ev.To != "coder" || ev.Text != "hello" {
		t.Fatalf("sent %+v, %v", ev, err)
	}
}

// A board file that cannot be read is reported, never shown as an empty board.
func TestTeamRoomReportsUnreadableBoard(t *testing.T) {
	src := teamRoomTestSources(t)
	path := filepath.Join(t.TempDir(), "board.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	src.board = board.NewStore(path)
	room := buildTeamRoom(src, nil)
	if room.BoardError == "" {
		t.Fatal("the room says the board could not be read")
	}
	if room.Cards == nil || room.Events == nil || room.Agents == nil || room.Runs == nil {
		t.Fatalf("a snapshot carries lists, never null: %+v", room)
	}
}

func TestTeamRoomTimelineIsBounded(t *testing.T) {
	src := teamRoomTestSources(t)
	for i := 0; i < mail.DefaultHistorySize; i++ {
		if _, err := src.mail.Send("user", "coder", "", "m"+strconv.Itoa(i)); err != nil {
			t.Fatal(err)
		}
		src.mail.Drain("coder")
	}
	card, err := src.board.Create("Busy", "", "", board.ColBacklog)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < teamRoomEventCap; i++ {
		if _, err := src.board.AddNote(card.ID, "coder", "n"+strconv.Itoa(i)); err != nil {
			t.Fatal(err)
		}
	}
	room := buildTeamRoom(src, nil)
	if len(room.Events) != teamRoomEventCap {
		t.Fatalf("the timeline keeps the latest %d entries, got %d", teamRoomEventCap, len(room.Events))
	}
}

func TestMailJournalKeepsOrderAndAcks(t *testing.T) {
	j := &mailJournal{index: make(map[string]int)}
	for i := 0; i < squadMailJournalCap+10; i++ {
		id := "msg-" + strconv.Itoa(i)
		j.record(mail.Message{ID: id, Text: id})
		j.record(mail.Message{ID: id, Text: "again"}) // a message read twice is kept once
	}
	got := j.snapshot()
	if len(got) != squadMailJournalCap {
		t.Fatalf("the journal is bounded: %d", len(got))
	}
	if got[0].Message.ID != "msg-10" || got[len(got)-1].Message.ID != "msg-"+strconv.Itoa(squadMailJournalCap+9) || got[0].Message.Text != "msg-10" {
		t.Fatalf("the oldest entries leave first: %s .. %s", got[0].Message.ID, got[len(got)-1].Message.ID)
	}
	j.acknowledge([]string{"msg-10", "msg-0", "unknown"})
	got = j.snapshot()
	if !got[0].Delivered || got[1].Delivered {
		t.Fatalf("only the acknowledged message is delivered: %+v %+v", got[0], got[1])
	}
	j.reset()
	if len(j.snapshot()) != 0 {
		t.Fatal("reset empties the journal")
	}
}

func TestTeamRoomRosterAndCancel(t *testing.T) {
	c := &ChatCLI{}
	roster := c.teamRoomRoster()
	if len(roster) == 0 {
		t.Fatal("the built-in specialists are in the roster")
	}
	for _, a := range roster {
		if a.Name == "" || a.State != TeamAgentIdle || a.Custom {
			t.Fatalf("a built-in agent starts idle: %+v", a)
		}
	}
	if again := c.teamRoomRoster(); &again[0] != &roster[0] {
		t.Fatal("the roster is reused between snapshots")
	}

	_, run := runs.Default().Begin(context.Background(), runs.Info{Kind: runs.KindWorker, Agent: "coder"})
	defer run.End(nil)
	if !c.TeamRoomCancelRunRPC(run.ID()) {
		t.Fatal("a running run of this process is cancelled")
	}
	if c.TeamRoomCancelRunRPC(" ") || c.TeamRoomCancelRunRPC("run-none-1") {
		t.Fatal("an empty or unknown run is not cancelled")
	}
}

// The exported entry points read the process-wide squad.
func TestTeamRoomRPCReadsTheProcessSquad(t *testing.T) {
	c := &ChatCLI{}
	room := c.TeamRoomRPC()
	if len(room.Agents) == 0 || room.Runs == nil || room.Events == nil || len(room.Columns) != len(board.Columns) {
		t.Fatalf("the room of an idle process still lists the squad: %+v", room)
	}
	if _, err := c.TeamRoomSendRPC("", "", "hi"); !errors.Is(err, ErrTeamRecipient) {
		t.Fatalf("a message with no recipient is refused: %v", err)
	}
}

// A question between two agents shows as the question and its answer, with
// the verdict; the run that answered is in the work tree only.
func TestTeamRoomShowsConsultations(t *testing.T) {
	src := teamRoomTestSources(t)
	ctx, coder := src.runs.Begin(context.Background(), runs.Info{Kind: runs.KindWorker, Agent: "coder"})
	defer coder.End(nil)
	_, consult := src.runs.Begin(ctx, runs.Info{Kind: runs.KindConsult, Agent: "reviewer", Task: "validate"})
	q, err := src.mail.Record(mail.Message{From: "coder", To: "reviewer", Kind: mail.KindReview, Text: "validate the handler"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := src.mail.Record(mail.Message{From: "reviewer", To: "coder", Kind: mail.KindAnswer, ReplyTo: q.ID, Verdict: mail.VerdictFail, Text: "VERDICT: FAIL"}); err != nil {
		t.Fatal(err)
	}
	consult.End(nil)

	room := buildTeamRoom(src, nil)
	mails := eventsOfKind(room, TeamEventMail)
	if len(mails) != 2 || mails[0].MailKind != mail.KindReview || mails[1].MailKind != mail.KindAnswer || mails[1].ReplyTo != q.ID || mails[1].Verdict != mail.VerdictFail {
		t.Fatalf("consultation on the timeline: %+v", mails)
	}
	if !mails[0].Delivered || !mails[1].Delivered {
		t.Fatalf("a consultation waits in no inbox: %+v", mails)
	}
	if starts := eventsOfKind(room, TeamEventRunStart); len(starts) != 1 || starts[0].To != "coder" {
		t.Fatalf("the answering run adds no start to the timeline: %+v", starts)
	}
	if ends := eventsOfKind(room, TeamEventRunEnd); len(ends) != 0 {
		t.Fatalf("the answering run adds no end to the timeline: %+v", ends)
	}
	var inTree bool
	for _, r := range room.Runs {
		if r.Kind == string(runs.KindConsult) && r.ParentID == coder.ID() {
			inTree = true
		}
	}
	if !inTree {
		t.Fatalf("the answering run is under the run that asked: %+v", room.Runs)
	}
}

func TestMailKindTagAndHistory(t *testing.T) {
	for kind, want := range map[mail.Message]string{
		{}:                        "",
		{Kind: mail.KindQuestion}: "mail.kind.question",
		{Kind: mail.KindReview}:   "mail.kind.review",
		{Kind: mail.KindAnswer}:   "mail.kind.answer",
		{Kind: mail.KindAnswer, Verdict: mail.VerdictPass}: "mail.kind.answer_pass",
		{Kind: mail.KindAnswer, Verdict: mail.VerdictFail}: "mail.kind.answer_fail",
	} {
		got := mailKindTag(kind)
		if want == "" && got != "" || want != "" && (got == "" || got == want) {
			t.Fatalf("%+v: tag %q (key %q must resolve)", kind, got, want)
		}
	}
	if line := mailLineHuman(mail.Message{Kind: mail.KindReview, Text: "check"}, "a → b", 0); !strings.Contains(line, "(") {
		t.Fatalf("the list marks a review request: %q", line)
	}
	reg := mail.NewRegistry(0)
	q, _ := reg.Record(mail.Message{From: "coder", To: "reviewer", Kind: mail.KindReview, Text: "check"})
	_, _ = reg.Record(mail.Message{From: "reviewer", To: "coder", Kind: mail.KindAnswer, ReplyTo: q.ID, Verdict: mail.VerdictFail, Text: "no"})
	out, err := newLiveMailAdapter(reg).History(10)
	if err != nil || !strings.Contains(out, "kind=review") || !strings.Contains(out, "reply_to="+q.ID) || !strings.Contains(out, "verdict=fail") {
		t.Fatalf("history for the model: %q, %v", out, err)
	}
}
