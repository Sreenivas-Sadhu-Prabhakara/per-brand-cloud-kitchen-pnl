// Package pnl works out a monthly profit and loss for each virtual brand that
// shares one cloud kitchen: revenue net of what the aggregators keep, the
// brand's own direct costs, and a share of the kitchen's rent, labour and prep
// costs allocated by a driver the owner chooses. It then says, brand by brand,
// whether dropping it would raise or lower the kitchen's profit.
//
// Every amount is an integer number of minor units (paise or centavos). No
// currency arithmetic in this package goes through a binary float.
package pnl

import (
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
)

// Money is an amount in minor units: paise for INR, centavos for PHP.
type Money int64

// Currency decides the symbol and digit grouping used when an amount is shown.
// It has no effect on any calculation.
type Currency string

const (
	INR Currency = "INR"
	PHP Currency = "PHP"
)

// ParseCurrency accepts the two currencies the tool is built for.
func ParseCurrency(raw string) (Currency, error) {
	switch Currency(strings.ToUpper(strings.TrimSpace(raw))) {
	case INR, "":
		return INR, nil
	case PHP:
		return PHP, nil
	}
	return "", fmt.Errorf("%q is not a currency this tool knows: use INR or PHP", raw)
}

// Symbol is the sign written before an amount.
func (c Currency) Symbol() string {
	if c == PHP {
		return "₱"
	}
	return "₹"
}

// ParseMoney reads an amount typed by a person — "12,34,567.5", "₹ 1,200",
// "-40" — into minor units exactly. More than two decimal places is refused
// rather than rounded, so nothing is silently lost.
func ParseMoney(raw string) (Money, error) {
	s := strings.TrimSpace(raw)
	for _, junk := range []string{"₹", "₱", "Rs.", "Rs", "PHP", "INR", ",", " ", "_"} {
		s = strings.ReplaceAll(s, junk, "")
	}
	if s == "" {
		return 0, nil
	}
	negative := false
	if s[0] == '-' || s[0] == '+' {
		negative = s[0] == '-'
		s = s[1:]
	}
	whole, frac, hasPoint := strings.Cut(s, ".")
	if whole == "" && (!hasPoint || frac == "") {
		return 0, fmt.Errorf("%q is not an amount", raw)
	}
	if len(frac) > 2 {
		return 0, fmt.Errorf("%q has more than two decimal places", raw)
	}
	for _, r := range whole + frac {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("%q is not an amount", raw)
		}
	}
	for len(frac) < 2 {
		frac += "0"
	}
	if whole == "" {
		whole = "0"
	}
	units, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || units > (1<<62)/100 {
		return 0, fmt.Errorf("%q is too large", raw)
	}
	cents, _ := strconv.ParseInt(frac, 10, 64)
	value := Money(units*100 + cents)
	if negative {
		value = -value
	}
	return value, nil
}

// Plain is the amount with two decimals and no grouping, as typed into a form.
func (m Money) Plain() string {
	sign := ""
	v := int64(m)
	if v < 0 {
		sign, v = "-", -v
	}
	return fmt.Sprintf("%s%d.%02d", sign, v/100, v%100)
}

// Format writes the amount for a person: Indian lakh/crore grouping for INR
// (₹12,34,567.50), thousands grouping for PHP (₱1,234,567.50).
func (m Money) Format(c Currency) string {
	sign := ""
	v := int64(m)
	if v < 0 {
		sign, v = "-", -v
	}
	return fmt.Sprintf("%s%s%s.%02d", sign, c.Symbol(), group(strconv.FormatInt(v/100, 10), c), v%100)
}

func group(digits string, c Currency) string {
	if len(digits) <= 3 {
		return digits
	}
	head, tail := digits[:len(digits)-3], digits[len(digits)-3:]
	step := 3
	if c == INR {
		step = 2
	}
	var parts []string
	for len(head) > step {
		parts = append([]string{head[len(head)-step:]}, parts...)
		head = head[:len(head)-step]
	}
	parts = append([]string{head}, parts...)
	return strings.Join(parts, ",") + "," + tail
}

// Rate is a percentage held in basis points: 2250 is 22.50 per cent.
type Rate int64

// ParseRate reads "22.5" or "22.5%" as 2250 basis points, refusing more than
// two decimal places and anything outside 0–100 per cent.
func ParseRate(raw string) (Rate, error) {
	s := strings.TrimSuffix(strings.TrimSpace(raw), "%")
	m, err := ParseMoney(s) // same shape: an exact decimal with two places
	if err != nil {
		return 0, fmt.Errorf("%q is not a percentage", raw)
	}
	r := Rate(m)
	if err := r.Validate(); err != nil {
		return 0, err
	}
	return r, nil
}

// Validate keeps a rate between nought and a hundred per cent.
func (r Rate) Validate() error {
	if r < 0 || r > 10000 {
		return fmt.Errorf("a rate of %s%% is outside 0–100%%", Money(r).Plain())
	}
	return nil
}

// String writes the rate as a percentage, "22.50%".
func (r Rate) String() string { return Money(r).Plain() + "%" }

// Of applies the rate to an amount, rounding half away from zero to the
// nearest minor unit.
func (r Rate) Of(m Money) Money { return mulDivRound(m, int64(r), 10000) }

// mulDivRound returns a*b/d rounded half away from zero, through big.Int so a
// large amount times a large weight cannot overflow.
func mulDivRound(a Money, b, d int64) Money {
	if d == 0 {
		return 0
	}
	n := new(big.Int).Mul(big.NewInt(int64(a)), big.NewInt(b))
	den := big.NewInt(d)
	q, rem := new(big.Int).QuoRem(n, den, new(big.Int))
	twice := new(big.Int).Abs(rem)
	twice.Lsh(twice, 1)
	if twice.Cmp(new(big.Int).Abs(den)) >= 0 {
		if (n.Sign() < 0) != (den.Sign() < 0) {
			q.Sub(q, big.NewInt(1))
		} else {
			q.Add(q, big.NewInt(1))
		}
	}
	return Money(q.Int64())
}

// ErrNoWeight is returned when every weight for an allocation is nought, so
// there is nothing to share the amount by.
var ErrNoWeight = errors.New("every weight is zero")

// Allocate splits amount across the weights in proportion, by the largest
// remainder method: each share is rounded down, and the minor units left over
// go one at a time to the shares that lost the most in rounding (the earlier
// one on a tie). The shares always add back to exactly amount.
func Allocate(amount Money, weights []int64) ([]Money, error) {
	if amount < 0 {
		return nil, errors.New("a cost to allocate cannot be negative")
	}
	total := big.NewInt(0)
	for _, w := range weights {
		if w < 0 {
			return nil, errors.New("an allocation weight cannot be negative")
		}
		total.Add(total, big.NewInt(w))
	}
	if total.Sign() == 0 {
		return nil, ErrNoWeight
	}
	shares := make([]Money, len(weights))
	remainders := make([]*big.Int, len(weights))
	var given Money
	for i, w := range weights {
		n := new(big.Int).Mul(big.NewInt(int64(amount)), big.NewInt(w))
		q, r := new(big.Int).QuoRem(n, total, new(big.Int))
		shares[i] = Money(q.Int64())
		remainders[i] = r
		given += shares[i]
	}
	for left := amount - given; left > 0; left-- {
		best := -1
		for i := range remainders {
			if weights[i] == 0 {
				continue
			}
			if best < 0 || remainders[i].Cmp(remainders[best]) > 0 {
				best = i
			}
		}
		shares[best]++
		remainders[best] = big.NewInt(-1) // one extra unit per share at most
	}
	return shares, nil
}
