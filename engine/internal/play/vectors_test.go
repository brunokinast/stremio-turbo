package play

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// The decision vectors are exported by the UI's tests
// (ui/tests/smartPlay/vectors.test.js): the same inputs must give the same
// outputs here. Infinity is stored as the string "Infinity".

func load(t *testing.T, name string, v any) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, v); err != nil {
		t.Fatal(err)
	}
}

// num is a vector number: null, a number or "Infinity".
type num struct{ v *float64 }

func (n *num) UnmarshalJSON(b []byte) error {
	switch string(b) {
	case "null":
		return nil
	case `"Infinity"`:
		inf := math.Inf(1)
		n.v = &inf
		return nil
	}
	var f float64
	if err := json.Unmarshal(b, &f); err != nil {
		return err
	}
	n.v = &f
	return nil
}

func eqNum(a, b *float64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b || math.Abs(*a-*b) <= 1e-9*math.Abs(*b)
}

func TestVectorsHealth(t *testing.T) {
	var v struct {
		Need []struct {
			Input NeedInput `json:"input"`
			Need  num       `json:"need"`
		} `json:"need"`
		Ratio []struct {
			Rate, Needed, Ratio num
			Healthy             bool
		} `json:"ratio"`
	}
	load(t, "health", &v)
	for _, c := range v.Need {
		if got := Need(c.Input); !eqNum(got, c.Need.v) {
			t.Errorf("Need(%+v) = %v, want %v", c.Input, deref(got), deref(c.Need.v))
		}
	}
	for _, c := range v.Ratio {
		if got := HealthRatio(c.Rate.v, c.Needed.v); !eqNum(got, c.Ratio.v) {
			t.Errorf("HealthRatio(%v, %v) = %v, want %v", deref(c.Rate.v), deref(c.Needed.v), deref(got), deref(c.Ratio.v))
		}
		if got := IsHealthy(c.Rate.v, c.Needed.v); got != c.Healthy {
			t.Errorf("IsHealthy(%v, %v) = %v", deref(c.Rate.v), deref(c.Needed.v), got)
		}
	}
}

func deref(p *float64) any {
	if p == nil {
		return nil
	}
	return *p
}

func TestVectorsDecide(t *testing.T) {
	var v []struct {
		Name       string
		Candidates []struct {
			ID                string
			Need, Rate, Ratio num
			Live              bool
		}
		TimeUp, HealthyLongEnough bool
		Result                    *string
	}
	load(t, "decide", &v)
	for _, c := range v {
		cs := make([]Candidate, len(c.Candidates))
		for i, x := range c.Candidates {
			cs[i] = Candidate{ID: x.ID, Need: x.Need.v, Rate: x.Rate.v, Ratio: x.Ratio.v, Live: x.Live}
		}
		d := Decide(cs, c.TimeUp, c.HealthyLongEnough)
		var got *string
		switch {
		case d.Winner != nil:
			got = &d.Winner.ID
		case d.None:
			s := "none"
			got = &s
		}
		if !reflect.DeepEqual(got, c.Result) {
			t.Errorf("%s: got %v, want %v", c.Name, strp(got), strp(c.Result))
		}
	}
}

func strp(p *string) any {
	if p == nil {
		return nil
	}
	return *p
}

func TestVectorsSteps(t *testing.T) {
	var v []struct {
		Name, StartKey string
		AvoidDv5       bool
		Tiers          []*RankedTier
		Steps          []struct {
			Key, Label, Match string
			Sources           []string
		}
	}
	load(t, "steps", &v)
	for _, c := range v {
		steps := QualitySteps(c.Tiers, c.StartKey, c.AvoidDv5)
		type out struct {
			Key, Label, Match string
			Sources           []string
		}
		got := make([]out, len(steps))
		for i, s := range steps {
			got[i] = out{s.Key, s.Label, string(s.Match), nil}
			for _, src := range s.Sources {
				got[i].Sources = append(got[i].Sources, src.InfoHash)
			}
		}
		want := make([]out, len(c.Steps))
		for i, s := range c.Steps {
			want[i] = out{s.Key, s.Label, s.Match, s.Sources}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n got %+v\nwant %+v", c.Name, got, want)
		}
	}
}

