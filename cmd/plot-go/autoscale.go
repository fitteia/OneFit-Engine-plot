package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// A command line with data but no data window ("world") - OneFit's
// compiled engine run without a -param file - is scaled from the data, as
// Grace autoscales it. The rule is OneFit's own (--autox/--autoy,
// OneFit-Engine's Axis.scale), so a bare plot looks like OneFit's: on a
// Normal axis a major step of 2, 5 or 10 times a power of ten giving about
// five intervals, the ends a quarter step out and on a step; on a
// Logarithmic one (-log x, y or xy) a decade step with 9 minor ticks, from
// 0.9 times the smallest value to 1.1 times the largest. The ranges hold
// the error bars too. The rest is OneFit's own project template
// (ofetemplate.go), so a bare plot has the suite's line widths and layout.
// Two things beyond OneFit's rule, so a bare plot reads where gracebat's
// would not: a larger x step when the tick labels would run into each other
// (xLabelsFit), and each set in a colour of its own (setColor).

const autoIntervals = 5

// The template's x axis, for xLabelsFit: its viewport width, its tick
// labels' char size, the font size per unit of char size (render's
// charUnit) and Helvetica's widths (em) of the characters a decimal label
// has.
const (
	xViewWidth   = 1.038397 - 0.183247
	xLabelSize   = 1.5 * 0.028
	digitWidth   = 0.556
	minusWidth   = 0.333
	pointWidth   = 0.278
	labelGapDigs = 1 // at least a digit's width between two labels
)

// setColors is Grace's order of set colours (s0 black, s1 red, s2 green,
// ...) without yellow (5) and light grey (7), which do not show on white.
var setColors = []int{1, 2, 3, 4, 6, 8, 9, 10, 11, 12, 13, 14, 15}

// setColor is set k's colour: one set stays black, as OneFit draws data.
func setColor(k int) int { return setColors[k%len(setColors)] }

// errorColumns gives, for each set type readData loads, the columns of
// its x and y errors (see agr.Columns: dxdx is right then left, dydy up
// then down).
var errorColumns = map[string][2][]int{
	"xy":         {nil, nil},
	"xydx":       {{2}, nil},
	"xydy":       {nil, {2}},
	"xydxdx":     {{2, 3}, nil},
	"xydydy":     {nil, {2, 3}},
	"xydxdy":     {{2}, {3}},
	"xydxdxdydy": {{2, 3}, {4, 5}},
}

// axisScale is an axis' data window and ticks.
type axisScale struct {
	min, max, step float64
	minor, prec    int
	format         string
}

// hasWorld reports whether the settings set the data window.
func hasWorld(settings string) bool {
	for _, line := range strings.Split(settings, "\n") {
		f := strings.Fields(strings.TrimPrefix(strings.TrimSpace(line), "@"))
		if len(f) > 0 && f[0] == "world" {
			return true
		}
	}
	return false
}

// logAxes reports which axes the settings make Logarithmic.
func logAxes(settings string) (x, y bool) {
	for _, line := range strings.Split(settings, "\n") {
		f := strings.Fields(strings.TrimPrefix(strings.TrimSpace(line), "@"))
		if len(f) == 3 && f[1] == "scale" {
			switch f[0] {
			case "xaxes":
				x = strings.EqualFold(f[2], "Logarithmic")
			case "yaxes":
				y = strings.EqualFold(f[2], "Logarithmic")
			}
		}
	}
	return x, y
}

// extent is the smallest and largest of the sets' values on one axis
// (axis 0 x, 1 y), error bars included; on a log axis only the positive
// ones count. ok is false when there is no such value.
func (g *graceRun) extent(axis int, log bool) (lo, hi float64, ok bool) {
	lo, hi = math.Inf(1), math.Inf(-1)
	add := func(v float64) {
		if math.IsNaN(v) || math.IsInf(v, 0) || (log && v <= 0) {
			return
		}
		lo, hi = math.Min(lo, v), math.Max(hi, v)
	}
	for _, d := range g.data {
		errs := errorColumns[d.typ][axis]
		for _, row := range d.rows {
			if len(row) <= axis {
				continue
			}
			v := row[axis]
			add(v)
			for _, c := range errs {
				if c < len(row) {
					add(v + math.Abs(row[c]))
					add(v - math.Abs(row[c]))
				}
			}
		}
	}
	return lo, hi, lo <= hi
}

// scaleAxis is OneFit's rule for one axis over [lo, hi].
func scaleAxis(lo, hi float64, log bool) axisScale {
	return scaleAxisFrom(lo, hi, log, 0)
}

// scaleXAxis is scaleAxis for the x axis: when the tick labels would
// touch, the next step of the 2/5/10 series, with the same quarter-step ends.
func scaleXAxis(lo, hi float64, log bool) axisScale {
	s := scaleAxis(lo, hi, log)
	for i := 0; i < 8 && !log && !xLabelsFit(s); i++ {
		s = scaleAxisFrom(lo, hi, log, nextStep(s.step))
	}
	return s
}

