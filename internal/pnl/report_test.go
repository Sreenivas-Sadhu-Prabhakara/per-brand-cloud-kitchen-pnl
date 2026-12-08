package pnl

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
)

// twoBrands is a small kitchen worked by hand: every figure below can be
// checked on paper.
//
//	A: 100 orders, gross 10,000.00, discount 1,000.00, 20% on gross-less-discount
//	   = 1,800.00, fees 200.00 -> net 7,000.00; direct 3,000.00 -> contribution 4,000.00
//	B: 300 orders, gross 15,000.00, no discount, 25% on gross = 3,750.00, no fees
//	   -> net 11,250.00; direct 9,000.00 -> contribution 2,250.00
//	Rent 4,000.00 by orders (1:3), fixed -> A 1,000, B 3,000
//	Packers 2,000.00 by prep (600:400), avoidable -> A 1,200, B 800
func twoBrands() *Kitchen {
	k := New()
	k.Brands = []Brand{{ID: "a", Name: "Alpha"}, {ID: "b", Name: "Beta"}}
	k.Months = []Month{{
		Period: "2026-11",
		Entries: []BrandMonth{
			{BrandID: "a", PrepMinutes: 600, FoodCost: 250000, Packaging: 50000, Sales: []SalesLine{
				{Channel: "Agg", Orders: 100, Gross: 1000000, Discount: 100000, CommissionRate: 2000, OtherFees: 20000},
			}},
			{BrandID: "b", PrepMinutes: 400, FoodCost: 900000, Sales: []SalesLine{
				{Channel: "Agg", Orders: 300, Gross: 1500000, CommissionRate: 2500, CommissionOnGross: true},
			}},
		},
		Pools: []CostPool{
			{Name: "Rent", Amount: 400000, Driver: ByOrders},
			{Name: "Packers", Amount: 200000, Driver: ByPrepTime, Avoidable: true},
		},
	}}
	k.Normalise()
	return k
}

func lineFor(t *testing.T, r Report, id string) Line {
	t.Helper()
	for _, l := range r.Lines {
		if l.BrandID == id {
			return l
		}
	}
	t.Fatalf("no line for %s", id)
	return Line{}
}

func TestReportByHand(t *testing.T) {
	r, err := twoBrands().Report("2026-11")
	if err != nil {
		t.Fatal(err)
	}
	a, b := lineFor(t, r, "a"), lineFor(t, r, "b")

	checks := []struct {
		name      string
		got, want Money
	}{
		{"A commission", a.Commission, 180000},
		{"A net revenue", a.NetRevenue, 700000},
		{"A contribution", a.Contribution, 400000},
		{"A avoidable", a.AvoidableShared, 120000},
		{"A margin", a.BrandMargin, 280000},
		{"A fixed", a.FixedShared, 100000},
		{"A profit", a.NetProfit, 180000},
		{"B commission", b.Commission, 375000},
		{"B net revenue", b.NetRevenue, 1125000},
		{"B contribution", b.Contribution, 225000},
		{"B avoidable", b.AvoidableShared, 80000},
		{"B margin", b.BrandMargin, 145000},
		{"B fixed", b.FixedShared, 300000},
		{"B profit", b.NetProfit, -155000},
		{"kitchen", r.KitchenProfit, 25000},
		{"shared", r.SharedCosts, 600000},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %d; want %d", c.name, c.got, c.want)
		}
	}
	if a.Verdict != Keep || b.Verdict != Fix {
		t.Errorf("verdicts A=%s B=%s; want keep, fix", a.Verdict, b.Verdict)
	}
	if a.DeductionRate != 3000 { // (1,000 + 1,800 + 200) / 10,000
		t.Errorf("A deduction rate = %s", a.DeductionRate)
	}
	if b.ProfitPerOrder != -517 { // -1,550.00 / 300 = -5.1667
		t.Errorf("B profit per order = %d", b.ProfitPerOrder)
	}
	if r.Total.NetProfit != a.NetProfit+b.NetProfit {
		t.Errorf("total %d != sum of brands", r.Total.NetProfit)
	}
	if len(a.Allocations) != 2 || a.Allocations[0].Percent != 2500 || a.Allocations[1].Percent != 6000 {
		t.Errorf("A allocations %+v", a.Allocations)
	}
}

