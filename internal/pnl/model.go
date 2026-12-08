package pnl

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Kitchen is everything the tool stores: one physical kitchen, the virtual
// brands it cooks for, and a month of figures at a time.
type Kitchen struct {
	Name     string   `json:"name"`
	Currency Currency `json:"currency"`
	Brands   []Brand  `json:"brands"`
	Months   []Month  `json:"months"`
}

// Brand is one virtual brand — a menu listed on the aggregators under its own
// name, cooked in the shared kitchen.
type Brand struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Month holds one calendar month's figures: what each brand sold and spent on
// its own account, and the costs the brands share.
type Month struct {
	Period  string       `json:"period"` // YYYY-MM
	Entries []BrandMonth `json:"entries"`
	Pools   []CostPool   `json:"pools"`
}

// BrandMonth is one brand's own side of a month. A brand with no entry in a
// month did not trade that month and takes no share of anything.
type BrandMonth struct {
	BrandID string      `json:"brandId"`
	Sales   []SalesLine `json:"sales"`
	// PrepMinutes is the kitchen time the brand used in the month — usually
	// orders multiplied by the average minutes of prep and cooking per order.
	// It only matters to pools allocated by prep time.
	PrepMinutes int64 `json:"prepMinutes"`
	FoodCost    Money `json:"foodCost"`
	Packaging   Money `json:"packaging"`
	// OtherDirect is any cost that belongs to this brand alone: its own ads,
	// a chef hired only for it, its listing fees.
	OtherDirect Money `json:"otherDirect"`
}

// SalesLine is one channel's sales for a brand in a month: one aggregator, or
// the brand's own direct orders.
type SalesLine struct {
	Channel string `json:"channel"`
	Orders  int64  `json:"orders"`
	// Gross is menu-price sales before any discount, excluding GST/VAT.
	Gross Money `json:"gross"`
	// Discount is the part of promotions the brand itself funded.
	Discount Money `json:"discount"`
	// CommissionRate is the aggregator's commission, as agreed in the brand's
	// contract with it. A direct channel carries nought.
	CommissionRate Rate `json:"commissionRate"`
	// CommissionOnGross charges the commission on Gross; otherwise it is
	// charged on Gross less Discount. Contracts differ — check yours.
	CommissionOnGross bool `json:"commissionOnGross"`
	// OtherFees is anything else the aggregator deducted in its payout
	// statement: payment-gateway fees, ads billed through it, tax on its fees
	// that the business cannot claim back, penalties.
	OtherFees Money `json:"otherFees"`
}

// Driver is the basis on which a shared cost is split between brands.
type Driver string

const (
	ByOrders     Driver = "orders"      // share of orders across all channels
	ByPrepTime   Driver = "prep_time"   // share of prep minutes
	ByNetRevenue Driver = "net_revenue" // share of revenue after aggregator deductions
	Equally      Driver = "equal"       // the same to every brand that traded
	ByManual     Driver = "manual"      // weights typed in by the owner
)

// Drivers lists every driver in the order the interface offers them.
func Drivers() []Driver { return []Driver{ByOrders, ByPrepTime, ByNetRevenue, Equally, ByManual} }

// Label is the driver's name in plain words.
func (d Driver) Label() string {
	switch d {
	case ByOrders:
		return "Order share"
	case ByPrepTime:
		return "Prep time"
	case ByNetRevenue:
		return "Net revenue share"
	case Equally:
		return "Equal split"
	case ByManual:
		return "Manual weights"
	}
	return string(d)
}

// CostPool is one shared cost for the month: the rent, the kitchen staff's
// wages, gas and electricity, the commissary's prep team.
type CostPool struct {
	Name   string `json:"name"`
	Amount Money  `json:"amount"`
	Driver Driver `json:"driver"`
	// Avoidable marks a cost that would shrink by the brand's share if that
	// brand stopped — the hourly staff who cook only to its orders, metered
	// gas. Rent, the head chef and the internet line are not avoidable by
	// dropping one brand: they stay, and fall on the brands that are left.
	Avoidable bool `json:"avoidable"`
	// Weights is used only by the manual driver: brand ID to weight. The
	// weights are relative; they need not add to a hundred.
	Weights map[string]int64 `json:"weights,omitempty"`
}

var periodPattern = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)