// nextStep is the step after step in the series 1, 2, 5, 10, 20, ...
func nextStep(step float64) float64 {
	mag := math.Pow(10, math.Floor(math.Log10(step)+1e-9))
	for _, m := range []float64{2, 5, 10} {
		if m*mag > step*(1+1e-9) {
			return round12(m * mag)
		}
	}
	return round12(20 * mag)
}

// labelWidth is a decimal tick label's width in viewport units.
func labelWidth(v float64, prec int) float64 {
	w := 0.0
	for _, c := range strconv.FormatFloat(v, 'f', prec, 64) {
		switch c {
		case '-':
			w += minusWidth
		case '.':
			w += pointWidth
		default:
			w += digitWidth
		}
	}
	return w * xLabelSize
}

// xLabelsFit reports whether every two neighbouring x tick labels of s have
// at least a digit's width between them.
func xLabelsFit(s axisScale) bool {
	n := math.Round((s.max - s.min) / s.step)
	if n < 1 {
		return true
	}
	spacing := xViewWidth / n
	gap := labelGapDigs * digitWidth * xLabelSize
	prev := labelWidth(s.min, s.prec)
	for k := 1.0; k <= n; k++ {
		w := labelWidth(round12(s.min+k*s.step), s.prec)
		if (prev+w)/2+gap > spacing {
			return false
		}
		prev = w
	}
	return true
}

// scaleAxisFrom is OneFit's rule with the step given (0: OneFit's own).
func scaleAxisFrom(lo, hi float64, log bool, given float64) axisScale {
	if log {
		return axisScale{min: 0.9 * lo, max: 1.1 * hi, step: 10, minor: 9, prec: 0, format: "power"}
	}
	if lo == hi {
		// one value: a window around it, as wide as the value (1 for 0)
		w := math.Abs(lo)
		if w == 0 {
			w = 1
		}
		lo, hi = lo-w/2, hi+w/2
	}
	raw := (hi - lo) / autoIntervals
	mag := math.Pow(10, math.Floor(math.Log10(raw)))
	step := 10 * mag
	for _, m := range []float64{2, 5} {
		if m*mag >= raw {
			step = m * mag
			break
		}
	}
	if given > 0 {
		step = given
	}
	s := axisScale{
		min:    round12(math.Floor((lo-step/4)/step) * step),
		max:    round12(math.Ceil((hi+step/4)/step) * step),
		step:   round12(step),
		minor:  1,
		format: "decimal",
	}
	if e := math.Floor(math.Log10(step)); e < 0 {
		s.prec = int(-e)
	}
	return s
}

// round12 drops the binary noise of a product of steps (0.30000000000000004).
func round12(v float64) float64 {
	r, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'g', 12, 64), 64)
	return r
}

// autoSettings are the settings scaling the loaded data, or "" when the
// settings give a data window or there is no data. Axes with no value to
// scale from (a log axis of no positive values) are warned about; a log
// one is drawn Normal, as the fallback appended after the settings.
func (g *graceRun) autoSettings() (before, after string) {
	settings := g.settings.String()
	if len(g.data) == 0 || hasWorld(settings) {
		return "", ""
	}
	logX, logY := logAxes(settings)
	var axes [2]axisScale
	var b, a strings.Builder
	for i, log := range []bool{logX, logY} {
		name := []string{"x", "y"}[i]
		lo, hi, ok := g.extent(i, log)
		if !ok && log {
			g.warn("no positive " + name + " values for a logarithmic " + name + " axis; Normal used")
			fmt.Fprintf(&a, "@    %saxes scale Normal\n", name)
			log = false
			lo, hi, ok = g.extent(i, false)
		}
		if !ok {
			g.warn("no " + name + " values to scale the " + name + " axis from; 0 to 1 used")
			lo, hi = 0, 1
		}
		if i == 0 {
			axes[i] = scaleXAxis(lo, hi, log)
		} else {
			axes[i] = scaleAxis(lo, hi, log)
		}
	}
	num := func(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }
	scale := func(log bool) string {
		if log {
			return "Logarithmic"
		}
		return "Normal"
	}
	r := []string{}
	for i, s := range axes {
		a := []string{"x", "y"}[i]
		r = append(r, "{"+a+"min}", num(s.min), "{"+a+"max}", num(s.max), "{"+a+"scale}", scale(s.format == "power"),
			"{"+a+"step}", num(s.step), "{"+a+"minor}", strconv.Itoa(s.minor),
			"{"+a+"format}", s.format, "{"+a+"prec}", strconv.Itoa(s.prec))
	}
	b.WriteString(ofeHead)
	b.WriteString(strings.NewReplacer(r...).Replace(ofeGraph))
	// a set with error bars is OneFit's data (symbols, its error bars
	// drawn: they are in the window), one without a curve (a line)
	for k, d := range g.data {
		symbol, line := "0", "1"
		if len(errorColumns[d.typ][0])+len(errorColumns[d.typ][1]) > 0 {
			symbol, line = "1", "0"
		}
		b.WriteString(strings.NewReplacer("{k}", strconv.Itoa(k), "{type}", d.typ, "{symbol}", symbol,
			"{line}", line, "{errorbar}", "on", "{color}", strconv.Itoa(setColor(k))).Replace(ofeSet))
	}
	return paramText(b.String()), a.String()
}