// The heart of the keep/kill view: B shows a loss, but dropping it leaves its
// rent on A and the kitchen goes from +250 to -1,200.
func TestDroppingAFixBrandLowersKitchenProfit(t *testing.T) {
	r, _ := twoBrands().Report("2026-11")
	b := lineFor(t, r, "b")
	if b.IfDropped == nil {
		t.Fatal("no drop result")
	}
	if b.IfDropped.KitchenProfit != -120000 || b.IfDropped.Change != -145000 {
		t.Errorf("drop B: kitchen %d change %d; want -120000, -145000", b.IfDropped.KitchenProfit, b.IfDropped.Change)
	}
	if len(b.IfDropped.Absorbed) != 1 || b.IfDropped.Absorbed[0].ExtraShared != 300000 || b.IfDropped.Absorbed[0].NetProfitNow != -120000 {
		t.Errorf("absorbed %+v", b.IfDropped.Absorbed)
	}
}

func TestDropChangeEqualsMinusBrandMarginOnExample(t *testing.T) {
	k := Example()
	for _, m := range k.Months {
		r, err := k.Report(m.Period)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range r.Lines {
			if l.IfDropped.Change != -l.BrandMargin {
				t.Errorf("%s %s: drop change %d, brand margin %d", m.Period, l.Name, l.IfDropped.Change, l.BrandMargin)
			}
		}
		var shared Money
		for _, l := range r.Lines {
			shared += l.AvoidableShared + l.FixedShared
		}
		if shared+r.Unallocated != r.SharedCosts {
			t.Errorf("%s: allocated %d + unallocated %d != pools %d", m.Period, shared, r.Unallocated, r.SharedCosts)
		}
	}
}

func TestExampleTellsTheStory(t *testing.T) {
	r, err := Example().Report("2026-11")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Verdict{"biryani-house": Keep, "salad-bowls": Fix, "dessert-box": Kill}
	for id, v := range want {
		if got := lineFor(t, r, id).Verdict; got != v {
			t.Errorf("%s: %s; want %s", id, got, v)
		}
	}
	if r.KitchenProfit <= 0 {
		t.Errorf("example kitchen should be profitable, got %d", r.KitchenProfit)
	}
	if d := lineFor(t, r, "dessert-box").IfDropped; d.Change <= 0 {
		t.Errorf("dropping the kill brand should raise profit, change %d", d.Change)
	}
}

func TestKillVerdict(t *testing.T) {
	k := twoBrands()
	k.Months[0].Entries[1].FoodCost = 1100000 // B contribution 250.00, less 800 avoidable
	r, _ := k.Report("2026-11")
	b := lineFor(t, r, "b")
	if b.Verdict != Kill || b.BrandMargin != -55000 || b.IfDropped.Change != 55000 {
		t.Errorf("B %s margin %d change %d", b.Verdict, b.BrandMargin, b.IfDropped.Change)
	}
	if !strings.Contains(b.Reason, "₹550.00") {
		t.Errorf("reason %q", b.Reason)
	}
}

func TestIdleBrand(t *testing.T) {
	k := twoBrands()
	k.Months[0].Entries[1] = BrandMonth{BrandID: "b"}
	k.Months[0].Pools = []CostPool{{Name: "Manager", Amount: 30000, Driver: Equally}}
	r, _ := k.Report("2026-11")
	b := lineFor(t, r, "b")
	if b.Verdict != Idle || b.FixedShared != 0 {
		t.Errorf("idle B: %s, fixed %d", b.Verdict, b.FixedShared)
	}
	if lineFor(t, r, "a").FixedShared != 30000 {
		t.Error("an equal split should skip a brand that did not trade")
	}
}

func TestUnallocatedPoolStillCounts(t *testing.T) {
	k := twoBrands()
	k.Months[0].Entries[0].PrepMinutes = 0
	k.Months[0].Entries[1].PrepMinutes = 0
	r, _ := k.Report("2026-11")
	if r.Unallocated != 200000 || len(r.Warnings) != 1 {
		t.Fatalf("unallocated %d warnings %v", r.Unallocated, r.Warnings)
	}
	if r.KitchenProfit != 25000 {
		t.Errorf("kitchen profit %d; the unshared pool must still be deducted", r.KitchenProfit)
	}
}

