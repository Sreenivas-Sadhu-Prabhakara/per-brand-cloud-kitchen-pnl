package pnl

import (
	"errors"
	"fmt"
	"sort"
)

// Verdict is the keep/kill reading of one brand's month.
type Verdict string

const (
	// Keep: the brand pays its full share of the kitchen and still profits.
	Keep Verdict = "keep"
	// Fix: the brand shows a loss once the shared costs are loaded on it, but
	// it more than covers what it alone causes. Closing it would leave its
	// share of rent and wages on the other brands and cut the kitchen's profit.
	// Fix the menu price, the commission mix or the discounts instead.
	Fix Verdict = "fix"
	// Kill: the brand does not cover even the costs that would go away with
	// it. The kitchen makes more without it.
	Kill Verdict = "kill"
	// Idle: the brand has an entry but sold nothing.
	Idle Verdict = "idle"
)

// Allocation is one shared cost's share landing on one brand.
type Allocation struct {
	Pool      string `json:"pool"`
	Driver    Driver `json:"driver"`
	Avoidable bool   `json:"avoidable"`
	Share     Money  `json:"share"`
	// Percent is the brand's share of the driver, in basis points, for
	// display; the money is allocated from the exact weights, not from this.
	Percent Rate `json:"percent"`
}

// Line is one brand's month, from gross sales down to profit. The same shape
// carries the kitchen total.
type Line struct {
	BrandID string `json:"brandId"`
	Name    string `json:"name"`

	Orders      int64 `json:"orders"`
	PrepMinutes int64 `json:"prepMinutes"`
	Gross       Money `json:"gross"`
	Discount    Money `json:"discount"`
	Commission  Money `json:"commission"`
	OtherFees   Money `json:"otherFees"`
	// NetRevenue is what the brand keeps of its sales: gross less the
	// discounts it funded, the commission and every other aggregator fee.
	NetRevenue Money `json:"netRevenue"`

	FoodCost    Money `json:"foodCost"`
	Packaging   Money `json:"packaging"`
	OtherDirect Money `json:"otherDirect"`
	DirectCosts Money `json:"directCosts"`
	// Contribution is net revenue less the brand's own direct costs.
	Contribution Money `json:"contribution"`

	// AvoidableShared is the brand's share of the shared costs marked
	// avoidable, which would go away with it.
	AvoidableShared Money `json:"avoidableShared"`
	// BrandMargin is what the kitchen would lose if the brand stopped:
	// contribution less its avoidable shared costs. It is the keep/kill number.
	BrandMargin Money `json:"brandMargin"`
	// FixedShared is the brand's share of the costs that stay whether it
	// trades or not.
	FixedShared Money `json:"fixedShared"`
	// NetProfit is the fully loaded figure: everything above, less every
	// shared cost allocated to the brand.
	NetProfit Money `json:"netProfit"`

	// DeductionRate is everything the aggregators and discounts took, as a
	// share of gross sales.
	DeductionRate Rate `json:"deductionRate"`
	// ProfitPerOrder is net profit per order, rounded to the minor unit.
	ProfitPerOrder Money `json:"profitPerOrder"`

	Allocations []Allocation `json:"allocations,omitempty"`
	Verdict     Verdict      `json:"verdict,omitempty"`
	Reason      string       `json:"reason,omitempty"`
	// IfDropped shows the same month re-run without this brand.
	IfDropped *DropResult `json:"ifDropped,omitempty"`
}

// DropResult is the month re-run as if one brand had not traded: its revenue
// and direct costs gone, its share of every avoidable cost gone, and every
// fixed cost spread over the brands that are left.
type DropResult struct {
	KitchenProfit Money `json:"kitchenProfit"`
	// Change is the kitchen's profit after the drop less its profit before.
	Change Money `json:"change"`
	// Absorbed lists, for each brand left, how much more fixed cost it carries.
	Absorbed []Absorbed `json:"absorbed"`
}

// Absorbed is one remaining brand's extra load after another is dropped.
type Absorbed struct {
	BrandID      string `json:"brandId"`
	Name         string `json:"name"`
	ExtraShared  Money  `json:"extraShared"`
	NetProfitNow Money  `json:"netProfitNow"`
}

