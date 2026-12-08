package pnl

import (
	"encoding/csv"
	"io"
	"strconv"
	"strings"
)

// WriteReportCSV writes the month as a spreadsheet: one row per brand and a
// kitchen total, amounts as plain decimals so a spreadsheet adds them up.
func WriteReportCSV(w io.Writer, r Report) error {
	out := csv.NewWriter(w)
	header := []string{"Period", "Brand", "Verdict", "Orders", "Prep minutes", "Gross sales", "Discounts funded",
		"Commission", "Other aggregator fees", "Net revenue", "Food cost", "Packaging", "Other direct",
		"Contribution", "Avoidable shared", "Brand margin", "Fixed shared", "Net profit", "Profit per order",
		"Kitchen profit if dropped", "Currency"}
	if err := out.Write(header); err != nil {
		return err
	}
	row := func(l Line) []string {
		dropped := ""
		if l.IfDropped != nil {
			dropped = l.IfDropped.KitchenProfit.Plain()
		}
		return []string{r.Period, cell(l.Name), string(l.Verdict), strconv.FormatInt(l.Orders, 10), strconv.FormatInt(l.PrepMinutes, 10),
			l.Gross.Plain(), l.Discount.Plain(), l.Commission.Plain(), l.OtherFees.Plain(), l.NetRevenue.Plain(),
			l.FoodCost.Plain(), l.Packaging.Plain(), l.OtherDirect.Plain(), l.Contribution.Plain(),
			l.AvoidableShared.Plain(), l.BrandMargin.Plain(), l.FixedShared.Plain(), l.NetProfit.Plain(),
			l.ProfitPerOrder.Plain(), dropped, string(r.Currency)}
	}
	for _, l := range r.Lines {
		if err := out.Write(row(l)); err != nil {
			return err
		}
	}
	if r.Unallocated != 0 {
		blank := make([]string, len(header))
		blank[0], blank[1], blank[17], blank[20] = r.Period, "Unallocated shared costs", (-r.Unallocated).Plain(), string(r.Currency)
		if err := out.Write(blank); err != nil {
			return err
		}
	}
	if err := out.Write(row(r.Total)); err != nil {
		return err
	}
	out.Flush()
	return out.Error()
}

// cell stops a brand name that begins with a formula character being run as a
// formula when the file is opened in a spreadsheet.
func cell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}
