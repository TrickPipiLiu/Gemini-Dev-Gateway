package runner_test

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/local/gemini-dev-gateway/internal/runner"
)

func TestRingBufferCircularWrapAndTailLines(t *testing.T) {
	rb := runner.NewRingBuffer(10)

	// Partial write (no overflow)
	_, _ = rb.Write([]byte("a\nb\nc"))
	got, overflow := rb.TailLines(0)
	if got != "a\nb\nc" || overflow {
		t.Fatalf("partial write mismatch: got=%q overflow=%v", got, overflow)
	}

	// Exact fill to capacity 10 (still no overflow)
	_, _ = rb.Write([]byte("\nd\ne\n"))
	got, overflow = rb.TailLines(0)
	if got != "a\nb\nc\nd\ne\n" || overflow {
		t.Fatalf("exact fill mismatch: got=%q overflow=%v", got, overflow)
	}

	// Wrap-around write drops oldest 3 bytes ("a\nb")
	_, _ = rb.Write([]byte("f\ng"))
	got, overflow = rb.TailLines(0)
	if got != "\nc\nd\ne\nf\ng" || !overflow {
		t.Fatalf("wrap-around mismatch: got=%q overflow=%v", got, overflow)
	}

	// TailLines(2) should return last 2 lines in chronological order
	tail, overflow := rb.TailLines(2)
	if tail != "f\ng" || !overflow {
		t.Fatalf("TailLines(2) mismatch: got=%q overflow=%v", tail, overflow)
	}

	// Single oversized write keeps only the final 10 bytes
	_, _ = rb.Write([]byte("0123456789ABCDEFGHIJ"))
	got, overflow = rb.TailLines(0)
	if got != "ABCDEFGHIJ" || !overflow {
		t.Fatalf("oversized write mismatch: got=%q overflow=%v", got, overflow)
	}
}

func BenchmarkRingBufferWriteSteadyState(b *testing.B) {
	rb := runner.NewRingBuffer(1 << 20) // 1 MB
	chunk := make([]byte, 256)
	for i := range chunk {
		chunk[i] = 'x'
	}
	// Pre-fill so benchmark measures full-buffer steady-state wrap writes.
	for i := 0; i < (1<<20)/len(chunk)+2; i++ {
		_, _ = rb.Write(chunk)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = rb.Write(chunk)
	}
}

func TestBGManagerConcurrentStartLimit(t *testing.T) {
	ws := t.TempDir()
	store := newTestStore(t, ws) // MaxBGJobs = 2
	bg := runner.NewBGManager(store)
	defer bg.ShutdownAll()

	const workers = 10
	var succeeded atomic.Int32
	var failed atomic.Int32
	var wg sync.WaitGroup
	startGate := make(chan struct{})

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-startGate
			if _, err := bg.Start("sleep", []string{"15"}, ws); err != nil {
				failed.Add(1)
			} else {
				succeeded.Add(1)
			}
		}()
	}
	close(startGate)
	wg.Wait()

	if succeeded.Load() != 2 || failed.Load() != workers-2 {
		t.Fatalf("expected strictly 2 started and %d rejected under concurrent Start, got started=%d rejected=%d",
			workers-2, succeeded.Load(), failed.Load())
	}
	if active := bg.ActiveCount(); active != 2 {
		t.Fatalf("expected ActiveCount=2, got %d", active)
	}
}

func TestRunnerCloseIdempotent(t *testing.T) {
	ws := t.TempDir()
	stateDir := t.TempDir()
	r, err := runner.NewRunner(newTestStore(t, ws), stateDir)
	if err != nil {
		t.Fatal(err)
	}
	r.Close()
	r.Close()
}
