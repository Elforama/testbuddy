package annotate

import (
	"image"
	"image/color"
	"math"
)

func hasPath(t Touch) bool {
	if t.Kind != "swipe" || len(t.Pts) < 2 {
		return false
	}
	p0, p1 := t.Pts[0], t.Pts[len(t.Pts)-1]
	return p0 != p1
}

func pathWidth(w, h int) float64 { return math.Max(4, float64(min(w, h))/80) }

func pathPoints(t Touch, w, h int) [][2]float64 {
	var ps [][2]float64
	for _, p := range t.Pts {
		ps = append(ps, [2]float64{p[0] * float64(w), p[1] * float64(h)})
	}
	return ps
}

func pathBox(t Touch, w, h int) image.Rectangle {
	ps := pathPoints(t, w, h)
	pad := pathWidth(w, h) * 4
	x0, y0, x1, y1 := ps[0][0], ps[0][1], ps[0][0], ps[0][1]
	for _, p := range ps[1:] {
		x0, y0 = math.Min(x0, p[0]), math.Min(y0, p[1])
		x1, y1 = math.Max(x1, p[0]), math.Max(y1, p[1])
	}
	r := image.Rect(int(math.Floor(x0-pad)), int(math.Floor(y0-pad)), int(math.Ceil(x1+pad)), int(math.Ceil(y1+pad)))
	return r.Intersect(image.Rect(0, 0, w, h))
}

func pathImage(t Touch, w, h int) *image.NRGBA {
	box := pathBox(t, w, h)
	img := image.NewNRGBA(image.Rect(0, 0, box.Dx(), box.Dy()))
	ps := pathPoints(t, w, h)
	for i := range ps {
		ps[i][0] -= float64(box.Min.X)
		ps[i][1] -= float64(box.Min.Y)
	}
	lw := pathWidth(w, h)
	end, prev := ps[len(ps)-1], ps[len(ps)-2]
	dx, dy := end[0]-prev[0], end[1]-prev[1]
	l := math.Hypot(dx, dy)
	ux, uy := dx/l, dy/l
	head := lw * 3
	base := [2]float64{end[0] - ux*head, end[1] - uy*head}
	wing := [2]float64{-uy * head * 0.7, ux * head * 0.7}
	tri := [3][2]float64{end, {base[0] + wing[0], base[1] + wing[1]}, {base[0] - wing[0], base[1] - wing[1]}}
	shaft := append(append([][2]float64(nil), ps[:len(ps)-1]...), base)
	for y := 0; y < box.Dy(); y++ {
		for x := 0; x < box.Dx(); x++ {
			p := [2]float64{float64(x) + 0.5, float64(y) + 0.5}
			d := math.Inf(1)
			for i := 1; i < len(shaft); i++ {
				d = math.Min(d, segDist(p, shaft[i-1], shaft[i]))
			}
			d = math.Min(d, math.Hypot(p[0]-ps[0][0], p[1]-ps[0][1])-lw*0.6)
			d -= lw / 2
			d = math.Min(d, triDist(p, tri))
			switch {
			case d <= 0:
				img.Set(x, y, color.NRGBA{255, 255, 255, 220})
			case d <= 1.5:
				img.Set(x, y, color.NRGBA{0, 0, 0, 140})
			}
		}
	}
	return img
}

func segDist(p, a, b [2]float64) float64 {
	vx, vy := b[0]-a[0], b[1]-a[1]
	l2 := vx*vx + vy*vy
	k := 0.0
	if l2 > 0 {
		k = math.Max(0, math.Min(1, ((p[0]-a[0])*vx+(p[1]-a[1])*vy)/l2))
	}
	return math.Hypot(p[0]-a[0]-k*vx, p[1]-a[1]-k*vy)
}

func triDist(p [2]float64, t [3][2]float64) float64 {
	side := func(a, b [2]float64) float64 { return (b[0]-a[0])*(p[1]-a[1]) - (b[1]-a[1])*(p[0]-a[0]) }
	s0, s1, s2 := side(t[0], t[1]), side(t[1], t[2]), side(t[2], t[0])
	if (s0 >= 0 && s1 >= 0 && s2 >= 0) || (s0 <= 0 && s1 <= 0 && s2 <= 0) {
		return 0
	}
	return math.Min(segDist(p, t[0], t[1]), math.Min(segDist(p, t[1], t[2]), segDist(p, t[2], t[0])))
}
