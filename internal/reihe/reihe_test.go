package reihe

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestFunkspruchKommtZuerstDran(t *testing.T) {
	r := Neu()
	nova, red, story := &Teilnehmer{1}, &Teilnehmer{2}, &Teilnehmer{3}
	ablauf := make(chan string, 20)
	laeuft, fertig := make(chan struct{}, 2), make(chan error, 2)
	// RED rechnet, der Storyteller wartet.
	versuche := 0
	go func() {
		fertig <- r.Mit(context.Background(), red, func(ctx context.Context) error {
			if versuche++; versuche > 1 {
				ablauf <- "red"
				return nil
			}
			laeuft <- struct{}{}
			<-ctx.Done()
			return ctx.Err()
		})
	}()
	<-laeuft
	go func() {
		fertig <- r.Mit(context.Background(), story, func(context.Context) error { ablauf <- "story"; return nil })
	}()
	for {
		r.mu.Lock()
		n := len(r.wartend)
		r.mu.Unlock()
		if n == 1 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	frei := r.SpielerSpricht(nova, time.Minute)
	for range 3 { // drei Anfragen, dazwischen schlaegt Nova etwas nach
		if err := r.Mit(context.Background(), nova, func(context.Context) error { ablauf <- "nova"; return nil }); err != nil {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	frei()
	for range 2 {
		if err := <-fertig; err != nil {
			t.Fatal(err)
		}
	}
	for i := range 5 {
		if wer := <-ablauf; (wer == "nova") != (i < 3) {
			t.Errorf("an Stelle %d kam %s", i, wer)
		}
	}
}

func TestReiheHaeltNichtEwigAuf(t *testing.T) {
	r := Neu()
	defer r.SpielerSpricht(&Teilnehmer{1}, 30*time.Millisecond)()
	ctx, ende := context.WithTimeout(context.Background(), 5*time.Second)
	defer ende()
	if err := r.Mit(ctx, &Teilnehmer{2}, func(context.Context) error { return nil }); err != nil {
		t.Fatal(err)
	}
}

func TestReiheEndetMitDerCrew(t *testing.T) {
	r := Neu()
	frei := r.SpielerSpricht(&Teilnehmer{1}, time.Minute)
	ctx, ende := context.WithCancel(context.Background())
	ende()
	if err := r.Mit(ctx, &Teilnehmer{2}, func(context.Context) error { return nil }); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	frei()
	if len(r.wartend) != 0 || r.laeuft != nil {
		t.Error("Platz nicht freigegeben")
	}
}
