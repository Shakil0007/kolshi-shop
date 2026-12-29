package main

import (
	"fmt"
	"math"
	"strings"
)

// Drawn product pictures, used until the shop uploads its own photo.
const artVersion = "1"

var artKinds = []string{"saree", "threepiece", "gown", "kurti", "jhumka", "necklace", "bangles", "tikli", "ring", "lipstick", "compact", "bottle", "kajal", "polish", "palette"}
var motifs = []string{"buti", "paisley", "dots", "floral", "chevron"}

func motif(kind, c string) string {
	switch kind {
	case "buti": // the stepped diamond of handloom jamdani
		return fmt.Sprintf(`<path d="M20 4h4v4h4v4h4v4h4v8h-4v4h-4v4h-4v4h-8v-4h-4v-4H8v-4H4v-8h4v-4h4V8h4V4z" fill="%s"/><path d="M18 14h8v4h4v4h-4v4h-8v-4h-4v-4h4z" fill="#fff" opacity=".45"/>`, c)
	case "paisley":
		return fmt.Sprintf(`<path d="M20 36C8 34 6 20 14 12c6-6 14-8 18-6-6 2-8 6-4 12 5 8 1 18-8 18z" fill="%s"/><path d="M19 30c-6-2-7-9-2-13" fill="none" stroke="#fff" stroke-width="1.6" opacity=".6"/><circle cx="21" cy="25" r="2.6" fill="#fff" opacity=".6"/>`, c)
	case "floral":
		s := ""
		for i := 0; i < 5; i++ {
			s += fmt.Sprintf(`<ellipse cx="20" cy="11" rx="4.4" ry="7" transform="rotate(%d 20 20)" fill="%s"/>`, i*72, c)
		}
		return s + `<circle cx="20" cy="20" r="3.4" fill="#fff" opacity=".8"/>`
	case "chevron":
		return fmt.Sprintf(`<path d="M0 12l10-8 10 8 10-8 10 8M0 28l10-8 10 8 10-8 10 8" fill="none" stroke="%s" stroke-width="2.6"/>`, c)
	}
	return fmt.Sprintf(`<circle cx="10" cy="10" r="2.6" fill="%s"/><circle cx="30" cy="30" r="2.6" fill="%s"/>`, c, c)
}

func (a Art) defs() string {
	return fmt.Sprintf(`<defs>
<pattern id="m" width="40" height="40" patternUnits="userSpaceOnUse" patternTransform="scale(1.15)">%s</pattern>
<pattern id="M" width="40" height="40" patternUnits="userSpaceOnUse" patternTransform="scale(2)">%s</pattern>
<pattern id="z" width="16" height="16" patternUnits="userSpaceOnUse"><path d="M8 1l7 7-7 7-7-7z" fill="none" stroke="#fff" stroke-width="1.6" opacity=".7"/><circle cx="8" cy="8" r="2" fill="#fff" opacity=".8"/></pattern>
<linearGradient id="f" x1="0" x2="1"><stop offset="0" stop-color="#000" stop-opacity=".28"/><stop offset=".12" stop-color="#fff" stop-opacity=".2"/><stop offset=".25" stop-color="#000" stop-opacity=".16"/><stop offset=".4" stop-color="#fff" stop-opacity=".16"/><stop offset=".55" stop-color="#000" stop-opacity=".2"/><stop offset=".7" stop-color="#fff" stop-opacity=".18"/><stop offset=".86" stop-color="#000" stop-opacity=".12"/><stop offset="1" stop-color="#000" stop-opacity=".3"/></linearGradient>
<linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#fff0b8"/><stop offset=".35" stop-color="#e2ab3a"/><stop offset=".6" stop-color="#a86c14"/><stop offset="1" stop-color="#f3cd6b"/></linearGradient>
<linearGradient id="s" x1="0" x2="1"><stop offset="0" stop-color="#fff" stop-opacity=".5"/><stop offset=".3" stop-color="#fff" stop-opacity="0"/><stop offset="1" stop-color="#000" stop-opacity=".3"/></linearGradient>
</defs>`, motif(a.Motif, a.C), motif(a.Motif, a.C))
}

// tint mixes a colour with white for the backdrop
func tint(hex string, keep float64) string {
	var r, g, b int
	fmt.Sscanf(hex, "#%02x%02x%02x", &r, &g, &b)
	m := func(v int) int { return int(255 - (255-float64(v))*keep) }
	return fmt.Sprintf("#%02x%02x%02x", m(r), m(g), m(b))
}
func pol(cx, cy, r, deg float64) (float64, float64) {
	t := deg * math.Pi / 180
	return cx + r*math.Cos(t), cy + r*math.Sin(t)
}

