package text

import (
	"os"
	"runtime"
	"testing"
)

// BenchmarkFaceRetained reports the heap a ready face keeps alive (its file
// bytes and parsed fonts) next to its file size, for a static and a
// variable font.
func BenchmarkFaceRetained(b *testing.B) {
	for _, file := range []string{"NotoSans-Regular.ttf", "AdwaitaSans-Regular.ttf"} {
		b.Run(file, func(b *testing.B) {
			path := fixtureDir + "/" + file
			info, err := os.Stat(path)
			if err != nil {
				b.Fatal(err)
			}
			var retained int64
			for b.Loop() {
				f := &Face{catalog: &Catalog{source: SystemSource{}}, path: path}
				var before, after runtime.MemStats
				runtime.GC()
				runtime.ReadMemStats(&before)
				if !f.ready() {
					b.Fatal("face not ready")
				}
				runtime.GC()
				runtime.ReadMemStats(&after)
				retained = int64(after.HeapAlloc) - int64(before.HeapAlloc)
				runtime.KeepAlive(f)
			}
			b.ReportMetric(float64(retained), "retained-B")
			b.ReportMetric(float64(info.Size()), "file-B")
		})
	}
}
