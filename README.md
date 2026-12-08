# Per-Brand Cloud-Kitchen P&L

A free, single-binary tool for cloud kitchens running several virtual brands out of one kitchen. It takes each brand's revenue **net of what the aggregators keep**, allocates the shared rent, labour and prep costs by **a driver you choose** (order share, prep time, net revenue, equal split or manual weights), and gives a **monthly per-brand contribution with a keep/kill view** — including what the kitchen's profit would be if each brand were dropped.

Part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/) — free, open-source tools for micro and small businesses in India and the Philippines. Explainer: <https://sreenivas-sadhu-prabhakara.github.io/per-brand-cloud-kitchen-pnl/>

## What it does

A cloud kitchen with four brands has one rent, one team and one gas bill. Its books say whether the kitchen made money; they do not say which brand made it, or which brand is hiding a loss inside a profitable kitchen. This tool:

- Works out each brand's **net revenue** per channel — gross sales less the discounts the brand funded, the aggregator's commission (on gross, or on gross less discount, per your contract) and any other payout deductions.
- Subtracts each brand's **own direct costs** — food cost, packaging, its own ads or staff — to give its **contribution**.
- Splits each **shared cost** by the driver you pick for it, by the largest-remainder method so the brand shares add back to the cost exactly.
- Separates shared costs into **avoidable** (would go with the brand: hourly packers, metered gas) and **fixed** (stay anyway: rent, salaried staff), giving each brand's **brand margin** — what the kitchen loses without it — and its fully loaded **net profit**.
- Reads each brand as **Keep**, **Fix, don't kill** (fully loaded loss but positive brand margin: closing it shifts its rent onto the others and lowers kitchen profit) or **Kill candidate** (does not cover even the costs that would go with it).
- **Re-runs the month without each brand** in turn: the kitchen's profit afterwards, and how much more fixed cost each remaining brand carries.
- Shows a **trend** across months, starts a new month from the last one (same brands, channels, rates and shared costs; sales at zero) and exports each month as **CSV**.

### Worked example (shipped with the tool; every figure invented)

```
                         Biryani House   Salad Bowls   Dessert Box       Kitchen
Net revenue                  5,79,480.00   2,35,325.00     83,737.50   8,98,542.50
Contribution                 3,00,980.00     67,725.00      4,737.50   3,73,442.50
Brand margin                 2,54,493.87     46,810.92     -5,862.29   2,95,442.50
Net profit                     76,952.55    -29,573.38    -36,936.67     10,442.50
Verdict                             Keep  Fix, don't kill  Kill candidate
```

Close Salad Bowls and the kitchen falls from ₹10,442.50 to −₹36,368.42. Close Dessert Box and it rises to ₹16,304.79.

## Who it's for

Cloud-kitchen and dark-kitchen operators in India and the Philippines running two or more virtual brands — on Swiggy and Zomato, GrabFood and foodpanda, or direct — and restaurants that have added a delivery-only brand on the side.

## The rules it implements

There is **no statutory rule** behind a per-brand P&L; this is management accounting. These are the calculation rules the tool implements, all covered by tests in `internal/pnl`:

| Rule | How it is implemented |
| --- | --- |
| Money is exact | Integer paise/centavos (`Money`), percentages as basis points (`Rate`); no binary floats in any currency arithmetic |
| Commission | `rate × (gross − brand-funded discount)` by default, or `rate × gross` per channel line; rounded half away from zero to the minor unit |
| Net revenue | gross − brand-funded discount − commission − other aggregator fees |
| Shared-cost allocation | Proportional to the chosen driver (orders, prep minutes, net revenue, equal, manual weights), largest-remainder rounding so shares sum exactly to the cost |
| Brand margin (keep/kill number) | contribution − allocated avoidable shared costs |
| Net profit | brand margin − allocated fixed shared costs |
| Verdict | Keep if net profit ≥ 0; Fix if net profit < 0 and brand margin > 0; Kill if brand margin ≤ 0 |
| Drop-one re-run | Brand removed; each avoidable pool reduced by the share it carried; every remaining pool re-allocated over the brands left. Change in kitchen profit = −brand margin |
| Unallocatable costs | A pool whose driver is zero for every brand is reported and still deducted from kitchen profit |

Sales are entered **excluding GST/VAT**, as aggregator payout statements show them. No commission rate, fee or tax rate is built in — you enter what your own contracts and statements say.

## Install and run

Go 1.25 or later; standard library only.

```sh
git clone https://github.com/Sreenivas-Sadhu-Prabhakara/per-brand-cloud-kitchen-pnl
cd per-brand-cloud-kitchen-pnl
go build -o per-brand-cloud-kitchen-pnl .
./per-brand-cloud-kitchen-pnl                       # http://127.0.0.1:8080/
./per-brand-cloud-kitchen-pnl -addr 127.0.0.1:8137 -data ~/kitchen.json

go test ./...                                         # tests
```

Open **Brands & settings** and load the example kitchen to try it, or add your brands, start a month and enter its figures.

Data lives in one JSON file (`-data`, default `./per-brand-cloud-kitchen-pnl-data.json`), written atomically with owner-only permissions. The tool binds to loopback and makes no outbound network call.

## Scope and accuracy

- **A planning aid, not accounts.** The verdicts are only as good as the drivers you pick and the avoidable/fixed flags you set. Allocating rent by orders rather than prep time can flip a verdict; try both.
- **It does not** read or import aggregator payout statements, reconcile payouts against bank receipts, or compute GST, VAT, TDS/TCS or income tax. Tax on aggregator commission that you cannot claim back can be entered as an "other fee"; check current rules with your accountant.
- **Prep time** is entered as total kitchen minutes per brand per month (orders × your average minutes per order); the tool does not time orders.
- **Avoidable costs** are assumed to shrink in proportion to the brand's share. Real costs are lumpier (you cannot let go of half a packer); treat the drop-one re-run as a first estimate.
- **One kitchen per data file.** For several kitchens, run with a separate `-data` file each.
- **Currency** (INR or PHP) changes only how amounts are displayed.
- The example kitchen's names, sales, rates and costs are invented and do not describe any real business or any aggregator's actual terms.

## Licence

MIT — see [LICENSE](LICENSE).