func TestManualAndNetRevenueDrivers(t *testing.T) {
	k := twoBrands()
	k.Months[0].Pools = []CostPool{
		{Name: "Head chef", Amount: 100000, Driver: ByManual, Weights: map[string]int64{"a": 1, "b": 4}},
		{Name: "Marketing", Amount: 360000, Driver: ByNetRevenue},
	}
	r, err := k.Report("2026-11")
	if err != nil {
		t.Fatal(err)
	}
	a := lineFor(t, r, "a")
	// net revenue 7,000 : 11,250 -> 3,600 * 7000/18250 = 1,380.82
	if a.Allocations[0].Share != 20000 || a.Allocations[1].Share != 138082 {
		t.Errorf("A allocations %+v", a.Allocations)
	}
}

func TestSingleBrandHasNoDropRun(t *testing.T) {
	k := twoBrands()
	k.Months[0].Entries = k.Months[0].Entries[:1]
	r, _ := k.Report("2026-11")
	if r.Lines[0].IfDropped != nil {
		t.Error("a one-brand kitchen has nothing to compare a drop against")
	}
	if r.Lines[0].FixedShared != 400000 {
		t.Error("the only brand should carry all the rent")
	}
}

func TestValidate(t *testing.T) {
	k := twoBrands()
	bad := []func(m *Month){
		func(m *Month) { m.Period = "2026-13" },
		func(m *Month) { m.Entries[0].BrandID = "ghost" },
		func(m *Month) { m.Entries[1].BrandID = "a" },
		func(m *Month) { m.Entries[0].FoodCost = -1 },
		func(m *Month) { m.Entries[0].Sales[0].Discount = 2000000 },
		func(m *Month) { m.Entries[0].Sales[0].CommissionRate = 10001 },
		func(m *Month) { m.Entries[0].Sales[0].Channel = " " },
		func(m *Month) { m.Pools[0].Driver = "vibes" },
		func(m *Month) { m.Pools[0].Amount = -5 },
		func(m *Month) { m.Pools[0].Name = "" },
		func(m *Month) { m.Pools[0].Driver = ByManual; m.Pools[0].Weights = map[string]int64{"zzz": 1} },
		func(m *Month) { m.Entries[0].PrepMinutes = -1 },
	}
	for i, mutate := range bad {
		m := twoBrands().Months[0]
		mutate(&m)
		if err := k.PutMonth(m); err == nil {
			t.Errorf("case %d accepted", i)
		}
	}
	if err := k.PutMonth(twoBrands().Months[0]); err != nil {
		t.Errorf("good month refused: %v", err)
	}
}

func TestBrandsAndMonths(t *testing.T) {
	k := New()
	b1, err := k.PutBrand(Brand{Name: "  Wok & Roll "})
	if err != nil || b1.ID != "wok-roll" || b1.Name != "Wok & Roll" {
		t.Fatalf("PutBrand %+v %v", b1, err)
	}
	b2, _ := k.PutBrand(Brand{Name: "Wok Roll"})
	if b2.ID != "wok-roll-2" {
		t.Errorf("second ID %s", b2.ID)
	}
	if _, err := k.PutBrand(Brand{Name: "wok & roll"}); err == nil {
		t.Error("duplicate name accepted")
	}
	if _, err := k.PutBrand(Brand{Name: ""}); err == nil {
		t.Error("empty name accepted")
	}
	if r, _ := k.PutBrand(Brand{ID: "wok-roll", Name: "Wok and Roll"}); r.Name != "Wok and Roll" || len(k.Brands) != 2 {
		t.Error("rename failed")
	}

	m := Month{Period: "2026-10", Entries: []BrandMonth{{BrandID: "wok-roll", Sales: []SalesLine{{Channel: "GrabFood", Orders: 5, Gross: 50000, CommissionRate: 3000, OtherFees: 100}}}},
		Pools: []CostPool{{Name: "Rent", Amount: 100, Driver: ByManual, Weights: map[string]int64{"wok-roll": 1}}, {Name: "Gas", Amount: 1, Driver: ByOrders, Weights: map[string]int64{"x": 1}}}}
	if err := k.PutMonth(m); err != nil {
		t.Fatal(err)
	}
	if got, _ := k.Month("2026-10"); got.Pools[1].Weights != nil {
		t.Error("weights should be dropped from a non-manual pool")
	}
	if err := k.RemoveBrand("wok-roll"); err == nil {
		t.Error("removed a brand with history")
	}
	if err := k.RemoveBrand("wok-roll-2"); err != nil {
		t.Error(err)
	}

	next, err := k.StartMonth("2026-10", "2026-11")
	if err != nil {
		t.Fatal(err)
	}
	s := next.Entries[0].Sales[0]
	if s.Channel != "GrabFood" || s.CommissionRate != 3000 || s.Orders != 0 || s.Gross != 0 || s.OtherFees != 0 {
		t.Errorf("started month carried %+v", s)
	}
	if next.Pools[0].Amount != 100 || next.Pools[0].Weights["wok-roll"] != 1 {
		t.Error("pools not carried")
	}
	next.Pools[0].Weights["wok-roll"] = 9
	if old, _ := k.Month("2026-10"); old.Pools[0].Weights["wok-roll"] != 1 {
		t.Error("the new month shares its weights map with the old one")
	}
	if _, err := k.StartMonth("2026-10", "2026-11"); err == nil {
		t.Error("started a month twice")
	}
	if _, err := k.StartMonth("2025-01", "2026-12"); err == nil {
		t.Error("started from a month that does not exist")
	}
	if k.Months[0].Period != "2026-10" || k.Months[1].Period != "2026-11" {
		t.Error("months out of order")
	}
	if !k.RemoveMonth("2026-11") || k.RemoveMonth("2026-11") {
		t.Error("RemoveMonth")
	}
	if _, err := k.Report("2030-01"); err == nil {
		t.Error("report for a missing month")
	}
}