// Report is one month for the whole kitchen.
type Report struct {
	Period   string   `json:"period"`
	Kitchen  string   `json:"kitchen"`
	Currency Currency `json:"currency"`
	Lines    []Line   `json:"lines"`
	Total    Line     `json:"total"`
	// SharedCosts is the total of every pool; Unallocated is the part of it
	// that could not be shared out because its driver had nothing to share
	// by. It still counts against the kitchen's profit.
	SharedCosts   Money    `json:"sharedCosts"`
	Unallocated   Money    `json:"unallocated"`
	KitchenProfit Money    `json:"kitchenProfit"`
	Warnings      []string `json:"warnings"`
}

// Report works out the month for every brand that traded, with the keep/kill
// reading and the drop-one re-run for each.
func (k *Kitchen) Report(period string) (Report, error) {
	m, ok := k.Month(period)
	if !ok {
		return Report{}, fmt.Errorf("there are no figures for %s", period)
	}
	if err := k.Validate(m); err != nil {
		return Report{}, err
	}
	r := k.compute(m, nil)
	for i := range r.Lines {
		line := &r.Lines[i]
		line.Verdict, line.Reason = verdict(*line, k.Currency)
		if len(r.Lines) < 2 {
			continue
		}
		dropped := k.compute(m, line)
		res := &DropResult{KitchenProfit: dropped.KitchenProfit, Change: dropped.KitchenProfit - r.KitchenProfit, Absorbed: []Absorbed{}}
		for _, after := range dropped.Lines {
			for _, before := range r.Lines {
				if before.BrandID == after.BrandID {
					res.Absorbed = append(res.Absorbed, Absorbed{
						BrandID:      after.BrandID,
						Name:         after.Name,
						ExtraShared:  after.FixedShared - before.FixedShared + after.AvoidableShared - before.AvoidableShared,
						NetProfitNow: after.NetProfit,
					})
				}
			}
		}
		line.IfDropped = res
	}
	return r, nil
}

// compute builds the month's lines. If drop is set, that brand is left out:
// each avoidable pool first loses the share it carried, and what remains of
// every pool is shared over the brands left.
func (k *Kitchen) compute(m Month, drop *Line) Report {
	r := Report{Period: m.Period, Kitchen: k.Name, Currency: k.Currency, Lines: []Line{}, Warnings: []string{}}
	for _, e := range m.Entries {
		if drop != nil && e.BrandID == drop.BrandID {
			continue
		}
		b, _ := k.Brand(e.BrandID)
		r.Lines = append(r.Lines, ownLine(b, e))
	}

	for _, p := range m.Pools {
		amount := p.Amount
		if drop != nil && p.Avoidable {
			for _, a := range drop.Allocations {
				if a.Pool == p.Name {
					amount -= a.Share
				}
			}
		}
		r.SharedCosts += amount
		weights, total := driverWeights(p, r.Lines, m)
		shares, err := Allocate(amount, weights)
		if errors.Is(err, ErrNoWeight) {
			if amount > 0 {
				r.Unallocated += amount
				r.Warnings = append(r.Warnings, fmt.Sprintf("%s (%s) could not be shared out: %s is zero for every brand this month. It still counts against the kitchen's profit.",
					p.Name, amount.Format(k.Currency), p.Driver.Label()))
			}
			continue
		}
		for i := range r.Lines {
			line := &r.Lines[i]
			line.Allocations = append(line.Allocations, Allocation{
				Pool: p.Name, Driver: p.Driver, Avoidable: p.Avoidable, Share: shares[i],
				Percent: Rate(mulDivRound(Money(weights[i]), 10000, total)),
			})
			if p.Avoidable {
				line.AvoidableShared += shares[i]
			} else {
				line.FixedShared += shares[i]
			}
		}
	}

	for i := range r.Lines {
		line := &r.Lines[i]
		line.BrandMargin = line.Contribution - line.AvoidableShared
		line.NetProfit = line.BrandMargin - line.FixedShared
		if line.Orders > 0 {
			line.ProfitPerOrder = mulDivRound(line.NetProfit, 1, line.Orders)
		}
		addInto(&r.Total, *line)
		if line.NetRevenue < 0 {
			r.Warnings = append(r.Warnings, fmt.Sprintf("%s kept less than nothing of its sales after aggregator deductions (%s).",
				line.Name, line.NetRevenue.Format(k.Currency)))
		}
	}
	r.Total.Name = "Whole kitchen"
	r.Total.BrandMargin = r.Total.Contribution - r.Total.AvoidableShared
	r.Total.NetProfit = r.Total.BrandMargin - r.Total.FixedShared - r.Unallocated
	r.Total.DeductionRate = deductionRate(r.Total)
	if r.Total.Orders > 0 {
		r.Total.ProfitPerOrder = mulDivRound(r.Total.NetProfit, 1, r.Total.Orders)
	}
	r.KitchenProfit = r.Total.NetProfit
	return r
}

