package model

import (
	"math"
	"strconv"
	"strings"
)

// Money rounds each decimal input to cents before subtracting costs. Converting
// through the shortest decimal avoids rounding 10.075 down to 10.07.
func Money(v float64) float64 {
	str := strconv.FormatFloat(math.Abs(v), 'f', -1, 64)
	whole, fraction, _ := strings.Cut(str, ".")
	if len(fraction) <= 2 {
		return v
	}
	fraction += "000"
	rounded, _ := strconv.ParseFloat(whole+"."+fraction[:2], 64)
	if fraction[2] >= '5' {
		rounded += 0.01
	}
	return math.Copysign(math.Round(rounded*100)/100, v)
}
