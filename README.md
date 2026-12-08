# Dye House Recipe & Batch-Lot Manager

A free, single-binary recipe book for small dye houses. It stores recipes (dye %, auxiliaries, liquor ratio, temperature and time) and generates batch cards for any weight of goods. It logs what was actually weighed and run against the target, and finds the recipe for a reordered shade by **CIEDE2000** colour difference.

Part of **[Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/)**, free open-source tools for micro and small businesses in India and the Philippines. Explainer: <https://sreenivas-sadhu-prabhakara.github.io/dye-house-recipe-batch-lot-manager/>

## What it does

- **Recipe book.** Lines dosed in % on weight of fabric (`owf`) or grams per litre (`gpl`), liquor ratio 1:N, process steps (°C, minutes, pH), buyer, shade card reference, and the approved standard as L\*a\*b\* or a screen swatch. Changing a recipe creates a new version, and every lot keeps a snapshot of the version and prices it was issued with.
- **Batch cards.** Scale a recipe to any lot weight. The card gives bath volume, the weight of every chemical (g under 1 kg, kg above), cost at your prices, GST/VAT at the rate on your invoice, and cost per kg of goods. Issuing a card numbers the lot (`LOT-2026-0001`) and logs it.
- **Actual against target.** Record weighed amounts, bath volume, step temperatures and times, shading additions, and the result shade. Deviations outside your tolerances are flagged. The shade gets a pass or fail in ΔE00, and the lot is marked right first time or not.
- **What the lot received.** Weighed amounts plus additions are converted back into the recipe's units. One click saves them as the recipe's next version.
- **Shade search.** Search by L\*a\*b\* reading or screen colour, with words and substrate. Recipes are ranked by ΔE00 against the standard *and every approved lot*, and each shows its right-first-time rate.
- **Chemical screening.** Each chemical carries the CAS numbers from its SDS (check digit verified) and the ZDHC MRSL conformance level its supplier declared. A recipe that uses a substance on your own restricted list cannot be issued.

## Who it's for

Small dye houses, process houses, hand-dyers and printing units in India and the Philippines. It is for any business where the master dyer's notebook is the only copy of what makes a shade.

## The named rules it implements

| Rule | Source | How the tool uses it |
| --- | --- | --- |
| CIELAB colour space (D65) | CIE 1976 L\*a\*b\*, ISO/CIE 11664-4 | Standards, results and screen colours are compared in L\*a\*b\* |
| CIEDE2000 colour difference | CIE Publication 142-2001; ISO/CIE 11664-6 | Shade pass/fail and search ranking (kL = kC = kH = 1); tested against Sharma, Wu & Dalal (2005) pairs |
| CIE 1976 ΔE\*ab | CIE 1976 | Shown beside ΔE00 for reference |
| ZDHC MRSL and conformance levels 1–3 | ZDHC Manufacturing Restricted Substances List | Per-chemical declared level; house-required minimum warns; **no list shipped**, you copy in the version you are bound by |
| OEKO-TEX limit values / buyer RSL | OEKO-TEX; buyer contracts | Entries typed into your restricted list by CAS number; a match blocks issuing a lot; **no limit values shipped** |
| CAS Registry Number check digit | CAS | CAS numbers are validated on entry |
| GST on dyes and auxiliaries (India) | CGST Act, 2017 and state acts; HSN 3204 for synthetic organic colouring matter | Per-chemical rate from your invoice; **no rate shipped, check current rules** |
| VAT on purchases (Philippines) | National Internal Revenue Code, as amended | Same per-chemical rate field; label switches to VAT; **no rate shipped** |

House conventions (not rules), all editable with stated defaults: weighing ±2 %, bath volume ±5 %, temperature ±2 °C, time ±5 min, shade pass limit ΔE00 1.0.

## Install and run

Requires Go 1.25+, and nothing outside the standard library.

```sh
go build -o dye-house-recipe-batch-lot-manager .
./dye-house-recipe-batch-lot-manager                      # http://127.0.0.1:8080
./dye-house-recipe-batch-lot-manager -addr 127.0.0.1:8137 -data ~/dyehouse.json
go test ./...
```

Data lives in one JSON file (`-data`). It is written atomically with owner-only permissions, and nothing is ever sent anywhere. Weights are held as integer milligrams, bath volumes as millilitres, money as paise or centavos, and doses as exact four-place decimals. There are no binary floats in any quantity or money arithmetic. Only colour readings, which are measurements, are floats.

Layout: `internal/dye/` holds the pure logic with tests. `server.go` is the stdlib JSON API, `store.go` the atomic JSON file, `web/` the embedded UI, and `docs/` the Pages explainer.

## Scope and accuracy

- It is **not colour-matching software**. It does not predict a recipe from a target colour, and does not model dye build-up or substrate.
- It does not connect to a spectrophotometer or a dispensing system. Readings are typed in.
- Screen colours (sRGB → L\*a\*b\*, D65) are approximations of fabric and are always marked "≈". Approve on fabric under the buyer's light source.
- The chemical check knows only what you typed: the CAS numbers a supplier declared and the list you copied in. It cannot detect undeclared impurities and is **not** a ZDHC or OEKO-TEX certification.
- No tax rates are shipped. Enter the rate on your invoice and check the current rules. The tool computes per-line tax rounded to the paisa/centavo and files nothing.
- Shading additions not on the original card are expressed in % owf in "what the lot received".
- Single user, single machine. There is no multi-user locking beyond one process, and no CSV import/export (back up by copying the JSON file).
- Lot numbers run per calendar year of the lot date (`PREFIX-YYYY-NNNN`). A hand-typed lot number is accepted if unique.

## License

MIT. See [LICENSE](LICENSE).
