package skins

import (
	"image/color"
	"testing"
)

func BenchmarkView(b *testing.B) {
	m := NewModel(Skin{Skin: testSkin(b, false), Cape: testCape()})
	for i := 0; i < b.N; i++ {
		m.View(300, 420, float64(i)/10, 0.2, color.RGBA{30, 30, 36, 255})
	}
}