func TestVectorsGroup(t *testing.T) {
	var v struct {
		Groups  []StreamGroup
		VideoID string `json:"videoId"`
		Live    [][2]json.RawMessage
		Ranked  []struct {
			Key, Label string
			Best       *int
			Weak       bool
			Sources    []struct {
				InfoHash      string
				FileIdx       *int
				AddonName     string
				ListedSeeders *int
				Size          *float64
				Seeders       *int
				Trackers      []string
			}
		}
		ResolutionOf []struct {
			Key        string
			Resolution *int
		}
		Fallback []struct {
			Tiers   [][2]json.RawMessage
			LastKey *string
			Result  *string
		}
	}
	load(t, "group", &v)
	live := Live{}
	for _, pair := range v.Live {
		var ih string
		var r struct {
			Seeders  int
			Trackers int
			DHT      bool `json:"dht"`
			Live     bool
		}
		_ = json.Unmarshal(pair[0], &ih)
		_ = json.Unmarshal(pair[1], &r)
		if r.Trackers > 0 || r.DHT || r.Live {
			live[ih] = r.Seeders
		}
	}
	ranked := RankTiers(GroupByQuality(v.Groups, v.VideoID), live)
	if len(ranked) != len(v.Ranked) {
		t.Fatalf("tiers: got %d, want %d", len(ranked), len(v.Ranked))
	}
	for i, want := range v.Ranked {
		got := ranked[i]
		if got.Key != want.Key || got.Label != want.Label || !reflect.DeepEqual(got.Best, want.Best) || got.Weak != want.Weak || len(got.Sources) != len(want.Sources) {
			t.Fatalf("tier %d: got %+v, want %+v", i, got, want)
		}
		for j, ws := range want.Sources {
			gs := got.Sources[j]
			if ws.Trackers == nil {
				ws.Trackers = []string{}
			}
			if gs.InfoHash != ws.InfoHash || !reflect.DeepEqual(gs.FileIdx, ws.FileIdx) || gs.AddonName != ws.AddonName ||
				!reflect.DeepEqual(gs.ListedSeeders, ws.ListedSeeders) || !eqNum(gs.Size, ws.Size) || !reflect.DeepEqual(gs.Seeders, ws.Seeders) || !reflect.DeepEqual(gs.Trackers, ws.Trackers) {
				t.Errorf("tier %s source %d: got %+v, want %+v", want.Key, j, gs, ws)
			}
		}
	}
	for _, c := range v.ResolutionOf {
		want := 0
		if c.Resolution != nil {
			want = *c.Resolution
		}
		if got := ResolutionOf(c.Key); got != want {
			t.Errorf("ResolutionOf(%q) = %d, want %d", c.Key, got, want)
		}
	}
	for _, c := range v.Fallback {
		var tiers []*RankedTier
		for _, pair := range c.Tiers {
			var key string
			var best *int
			_ = json.Unmarshal(pair[0], &key)
			_ = json.Unmarshal(pair[1], &best)
			tiers = append(tiers, &RankedTier{Key: key, Best: best, Sources: []*RankedSource{{}}})
		}
		last := ""
		if c.LastKey != nil {
			last = *c.LastKey
		}
		var got *string
		if ft := FallbackTier(tiers, last); ft != nil {
			got = &ft.Key
		}
		if !reflect.DeepEqual(got, c.Result) {
			t.Errorf("FallbackTier(%q) = %v, want %v", last, strp(got), strp(c.Result))
		}
	}
}

func TestVectorsRelease(t *testing.T) {
	var v []struct {
		Name    string
		Release Release
		Quality Quality
		Rank    int
	}
	load(t, "release", &v)
	for _, c := range v {
		if got := ParseRelease(c.Name); !reflect.DeepEqual(got, c.Release) {
			gj, _ := json.Marshal(got)
			wj, _ := json.Marshal(c.Release)
			t.Errorf("ParseRelease(%q) = %s, want %s", c.Name, gj, wj)
		}
		q := ParseQuality(c.Name)
		if !reflect.DeepEqual(q, c.Quality) || ResolutionRank(q.Resolution) != c.Rank {
			t.Errorf("ParseQuality(%q) = %+v rank %d", c.Name, q, ResolutionRank(q.Resolution))
		}
	}
}

func TestVectorsWinnerAndHold(t *testing.T) {
	var v struct {
		Winner []struct {
			Name   string
			Rates  [][2]json.RawMessage
			Sizes  [][2]json.RawMessage
			Winner *string
		}
		Hold []struct {
			Rate, Needed float64
			Hold         bool
		}
	}
	load(t, "winner", &v)
	for _, c := range v.Winner {
		var sources []*RankedSource
		for _, pair := range c.Sizes {
			s := &RankedSource{}
			_ = json.Unmarshal(pair[0], &s.InfoHash)
			_ = json.Unmarshal(pair[1], &s.Size)
			sources = append(sources, s)
		}
		rates := map[string]*float64{}
		for _, pair := range c.Rates {
			var ih string
			var r *float64
			_ = json.Unmarshal(pair[0], &ih)
			_ = json.Unmarshal(pair[1], &r)
			rates[ih] = r
		}
		var got *string
		if w := ChooseWinner(sources, rates); w != nil {
			got = &w.InfoHash
		}
		if !reflect.DeepEqual(got, c.Winner) {
			t.Errorf("%s: got %v, want %v", c.Name, strp(got), strp(c.Winner))
		}
	}
	for _, c := range v.Hold {
		if got := ShouldHold(c.Rate, c.Needed); got != c.Hold {
			t.Errorf("ShouldHold(%v, %v) = %v", c.Rate, c.Needed, got)
		}
	}
}