// ValidPeriod checks a month key is YYYY-MM.
func ValidPeriod(p string) error {
	if !periodPattern.MatchString(p) {
		return fmt.Errorf("%q is not a month: write it as YYYY-MM, e.g. 2026-11", p)
	}
	return nil
}

// New is an empty kitchen.
func New() *Kitchen { return &Kitchen{Currency: INR, Brands: []Brand{}, Months: []Month{}} }

// Normalise fills nil slices and keeps brands and months in a stable order, so
// the data file and the interface never see a null list.
func (k *Kitchen) Normalise() {
	if k.Currency == "" {
		k.Currency = INR
	}
	if k.Brands == nil {
		k.Brands = []Brand{}
	}
	if k.Months == nil {
		k.Months = []Month{}
	}
	for i := range k.Months {
		k.Months[i].normalise()
	}
	sort.Slice(k.Months, func(i, j int) bool { return k.Months[i].Period < k.Months[j].Period })
}

func (m *Month) normalise() {
	if m.Entries == nil {
		m.Entries = []BrandMonth{}
	}
	if m.Pools == nil {
		m.Pools = []CostPool{}
	}
	for i := range m.Entries {
		if m.Entries[i].Sales == nil {
			m.Entries[i].Sales = []SalesLine{}
		}
	}
}

// Brand finds a brand by ID.
func (k *Kitchen) Brand(id string) (Brand, bool) {
	for _, b := range k.Brands {
		if b.ID == id {
			return b, true
		}
	}
	return Brand{}, false
}

// Month finds a month by period.
func (k *Kitchen) Month(period string) (Month, bool) {
	for _, m := range k.Months {
		if m.Period == period {
			return m, true
		}
	}
	return Month{}, false
}

// Slug makes a brand ID from its name: lower case, letters and digits joined
// by hyphens.
func Slug(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimSuffix(b.String(), "-")
}

// PutBrand adds a brand or renames an existing one. A new brand with no ID gets
// one made from its name.
func (k *Kitchen) PutBrand(in Brand) (Brand, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.ID = strings.TrimSpace(in.ID)
	if in.Name == "" {
		return Brand{}, fmt.Errorf("a brand needs a name")
	}
	if len(in.Name) > 80 {
		return Brand{}, fmt.Errorf("a brand name can be at most 80 characters")
	}
	for _, b := range k.Brands {
		if b.ID != in.ID && strings.EqualFold(b.Name, in.Name) {
			return Brand{}, fmt.Errorf("there is already a brand called %q", b.Name)
		}
	}
	if in.ID != "" {
		for i, b := range k.Brands {
			if b.ID == in.ID {
				k.Brands[i].Name = in.Name
				return k.Brands[i], nil
			}
		}
		return Brand{}, fmt.Errorf("no brand has the ID %q", in.ID)
	}
	base := Slug(in.Name)
	if base == "" {
		base = "brand"
	}
	id := base
	for n := 2; ; n++ {
		if _, taken := k.Brand(id); !taken {
			break
		}
		id = fmt.Sprintf("%s-%d", base, n)
	}
	in.ID = id
	k.Brands = append(k.Brands, in)
	return in, nil
}