func TestTrend(t *testing.T) {
	k := Example()
	// a fourth brand that only trades in November
	k.Brands = append(k.Brands, Brand{ID: "late", Name: "Late Launch"})
	k.Months[1].Entries = append(k.Months[1].Entries, BrandMonth{BrandID: "late", PrepMinutes: 10, Sales: []SalesLine{{Channel: "Direct", Orders: 1, Gross: 100}}})
	tr, err := k.Trend("", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(tr.Periods) != 2 || len(tr.KitchenProfit) != 2 {
		t.Fatalf("periods %v", tr.Periods)
	}
	byID := map[string]TrendRow{}
	for _, row := range tr.Rows {
		if len(row.Cells) != 2 {
			t.Errorf("%s has %d cells", row.Name, len(row.Cells))
		}
		byID[row.BrandID] = row
	}
	if tr.Rows[0].BrandID != "biryani-house" {
		t.Errorf("rows should be ordered by total margin, first is %s", tr.Rows[0].BrandID)
	}
	d := byID["dessert-box"]
	if d.KillMonths != 1 || d.Streak != 1 || d.LossMonths != 2 || d.Traded != 2 {
		t.Errorf("dessert trend %+v", d)
	}
	late := byID["late"]
	if late.Cells[0].Traded || !late.Cells[1].Traded || late.Traded != 1 {
		t.Errorf("late launch cells %+v", late.Cells)
	}
	if s := byID["salad-bowls"]; s.KillMonths != 0 || s.LossMonths != 2 || s.Streak != 0 {
		t.Errorf("salad trend %+v", s)
	}

	only, _ := k.Trend("2026-11", "2026-11")
	if len(only.Periods) != 1 {
		t.Errorf("bounded trend %v", only.Periods)
	}
}

func TestReportCSV(t *testing.T) {
	k := twoBrands()
	k.Brands[0].Name = "=HYPERLINK(1)"
	r, _ := k.Report("2026-11")
	var buf bytes.Buffer
	if err := WriteReportCSV(&buf, r); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(&buf).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 4 {
		t.Fatalf("%d rows", len(rows))
	}
	if rows[1][1] != "'=HYPERLINK(1)" {
		t.Errorf("formula not neutralised: %q", rows[1][1])
	}
	if rows[2][17] != "-1550.00" || rows[3][17] != "250.00" || rows[3][1] != "Whole kitchen" {
		t.Errorf("profit cells %q %q %q", rows[2][17], rows[3][17], rows[3][1])
	}
	if rows[2][19] != "-1200.00" {
		t.Errorf("if-dropped cell %q", rows[2][19])
	}
}
