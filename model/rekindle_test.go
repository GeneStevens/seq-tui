package model_test

import (
	"testing"

	"github.com/GeneStevens/seq-tui/model"
	pb "github.com/GeneStevens/seq/protocol/seqv1"
)

func rekindleWorld(rec *pb.RekindleInfo) *model.Model {
	m := model.New()
	m.Apply(&pb.ServerMessage{Body: &pb.ServerMessage_Welcome{Welcome: &pb.Welcome{Classes: []*pb.ClassInfo{{Id: "warrior", Name: "Warrior"}, {Id: "cleric", Name: "Dawn Cleric"}}}}})
	m.Apply(&pb.ServerMessage{Body: &pb.ServerMessage_Snapshot{Snapshot: &pb.Snapshot{Space: "z", Seq: 1, GameTimeMs: 1000,
		Self: &pb.SelfState{Entity: &pb.EntityState{Id: "hale", Name: "Hale", Level: 10, Hp: 10, MaxHp: 10, Pos: &pb.Pos{}}, Rekindle: rec}}}})
	return m
}

func rekindleEvent(m *model.Model, seq uint64, r *pb.RekindleEvent) {
	m.Apply(&pb.ServerMessage{Body: &pb.ServerMessage_Event{Event: &pb.Event{Seq: seq, GameTimeMs: int64(seq) * 1000,
		Text: r.GetText(), Body: &pb.Event_Rekindle{Rekindle: r}}}})
}

func preview(m *model.Model, seq uint64, token string, expires int64) {
	rekindleEvent(m, seq, &pb.RekindleEvent{Kind: "preview", Npc: "isolde", Text: "Isolde offers to Rekindle you", Preview: &pb.RekindlePreviewInfo{
		Token: token, ExpiresAtMs: expires, Count: 1, Title: "the Kindled", Classes: []string{"warrior", "cleric"},
		Resets: []string{"your level"}, Stays: []string{"your name"}, Banked: 12, Purse: 340}})
}

func TestTitled(t *testing.T) {
	for _, c := range []struct{ name, title, want string }{
		{"Aria", "", "Aria"},
		{"Aria", "the Kindled", "Aria <the Kindled>"},
		{"Aria", " ", "Aria"},
		{"Aria the Kindled", "the Kindled", "Aria the Kindled"},
	} {
		if got := model.Titled(c.name, c.title); got != c.want {
			t.Errorf("Titled(%q, %q) = %q, want %q", c.name, c.title, got, c.want)
		}
	}
	for n, want := range map[uint32]string{0: "", 1: "Rekindled once", 3: "Rekindled 3 times"} {
		if got := model.RekindleTimes(n); got != want {
			t.Errorf("RekindleTimes(%d) = %q, want %q", n, got, want)
		}
	}
}

// No count, no title: a character that never Rekindled has neither.
func TestNoRekindlingAtCountZero(t *testing.T) {
	m := rekindleWorld(nil)
	if m.RekindleCount() != 0 || m.SelfTitle() != "" {
		t.Errorf("count %d, title %q", m.RekindleCount(), m.SelfTitle())
	}
	if locked, purse := m.BankLock(); locked || purse != 0 {
		t.Errorf("a bank locked with %d held", purse)
	}
}

// Step 1 shows the server's preview with its token; step 2, the confirm, ends it:
// the character's record takes the count and title and the bank is locked.
func TestPreviewThenConfirm(t *testing.T) {
	m := rekindleWorld(&pb.RekindleInfo{Eligible: true})
	preview(m, 2, "tok-1", 120_000)
	o := m.Offer
	if o == nil || o.Token() != "tok-1" || o.NPC != "isolde" || o.Info.GetBanked() != 12 || o.Info.GetPurse() != 340 {
		t.Fatalf("offer %+v", o)
	}
	if o.Expired(m.GameTimeMs) {
		t.Error("a fresh offer is expired")
	}
	if id := m.ClassID(o, "cleric"); id != "cleric" {
		t.Errorf("by id: %q", id)
	}
	if id := m.ClassID(o, "dawn CLERIC"); id != "cleric" {
		t.Errorf("by name: %q", id)
	}
	if id := m.ClassID(o, "bard"); id != "bard" {
		t.Errorf("a class the preview does not list is left to the server: %q", id)
	}
	if got := m.OfferClasses(o); len(got) != 2 || got[0] != "warrior" || got[1] != "Dawn Cleric (cleric)" {
		t.Errorf("classes %q", got)
	}
	rekindleEvent(m, 3, &pb.RekindleEvent{Kind: "confirm", Text: "You are Rekindled", ClassFrom: "warrior", ClassTo: "cleric", Count: 1, Title: "the Kindled"})
	if m.Offer != nil {
		t.Error("the offer outlived the confirm")
	}
	if m.RekindleCount() != 1 || m.SelfTitle() != "the Kindled" {
		t.Errorf("count %d title %q", m.RekindleCount(), m.SelfTitle())
	}
	if locked, _ := m.BankLock(); !locked {
		t.Error("the bank is not locked after a Rekindling")
	}
	if got := m.RekindleConfirmed(); got != "You are Rekindled" {
		t.Errorf("confirmed %q", got)
	}
	if m.Self.Rekindle.GetEligible() {
		t.Error("still eligible right after a Rekindling")
	}
}

