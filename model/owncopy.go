package model

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	pb "github.com/GeneStevens/seq/protocol/seqv1"
)

// An instance of your own (D279.5): a private copy of the shared zone, opened on
// one of the account's charges rather than crowns, which the party enters free.
// The words are the web client's (SWEB-329), so both clients say the same.
const (
	// CopyKind is InstancePreset.kind for a private copy of the zone.
	CopyKind = "copy"
	// CopyChargesMax is the most charges an account holds; one comes each hour.
	CopyChargesMax = 2

	CopyHelp   = "This zone as an instance of your own, for you and your party: its camps and its quests."
	CopyShared = "Rares, troubles and events stay in the shared world."
	CopyAsleep = "Asleep, as you left it. Going back in costs nothing."
	CopyInside = "your own instance"
	CopySpent  = "A charge is spent when you first go in."
)

// CopyPreset is the zone's private copy on its menu, nil when it offers none.
func (m *Model) CopyPreset() *pb.InstancePreset {
	for _, p := range m.Presets {
		if p.GetKind() == CopyKind {
			return p
		}
	}
	return nil
}

// OwnCopy says whether the character is inside an instance of its own.
func (m *Model) OwnCopy() bool { return m.Instance.GetPrivateCopy() }

// CopyAsleepHere says whether the player holds a place in this zone's private
// copy and is not in it: it sleeps as it was left, and going back in is free.
func (m *Model) CopyAsleepHere() bool {
	c := m.CopyPreset()
	if c == nil || m.InInstance() {
		return false
	}
	if m.Opened != nil {
		return m.Opened.Preset == c.GetId()
	}
	r := m.Replacing
	return r != nil && r.Instance != "" && r.Name == c.GetName()
}

// untilWords is a wait as "in 42 min", "in under a minute" or "in 1 h 5 min".
func untilWords(d time.Duration) string {
	mins := int64((max(d, 0) + time.Minute - 1) / time.Minute)
	switch {
	case mins <= 1:
		return "in under a minute"
	case mins < 60:
		return fmt.Sprintf("in %d min", mins)
	case mins%60 == 0:
		return fmt.Sprintf("in %d h", mins/60)
	}
	return fmt.Sprintf("in %d h %d min", mins/60, mins%60)
}

// ChargeLine says the charges: "Charges: 2 of 2", "Charges: 1 of 2 · the next
// comes in 42 min" or "No charge now · the next comes in 42 min"; "" before the
// server has said.
func (r *Replacing) ChargeLine(now time.Time) string {
	if r == nil {
		return ""
	}
	next := ""
	if r.NextChargeMs > 0 {
		next = "the next comes " + untilWords(time.UnixMilli(r.NextChargeMs).Sub(now))
	}
	if r.CopyCharges <= 0 {
		if next == "" {
			return "No charge now"
		}
		return "No charge now · " + next
	}
	line := fmt.Sprintf("Charges: %d of %d", min(r.CopyCharges, CopyChargesMax), CopyChargesMax)
	if r.CopyCharges < CopyChargesMax && next != "" {
		line += " · " + next
	}
	return line
}

// FreeWords says who comes in free: the party, named when its members are known.
func FreeWords(party []string) string {
	if len(party) == 0 {
		return "Anyone in your party comes in free."
	}
	return "Free for your party: " + strings.Join(party, ", ") + "."
}

var yourPrefix = regexp.MustCompile(`(?i)^your\s+`)

// yours is "your NAME", never doubled: "Your own Thornwick" is "your own Thornwick".
func yours(name string) string { return "your " + yourPrefix.ReplaceAllString(name, "") }

// CopyConfirm is what opening an instance of your own asks first: what it
// replaces, then when the charge is spent.
func (r *Replacing) CopyConfirm() string {
	if r == nil || r.Instance == "" {
		return CopySpent
	}
	name := r.Name
	if name == "" {
		name = "instance"
	}
	if r.Replace == "close" {
		return "This ends " + yours(name) + ". " + CopySpent
	}
	return "You leave " + yours(name) + ". " + CopySpent
}

// CrowdLine is the count of others in view the server does not list (D279.4):
// "and 176 others nearby", "and 1 other nearby"; "" for none.
func CrowdLine(n uint32) string {
	switch n {
	case 0:
		return ""
	case 1:
		return "and 1 other nearby"
	}
	return fmt.Sprintf("and %d others nearby", n)
}

// WhoTitle is the head of a who answer: "Who (40) · 12 in Thornwick". The zone's
// count is said when the server gave one, or the query named the zone.
func WhoTitle(listed int, zoneCount uint32, zone string, asked bool) string {
	t := fmt.Sprintf("Who (%d)", listed)
	if zone != "" && (zoneCount > 0 || asked) {
		t += fmt.Sprintf(" · %d in %s", zoneCount, zone)
	}
	return t
}