func ownLine(b Brand, e BrandMonth) Line {
	l := Line{BrandID: b.ID, Name: b.Name, PrepMinutes: e.PrepMinutes, FoodCost: e.FoodCost, Packaging: e.Packaging, OtherDirect: e.OtherDirect, Allocations: []Allocation{}}
	for _, s := range e.Sales {
		base := s.Gross - s.Discount
		if s.CommissionOnGross {
			base = s.Gross
		}
		l.Orders += s.Orders
		l.Gross += s.Gross
		l.Discount += s.Discount
		l.Commission += s.CommissionRate.Of(base)
		l.OtherFees += s.OtherFees
	}
	l.NetRevenue = l.Gross - l.Discount - l.Commission - l.OtherFees
	l.DirectCosts = l.FoodCost + l.Packaging + l.OtherDirect
	l.Contribution = l.NetRevenue - l.DirectCosts
	l.DeductionRate = deductionRate(l)
	return l
}

func deductionRate(l Line) Rate {
	if l.Gross <= 0 {
		return 0
	}
	return Rate(mulDivRound(l.Discount+l.Commission+l.OtherFees, 10000, int64(l.Gross)))
}

func addInto(t *Line, l Line) {
	t.Orders += l.Orders
	t.PrepMinutes += l.PrepMinutes
	t.Gross += l.Gross
	t.Discount += l.Discount
	t.Commission += l.Commission
	t.OtherFees += l.OtherFees
	t.NetRevenue += l.NetRevenue
	t.FoodCost += l.FoodCost
	t.Packaging += l.Packaging
	t.OtherDirect += l.OtherDirect
	t.DirectCosts += l.DirectCosts
	t.Contribution += l.Contribution
	t.AvoidableShared += l.AvoidableShared
	t.FixedShared += l.FixedShared
}

// driverWeights returns each line's weight for the pool and their total.
// Negative net revenue weighs nothing: a brand cannot be handed a negative
// share of the rent.
func driverWeights(p CostPool, lines []Line, m Month) ([]int64, int64) {
	weights := make([]int64, len(lines))
	var total int64
	for i, l := range lines {
		var w int64
		switch p.Driver {
		case ByOrders:
			w = l.Orders
		case ByPrepTime:
			w = l.PrepMinutes
		case ByNetRevenue:
			w = max(int64(l.NetRevenue), 0)
		case Equally:
			if l.Orders > 0 || l.Gross > 0 {
				w = 1
			}
		case ByManual:
			w = p.Weights[l.BrandID]
		}
		weights[i] = w
		total += w
	}
	return weights, total
}

func verdict(l Line, c Currency) (Verdict, string) {
	switch {
	case l.Orders == 0 && l.Gross == 0:
		if l.BrandMargin < 0 {
			return Kill, fmt.Sprintf("No sales this month, yet it carried %s of costs that would go with it.", (-l.BrandMargin).Format(c))
		}
		return Idle, "No sales this month."
	case l.NetProfit >= 0:
		return Keep, fmt.Sprintf("Profitable after its full share of shared costs: %s.", l.NetProfit.Format(c))
	case l.BrandMargin > 0:
		return Fix, fmt.Sprintf("Shows a loss of %s once rent and shared labour are loaded on it, but it brings in %s more than the costs that would go with it. Closing it moves its %s of fixed costs onto the other brands and lowers the kitchen's profit by %s. Fix price, discounts or channel mix before killing it.",
			(-l.NetProfit).Format(c), l.BrandMargin.Format(c), l.FixedShared.Format(c), l.BrandMargin.Format(c))
	default:
		return Kill, fmt.Sprintf("Does not cover even the costs that would go with it: the kitchen would make %s more this month without it.", (-l.BrandMargin).Format(c))
	}
}

