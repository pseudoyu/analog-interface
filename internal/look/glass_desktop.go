//go:build !ios

package look

import "github.com/egoist/mygo/ui/shader"

// Glass is the CRT's face: the navy that glows brighter at its middle, the scanlines, and the dark at its rim.
var Glass = shader.MustCompile(`package main

var Navy vec4
var Wobble float

func Fragment(dst vec4, pos vec2) vec4 {
	size := rectSize()
	uv := pos / size
	d := length((uv - vec2(0.5, 0.45)) * vec2(1.0, 1.15))
	glow := 1.35 - 1.1*smoothstep(0.0, 0.75, d)
	c := Navy.rgb * glow
	if mod(pos.y, 3.0) < 1.0 {
		c = c * 0.78
	}
	if Wobble > 0.0 {
		c = c * (1.0 + 0.6*Wobble*sin(uv.y*38.0+uv.x*7.0))
		c = c + vec3(0.22, 0.02, 0.28)*Wobble*(0.5+0.5*sin(uv.x*11.0-uv.y*5.0))
	}
	shine := 0.07 * (1.0 - smoothstep(0.0, 0.45, length((uv-vec2(0.3, 0.18))*vec2(1.0, 1.6))))
	c = c + vec3(shine)
	return vec4(c, 1.0)
}
`)
