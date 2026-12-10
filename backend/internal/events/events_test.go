package events

import (
	"bufio"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPublishReachesAllSubscribers(t *testing.T) {
	h := NewHub()
	a, cancelA := h.Subscribe()
	b, cancelB := h.Subscribe()
	defer cancelA()
	defer cancelB()
	h.Publish(AlertRaised, "p1", "a1")
	for _, ch := range []<-chan Event{a, b} {
		ev := <-ch
		if ev.Kind != AlertRaised || ev.PatientID != "p1" || ev.AlertID != "a1" || ev.At.IsZero() {
			t.Fatalf("bad event %+v", ev)
		}
	}
}

func TestCancelStopsDelivery(t *testing.T) {
	h := NewHub()
	_, cancel := h.Subscribe()
	if h.Subscribers() != 1 {
		t.Fatal("want 1 subscriber")
	}
	cancel()
	cancel() // twice is fine
	if h.Subscribers() != 0 {
		t.Fatal("want 0 subscribers")
	}
	h.Publish(Reading, "p", "") // must not panic or block
}

func TestPublishNeverBlocksOnASlowSubscriber(t *testing.T) {
	h := NewHub()
	_, cancel := h.Subscribe() // nobody reads
	defer cancel()
	done := make(chan struct{})
	go func() {
		for i := 0; i < bufferSize*3; i++ {
			h.Publish(Reading, "p", "")
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Publish blocked")
	}
}

func TestServeStreamsEvents(t *testing.T) {
	h := NewHub()
	srv := httptest.NewServer(http.HandlerFunc(h.serve))
	defer srv.Close()

	res, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if ct := res.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content type %q", ct)
	}

	// Wait until the handler has subscribed, then publish.
	for i := 0; i < 100 && h.Subscribers() == 0; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	h.Publish(Reading, "patient-1", "")

	sc := bufio.NewScanner(res.Body)
	var got []string
	for sc.Scan() {
		got = append(got, sc.Text())
		if strings.HasPrefix(sc.Text(), "data:") {
			break
		}
	}
	joined := strings.Join(got, "|")
	if !strings.Contains(joined, "event: reading") || !strings.Contains(joined, `"patient_id":"patient-1"`) {
		t.Fatalf("stream: %s", joined)
	}
}