// TrendCell is one brand in one month.
type TrendCell struct {
	Period      string  `json:"period"`
	Traded      bool    `json:"traded"`
	NetRevenue  Money   `json:"netRevenue"`
	BrandMargin Money   `json:"brandMargin"`
	NetProfit   Money   `json:"netProfit"`
	Verdict     Verdict `json:"verdict"`
}

// TrendRow is one brand across months.
type TrendRow struct {
	BrandID string      `json:"brandId"`
	Name    string      `json:"name"`
	Cells   []TrendCell `json:"cells"`
	// TotalMargin and TotalProfit add up the months it traded.
	TotalMargin Money `json:"totalMargin"`
	TotalProfit Money `json:"totalProfit"`
	// KillMonths counts the months it failed to cover its own avoidable
	// costs; LossMonths the months it showed a fully loaded loss.
	KillMonths int `json:"killMonths"`
	LossMonths int `json:"lossMonths"`
	Traded     int `json:"traded"`
	// Streak is how many of the latest months in a row were kill months.
	Streak int `json:"streak"`
}

// Trend is every brand over a run of months.
type Trend struct {
	Periods       []string   `json:"periods"`
	Rows          []TrendRow `json:"rows"`
	KitchenProfit []Money    `json:"kitchenProfit"`
}

// Trend lays out each brand month by month between from and to inclusive; an
// empty bound is open. One bad month does not lose all the others: it is
// skipped and named in the error.
func (k *Kitchen) Trend(from, to string) (Trend, error) {
	t := Trend{Periods: []string{}, Rows: []TrendRow{}, KitchenProfit: []Money{}}
	rows := map[string]*TrendRow{}
	var order []string
	var bad []string
	for _, m := range k.Months {
		if (from != "" && m.Period < from) || (to != "" && m.Period > to) {
			continue
		}
		r, err := k.Report(m.Period)
		if err != nil {
			bad = append(bad, m.Period)
			continue
		}
		t.Periods = append(t.Periods, m.Period)
		t.KitchenProfit = append(t.KitchenProfit, r.KitchenProfit)
		for _, l := range r.Lines {
			if rows[l.BrandID] == nil {
				rows[l.BrandID] = &TrendRow{BrandID: l.BrandID, Name: l.Name}
				order = append(order, l.BrandID)
			}
		}
		for _, id := range order {
			row := rows[id]
			cell := TrendCell{Period: m.Period}
			for _, l := range r.Lines {
				if l.BrandID == id {
					cell = TrendCell{Period: m.Period, Traded: true, NetRevenue: l.NetRevenue, BrandMargin: l.BrandMargin, NetProfit: l.NetProfit, Verdict: l.Verdict}
				}
			}
			// pad a brand that first appears late with the months before it
			for len(row.Cells) < len(t.Periods)-1 {
				row.Cells = append(row.Cells, TrendCell{Period: t.Periods[len(row.Cells)]})
			}
			row.Cells = append(row.Cells, cell)
		}
	}
	for _, id := range order {
		row := rows[id]
		for _, c := range row.Cells {
			if !c.Traded {
				continue
			}
			row.Traded++
			row.TotalMargin += c.BrandMargin
			row.TotalProfit += c.NetProfit
			if c.Verdict == Kill {
				row.KillMonths++
			}
			if c.NetProfit < 0 {
				row.LossMonths++
			}
		}
		for i := len(row.Cells) - 1; i >= 0 && row.Cells[i].Traded && row.Cells[i].Verdict == Kill; i-- {
			row.Streak++
		}
		t.Rows = append(t.Rows, *row)
	}
	sort.SliceStable(t.Rows, func(i, j int) bool { return t.Rows[i].TotalMargin > t.Rows[j].TotalMargin })
	if len(bad) > 0 {
		return t, fmt.Errorf("these months have figures the tool cannot read and were left out: %v", bad)
	}
	return t, nil
}
