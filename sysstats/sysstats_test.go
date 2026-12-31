package sysstats

import (
	"context"
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestWithDeterministicReturnsSnapshotWithoutStarting(t *testing.T) {
	want := Snapshot{
		HasCPU:         true,
		AppCPUPct:      3.4,
		SysCPUPct:      28.1,
		CPUCores:       12,
		HasRAM:         true,
		AppRAMPct:      1.2,
		SysRAMPct:      52.0,
		RAMTotalBytes:  36 << 30,
		AppRAMBytes:    450 << 20,
		SysRAMBytes:    19 << 30,
		HasDisk:        true,
		DiskUsedPct:    44.0,
		DiskUsedBytes:  407 << 30,
		DiskTotalBytes: 926 << 30,
		DiskFreeBytes:  519 << 30,
		DiskPath:       "/Users/test",
	}

	s := WithDeterministic(want)
	var called atomic.Int32
	s.SetOnUpdate(func() { called.Add(1) })
	s.Start()
	defer s.Stop()

	got := s.Snapshot()
	if got != want {
		t.Fatalf("Snapshot() = %+v, want %+v", got, want)
	}
	if got2 := s.SampleOnce(context.Background()); got2 != want {
		t.Fatalf("SampleOnce() on deterministic sampler = %+v, want %+v", got2, want)
	}
	if called.Load() != 0 {
		t.Fatalf("deterministic sampler should not invoke onUpdate, got %d", called.Load())
	}
}

func TestSamplerSkipsBackgroundWhenNoExecSet(t *testing.T) {
	for _, envKey := range []string{"MABUCHII_NO_EXEC", "MAB_NO_EXEC"} {
		t.Run(envKey, func(t *testing.T) {
			t.Setenv("MABUCHII_NO_EXEC", "")
			t.Setenv("MAB_NO_EXEC", "")
			t.Setenv(envKey, "1")
			s := New(20 * time.Millisecond)
			var updates atomic.Int32
			s.SetOnUpdate(func() { updates.Add(1) })
			s.Start()
			time.Sleep(60 * time.Millisecond)
			s.Stop()
			s.Stop() // idempotent

			if updates.Load() != 0 {
				t.Fatalf("expected 0 background updates when %s=1, got %d", envKey, updates.Load())
			}
		})
	}
}

func TestSamplerStartStopConcurrentReads(t *testing.T) {
	t.Setenv("MABUCHII_NO_EXEC", "")
	t.Setenv("MAB_NO_EXEC", "")
	s := New(50 * time.Millisecond)
	updated := make(chan struct{}, 4)
	s.SetOnUpdate(func() {
		select {
		case updated <- struct{}{}:
		default:
		}
	})
	s.Start()
	s.Start() // idempotent

	var wg sync.WaitGroup
	stopReaders := make(chan struct{})
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stopReaders:
					return
				default:
					_ = s.Snapshot()
					time.Sleep(time.Millisecond)
				}
			}
		}()
	}

	select {
	case <-updated:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for background sampler update")
	}

	snap := s.Snapshot()
	close(stopReaders)
	wg.Wait()
	s.Stop()
	s.Stop()

	if runtime.GOOS == "darwin" || runtime.GOOS == "linux" {
		if !snap.HasRAM || snap.RAMTotalBytes == 0 {
			t.Fatalf("expected live RAM reading on %s, got %+v", runtime.GOOS, snap)
		}
		if !snap.HasDisk || snap.DiskTotalBytes == 0 {
			t.Fatalf("expected live Disk reading on %s, got %+v", runtime.GOOS, snap)
		}
		if !snap.HasCPU || snap.CPUCores <= 0 {
			t.Fatalf("expected live CPU reading on %s, got %+v", runtime.GOOS, snap)
		}
		if snap.AppCPUPct < 0 || snap.AppCPUPct > snap.SysCPUPct+0.001 {
			t.Fatalf("expected 0 <= AppCPUPct <= SysCPUPct, got app=%v sys=%v", snap.AppCPUPct, snap.SysCPUPct)
		}
		if snap.AppRAMPct < 0 || snap.AppRAMPct > snap.SysRAMPct+0.001 {
			t.Fatalf("expected 0 <= AppRAMPct <= SysRAMPct, got app=%v sys=%v", snap.AppRAMPct, snap.SysRAMPct)
		}
	}
}

func TestCPUTicksBusyPercentSince(t *testing.T) {
	prior := CPUTicks{Busy: 100, Total: 400}
	cur := CPUTicks{Busy: 175, Total: 500}
	got := cur.BusyPercentSince(prior)
	if math.Abs(got-75.0) > 1e-6 {
		t.Fatalf("BusyPercentSince = %v, want 75", got)
	}
	if z := prior.BusyPercentSince(cur); z != 0 {
		t.Fatalf("backwards counter = %v, want 0", z)
	}
	if z := prior.BusyPercentSince(prior); z != 0 {
		t.Fatalf("zero delta = %v, want 0", z)
	}
}

