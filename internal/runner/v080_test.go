package runner_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/local/gemini-dev-gateway/internal/config"
	"github.com/local/gemini-dev-gateway/internal/runner"
)

func TestManagedTaskAutoDetachSurvivesRequestCancelAndCapturesSpillLog(t *testing.T) {
	ws := t.TempDir()
	stateDir := t.TempDir()
	yamlStr := fmt.Sprintf(`
version: 1
mode: TURBO
workspaces:
  - %s
env_passthrough: [PATH, HOME]
limits:
  max_inline_output_bytes: 512
  head_bytes: 128
  tail_bytes: 256
  default_timeout_sec: 10
  max_timeout_sec: 30
  max_bg_jobs: 2
  max_detached_tasks: 4
`, ws)
	p, err := config.Parse([]byte(yamlStr))
	if err != nil {
		t.Fatal(err)
	}
	store := config.NewStaticStore(p)
	run, err := runner.NewRunner(store, stateDir)
	if err != nil {
		t.Fatal(err)
	}
	defer run.Close()
	bg := runner.NewBGManager(store)
	bg.SetLogsDir(run.LogsDir())
	defer bg.ShutdownAll()

	var completed atomic.Bool
	var completedExit atomic.Int32
	var completedSpill atomic.Value

	reqCtx, cancelReq := context.WithCancel(context.Background())
	// Emit secrets + oversized output after 1.3s so soft-wait=1s detaches first.
	script := `echo "start Bearer sk-secret999 Password=dbpass123"
sleep 1.4
python3 -c "print('X' * 2000)"
echo "err-line Password=errpass" >&2`

	snap, info, detached, err := bg.RunManagedTask(reqCtx, runner.ManagedTaskOptions{
		Lane:       "A",
		RawScript:  script,
		CWD:        ws,
		TimeoutSec: 10,
		OnComplete: func(_ runner.BGJobInfo, res runner.ExecResult, wasDetached bool) {
			if wasDetached {
				completedExit.Store(int32(res.ExitCode))
				completedSpill.Store(res.SpillLog)
				completed.Store(true)
			}
		},
	}, 1)
	if err != nil {
		t.Fatalf("RunManagedTask: %v", err)
	}
	if !detached || info == nil || info.Kind != runner.BGJobKindTask {
		t.Fatalf("expected detached task job, got detached=%v info=%+v snap=%+v", detached, info, snap)
	}

	// Simulate HTTP handler returning & cancelling request context right after soft-wait return.
	cancelReq()

	// P0-2 redaction check: Args and DisplayCmd must contain zero plaintext secrets.
	joinedInfo := info.DisplayCmd + " " + strings.Join(info.Args, " ")
	if strings.Contains(joinedInfo, "sk-secret999") || strings.Contains(joinedInfo, "dbpass123") {
		t.Fatalf("BGJobInfo leaked raw secret: %q", joinedInfo)
	}
	for _, j := range bg.List() {
		all := j.DisplayCmd + " " + strings.Join(j.Args, " ")
		if strings.Contains(all, "sk-secret999") || strings.Contains(all, "dbpass123") {
			t.Fatalf("BGManager.List leaked raw secret: %q", all)
		}
	}

	// Wait for completion via BGManager.Wait.
	finalInfo, finalRes, _, _, err := bg.Wait(context.Background(), info.JobID, 5, 100)
	if err != nil {
		t.Fatalf("Wait: %v", err)
	}
	if finalInfo.Running || finalInfo.ExitCode != 0 {
		t.Fatalf("expected task finished with exit 0 after request ctx cancel, got %+v", finalInfo)
	}
	if finalRes == nil || !finalRes.Truncated || finalRes.SpillLog == "" {
		t.Fatalf("expected truncated final ExecResult with spill_log, got %+v", finalRes)
	}
	if strings.Contains(finalRes.Stdout, "sk-secret999") || strings.Contains(finalRes.Stderr, "errpass") {
		t.Fatalf("final ExecResult leaked secret: stdout=%q stderr=%q", finalRes.Stdout, finalRes.Stderr)
	}
	if !completed.Load() || completedExit.Load() != 0 {
		t.Fatalf("expected OnComplete callback fired before Wait returned")
	}

	// Verify spill_log exists with 0600 permissions and contains redacted secrets.
	st, err := os.Stat(finalRes.SpillLog)
	if err != nil {
		t.Fatalf("stat spill_log: %v", err)
	}
	if perm := st.Mode().Perm(); perm != 0o600 {
		t.Fatalf("expected spill_log perm 0600, got %o", perm)
	}
	spillBytes, _ := os.ReadFile(finalRes.SpillLog)
	if strings.Contains(string(spillBytes), "sk-secret999") || strings.Contains(string(spillBytes), "errpass") {
		t.Fatalf("spill_log leaked raw secret")
	}
}