// cloth paints one shape as fabric: colour, woven pattern, then folds
func cloth(d, fill, pat string) string {
	return fmt.Sprintf(`<path d="%s" fill="%s"/><path d="%s" fill="url(#%s)"/><path d="%s" fill="url(#f)"/>`, d, fill, d, pat, d)
}
func gem(x, y, r float64, c string) string {
	return fmt.Sprintf(`<circle cx="%.1f" cy="%.1f" r="%.1f" fill="url(#g)"/><circle cx="%.1f" cy="%.1f" r="%.1f" fill="%s"/><circle cx="%.1f" cy="%.1f" r="%.1f" fill="#fff" opacity=".7"/>`, x, y, r, x, y, r*.68, c, x-r*.2, y-r*.25, r*.18)
}
func pearl(x, y, r float64) string {
	return fmt.Sprintf(`<circle cx="%.1f" cy="%.1f" r="%.1f" fill="#f6ecdf" stroke="#c9b18e" stroke-width=".8"/><circle cx="%.1f" cy="%.1f" r="%.1f" fill="#fff"/>`, x, y, r, x-r*.3, y-r*.3, r*.3)
}

func (a Art) SVG() string {
	b := &strings.Builder{}
	fmt.Fprintf(b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 600 750">%s<rect width="600" height="750" fill="%s"/>`, a.defs(), tint(a.A, .16))
	// a carved window arch behind every product
	fmt.Fprintf(b, `<path d="M70 750V330q0-60 46-96 34-26 60-26 0-52 60-70 40-12 64-58 24 46 64 58 60 18 60 70 26 0 60 26 46 36 46 96v420z" fill="%s"/>`, tint(a.A, .32))
	switch a.Kind {
	case "saree":
		b.WriteString(`<rect x="96" y="112" width="408" height="14" rx="7" fill="url(#g)"/><circle cx="96" cy="119" r="13" fill="url(#g)"/><circle cx="504" cy="119" r="13" fill="url(#g)"/>`)
		b.WriteString(cloth("M300 119h164q14 200-4 400-24 14-50 4t-52 6-58-4z", a.A, "m"))
		fmt.Fprintf(b, `<path d="M428 119h36q14 200-4 400-18 10-34 6 16-200 2-406z" fill="%s"/><path d="M428 119h36q14 200-4 400-18 10-34 6 16-200 2-406z" fill="url(#z)"/>`, a.B)
		b.WriteString(cloth("M130 119h206q12 260 8 520-28 12-54 0t-54 4-56 0-54-2q14-262 4-522z", a.A, "m"))
		// the pallu: big motifs between bands, then tassels
		fmt.Fprintf(b, `<path d="M128 452q106 16 216 0 2 96 0 187-28 12-54 0t-54 4-56 0-54-2q4-96 2-189z" fill="%s"/><path d="M128 474q106 16 216 0v116q-110 16-216 0z" fill="%s"/><path d="M128 474q106 16 216 0v116q-110 16-216 0z" fill="url(#M)"/><path d="M128 452q106 16 216 0v22q-110 16-216 0zM126 592q106 16 218 0v22q-110 16-218 0z" fill="url(#z)"/>`, a.B, a.A)
		fmt.Fprintf(b, `<path d="M130 119h30q10 260-4 522l-30 0q14-262 4-522z" fill="%s"/><path d="M130 119h30q10 260-4 522l-30 0q14-262 4-522z" fill="url(#z)"/>`, a.B)
		b.WriteString(`<path d="M130 119h206q12 260 8 520-28 12-54 0t-54 4-56 0-54-2q14-262 4-522z" fill="url(#f)"/>`)
		for i := 0; i < 15; i++ {
			x := 134 + float64(i)*14.6
			fmt.Fprintf(b, `<path d="M%.0f 640l-3 38h7z" fill="%s"/><circle cx="%.0f" cy="640" r="3.4" fill="url(#g)"/>`, x, a.B, x)
		}
	case "threepiece", "gown", "kurti":
		b.WriteString(`<path d="M300 92q0-26 18-26t14 20q-3 12-32 22" fill="none" stroke="url(#g)" stroke-width="7" stroke-linecap="round"/><path d="M300 108L196 160h208z" fill="none" stroke="url(#g)" stroke-width="8" stroke-linejoin="round"/>`)
		body, hem := "M226 148l50-18q24 26 48 0l50 18 26 40-10 122 38 300q-128 30-256 0l38-300-10-122z", "M172 610l4-34q124 28 248 0l4 34q-128 30-256 0z"
		if a.Kind == "gown" {
			body, hem = "M226 148l50-18q24 26 48 0l50 18 22 40-20 118q96 160 116 340-192 44-384 0 20-180 116-340l-20-118z", "M108 646l5-38q187 42 374 0l5 38q-192 44-384 0z"
		}
		if a.Kind == "threepiece" {
			b.WriteString(cloth("M214 560h72l-6 130h-54zM314 560h72l-12 130h-54z", a.B, "z"))
		}
		if a.Kind == "kurti" {
			body, hem = "M226 148l50-18q24 26 48 0l50 18 26 40-10 122 28 220q-118 28-236 0l28-220-10-122z", "M182 530l4-30q114 26 228 0l4 30q-118 28-236 0z"
		}
		b.WriteString(cloth("M230 148q-60 24-84 200l54 14 30-130zM370 148q60 24 84 200l-54 14-30-130z", a.A, "m"))
		fmt.Fprintf(b, `<path d="M150 322l-4 26 54 14 5-26zM450 322l4 26-54 14-5-26z" fill="%s"/><path d="M150 322l-4 26 54 14 5-26zM450 322l4 26-54 14-5-26z" fill="url(#z)"/>`, a.B)
		b.WriteString(cloth(body, a.A, "m"))
		fmt.Fprintf(b, `<path d="%s" fill="%s"/><path d="%s" fill="url(#z)"/>`, hem, a.B, hem)
		fmt.Fprintf(b, `<path d="M262 135q38 46 76 0l10 6-14 110q-34 34-68 0l-14-110z" fill="%s"/><path d="M262 135q38 46 76 0l10 6-14 110q-34 34-68 0l-14-110z" fill="url(#z)"/>`, a.B)
		for i := 0; i < 4; i++ {
			b.WriteString(gem(300, 182+float64(i)*22, 6, a.C))
		}
		if a.Kind != "kurti" { // the dupatta over one shoulder
			b.WriteString(cloth("M352 138q54 4 66 60 26 220 8 440-34 16-64 0 22-220-14-430-10-44 4-70z", a.B, "m"))
			fmt.Fprintf(b, `<path d="M364 600q32 14 64 0l-2 38q-34 16-64 0z" fill="%s"/><path d="M364 600q32 14 64 0l-2 38q-34 16-64 0z" fill="url(#z)"/>`, a.A)
		}
	case "jhumka":
		for _, x := range []float64{205, 395} {
			fmt.Fprintf(b, `<path d="M%.0f 236q-2-44 22-44t20 36" fill="none" stroke="url(#g)" stroke-width="6"/>`, x)
			for i := 0; i < 12; i++ {
				px, py := pol(x, 278, 44, float64(i)*30)
				fmt.Fprintf(b, `<circle cx="%.1f" cy="%.1f" r="14" fill="url(#g)"/>`, px, py)
				b.WriteString(gem(px, py, 7, a.C))
			}
			b.WriteString(gem(x, 278, 34, a.A))
			fmt.Fprintf(b, `<path d="M%.0f 336h24v22h-24z" fill="url(#g)"/><path d="M%.0f 470q0-116 84-116t84 116q-84 30-168 0z" fill="url(#g)"/><path d="M%.0f 470q0-116 84-116t84 116q-84 30-168 0z" fill="url(#z)"/><path d="M%.0f 444q84 30 164 0l2 26q-84 30-168 0z" fill="%s"/>`, x-12, x-84, x-84, x-82, a.A)
			for i := 0; i < 9; i++ {
				dx := -72 + float64(i)*18
				dy := 488 - dx*dx/420
				b.WriteString(pearl(x+dx, dy, 7) + pearl(x+dx, dy+17, 5) + gem(x+dx, dy+36, 9, a.C))
			}
		}
	case "necklace", "tikli":
		if a.Kind == "tikli" {
			for i := 0; i < 15; i++ {
				b.WriteString(pearl(300, 120+float64(i)*15, 6.5))
			}
			for i := 0; i < 14; i++ {
				x, y := pol(300, 420, 82, float64(i)*360/14)
				b.WriteString(gem(x, y, 19, []string{a.A, a.C}[i%2]))
			}
			b.WriteString(gem(300, 420, 58, a.A))
			for i := -3; i <= 3; i++ {
				x := 300 + float64(i)*24
				y := 520 - math.Abs(float64(i))*10
				b.WriteString(pearl(x, y, 8) + gem(x, y+24, 11, a.C))
			}
			break
		}
		for ring := 0; ring < 3; ring++ {
			r, n := 150+float64(ring)*36, 17+ring*4
			for i := 0; i <= n; i++ {
				deg := -18 + 216*float64(i)/float64(n)
				x, y := pol(300, 290, r, deg)
				y += float64(ring) * 8 * math.Sin(deg*math.Pi/180)
				if ring == 0 {
					b.WriteString(pearl(x, y, 10))
				} else {
					b.WriteString(gem(x, y, 14+float64(ring)*2, []string{a.A, a.C}[(i+ring)%2]))
				}
			}
		}
		for i := -4; i <= 4; i++ {
			x, y := pol(300, 306, 250, 90+float64(i)*13)
			b.WriteString(pearl(x, y, 7) + gem(x, y+22, 12, a.C))
		}
		b.WriteString(gem(300, 575, 34, a.A) + pearl(300, 622, 11))
	case "bangles":
		for i := 0; i < 11; i++ {
			y := 560 - float64(i)*30
			c := []string{a.A, "url(#g)", a.B, a.A, a.C}[i%5]
			x := 300 + 10*math.Sin(float64(i)*1.7)
			fmt.Fprintf(b, `<ellipse cx="%.0f" cy="%.0f" rx="168" ry="52" fill="none" stroke="%s" stroke-width="20"/><ellipse cx="%.0f" cy="%.0f" rx="168" ry="52" fill="none" stroke="#fff" stroke-width="3" stroke-dasharray="3 15" opacity=".8"/><path d="M%.0f %.0fa168 52 0 0 0 90 40" fill="none" stroke="#fff" stroke-width="6" opacity=".45" stroke-linecap="round"/>`, x, y, c, x, y, x-160, y+4)
		}
	case "ring":
		b.WriteString(`<ellipse cx="300" cy="500" rx="118" ry="124" fill="none" stroke="url(#g)" stroke-width="28"/>`)
		for i := 0; i < 12; i++ {
			x, y := pol(300, 330, 74, float64(i)*30)
			b.WriteString(gem(x, y, 22, a.C))
		}
		b.WriteString(gem(300, 330, 62, a.A))
		fmt.Fprintf(b, `<path d="M300 292l34 24-13 40h-42l-13-40z" fill="#fff" opacity=".28"/>`)
	case "lipstick":
		fmt.Fprintf(b, `<path d="M252 330V200q6-74 96-92v222z" fill="%s"/><path d="M252 330V200q6-74 96-92v222z" fill="url(#s)"/><path d="M252 204q40-10 96-96" fill="none" stroke="#fff" stroke-width="3" opacity=".5"/><rect x="238" y="322" width="124" height="92" fill="url(#g)"/><rect x="238" y="352" width="124" height="30" fill="url(#z)"/><rect x="222" y="410" width="156" height="240" rx="8" fill="%s"/><rect x="222" y="410" width="156" height="240" rx="8" fill="url(#s)"/><rect x="222" y="510" width="156" height="40" fill="%s"/><rect x="222" y="510" width="156" height="40" fill="url(#z)"/><path d="M430 640q-26-40 10-60t70 10-10 54-70-4z" fill="%s"/>`, a.A, a.B, a.C, a.A)
	case "compact":
		fmt.Fprintf(b, `<circle cx="300" cy="260" r="168" fill="%s"/><circle cx="300" cy="260" r="168" fill="none" stroke="url(#g)" stroke-width="14"/><circle cx="300" cy="260" r="138" fill="#e9f3f6"/><path d="M210 330l130-170M250 350l130-170" stroke="#fff" stroke-width="18" opacity=".8"/><rect x="262" y="420" width="76" height="22" rx="8" fill="url(#g)"/><ellipse cx="300" cy="550" rx="186" ry="116" fill="%s"/><ellipse cx="300" cy="540" rx="186" ry="112" fill="none" stroke="url(#g)" stroke-width="14"/><ellipse cx="300" cy="540" rx="142" ry="82" fill="%s"/><ellipse cx="300" cy="540" rx="142" ry="82" fill="url(#z)" opacity=".5"/>`, a.B, a.B, a.A)
	case "bottle":
		fmt.Fprintf(b, `<path d="M286 120h92v22h-40v44h-52z" fill="url(#g)"/><rect x="246" y="184" width="108" height="66" rx="6" fill="%s"/><rect x="246" y="184" width="108" height="66" rx="6" fill="url(#s)"/><rect x="190" y="248" width="220" height="402" rx="34" fill="#fff" opacity=".85"/><rect x="206" y="280" width="188" height="354" rx="24" fill="%s"/><rect x="190" y="248" width="220" height="402" rx="34" fill="url(#s)"/><rect x="226" y="390" width="148" height="130" rx="8" fill="%s"/><g transform="translate(270 422) scale(1.5)">%s</g>`, a.B, a.A, a.B, motif("floral", "#fff"))
	case "kajal":
		for i, c := range []string{a.A, a.B} {
			fmt.Fprintf(b, `<g transform="rotate(%d 300 390)"><path d="M300 96l24 74h-48z" fill="%s"/><path d="M276 170h48l10 60h-68z" fill="#e8c9a4"/><rect x="266" y="228" width="68" height="400" rx="8" fill="%s"/><rect x="266" y="228" width="68" height="400" rx="8" fill="url(#s)"/><rect x="266" y="300" width="68" height="34" fill="url(#g)"/><rect x="266" y="590" width="68" height="34" fill="url(#g)"/></g>`, -14+i*30, c, c)
		}
	case "polish":
		for i, c := range []string{a.A, a.B, a.C} {
			x := 88 + i*146
			fmt.Fprintf(b, `<path d="M%d 210h52l10 200h-72z" fill="#241a24"/><path d="M%d 210h52l10 200h-72z" fill="url(#s)"/><rect x="%d" y="408" width="132" height="210" rx="26" fill="%s"/><rect x="%d" y="408" width="132" height="210" rx="26" fill="url(#s)"/><path d="M%d 440v140" stroke="#fff" stroke-width="10" stroke-linecap="round" opacity=".6"/>`, x+40, x+40, x, c, x, x+22)
		}
	case "palette":
		fmt.Fprintf(b, `<rect x="92" y="190" width="416" height="400" rx="26" fill="%s"/><rect x="92" y="190" width="416" height="400" rx="26" fill="none" stroke="url(#g)" stroke-width="10"/>`, a.B)
		for i := 0; i < 12; i++ {
			c := []string{a.A, a.C, tint(a.A, .6), tint(a.C, .55), "#7a4326", "#e7b98f", "#c9803d", "#4a2130", tint(a.A, .35), "#f2dcc4", "#8d3b52", "#2d2230"}[i]
			fmt.Fprintf(b, `<circle cx="%d" cy="%d" r="42" fill="%s"/><circle cx="%d" cy="%d" r="42" fill="url(#s)" opacity=".5"/>`, 158+i%4*95, 262+i/4*126, c, 158+i%4*95, 262+i/4*126)
		}
	}
	b.WriteString(`</svg>`)
	return b.String()
}

// loom is the front-page picture: a jamdani cloth that weaves itself, row by row
func loom() string {
	b := &strings.Builder{}
	b.WriteString(`<svg class="loom" viewBox="0 0 900 720" preserveAspectRatio="xMidYMin slice" aria-hidden="true"><defs><symbol id="bt" viewBox="0 0 44 40">` + motif("buti", "currentColor") + `</symbol><linearGradient id="lf" x1="0" x2="1">`)
	for i := 0; i <= 12; i++ {
		c, o := "#000", ".22"
		if i%2 == 1 {
			c, o = "#fff", ".14"
		}
		fmt.Fprintf(b, `<stop offset="%.3f" stop-color="%s" stop-opacity="%s"/>`, float64(i)/12, c, o)
	}
	b.WriteString(`</linearGradient></defs><g class="warp">`)
	for x := 20; x < 900; x += 20 {
		fmt.Fprintf(b, `<path d="M%d 0v720"/>`, x)
	}
	b.WriteString(`</g><g class="cloth"><path class="web" d="M0 0h900v640q-76 40-150 0t-150 0-150 0-150 0-150 0-150 0z"/>`)
	for r := 0; r < 9; r++ {
		fmt.Fprintf(b, `<g class="r r%d">`, r)
		size, step := 44, 90
		if r >= 7 {
			size, step = 80, 100
		}
		for i := -1; i*step < 900; i++ {
			x := i*step + 22 + r%2*step/2
			y := 24 + r*68
			if r >= 7 {
				y = 470 + (r-7)*82
			}
			fmt.Fprintf(b, `<use href="#bt" x="%d" y="%d" width="%d" height="%d"/>`, x, y, size, size)
		}
		b.WriteString(`</g>`)
	}
	b.WriteString(`<path class="band" d="M0 446h900M0 456h900M0 634h900" /><path d="M0 0h900v640q-76 40-150 0t-150 0-150 0-150 0-150 0-150 0z" fill="url(#lf)"/></g><g class="shuttle"><path d="M0 0q50-20 100 0-50 20-100 0z"/><path d="M-900 0h902" class="weft"/></g></svg>`)
	return b.String()
}