func TestParsePSProcessesSumsMabuchiiAndDescendants(t *testing.T) {
	raw := `
  100     1   12.0   20480 /Users/dev/bin/mabuchii
  200   100   24.0  102400 /bin/zsh
  201   200   36.0  204800 /usr/local/bin/claude
  300     1    6.0   10240 /Users/dev/bin/mabuchii
  301   300   18.0   51200 /usr/bin/codex
  999     1  144.0  409600 /Applications/Google Chrome.app/Contents/MacOS/Google Chrome
  bad  line   here
`
	// 12 cores:
	// Mabuchii tree = 100 + 200 + 201 + 300 + 301 => CPU = 12+24+36+6+18 = 96 => 96/12 = 8%
	// Mabuchii RSS = (20480 + 102400 + 204800 + 10240 + 51200) * 1024 = 389120 * 1024
	// Whole system = (96 + 144) / 12 = 240 / 12 = 20%
	got, ok := ParsePSProcesses(raw, 100, 12)
	if !ok {
		t.Fatal("expected ParsePSProcesses ok=true")
	}
	if !got.HasApp || !got.HasSys {
		t.Fatalf("expected HasApp & HasSys true, got %+v", got)
	}
	if math.Abs(got.AppCPUPct-8.0) > 1e-6 {
		t.Fatalf("AppCPUPct = %v, want 8.0", got.AppCPUPct)
	}
	if math.Abs(got.SysCPUPct-20.0) > 1e-6 {
		t.Fatalf("SysCPUPct = %v, want 20.0", got.SysCPUPct)
	}
	wantRAM := uint64(20480+102400+204800+10240+51200) * 1024
	if got.AppRAMBytes != wantRAM {
		t.Fatalf("AppRAMBytes = %d, want %d", got.AppRAMBytes, wantRAM)
	}
}

func TestParsePSProcessesMatchesDefaultAndCustomRootNames(t *testing.T) {
	for _, bin := range []string{"mabuchii", "mab", "mabu"} {
		t.Run(bin, func(t *testing.T) {
			raw := "  300 1 12.0 10240 /Users/dev/bin/" + bin + "\n  301 300 18.0 51200 /usr/bin/codex\n  999 1 30.0 40960 /bin/other\n"
			// selfPID=100 is not in the sample; daemon/other window must still be matched by name.
			got, ok := ParsePSProcesses(raw, 100, 1)
			if !ok || !got.HasApp {
				t.Fatalf("%s: expected HasApp=true, got %+v (ok=%v)", bin, got, ok)
			}
			if math.Abs(got.AppCPUPct-30.0) > 1e-6 {
				t.Fatalf("%s: AppCPUPct = %v, want 30.0", bin, got.AppCPUPct)
			}
			wantRAM := uint64(10240+51200) * 1024
			if got.AppRAMBytes != wantRAM {
				t.Fatalf("%s: AppRAMBytes = %d, want %d", bin, got.AppRAMBytes, wantRAM)
			}
		})
	}

	raw := "  400 1 15.0 2048 /usr/local/bin/customapp\n  401 400 5.0 1024 /bin/sh\n  500 1 10.0 4096 /Users/dev/bin/mabu\n"
	got, ok := ParsePSProcessesForRoots(raw, 100, 1, []string{"customapp"})
	if !ok || !got.HasApp {
		t.Fatalf("custom root: expected HasApp=true, got %+v (ok=%v)", got, ok)
	}
	if math.Abs(got.AppCPUPct-20.0) > 1e-6 {
		t.Fatalf("custom root: AppCPUPct = %v, want 20.0", got.AppCPUPct)
	}
	if got.AppRAMBytes != uint64(2048+1024)*1024 {
		t.Fatalf("custom root: AppRAMBytes = %d, want %d", got.AppRAMBytes, uint64(2048+1024)*1024)
	}
}

func TestFormatBytesCompact(t *testing.T) {
	cases := []struct {
		bytes uint64
		want  string
	}{
		{512, "512B"},
		{1024, "1K"},
		{512 << 20, "512M"},
		{36 << 30, "36G"},
		{926 << 30, "926G"},
		{1 << 40, "1T"},
		{uint64(1.5 * float64(1<<40)), "1.5T"},
		{2 << 40, "2T"},
	}
	for _, tc := range cases {
		if got := FormatBytesCompact(tc.bytes); got != tc.want {
			t.Errorf("FormatBytesCompact(%d) = %q, want %q", tc.bytes, got, tc.want)
		}
	}
}
