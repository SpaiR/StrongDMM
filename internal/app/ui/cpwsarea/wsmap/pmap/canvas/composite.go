package canvas

import (
	"sdmm/internal/platform"

	"github.com/go-gl/gl/v3.3-core/gl"
	"github.com/rs/zerolog/log"
)

// The compositor combines the canvas layers into the picture the UI shows. The overlay layer
// holds premultiplied colors, so the overlay is stacked above the map with a single "over"
// operation
//	picture = overlay.rgb + map.rgb * (1 - overlay.a)

var (
	compositeInitialized bool

	compositeProgram uint32
	compositeVao     uint32
	compositeVbo     uint32

	compositeUniformMap     int32
	compositeUniformOverlay int32
)

func compositeTryInit() {
	if compositeInitialized {
		return
	}
	compositeInitialized = true

	var err error
	if compositeProgram, err = platform.NewShaderProgram(compositeVertexShader(), compositeFragmentShader()); err != nil {
		log.Fatal().Msgf("unable to create the compositor shader: %v", err)
	}

	compositeUniformMap = gl.GetUniformLocation(compositeProgram, gl.Str("Map\x00"))
	compositeUniformOverlay = gl.GetUniformLocation(compositeProgram, gl.Str("Overlay\x00"))

	// A single quad which covers the whole viewport.
	quad := []float32{
		-1, -1,
		1, -1,
		-1, 1,
		1, 1,
	}

	gl.GenVertexArrays(1, &compositeVao)
	gl.GenBuffers(1, &compositeVbo)

	gl.BindVertexArray(compositeVao)
	gl.BindBuffer(gl.ARRAY_BUFFER, compositeVbo)
	gl.BufferData(gl.ARRAY_BUFFER, len(quad)*platform.FloatSize, gl.Ptr(quad), gl.STATIC_DRAW)
	gl.EnableVertexAttribArray(0)
	gl.VertexAttribPointerWithOffset(0, 2, gl.FLOAT, false, 2*platform.FloatSize, 0)
	gl.BindBuffer(gl.ARRAY_BUFFER, 0)
	gl.BindVertexArray(0)
}

// compositeDraw draws the overlay layer above the map layer into the currently bound target.
func compositeDraw(mapTexture, overlayTexture uint32) {
	compositeTryInit()

	gl.Disable(gl.BLEND)
	gl.UseProgram(compositeProgram)

	gl.ActiveTexture(gl.TEXTURE0)
	gl.BindTexture(gl.TEXTURE_2D, mapTexture)
	gl.Uniform1i(compositeUniformMap, 0)

	gl.ActiveTexture(gl.TEXTURE1)
	gl.BindTexture(gl.TEXTURE_2D, overlayTexture)
	gl.Uniform1i(compositeUniformOverlay, 1)

	gl.BindVertexArray(compositeVao)
	gl.DrawArrays(gl.TRIANGLE_STRIP, 0, 4)
	gl.BindVertexArray(0)

	gl.BindTexture(gl.TEXTURE_2D, 0)
	gl.ActiveTexture(gl.TEXTURE0)
	gl.BindTexture(gl.TEXTURE_2D, 0)
	gl.UseProgram(0)
}

func compositeVertexShader() string {
	return `
#version 330 core

layout (location = 0) in vec2 in_pos;

out vec2 frag_uv;

void main() {
	frag_uv = (in_pos + 1.0) / 2.0;
	gl_Position = vec4(in_pos, 0, 1);
}
` + "\x00"
}

func compositeFragmentShader() string {
	return `
#version 330 core

uniform sampler2D Map;
uniform sampler2D Overlay;

in vec2 frag_uv;

out vec4 outputColor;

void main() {
	vec4 overlay = texture(Overlay, frag_uv);
	vec3 map = texture(Map, frag_uv).rgb;
	outputColor = vec4(overlay.rgb + map * (1.0 - overlay.a), 1.0);
}
` + "\x00"
}