func TestManagedTaskHardTimeoutAndKillSwitchStopsSyncAndDetached(t *testing.T) {
	ws := t.TempDir()
	store := newTestStore(t, ws)
	bg := runner.NewBGManager(store)
	defer bg.ShutdownAll()

	// 1. Detached task respects hard timeout_sec (2s) even after soft-wait detach (1s).
	var timedOutCB atomic.Bool
	_, info, detached, err := bg.RunManagedTask(context.Background(), runner.ManagedTaskOptions{
		Lane:       "A",
		Bin:        "sleep",
		Args:       []string{"15"},
		CWD:        ws,
		TimeoutSec: 2,
		OnComplete: func(_ runner.BGJobInfo, res runner.ExecResult, _ bool) {
			if res.TimedOut {
				timedOutCB.Store(true)
			}
		},
	}, 1)
	if err != nil || !detached || info == nil {
		t.Fatalf("expected detached sleep, got detached=%v err=%v", detached, err)
	}
	finalInfo, finalRes, _, _, err := bg.Wait(context.Background(), info.JobID, 5, 50)
	if err != nil {
		t.Fatalf("Wait timed-out task: %v", err)
	}
	if finalInfo.Running || !finalInfo.TimedOut || finalRes == nil || !finalRes.TimedOut || !timedOutCB.Load() {
		t.Fatalf("expected hard timeout enforced, got info=%+v res=%+v cb=%v", finalInfo, finalRes, timedOutCB.Load())
	}

	// 2. Kill Switch (StopAllActive) terminates BOTH an in-flight sync task (<syncWait) AND a running service.
	svcInfo, err := bg.Start("sleep", []string{"20"}, ws)
	if err != nil {
		t.Fatalf("Start service: %v", err)
	}

	syncDone := make(chan runner.ExecResult, 1)
	go func() {
		res, _, _, _ := bg.RunManagedTask(context.Background(), runner.ManagedTaskOptions{
			Lane:       "A",
			Bin:        "sleep",
			Args:       []string{"20"},
			CWD:        ws,
			TimeoutSec: 20,
		}, 10)
		syncDone <- res
	}()

	time.Sleep(250 * time.Millisecond)
	stopped := bg.StopAllActive()
	if stopped < 2 {
		t.Fatalf("expected StopAllActive to stop both service and in-flight sync task (>=2), got %d", stopped)
	}

	select {
	case res := <-syncDone:
		if res.ExitCode == 0 {
			t.Fatalf("expected killed sync task to return non-zero exit code, got %+v", res)
		}
	case <-time.After(4 * time.Second):
		t.Fatalf("sync task was not terminated by Kill Switch StopAllActive")
	}

	st, err := bg.Status(svcInfo.JobID)
	if err != nil || st.Running {
		t.Fatalf("expected service stopped by Kill Switch, got %+v err=%v", st, err)
	}
}

