package pnl

// Example is a made-up three-brand kitchen with two months of figures, for
// trying the tool before typing in your own. Every number in it is invented.
func Example() *Kitchen {
	k := New()
	k.Name = "Example kitchen (invented figures)"
	k.Brands = []Brand{
		{ID: "biryani-house", Name: "Biryani House"},
		{ID: "salad-bowls", Name: "Salad Bowls"},
		{ID: "dessert-box", Name: "Dessert Box"},
	}
	rs := func(rupees int64) Money { return Money(rupees * 100) }
	line := func(ch string, orders, gross, disc int64, rate Rate, fees int64) SalesLine {
		return SalesLine{Channel: ch, Orders: orders, Gross: rs(gross), Discount: rs(disc), CommissionRate: rate, OtherFees: rs(fees)}
	}
	pools := func() []CostPool {
		return []CostPool{
			{Name: "Rent", Amount: rs(90000), Driver: ByPrepTime},
			{Name: "Salaried kitchen staff", Amount: rs(165000), Driver: ByPrepTime},
			{Name: "Hourly packers and dispatch", Amount: rs(36000), Driver: ByOrders, Avoidable: true},
			{Name: "Gas and electricity", Amount: rs(42000), Driver: ByPrepTime, Avoidable: true},
			{Name: "Manager and POS software", Amount: rs(30000), Driver: Equally},
		}
	}
	k.Months = []Month{
		{
			Period: "2026-10",
			Entries: []BrandMonth{
				{BrandID: "biryani-house", PrepMinutes: 30600, FoodCost: rs(242000), Packaging: rs(25500), Sales: []SalesLine{
					line("Swiggy", 1350, 405000, 20250, 2200, 8100),
					line("Zomato", 1050, 315000, 15750, 2400, 6300),
					line("Direct", 150, 45000, 0, 0, 0),
				}},
				{BrandID: "salad-bowls", PrepMinutes: 13500, FoodCost: rs(142500), Packaging: rs(21000), OtherDirect: rs(15000), Sales: []SalesLine{
					line("Swiggy", 950, 237500, 23750, 2200, 4750),
					line("Zomato", 550, 137500, 13750, 2500, 2750),
				}},
				{BrandID: "dessert-box", PrepMinutes: 4400, FoodCost: rs(49500), Packaging: rs(13200), OtherDirect: rs(8000), Sales: []SalesLine{
					line("Swiggy", 770, 115500, 17325, 2200, 2310),
					line("Zomato", 330, 49500, 7425, 2500, 990),
				}},
			},
			Pools: pools(),
		},
		{
			Period: "2026-11",
			Entries: []BrandMonth{
				{BrandID: "biryani-house", PrepMinutes: 31800, FoodCost: rs(252000), Packaging: rs(26500), Sales: []SalesLine{
					line("Swiggy", 1400, 420000, 21000, 2200, 8400),
					line("Zomato", 1100, 330000, 16500, 2400, 6600),
					line("Direct", 150, 45000, 0, 0, 0),
				}},
				{BrandID: "salad-bowls", PrepMinutes: 12600, FoodCost: rs(133000), Packaging: rs(19600), OtherDirect: rs(15000), Sales: []SalesLine{
					line("Swiggy", 900, 225000, 22500, 2200, 4500),
					line("Zomato", 500, 125000, 12500, 2500, 2500),
				}},
				{BrandID: "dessert-box", PrepMinutes: 4000, FoodCost: rs(45000), Packaging: rs(12000), OtherDirect: rs(22000), Sales: []SalesLine{
					line("Swiggy", 700, 105000, 26250, 2200, 2100),
					line("Zomato", 300, 45000, 11250, 2500, 900),
				}},
			},
			Pools: pools(),
		},
	}
	k.Normalise()
	return k
}
