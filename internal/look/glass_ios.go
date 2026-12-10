//go:build ios

package look

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// Glass is a solid CRT face on iOS. MyGo beta.4 selects its GLSL shader path for
// iOS even though the renderer is Metal, so custom shaders render no output there.
type solidGlass struct{}

var Glass solidGlass

func (solidGlass) Draw(p *ui.Painter, r ui.Rect, _ shader.Options) {
	p.Fill(r, s.Hex("#07151f"), 12)
}