func TestDualPoolQuotaIsolationServiceVsTask(t *testing.T) {
	ws := t.TempDir()
	yamlStr := fmt.Sprintf(`
version: 1
mode: AUTO_DEV
workspaces:
  - %s
env_passthrough: [PATH, HOME]
limits:
  max_bg_jobs: 1
  max_detached_tasks: 2
`, ws)
	p, err := config.Parse([]byte(yamlStr))
	if err != nil {
		t.Fatal(err)
	}
	bg := runner.NewBGManager(config.NewStaticStore(p))
	defer bg.ShutdownAll()

	// Fill service pool (max 1).
	if _, err := bg.Start("sleep", []string{"15"}, ws); err != nil {
		t.Fatalf("Start service 1: %v", err)
	}
	if _, err := bg.Start("sleep", []string{"15"}, ws); err == nil {
		t.Fatalf("expected 2nd service rejected when max_bg_jobs=1")
	}

	// Task pool (max 2) must still succeed even while service pool is full.
	_, t1, det1, err := bg.RunManagedTask(context.Background(), runner.ManagedTaskOptions{
		Bin: "sleep", Args: []string{"10"}, CWD: ws, TimeoutSec: 10,
	}, 1)
	if err != nil || !det1 || t1 == nil {
		t.Fatalf("expected task 1 detached despite full service pool: det=%v err=%v", det1, err)
	}
	_, t2, det2, err := bg.RunManagedTask(context.Background(), runner.ManagedTaskOptions{
		Bin: "sleep", Args: []string{"10"}, CWD: ws, TimeoutSec: 10,
	}, 1)
	if err != nil || !det2 || t2 == nil {
		t.Fatalf("expected task 2 detached: det=%v err=%v", det2, err)
	}
	// 3rd concurrent task must fail closed.
	if _, _, _, err := bg.RunManagedTask(context.Background(), runner.ManagedTaskOptions{
		Bin: "sleep", Args: []string{"10"}, CWD: ws, TimeoutSec: 10,
	}, 1); err == nil {
		t.Fatalf("expected 3rd task rejected when max_detached_tasks=2")
	}
}

