package screen_test

import (
	"strings"
	"testing"
	"time"

	"github.com/GeneStevens/seq-tui/model"
	"github.com/GeneStevens/seq-tui/screen"
	pb "github.com/GeneStevens/seq/protocol/seqv1"
)

// An instance of your own (D279.5) on the instance menu, in each state the server
// can put it in, and the zone's name inside one: the web client's words.
func TestAnInstanceOfYourOwnInEachState(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	in42 := now.Add(42 * time.Minute).UnixMilli()
	delve := &pb.InstancePreset{Id: "warren", Name: "Warren Delve", Entrance: "warren-door", PartyCap: 4}
	own := &pb.InstancePreset{Id: "own", Name: "Your own Thornwick Downs", Entrance: "downs-door", PartyCap: 6, Kind: model.CopyKind}
	for _, c := range []struct {
		name    string
		presets []*pb.InstancePreset
		set     func(m *model.Model, v *screen.View)
		want    []string
		not     []string
	}{
		{"2 charges", []*pb.InstancePreset{delve, own}, func(m *model.Model, v *screen.View) {
			m.Replacing = &model.Replacing{CopyCharges: 2}
		}, []string{"Your own Thornwick Downs", "Charges: 2 of 2", "Anyone in your party comes in free.", model.CopyHelp, model.CopyShared}, []string{"the next comes"}},
		{"1 charge", []*pb.InstancePreset{delve, own}, func(m *model.Model, v *screen.View) {
			m.Replacing = &model.Replacing{CopyCharges: 1, NextChargeMs: in42}
		}, []string{"Charges: 1 of 2 · the next comes in 42 min"}, nil},
		{"0 charges", []*pb.InstancePreset{delve, own}, func(m *model.Model, v *screen.View) {
			m.Replacing = &model.Replacing{NextChargeMs: in42}
		}, []string{"No charge now · the next comes in 42 min"}, nil},
		{"replacing", []*pb.InstancePreset{delve, own}, func(m *model.Model, v *screen.View) {
			m.Replacing = &model.Replacing{Instance: "inst-9", Name: "Your own Thornwick", Replace: "close", CopyCharges: 2}
			v.Menu.Confirm = m.Replacing.CopyConfirm()
		}, []string{"This ends your own Thornwick. A charge is spent when you first go in. Enter opens it, Esc cancels."}, nil},
		{"asleep", []*pb.InstancePreset{delve, own}, func(m *model.Model, v *screen.View) {
			m.Opened = &model.Opened{Space: "inst-9", Preset: "own"}
			m.Replacing = &model.Replacing{Instance: "inst-9", Name: own.Name, Replace: "close", CopyCharges: 1}
		}, []string{model.CopyAsleep, "R walks you back to its door"}, []string{"Charges:"}},
		{"not offered", []*pb.InstancePreset{delve}, func(m *model.Model, v *screen.View) {}, []string{"Warren Delve"}, []string{"Charges", model.CopyShared, "your own"}},
		{"inside", nil, func(m *model.Model, v *screen.View) {
			v.Menu = nil
			m.Instance = &pb.InstanceInfo{Preset: "own", PrivateCopy: true}
		}, []string{" · your own instance"}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := replay(t, caseNamed(t, "vendor"))
			m.Presets = c.presets
			v := screen.View{Conn: screen.ConnOnline, Now: now, Menu: &screen.Menu{Sel: len(c.presets) - 1}}
			c.set(m, &v)
			out := screen.Render(m, v, 120, 40, screen.Plain())
			for _, w := range c.want {
				if !strings.Contains(out, w) {
					t.Errorf("no %q in:\n%s", w, out)
				}
			}
			for _, w := range c.not {
				if strings.Contains(out, w) {
					t.Errorf("%q shown:\n%s", w, out)
				}
			}
		})
	}
}

// The others in view the server does not send are counted on Nearby's last row
// (D279.4), and the row is not there when nobody is left out.
func TestTheCrowdLineUnderNearby(t *testing.T) {
	m := replay(t, caseNamed(t, "vendor"))
	for _, c := range []struct {
		crowd uint32
		want  string
	}{{176, "and 176 others nearby"}, {1, "and 1 other nearby"}, {0, ""}} {
		m.Crowd = c.crowd
		out := screen.Render(m, screen.View{Conn: screen.ConnOnline}, 120, 40, screen.Plain())
		if c.want != "" && !strings.Contains(out, c.want) || c.want == "" && strings.Contains(out, "others nearby") {
			t.Errorf("crowd %d: want %q in:\n%s", c.crowd, c.want, out)
		}
	}
}
