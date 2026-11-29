package connectiontime

import (
	"sync"
	"testing"
	"time"
)

func TestConnectionIntervalUnion(t *testing.T) {
	start := time.Unix(1700000000, 0)
	now := start
	tr := &tracker{entries: map[Key]*entry{}, now: func() time.Time { return now }}
	key := Key{Tag: "in", Port: 80, IP: "192.0.2.1"}
	a := tr.begin(key)
	a.identify("Alice")
	at := func(s int) { now = start.Add(time.Duration(s) * time.Second) }
	at(2)
	b := tr.begin(key)
	b.identify("bob")
	at(3)
	a.identify("Alice") // a multiplexed child
	at(4)
	c := tr.begin(key)
	c.identify("ALICE")
	at(5)
	a.end()
	at(6)
	totals := map[string]time.Duration{}
	first := map[string]int64{}
	last := map[string]int64{}
	collect := func(final bool) {
		for _, d := range tr.take(final) {
			totals[d.Email] += time.Duration(d.Nanos)
			if first[d.Email] == 0 {
				first[d.Email] = d.First
			}
			last[d.Email] = d.Last
		}
	}
	collect(false)
	at(7)
	b.end()
	at(8)
	c.end()
	c.end()
	c.identify("late")
	at(15)
	collect(false)
	at(20)
	c = tr.begin(key)
	c.identify("alice")
	at(23)
	c.end()
	collect(true)
	want := map[string]time.Duration{"": 11 * time.Second, "alice": 11 * time.Second, "bob": 5 * time.Second}
	for user, d := range want {
		if totals[user] != d {
			t.Errorf("%s duration %v want %v", user, totals[user], d)
		}
	}
	if first[""] != start.Unix() || last[""] != start.Unix()+20 || first["bob"] != start.Unix()+2 || last["bob"] != first["bob"] {
		t.Fatalf("wrong connection starts: first %v last %v", first, last)
	}
	if len(totals) != 3 || len(tr.entries) != 0 {
		t.Fatal("stale connection references")
	}
}

func TestUserConnectionTimesWhenIdentificationIsDelayed(t *testing.T) {
	start := time.Unix(1700000000, 0)
	now := start
	tr := &tracker{entries: map[Key]*entry{}, now: func() time.Time { return now }}
	k := Key{Tag: "in", Port: 80, IP: "2001:db8::1"}
	early := tr.begin(k)
	now = start.Add(2 * time.Second)
	later := tr.begin(k)
	later.identify("user")
	now = start.Add(4 * time.Second)
	early.identify("user")
	now = start.Add(6 * time.Second)
	later.end()
	early.end()
	for _, row := range tr.take(true) {
		if row.First != start.Unix() || row.Last != start.Add(2*time.Second).Unix() {
			t.Fatalf("unexpected start times: %+v", row)
		}
		want := 6 * time.Second
		if row.User {
			want = 4 * time.Second
		}
		if time.Duration(row.Nanos) != want {
			t.Fatalf("unexpected measured interval: %+v", row)
		}
	}
}

func TestConcurrentConnectionCheckpoints(t *testing.T) {
	tr := &tracker{entries: make(map[Key]*entry), now: time.Now}
	k := Key{Tag: "in", Port: 80, IP: "192.0.2.2"}
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c := tr.begin(k)
			c.identify("a")
			tr.take(false)
			c.end()
		}()
	}
	wg.Wait()
	tr.take(true)
	if len(tr.entries) != 0 {
		t.Fatal("closed entries retained")
	}
}