func TestReadFilesBatchBudgetSymlinkAndBenignENOENT(t *testing.T) {
	dir := t.TempDir()
	f1 := filepath.Join(dir, "a.txt")
	f2 := filepath.Join(dir, "b.txt")
	missing := filepath.Join(dir, "does-not-exist.txt")
	sym := filepath.Join(dir, "link.txt")

	if err := os.WriteFile(f1, []byte("line1\nPassword=topsecret\nline3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f2, []byte(strings.Repeat("A", 200*1024)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(f1, sym); err != nil {
		t.Fatal(err)
	}

	// 1. Benign ENOENT keeps valid items & redacts secrets; budget caps total bytes <= 256 KB.
	res, isSec, err := runner.ReadFilesBatch([]runner.BatchReadRequest{
		{Path: f1, StartLine: 1, EndLine: 3, LineNumbers: true},
		{Path: missing},
		{Path: f2},
		{Path: f2}, // pushes past 256 KB total budget
	})
	if err != nil || isSec {
		t.Fatalf("ReadFilesBatch unexpected error=%v isSec=%v", err, isSec)
	}
	if len(res.Items) != 4 {
		t.Fatalf("expected 4 items, got %d", len(res.Items))
	}
	if strings.Contains(res.Items[0].Content, "topsecret") || !strings.Contains(res.Items[0].Content, "[REDACTED_SECRET]") {
		t.Fatalf("expected secret redacted in item 0: %q", res.Items[0].Content)
	}
	if res.Items[1].Error == "" {
		t.Fatalf("expected per-item error on missing file")
	}
	if !res.Truncated || res.TotalBytes > 256*1024 {
		t.Fatalf("expected total bytes <= 256 KB with Truncated=true, got bytes=%d trunc=%v", res.TotalBytes, res.Truncated)
	}

	// 2. Symlink in any item triggers whole-batch security violation with zero content.
	badRes, isSec, err := runner.ReadFilesBatch([]runner.BatchReadRequest{
		{Path: f1},
		{Path: sym},
	})
	if !isSec || err == nil || len(badRes.Items) != 0 {
		t.Fatalf("expected symlink security violation with zero items, got isSec=%v err=%v res=%+v", isSec, err, badRes)
	}
}

func TestBatchPatchConcurrentLockReposNoDeadlockOrLostUpdate(t *testing.T) {
	ws := t.TempDir()
	repoA := filepath.Join(ws, "repoA")
	repoB := filepath.Join(ws, "repoB")
	if err := os.MkdirAll(filepath.Join(repoA, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repoB, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	fileA := filepath.Join(repoA, "a.txt")
	fileB := filepath.Join(repoB, "b.txt")
	if err := os.WriteFile(fileA, []byte("A=0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fileB, []byte("B=0\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	run, err := runner.NewRunner(newTestStore(t, ws), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer run.Close()

	// Two goroutines acquire locks in opposite path orders; LockRepos sorts keys so no deadlock occurs.
	var wg sync.WaitGroup
	for g := 0; g < 2; g++ {
		wg.Add(1)
		reverse := g == 1
		go func() {
			defer wg.Done()
			for iter := 0; iter < 15; iter++ {
				paths := []string{fileA, fileB}
				if reverse {
					paths = []string{fileB, fileA}
				}
				unlock := run.LockRepos(paths)
				curA, _ := os.ReadFile(fileA)
				curB, _ := os.ReadFile(fileB)
				var nA, nB int
				_, _ = fmt.Sscanf(string(curA), "A=%d", &nA)
				_, _ = fmt.Sscanf(string(curB), "B=%d", &nB)
				_, patchErr := runner.BatchPatchFilesAtomic([]runner.BatchPatchFileRequest{
					{Path: fileA, Edits: []runner.FSEditChunk{{OldText: fmt.Sprintf("A=%d", nA), NewText: fmt.Sprintf("A=%d", nA+1)}}},
					{Path: fileB, Edits: []runner.FSEditChunk{{OldText: fmt.Sprintf("B=%d", nB), NewText: fmt.Sprintf("B=%d", nB+1)}}},
				})
				unlock()
				if patchErr != nil {
					t.Errorf("BatchPatchFilesAtomic iter %d failed: %v", iter, patchErr)
					return
				}
			}
		}()
	}
	wg.Wait()

	finalA, _ := os.ReadFile(fileA)
	finalB, _ := os.ReadFile(fileB)
	if strings.TrimSpace(string(finalA)) != "A=30" || strings.TrimSpace(string(finalB)) != "B=30" {
		t.Fatalf("expected 30 lossless increments on both repos, got A=%q B=%q", finalA, finalB)
	}
}

func TestLogsWithResultCapsSingleLineOutputForTaskAndService(t *testing.T) {
	ws := t.TempDir()
	yamlStr := fmt.Sprintf(`
version: 1
mode: TURBO
workspaces:
  - %s
env_passthrough: [PATH, HOME]
limits:
  max_inline_output_bytes: 512
  head_bytes: 128
  tail_bytes: 256
  default_timeout_sec: 15
  max_timeout_sec: 30
  max_bg_jobs: 2
  max_detached_tasks: 4
`, ws)
	p, err := config.Parse([]byte(yamlStr))
	if err != nil {
		t.Fatal(err)
	}
	bg := runner.NewBGManager(config.NewStaticStore(p))
	defer bg.ShutdownAll()

	// Emit a 200 KB single line with ZERO newlines, then keep running.
	script := `python3 -c "import sys, time; sys.stdout.write('A' * 200000); sys.stdout.flush(); time.sleep(6)"`

	svcInfo, err := bg.StartService(runner.BGServiceOptions{
		RawScript:  script,
		CWD:        ws,
		TimeoutSec: 15,
	})
	if err != nil {
		t.Fatalf("StartService: %v", err)
	}

	_, taskInfo, detached, err := bg.RunManagedTask(context.Background(), runner.ManagedTaskOptions{
		Lane:       "A",
		RawScript:  script,
		CWD:        ws,
		TimeoutSec: 15,
	}, 1)
	if err != nil || !detached || taskInfo == nil {
		t.Fatalf("expected detached task, got detached=%v err=%v", detached, err)
	}

	// Give service time to flush its 200 KB single line (task already ran >= 1s).
	time.Sleep(400 * time.Millisecond)

	sInfo, sRes, sLogs, sOverflow, err := bg.LogsWithResult(svcInfo.JobID, 200)
	if err != nil {
		t.Fatalf("LogsWithResult service: %v", err)
	}
	if !sInfo.Running || sRes != nil || !sOverflow || len(sLogs) > 1024 {
		t.Fatalf("expected running service single-line logs capped <=1024 with overflow=true, got running=%v overflow=%v len=%d", sInfo.Running, sOverflow, len(sLogs))
	}

	tInfo, tRes, tLogs, tOverflow, err := bg.LogsWithResult(taskInfo.JobID, 200)
	if err != nil {
		t.Fatalf("LogsWithResult task: %v", err)
	}
	if !tInfo.Running || tRes != nil || !tOverflow || len(tLogs) > 1024 {
		t.Fatalf("expected running task single-line logs capped <=1024 with overflow=true, got running=%v overflow=%v len=%d", tInfo.Running, tOverflow, len(tLogs))
	}

	bg.StopAllActive()
}

func TestRunManagedTaskEarlyRequestCancelTerminatesImmediately(t *testing.T) {
	ws := t.TempDir()
	bg := runner.NewBGManager(newTestStore(t, ws))
	defer bg.ShutdownAll()

	reqCtx, cancel := context.WithCancel(context.Background())
	type outcome struct {
		res      runner.ExecResult
		info     *runner.BGJobInfo
		detached bool
		err      error
		elapsed  time.Duration
	}
	ch := make(chan outcome, 1)
	start := time.Now()
	go func() {
		res, info, det, err := bg.RunManagedTask(reqCtx, runner.ManagedTaskOptions{
			Lane:       "A",
			Bin:        "sleep",
			Args:       []string{"20"},
			CWD:        ws,
			TimeoutSec: 20,
		}, 10)
		ch <- outcome{res: res, info: info, detached: det, err: err, elapsed: time.Since(start)}
	}()

	time.Sleep(300 * time.Millisecond)
	cancel()

	select {
	case got := <-ch:
		if got.err != nil {
			t.Fatalf("unexpected error: %v", got.err)
		}
		if got.elapsed > 4*time.Second {
			t.Fatalf("expected early cancel to return promptly (<4s), took %v", got.elapsed)
		}
		if got.detached || got.info != nil || got.res.ExitCode == 0 {
			t.Fatalf("expected terminated non-detached result, got det=%v info=%+v res=%+v", got.detached, got.info, got.res)
		}
		if bg.ActiveCount() != 0 || len(bg.List()) != 0 {
			t.Fatalf("expected zero active/listed jobs after cancel, got active=%d list=%d", bg.ActiveCount(), len(bg.List()))
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("RunManagedTask did not return after reqCtx cancellation")
	}
}

func TestBatchPatchPhase1MismatchOversizeUpdatedAndPhase2aReadOnlyDir(t *testing.T) {
	// Case A: Phase 1 mismatch -> zero disk writes on earlier valid file.
	dirA := t.TempDir()
	f1 := filepath.Join(dirA, "one.txt")
	f2 := filepath.Join(dirA, "two.txt")
	if err := os.WriteFile(f1, []byte("keep-one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f2, []byte("keep-two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := runner.BatchPatchFilesAtomic([]runner.BatchPatchFileRequest{
		{Path: f1, Edits: []runner.FSEditChunk{{OldText: "keep-one", NewText: "changed-one"}}},
		{Path: f2, Edits: []runner.FSEditChunk{{OldText: "does-not-exist", NewText: "x"}}},
	}); err == nil {
		t.Fatalf("expected Phase 1 mismatch error")
	}
	if got, _ := os.ReadFile(f1); string(got) != "keep-one\n" {
		t.Fatalf("expected f1 untouched after Phase 1 mismatch, got %q", got)
	}

	// Case B: Original total file size > 10 MB -> rejected in Phase 1 with 0 disk writes.
	dirB := t.TempDir()
	bigOrig := "UNIQUE_HEAD\n" + strings.Repeat("Z", 4*1024*1024)
	var origReqs []runner.BatchPatchFileRequest
	for i := 0; i < 3; i++ {
		fp := filepath.Join(dirB, fmt.Sprintf("orig-%d.txt", i))
		if err := os.WriteFile(fp, []byte(bigOrig), 0o644); err != nil {
			t.Fatal(err)
		}
		origReqs = append(origReqs, runner.BatchPatchFileRequest{
			Path:  fp,
			Edits: []runner.FSEditChunk{{OldText: "UNIQUE_HEAD", NewText: "PATCHED_HEAD"}},
		})
	}
	if _, err := runner.BatchPatchFilesAtomic(origReqs); err == nil || !strings.Contains(err.Error(), "total file size") {
		t.Fatalf("expected >10MB original total size error, got %v", err)
	}

	// Case C (P1-2 Option A): Cumulative updated content > 10 MB -> rejected in Phase 1 with 0 disk writes.
	dirC := t.TempDir()
	bigNew := strings.Repeat("U", 4*1024*1024)
	var updReqs []runner.BatchPatchFileRequest
	var updPaths []string
	for i := 0; i < 3; i++ {
		fp := filepath.Join(dirC, fmt.Sprintf("small-%d.txt", i))
		if err := os.WriteFile(fp, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		updPaths = append(updPaths, fp)
		updReqs = append(updReqs, runner.BatchPatchFileRequest{
			Path:  fp,
			Edits: []runner.FSEditChunk{{OldText: "x", NewText: bigNew}},
		})
	}
	if _, err := runner.BatchPatchFilesAtomic(updReqs); err == nil || !strings.Contains(err.Error(), "total updated content") {
		t.Fatalf("expected >10MB cumulative updated content error, got %v", err)
	}
	for _, fp := range updPaths {
		if got, _ := os.ReadFile(fp); string(got) != "x\n" {
			t.Fatalf("expected %s untouched after updated size rejection", fp)
		}
	}

	// Case D: Phase 2a staging EACCES in read-only dir -> target file untouched and staged temps cleaned up.
	if os.Geteuid() != 0 {
		dirWritable := t.TempDir()
		dirRO := t.TempDir()
		wFile := filepath.Join(dirWritable, "w.txt")
		roFile := filepath.Join(dirRO, "ro.txt")
		if err := os.WriteFile(wFile, []byte("w-orig\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(roFile, []byte("ro-orig\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(dirRO, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dirRO, 0o755) })

		if _, err := runner.BatchPatchFilesAtomic([]runner.BatchPatchFileRequest{
			{Path: wFile, Edits: []runner.FSEditChunk{{OldText: "w-orig", NewText: "w-new"}}},
			{Path: roFile, Edits: []runner.FSEditChunk{{OldText: "ro-orig", NewText: "ro-new"}}},
		}); err == nil {
			t.Fatalf("expected Phase 2a staging error in read-only directory")
		}
		if got, _ := os.ReadFile(wFile); string(got) != "w-orig\n" {
			t.Fatalf("expected wFile untouched after Phase 2a failure, got %q", got)
		}
		entries, err := os.ReadDir(dirWritable)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".gdg-tmp-") {
				t.Fatalf("leaked temp file in dirWritable: %s", e.Name())
			}
		}
	}
}

func TestStartServiceRejectsNegativeTimeout(t *testing.T) {
	ws := t.TempDir()
	bg := runner.NewBGManager(newTestStore(t, ws))
	defer bg.ShutdownAll()

	if _, err := bg.StartService(runner.BGServiceOptions{
		Bin:        "echo",
		Args:       []string{"hi"},
		CWD:        ws,
		TimeoutSec: -1,
	}); err == nil {
		t.Fatalf("expected StartService to reject negative timeout_sec")
	}
}
