// Copyright 2026 Han Li and contributors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//   http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package kit

import (
	"math"

	s "github.com/egoist/mygo/style"
)

// The colours of a theme that changes flow from the colours of the one before (Env.SetTheme): each is mixed with the colour that it becomes
// in OKLab, the space whose steps are what the eye sees as steps of lightness, chroma and hue, and not in the bytes of sRGB, which
// would take a light surface to a dark one through a muddy middle that is darker than either end looks. The alpha of a colour is mixed as
// it is. A colour that is the same in both is the colour, to the byte, at every step; the ends of the flow are the two themes' own colours,
// not what the mix rounds to.

// srgbLinear is the light of each byte of an sRGB channel, from 0 to 1, as the table that the mix reads, so that it takes no power of a
// float to decode a colour.
var srgbLinear = func() (table [256]float64) {
	for i := range table {
		c := float64(i) / 255
		if c <= 0.04045 {
			table[i] = c / 12.92
		} else {
			table[i] = math.Pow((c+0.055)/1.055, 2.4)
		}
	}
	return table
}()

// lab is a colour in OKLab: its lightness and the two axes of its chroma.
type lab struct{ l, a, b float64 }

// labOf is the OKLab of an sRGB colour (Björn Ottosson's matrices, which the CSS colour module has).
func labOf(c s.Color) lab {
	r, g, b := srgbLinear[c.R], srgbLinear[c.G], srgbLinear[c.B]
	l := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*b)
	m := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*b)
	n := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*b)
	return lab{
		l: 0.2104542553*l + 0.7936177850*m - 0.0040720468*n,
		a: 1.9779984951*l - 2.4285922050*m + 0.4505937099*n,
		b: 0.0259040371*l + 0.7827717662*m - 0.8086757660*n,
	}
}

// srgbByte is a channel of light, from 0 to 1, as the byte of sRGB that is nearest to it: a mix of two colours that is outside the gamut of
// sRGB (the middle of two bright colours of different hues is) is cut to its edge.
func srgbByte(linear float64) uint8 {
	linear = math.Max(0, math.Min(linear, 1))
	c := 12.92 * linear
	if linear > 0.0031308 {
		c = 1.055*math.Pow(linear, 1/2.4) - 0.055
	}
	return uint8(c*255 + 0.5)
}

// labColour is the colour that is t of the way from the OKLab colours from to to, with the alpha that is t of the way from alpha to beta (each
// from 0 to 255).
func labColour(from, to lab, alpha, beta float64, t float64) s.Color {
	l, a, b := from.l+(to.l-from.l)*t, from.a+(to.a-from.a)*t, from.b+(to.b-from.b)*t
	lp := l + 0.3963377774*a + 0.2158037573*b
	mp := l - 0.1055613458*a - 0.0638541728*b
	sp := l - 0.0894841775*a - 1.2914855480*b
	lc, mc, sc := lp*lp*lp, mp*mp*mp, sp*sp*sp
	return s.RGBA(
		srgbByte(4.0767416621*lc-3.3077115913*mc+0.2309699292*sc),
		srgbByte(-1.2684380046*lc+2.6097574011*mc-0.3413193965*sc),
		srgbByte(-0.0041960863*lc-0.7034186147*mc+1.7076147010*sc),
		float32((alpha+(beta-alpha)*t)/255),
	)
}

// mixColour is the colour that is t of the way from a to b: a at 0 or below and b at 1 or above, and a where the two are the same colour. A
// colour that the theme decides (s.Palette, s.LightDark), which the schemes of the kit are made of none, is the other one from the middle
// of the way on, as a mix of it would be black.
func mixColour(a, b s.Color, t float32) s.Color {
	switch {
	case t <= 0 || a == b:
		return a
	case t >= 1:
		return b
	case a.Themed() || b.Themed():
		if t < 0.5 {
			return a
		}
		return b
	}
	// A colour that is not there has no colour to take along: the mix of it and another is the other one, in the alpha that the mix has.
	from, to := labOf(a), labOf(b)
	switch {
	case a.A == 0:
		from = to
	case b.A == 0:
		to = from
	}
	return labColour(from, to, float64(a.A), float64(b.A), float64(t))
}

// fields are the colours of the palette, each once, in the order that they are declared in: what Mix goes through. A test holds the list to
// the fields of Palette (TestThePaletteMixesEveryColourItHas), so that a colour that is added to the palette and not to the list is found.
func (p *Palette) fields() [40]*s.Color {
	return [40]*s.Color{
		&p.Background, &p.OnBackground,
		&p.Surface, &p.SurfaceDim, &p.SurfaceBright,
		&p.SurfaceContainerLowest, &p.SurfaceContainerLow, &p.SurfaceContainer,
		&p.SurfaceContainerHigh, &p.SurfaceContainerHighest,
		&p.OnSurface, &p.OnSurfaceVariant, &p.Outline, &p.OutlineVariant,
		&p.InverseSurface, &p.InverseOnSurface, &p.InversePrimary,
		&p.SurfaceVariant, &p.Shadow, &p.Scrim,
		&p.Primary, &p.OnPrimary, &p.PrimaryContainer, &p.OnPrimaryContainer,
		&p.PrimaryFixed, &p.PrimaryFixedDim, &p.OnPrimaryFixed, &p.OnPrimaryFixedVariant,
		&p.Secondary, &p.OnSecondary, &p.SecondaryContainer, &p.OnSecondaryContainer,
		&p.Tertiary, &p.OnTertiary, &p.TertiaryContainer, &p.OnTertiaryContainer,
		&p.Error, &p.OnError, &p.ErrorContainer, &p.OnErrorContainer,
	}
}

// Mix is the palette that is t of the way from p to other, colour by colour, in OKLab: p at 0 or below, other at 1 or above, and in between
// what the theme shows while its colours flow from the colours of one scheme to those of another (Env.SetTheme). It allocates nothing.
func (p Palette) Mix(other Palette, t float32) Palette {
	switch {
	case t <= 0:
		return p
	case t >= 1:
		return other
	}
	mixed := p
	to, at := other.fields(), mixed.fields()
	for i, colour := range at {
		*colour = mixColour(*colour, *to[i], t)
	}
	return mixed
}

// Mix is the layers that are t of the way from l to other, as Palette.Mix is of the colours of a scheme.
func (l Layers) Mix(other Layers, t float32) Layers {
	return Layers{Window: mixColour(l.Window, other.Window, t), Pane: mixColour(l.Pane, other.Pane, t), Item: mixColour(l.Item, other.Item, t)}
}
