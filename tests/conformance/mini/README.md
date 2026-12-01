# The mini suite

A model small enough to check every answer by hand. All names are made
up.

## Sales

| SaleID | OrderDate  | ShipDate   | ProductKey | StoreKey | Qty | Amount | Cost |
|-------:|------------|------------|-----------:|---------:|----:|-------:|-----:|
| 1 | 2023-01-15 | 2023-01-20 | 1 | 1 | 2 | 20 | 12 |
| 2 | 2023-02-10 | 2023-02-12 | 2 | 1 | 1 | 25 | 15 |
| 3 | 2023-03-05 | 2023-04-02 | 1 | 2 | 5 | 50 | 30 |
| 4 | 2023-12-20 | 2024-01-03 | 3 | 2 | 3 | 24 | 10 |
| 5 | 2024-01-10 | 2024-01-11 | 2 | 2 | 2 | 50 | 30 |
| 6 | 2024-02-14 | 2024-02-20 | 1 | 1 | 1 | 10 | 6 |
| 7 | 2024-03-01 | 2024-03-02 | 3 | 1 | 4 | 32 | 12 |
| 8 | 2024-03-15 | 2024-03-18 | 2 | 2 | 0 | (blank) | (blank) |
| 9 | 2024-03-20 | 2024-03-22 | **9** | 1 | 1 | 7 | 3 |

Product key 9 does not exist, so row 9 belongs to the blank member.

**Product:** 1 Widget/Hardware/10, 2 Gadget/Hardware/25, 3 Manual/Books/8,
4 Poster/Decor/(blank price; no sales).
**Store:** 1 Alderton/North, 2 Birchfield/South, 3 Cedarholm/East (no sales).
**Date:** every day of 2023 and 2024 (731 rows), marked as the date table.
Order date is the active relationship and ship date the inactive one.

## Totals worth knowing

| Slice | Amount | Cost | Qty | Rows |
|-------|-------:|-----:|----:|-----:|
| All | 218 | 118 | 19 | 9 |
| North (store 1: rows 1,2,6,7,9) | 94 | 48 | 9 | 5 |
| South (store 2: rows 3,4,5,8) | 124 | 70 | 10 | 4 |
| Hardware (rows 1,2,3,5,6,8) | 155 | | | |
| Books (rows 4,7) | 56 | | | |
| Widget / Gadget / Manual | 80 / 75 / 56 | | | |
| Order year 2023 / 2024 | 119 / 99 | | | |
| Ship year 2023 / 2024 | 95 / 123 | | | |
| Order months 2024: Jan / Feb / Mar | 50 / 10 / 39 | | | |

Some cases worked through:

- **CTX-006** `SUMX(Product, [Total])` = 80 + 75 + 56 + blank = 211. The
  orphan row's 7 is not attributed to any product row.
- **CTX-008** a calculated column `SUM(Sales[Amount])` without context
  transition is 218 on each of the 4 product rows: 872.
- **FLT-001** North share = 94 / 218 = 0.431193, South = 124 / 218 = 0.568807.
- **TIM-004** previous month for April 2024 is all of March 2024
  (whole-month rule, SPEC 8.3): 32 + 7 = 39.
- **TIM-008** three months back from February 2024 covers December 2023
  to February 2024: 24 + 50 + 10 = 84.
- **RLT-001** quantity times list price: 20+25+50+24+50+10+32+0 = 211; the
  orphan row's RELATED price is blank, and blank times 1 is blank.
- **ITR-006** row 8 divides a blank amount by a zero quantity, which is
  `DIV0`, so the whole `MAXX` fails.
