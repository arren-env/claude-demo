package cpu

import "testing"

// BenchmarkRun measures instructions per second on a tight loop.
// Target (plan §6): ≥ 1,000,000 instr/s.
func BenchmarkRun(b *testing.B) {
	c := boot(w(0x1C, 1, 0), w(0x2A, 1, 0), 0x7FFF, w(0x32, 0, 0), 0, w(0x30, 0, 0), 0)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c.Run(1000)
	}
	b.ReportMetric(float64(b.N)*1000/b.Elapsed().Seconds(), "instr/s")
}
