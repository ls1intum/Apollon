package diagram

import (
	"os"
	"testing"
	"time"
)

// Run outside -race. Compare medians, not individual timings on shared CI
// runners. The memory limits are deliberately tighter than the time limits.
// Review these budgets with benchmark evidence if a fixture or algorithm changes.
func TestPerformanceBudgets(t *testing.T) {
	if os.Getenv("APOLLON_CHECK_PERFORMANCE") != "1" {
		t.Skip("set APOLLON_CHECK_PERFORMANCE=1 to run the performance gate")
	}
	for _, tc := range []struct {
		model, format            string
		millis, kib, allocations int64
	}{
		// Include the four font files, but never shape their base64 as label text.
		{"single-class", "embedded-strict", 40, 14000, 2500},
		{"50", "svg", 8, 760, 5900},
		{"50", "pdf", 15, 1150, 12500},
		{"activity-50", "svg", 8, 620, 4500},
		{"activity-50", "pdf", 15, 840, 7100},
		{"usecase-50", "svg", 5, 310, 3000},
		{"usecase-50", "pdf", 12, 1150, 10100},
		{"perf-routing-30-nodes", "svg", 120, 10500, 100000},
	} {
		t.Run(tc.model+"/"+tc.format, func(t *testing.T) {
			raw := fixture(t, tc.model)
			render := Render
			switch tc.format {
			case "embedded-strict":
				render = (Options{EmbedInter: true, StrictGlyphs: true}).Render
			case "pdf":
				render = RenderPDF
			}
			sample := func() testing.BenchmarkResult {
				return testing.Benchmark(func(b *testing.B) {
					for b.Loop() {
						if _, err := render(raw); err != nil {
							b.Fatal(err)
						}
					}
				})
			}
			a, b, c := sample(), sample(), sample()
			latency := median(a.NsPerOp(), b.NsPerOp(), c.NsPerOp())
			memory := median(a.AllocedBytesPerOp(), b.AllocedBytesPerOp(), c.AllocedBytesPerOp())
			allocations := median(a.AllocsPerOp(), b.AllocsPerOp(), c.AllocsPerOp())
			t.Logf("%s/op, %d bytes/op, %d allocs/op", time.Duration(latency), memory, allocations)
			if latency > tc.millis*int64(time.Millisecond) || memory > tc.kib*1024 || allocations > tc.allocations {
				t.Errorf("budget exceeded (limits %d ms, %d KiB and %d allocs per conversion)", tc.millis, tc.kib, tc.allocations)
			}
		})
	}
}

func median(a, b, c int64) int64 { return max(min(a, b), min(max(a, b), c)) }