// RemoveBrand deletes a brand that has no figures in any month. A brand with
// history is refused: deleting it would quietly rewrite every past month's
// allocation.
func (k *Kitchen) RemoveBrand(id string) error {
	for _, m := range k.Months {
		for _, e := range m.Entries {
			if e.BrandID == id {
				return fmt.Errorf("that brand has figures in %s; remove it from those months first", m.Period)
			}
		}
	}
	for i, b := range k.Brands {
		if b.ID == id {
			k.Brands = append(k.Brands[:i], k.Brands[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("no brand has the ID %q", id)
}

// Validate checks a month against the kitchen's brands before it is saved.
func (k *Kitchen) Validate(m Month) error {
	if err := ValidPeriod(m.Period); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, e := range m.Entries {
		b, ok := k.Brand(e.BrandID)
		if !ok {
			return fmt.Errorf("%s: no brand has the ID %q", m.Period, e.BrandID)
		}
		if seen[e.BrandID] {
			return fmt.Errorf("%s: %s is entered twice", m.Period, b.Name)
		}
		seen[e.BrandID] = true
		if e.PrepMinutes < 0 {
			return fmt.Errorf("%s: prep minutes cannot be negative", b.Name)
		}
		for name, v := range map[string]Money{"food cost": e.FoodCost, "packaging": e.Packaging, "other direct cost": e.OtherDirect} {
			if v < 0 {
				return fmt.Errorf("%s: %s cannot be negative", b.Name, name)
			}
		}
		for _, s := range e.Sales {
			label := b.Name + ", " + strings.TrimSpace(s.Channel)
			if strings.TrimSpace(s.Channel) == "" {
				return fmt.Errorf("%s: every sales line needs a channel name", b.Name)
			}
			if s.Orders < 0 || s.Gross < 0 || s.Discount < 0 || s.OtherFees < 0 {
				return fmt.Errorf("%s: orders, sales, discounts and fees cannot be negative", label)
			}
			if s.Discount > s.Gross {
				return fmt.Errorf("%s: the discount is larger than the gross sales", label)
			}
			if err := s.CommissionRate.Validate(); err != nil {
				return fmt.Errorf("%s: %w", label, err)
			}
		}
	}
	for _, p := range m.Pools {
		name := strings.TrimSpace(p.Name)
		if name == "" {
			return fmt.Errorf("%s: every shared cost needs a name", m.Period)
		}
		if p.Amount < 0 {
			return fmt.Errorf("%s: %s cannot be negative", m.Period, name)
		}
		known := false
		for _, d := range Drivers() {
			known = known || d == p.Driver
		}
		if !known {
			return fmt.Errorf("%s: %q is not an allocation driver", name, p.Driver)
		}
		for id, w := range p.Weights {
			if w < 0 {
				return fmt.Errorf("%s: a weight cannot be negative", name)
			}
			if !seen[id] {
				return fmt.Errorf("%s: a weight is set for %q, which has no figures this month", name, id)
			}
		}
	}
	return nil
}

// PutMonth saves a month, replacing any already held for the same period.
func (k *Kitchen) PutMonth(m Month) error {
	m.normalise()
	for i := range m.Pools {
		m.Pools[i].Name = strings.TrimSpace(m.Pools[i].Name)
		if m.Pools[i].Driver != ByManual {
			m.Pools[i].Weights = nil
		}
	}
	for i := range m.Entries {
		for j := range m.Entries[i].Sales {
			m.Entries[i].Sales[j].Channel = strings.TrimSpace(m.Entries[i].Sales[j].Channel)
		}
	}
	if err := k.Validate(m); err != nil {
		return err
	}
	for i := range k.Months {
		if k.Months[i].Period == m.Period {
			k.Months[i] = m
			return nil
		}
	}
	k.Months = append(k.Months, m)
	k.Normalise()
	return nil
}

// RemoveMonth deletes a month's figures.
func (k *Kitchen) RemoveMonth(period string) bool {
	for i := range k.Months {
		if k.Months[i].Period == period {
			k.Months = append(k.Months[:i], k.Months[i+1:]...)
			return true
		}
	}
	return false
}

// StartMonth begins a new month from an earlier one: the same brands and
// channels with the same commission rates, and the same shared costs, with
// every sales and cost figure for the brands set back to nought. Rent and wages
// rarely change month to month; sales always do.
func (k *Kitchen) StartMonth(from, to string) (Month, error) {
	if err := ValidPeriod(to); err != nil {
		return Month{}, err
	}
	if _, exists := k.Month(to); exists {
		return Month{}, fmt.Errorf("%s already has figures", to)
	}
	src, ok := k.Month(from)
	if !ok {
		return Month{}, fmt.Errorf("there are no figures for %s to start from", from)
	}
	out := Month{Period: to, Entries: []BrandMonth{}, Pools: []CostPool{}}
	for _, e := range src.Entries {
		fresh := BrandMonth{BrandID: e.BrandID, Sales: []SalesLine{}}
		for _, s := range e.Sales {
			fresh.Sales = append(fresh.Sales, SalesLine{Channel: s.Channel, CommissionRate: s.CommissionRate, CommissionOnGross: s.CommissionOnGross})
		}
		out.Entries = append(out.Entries, fresh)
	}
	for _, p := range src.Pools {
		cp := p
		if p.Weights != nil {
			cp.Weights = map[string]int64{}
			for id, w := range p.Weights {
				cp.Weights[id] = w
			}
		}
		out.Pools = append(out.Pools, cp)
	}
	if err := k.PutMonth(out); err != nil {
		return Month{}, err
	}
	return out, nil
}
