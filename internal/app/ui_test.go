package app

import (
	"image"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

func TestAppThemeShapesInterfaceText(t *testing.T) {
	theme := newAppTheme()
	for _, value := range []string{"bw-lite", "轻量级 Bitwarden SSH Agent"} {
		gtx := layout.Context{
			Ops:         new(op.Ops),
			Constraints: layout.Constraints{Max: image.Pt(400, 100)},
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		}
		dims := material.Body1(theme, value).Layout(gtx)
		if dims.Size.X <= 0 || dims.Size.Y <= 0 {
			t.Fatalf("界面文本 %q 未生成可见字形，尺寸为 %v", value, dims.Size)
		}
	}
}
