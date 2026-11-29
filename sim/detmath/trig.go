package detmath

// Trigonometry for great-circle distances (TECH_DESIGN §3 rule 7). Only + − × ÷
// and Sqrt are used, every product is wrapped in float64() so no fused
// multiply-add is emitted, and the series have a fixed number of terms, so the
// results are bit-identical on every architecture. Accuracy is about 1e-15
// relative for the inputs the game uses (|x| ≤ 4π).

// Pi is π.
const Pi = 3.141592653589793

const (
	pio2Hi = 1.5707963267341256    // the high part of π/2 (33 significant bits)
	pio2Lo = 6.077100506506192e-11 // π/2 − pio2Hi
)

// reduce returns r and n with x = n·π/2 + r and |r| ≤ π/4 (about).
func reduce(x float64) (float64, int) {
	k := float64(x * 0.6366197723675814) // 2/π
	var n int
	if k >= 0 {
		n = int(k + 0.5)
	} else {
		n = -int(-k + 0.5)
	}
	fn := float64(n)
	r := float64(x-float64(fn*pio2Hi)) - float64(fn*pio2Lo)
	return r, n
}

// sinPoly and cosPoly are Taylor series, accurate for |r| ≤ π/4.
func sinPoly(r float64) float64 {
	r2 := float64(r * r)
	// r − r³/3! + r⁵/5! − … + r¹⁷/17!, evaluated with Horner's rule.
	p := 1.0 / 355687428096000 // 1/17!
	p = float64(float64(p*r2) - 1.0/1307674368000)
	p = float64(float64(p*r2) + 1.0/6227020800)
	p = float64(float64(p*r2) - 1.0/39916800)
	p = float64(float64(p*r2) + 1.0/362880)
	p = float64(float64(p*r2) - 1.0/5040)
	p = float64(float64(p*r2) + 1.0/120)
	p = float64(float64(p*r2) - 1.0/6)
	return r + float64(float64(r*r2)*p)
}

func cosPoly(r float64) float64 {
	r2 := float64(r * r)
	// 1 − r²/2! + r⁴/4! − … + r¹⁶/16!
	p := 1.0 / 20922789888000
	p = float64(float64(p*r2) - 1.0/87178291200)
	p = float64(float64(p*r2) + 1.0/479001600)
	p = float64(float64(p*r2) - 1.0/3628800)
	p = float64(float64(p*r2) + 1.0/40320)
	p = float64(float64(p*r2) - 1.0/720)
	p = float64(float64(p*r2) + 1.0/24)
	p = float64(float64(p*r2) - 0.5)
	return 1 + float64(r2*p)
}

// Sin returns sin(x).
func Sin(x float64) float64 {
	r, n := reduce(x)
	switch n & 3 {
	case 0:
		return sinPoly(r)
	case 1:
		return cosPoly(r)
	case 2:
		return -sinPoly(r)
	default:
		return -cosPoly(r)
	}
}

// Cos returns cos(x).
func Cos(x float64) float64 {
	r, n := reduce(x)
	switch n & 3 {
	case 0:
		return cosPoly(r)
	case 1:
		return -sinPoly(r)
	case 2:
		return -cosPoly(r)
	default:
		return sinPoly(r)
	}
}

// Asin returns arcsin(x) for x in [−1, 1]; values outside are clamped.
func Asin(x float64) float64 {
	if x < 0 {
		return -Asin(-x)
	}
	if x > 1 {
		x = 1
	}
	if x <= 0.5 {
		return asinSeries(x)
	}
	// asin(x) = π/2 − 2·asin(√((1 − x)/2)), whose argument is ≤ 0.5.
	return float64(pio2Hi-float64(2*asinSeries(Sqrt(float64((1-x)/2))))) + pio2Lo
}

// asinSeries is Σ (2n)!/(4ⁿ(n!)²(2n+1)) x^(2n+1), accurate for |x| ≤ 0.5.
func asinSeries(x float64) float64 {
	x2 := float64(x * x)
	term := x // x^(2n+1) · (2n)!/(4ⁿ(n!)²)
	sum := x
	for n := 1; n <= 26; n++ {
		fn := float64(n)
		term = float64(float64(term*x2) * float64(float64(float64(2*fn)-1)/float64(2*fn)))
		sum += float64(term / float64(float64(2*fn)+1))
	}
	return sum
}

// EarthKm is the mean Earth radius used for distances (as in tools/datagen).
const EarthKm = 6371.0088

// GreatCircleKm returns the haversine distance in km between two points given
// in degrees.
func GreatCircleKm(lat1, lon1, lat2, lon2 float64) float64 {
	const rad = Pi / 180
	dLat := float64(float64(lat2-lat1) * rad)
	dLon := float64(float64(lon2-lon1) * rad)
	sLat := Sin(dLat / 2)
	sLon := Sin(dLon / 2)
	a := float64(sLat*sLat) + float64(float64(float64(Cos(float64(lat1*rad))*Cos(float64(lat2*rad)))*sLon)*sLon)
	if a > 1 {
		a = 1
	}
	return float64(float64(2*EarthKm) * Asin(Sqrt(a)))
}
