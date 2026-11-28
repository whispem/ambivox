//go:build e2e

package e2e

import (
	"bufio"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/whispem/ambivox/server/internal/testclient"
)

const (
	soakSaid       = "hello world and friend"
	soakTranslated = "bonjour monde et ami"
	soakReply      = "merci ami"
	soakReplied    = "thanks friend"
	soakExchanges  = 3
)

type soakSample struct {
	heap       uint64
	goroutines int
	engineRSS  uint64
}

// TestSoak holds calls for AMBIVOX_SOAK (a duration such as 1h), one after
// another, and fails if memory, goroutines or latency keep growing, or if
// anything is lost or left behind.
func TestSoak(t *testing.T) {
	duration, _ := time.ParseDuration(os.Getenv("AMBIVOX_SOAK"))
	if duration <= 0 {
		t.Skip("set AMBIVOX_SOAK to a duration, such as 1h (see `make soak`)")
	}
	h := startFor(t, duration+5*time.Minute)
	said, reply := h.speak(soakSaid, "en"), h.speak(soakReply, "fr")

	began := time.Now()
	var samples []soakSample
	var latencies []time.Duration
	calls := 0
	for time.Since(began) < duration {
		latencies = append(latencies, h.soakCall(said, reply)...)
		calls++
		h.eventually("the call to be gone", func() bool {
			return h.metric("ambivox_rooms") == 0 && h.metric("ambivox_peers") == 0 && h.metric("ambivox_engine_streams") == 0
		})
		samples = append(samples, h.soakSample())
	}

	for _, counter := range []string{"ambivox_engine_errors", "ambivox_engine_backlog_dropped_ms", "ambivox_engine_frames_dropped", "ambivox_media_frames_dropped"} {
		if n := h.metric(counter); n != 0 {
			t.Errorf("%s = %g", counter, n)
		}
	}

	warm, last := samples[min(max(len(samples)/4, 5), len(samples)-1)], samples[len(samples)-1]
	tenth := max(len(latencies)/10, 1)
	early, late := p95(latencies[:tenth]), p95(latencies[len(latencies)-tenth:])
	t.Logf("%d calls, %d utterances in %s", calls, len(latencies), time.Since(began).Round(time.Second))
	t.Logf("time to the translated voice, p95: %s in the first tenth, %s in the last", early.Round(time.Millisecond), late.Round(time.Millisecond))
	t.Logf("server heap: %d KiB after warm-up, %d KiB at the end", warm.heap>>10, last.heap>>10)
	t.Logf("goroutines: %d after warm-up, %d at the end", warm.goroutines, last.goroutines)
	t.Logf("engine RSS: %d KiB after warm-up, %d KiB at the end", warm.engineRSS>>10, last.engineRSS>>10)

	if last.heap > warm.heap+16<<20 {
		t.Errorf("server heap grew from %d to %d KiB", warm.heap>>10, last.heap>>10)
	}
	if last.goroutines > warm.goroutines+10 {
		t.Errorf("goroutines grew from %d to %d", warm.goroutines, last.goroutines)
	}
	if warm.engineRSS > 0 && last.engineRSS > warm.engineRSS+32<<20 {
		t.Errorf("engine RSS grew from %d to %d KiB", warm.engineRSS>>10, last.engineRSS>>10)
	}
	if late > 2*early+100*time.Millisecond {
		t.Errorf("latency p95 went from %s to %s", early, late)
	}
}

func (h *harness) soakCall(said, reply [][]byte) []time.Duration {
	h.t.Helper()
	call := h.room()
	url := "ws" + strings.TrimPrefix(h.server.URL, "http") + "/ws"
	var clients []*testclient.Client
	for _, who := range []struct{ lang, voice, name string }{{"en", "female", "Alice"}, {"fr", "male", "Bob"}} {
		client, _, err := testclient.JoinWith(h.ctx, url, testclient.Event{"room": call.Room, "token": call.Token, "lang": who.lang, "voice": who.voice, "name": who.name})
		if err != nil {
			h.t.Fatal(err)
		}
		defer client.Close()
		if err := client.Connect(h.ctx); err != nil {
			h.t.Fatal(err)
		}
		clients = append(clients, client)
	}
	alice, bob := clients[0], clients[1]

	var latencies []time.Duration
	for range soakExchanges {
		latencies = append(latencies, h.timedSay(alice, bob, said))
		h.bothCaptioned(clients, soakTranslated)
		latencies = append(latencies, h.timedSay(bob, alice, reply))
		h.bothCaptioned(clients, soakReplied)
	}
	return latencies
}

func (h *harness) bothCaptioned(clients []*testclient.Client, want string) {
	h.t.Helper()
	for _, client := range clients {
		if got := h.caption(client, "translation"); got != want {
			h.t.Fatalf("translation caption = %q, want %q", got, want)
		}
	}
}

// timedSay plays packets and returns how long the first translated packet took
// to arrive after the first one was sent.
func (h *harness) timedSay(from, to *testclient.Client, packets [][]byte) time.Duration {
	h.t.Helper()
	before := len(to.Packets())
	began := time.Now()
	var latency time.Duration
	heard := func() bool {
		if latency == 0 && len(to.Packets()) > before {
			latency = time.Since(began)
		}
		return latency != 0
	}
	ticker := time.NewTicker(frame)
	defer ticker.Stop()
	for _, packet := range packets {
		if err := from.WriteAudio(packet, frame); err != nil {
			h.t.Fatal(err)
		}
		<-ticker.C
		heard()
	}
	h.eventually("translated speech", heard)
	last, quietSince := len(to.Packets()), time.Now()
	for time.Since(quietSince) < 600*time.Millisecond {
		time.Sleep(50 * time.Millisecond)
		if n := len(to.Packets()); n != last {
			last, quietSince = n, time.Now()
		}
	}
	return latency
}

func (h *harness) metric(name string) float64 {
	h.t.Helper()
	resp, err := http.Get(h.server.URL + "/metrics")
	if err != nil {
		h.t.Fatal(err)
	}
	defer resp.Body.Close()
	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		if value, ok := strings.CutPrefix(scanner.Text(), name+" "); ok {
			n, _ := strconv.ParseFloat(value, 64)
			return n
		}
	}
	return -1
}

func (h *harness) soakSample() soakSample {
	runtime.GC()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	return soakSample{heap: stats.HeapInuse, goroutines: runtime.NumGoroutine(), engineRSS: residentBytes(h.engine.Process.Pid)}
}

func residentBytes(pid int) uint64 {
	out, err := exec.Command("ps", "-o", "rss=", "-p", fmt.Sprint(pid)).Output()
	if err != nil {
		return 0
	}
	kib, _ := strconv.ParseUint(strings.TrimSpace(string(out)), 10, 64)
	return kib << 10
}

func p95(values []time.Duration) time.Duration {
	sorted := slices.Sorted(slices.Values(values))
	return sorted[len(sorted)*95/100]
}
