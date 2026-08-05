package ui

import (
	_ "embed"

	"fyne.io/fyne/v2"
)

//go:embed assets/fonts/NotoSansSC-Regular.ttf
var notoSansSCBytes []byte

//go:embed assets/fonts/SarasaMonoSC-Regular.ttf
var sarasaMonoSCBytes []byte

// notoSansSCRegular 返回嵌入的 Noto Sans SC 静态字体，
// 作为所有非等宽文本的字形来源，覆盖中文与拉丁字符。
// 选用 Noto Sans SC 是因为它属于无衬线字体，视觉密度对齐 Apple SF Pro；
// 必须使用静态版本（非 variable font），否则 Fyne 当前依赖的
// go-text/typesetting 解析器在加载 glyf 表时会触发越界 panic。
// 字体子集化逻辑见 scripts/subset_fonts.py。
func notoSansSCRegular() fyne.Resource {
	return fyne.NewStaticResource("NotoSansSC-Regular.ttf", notoSansSCBytes)
}

// notoSansSCMonospace 返回等宽字体，用于指纹等需要对齐的文本。
// 使用 Sarasa Mono SC（等距更纱黑体），保持中英文等宽对齐。
func notoSansSCMonospace() fyne.Resource {
	return fyne.NewStaticResource("SarasaMonoSC-Regular.ttf", sarasaMonoSCBytes)
}