// Doing nothing cancels: the offer goes with the server's cancel and expired
// events, and it reads as lapsed by the game's clock before they come.
func TestCancelByDoingNothingAndExpiry(t *testing.T) {
	m := rekindleWorld(&pb.RekindleInfo{Eligible: true})
	preview(m, 2, "tok-1", 120_000)
	preview(m, 3, "tok-2", 125_000) // a new preview replaces the first
	if m.Offer.Token() != "tok-2" {
		t.Errorf("token %q, want the new one", m.Offer.Token())
	}
	if !m.Offer.Expired(125_000) || m.Offer.Expired(124_999) {
		t.Error("the offer lapses at its time and not before")
	}
	rekindleEvent(m, 4, &pb.RekindleEvent{Kind: "expired", Text: "The offer has lapsed"})
	if m.Offer != nil || m.RekindleWords() != "The offer has lapsed" {
		t.Errorf("offer %+v words %q", m.Offer, m.RekindleWords())
	}
	preview(m, 5, "tok-3", 300_000)
	rekindleEvent(m, 6, &pb.RekindleEvent{Kind: "cancel", Text: "The offer is withdrawn"})
	if m.Offer != nil {
		t.Error("a cancel left the offer")
	}
	if m.RekindleCount() != 0 {
		t.Error("a cancelled offer changed the count")
	}
	if m.Offer.Token() != "" {
		t.Error("no offer has no token: a confirm sends none and the server refuses it")
	}
	if got := m.ClassID(nil, " cleric "); got != "cleric" {
		t.Errorf("class without an offer: %q", got)
	}
}

// A refused confirm shows the server's words and changes nothing here.
func TestRefusedConfirmShowsTheServersWords(t *testing.T) {
	m := rekindleWorld(&pb.RekindleInfo{Eligible: true})
	preview(m, 2, "tok-1", 120_000)
	m.IntentSent("i1", 1, "rekindle_confirm")
	m.Apply(&pb.ServerMessage{Body: &pb.ServerMessage_IntentResult{IntentResult: &pb.IntentResult{IntentId: "i1", Accepted: false,
		Reason: "stale_token", Text: "That Rekindling offer has lapsed; ask again"}}})
	st, ok := m.Intent("i1")
	if !ok || st.State != model.IntentDenied || st.Text != "That Rekindling offer has lapsed; ask again" || st.Reason != "stale_token" {
		t.Errorf("status %+v", st)
	}
	if m.Offer == nil {
		t.Error("a refusal ended the offer: that is the server's cancel event's word")
	}
	if m.RekindleCount() != 0 {
		t.Error("a refused confirm changed the count")
	}
}

// The unlock event opens the bank again; a snapshot carries the purse.
func TestUnlockAndTheHeldPurse(t *testing.T) {
	m := rekindleWorld(&pb.RekindleInfo{Count: 2, Title: "the Twice-Kindled", Locked: true, Purse: 500})
	if locked, purse := m.BankLock(); !locked || purse != 500 {
		t.Errorf("locked %v purse %d", locked, purse)
	}
	rekindleEvent(m, 2, &pb.RekindleEvent{Kind: "unlocked", Text: "Your bank is open again"})
	if locked, _ := m.BankLock(); locked {
		t.Error("still locked after the unlock event")
	}
	rekindleEvent(m, 3, &pb.RekindleEvent{Kind: "eligible", Text: "You may Rekindle"})
	if !m.Self.Rekindle.GetEligible() {
		t.Error("not eligible after the eligible event")
	}
}

// A refused withdrawal from a locked bank gives the server's reason, kept to show
// beside the lock; without one the client's fallback says why.
func TestBankLockReasonIsTheServers(t *testing.T) {
	m := rekindleWorld(&pb.RekindleInfo{Locked: true, Purse: 5})
	if got := m.BankLockWords(); got == "" {
		t.Error("no words for the lock")
	}
	m.IntentSent("i2", 2, "bank_withdraw")
	m.Apply(&pb.ServerMessage{Body: &pb.ServerMessage_IntentResult{IntentResult: &pb.IntentResult{IntentId: "i2", Reason: "bank_locked", Text: "Your bank is locked since you Rekindled"}}})
	if got := m.BankLockWords(); got != "Your bank is locked since you Rekindled" {
		t.Errorf("lock words %q", got)
	}
	st, _ := m.Intent("i2")
	if st.State != model.IntentDenied || st.Reason != "bank_locked" {
		t.Errorf("status %+v", st)
	}
}

// A title comes with a character in view, in the party and as the character's own.
func TestTitlesFollowCharactersAndTheParty(t *testing.T) {
	m := rekindleWorld(&pb.RekindleInfo{Count: 1, Title: "the Kindled"})
	m.Apply(&pb.ServerMessage{Body: &pb.ServerMessage_Event{Event: &pb.Event{Seq: 2, Body: &pb.Event_EntityAppeared{EntityAppeared: &pb.EntityAppeared{
		Entity: &pb.EntityState{Id: "cora", Name: "Cora", Kind: pb.EntityKind_ENTITY_KIND_CHARACTER, Title: "the Twice-Kindled"}}}}}})
	if got := m.Entities["cora"].GetTitle(); got != "the Twice-Kindled" {
		t.Errorf("entity title %q", got)
	}
	m.Apply(&pb.ServerMessage{Body: &pb.ServerMessage_Party{Party: &pb.PartyState{Id: "p", Leader: "Hale", Members: []*pb.PartyMemberInfo{
		{Name: "Hale", Online: true, Leader: true}, {Name: "Cora", Online: true, Title: "the Twice-Kindled"}, {Name: "Dane", Online: true}}}}})
	var got []string
	for _, mt := range m.Mates() {
		got = append(got, mt.Title)
	}
	if len(got) != 3 || got[0] != "the Kindled" || got[1] != "the Twice-Kindled" || got[2] != "" {
		t.Errorf("mate titles %q", got)
	}
}
