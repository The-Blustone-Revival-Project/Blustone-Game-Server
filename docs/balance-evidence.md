# Balance evidence

Use this record alongside the [balance guide](balance.md) when adjusting
[the shipped settings](../config/balance/). Each assessment applies to the
specific claim in its row. A value visible in a client table or screenshot
confirms what the client contained or displayed. The original server's
calculation can still be uncertain.

| Assessment | Meaning |
|---|---|
| Confirmed | A direct observation establishes the stated value. |
| Strong inference | Several observations point to the same interpretation. |
| Moderate inference | A pattern fits the observations, with plausible alternatives. |
| Weak inference | A nearby value or convention suggests a starting point. |
| Unconfirmed | No evidence supports this particular number yet. |
| Operator choice | An intentional setting for this server. Historical accuracy is not a goal for this setting. |

## Team level cap and progression

**Confirmed announcement.** The Blustone 2.5.9.0 Update Preview screenshot
announces a team level cap increase from 99 to 150. The separate dispatch
completion screenshot shows Team Level 109 in play, confirming progression
beyond 99. Neither image establishes the XP thresholds or level-up rewards.

**Player recollection.** The XP required for each successive team level
grew exponentially. No player reached team level 150 before the original
service ended. Based on the pace of play, the player estimates that reaching
150 would have taken about five years with regular fuel deliveries and
natural fuel recovery. The exact growth rate and per-level XP requirements
remain unconfirmed.

**Implemented estimate.** [Team levels](../internal/world/team_level.go)
keep ten 100-XP tutorial steps, then raise the cost by about 5.03% each step.
Four 45-fuel deliveries and 240 recovered fuel per day at 30 XP per 12 fuel
give 1,050 XP per day on average. At that pace 1,916,250 XP takes 1,825 days.
This estimate excludes bonus fuel, missed recovery and other game modes.
Individual hunter levels are independent.

## Searching Hunter

| Setting | Evidence and confidence |
|---|---|
| 30 ordinary positions, village to summit | Strong inference from the recorded Gameplay 1 sequence at 1:17â€“2:00. Joy precedes Locke at positions 21 and 22. |
| Area link | Confirmed in the native client. SetArea indexes nonempty `explore_id` values. The Hunter List uses GetPairArea with the ordinary search reference `id`, then checks IsClearArea. Unpaired hunters can appear on the map while absent from the list. |
| One hunter per area from Z001 through Z030 | Operator choice. Original pairings are unconfirmed. The client allows up to three uncleared areas in the list alongside cleared areas. Verify the resulting display on a stock client. |

## Daily Sign In Supply

Source A is the operator's original service screenshot (365 days signed
in, day 1 stamped). Source B is the revival screenshot (3 days signed in,
day 4 highlighted). The [configured calendar](../config/balance/daily-sign-in.json)
uses the original placement and amounts. Item IDs are inferred from icons
and verified against the local build 28010 item catalog. Neither screenshot
contains the original server's item IDs.

| Days | Reward | Assessment |
|---|---|---|
| 1, 8, 15, 22 | 10,000 rupees | Confirmed for 8, 15 and 22. Strong inference for day 1 under the stamp. |
| 2, 9, 16, 23 | 50, 60, 50, 60 free Manda | Amounts confirmed. Free balance is a strong inference. |
| 3, 10, 17, 24 | 150 fuel | Confirmed |
| 4, 18 and 11, 25 | 50 basic and 20 advanced toolboxes respectively | Quantities confirmed. Strong inference for item mapping. |
| 5, 19 and 6 | 8 helium capsules and 6 invitations respectively | Quantities confirmed. Strong inference for item mapping. |
| 12, 26 | 3 Metron crystals | Quantity confirmed. Strong inference for item mapping. |
| 13, 20, 27 | 3 burning, frozen and sparkling hearts respectively | Quantities confirmed. The labeled Secret Shop screenshot confirms the heart colors. |
| 7 | 2 two-star recruitment tickets (GC7) | Quantity confirmed. Strong inference from green scroll. |
| 14 | 1 ten-plus-one coupon (GC10) | Quantity confirmed. Strong inference from bundled scrolls. |
| 21, 28 | 1 three-star selection (GC9), 1 four-star selection (GC12) | Quantities confirmed. Strong inference from blue and pink selection art. |

The 28-cell layout is confirmed. Local 08:00 timing and repeating after day 28
are operator choices. Source B shows smaller Manda and ticket artwork.
The supplied UI_ITEM.jet confirms 150Ã—150 variants for all five icons.
The same pack also contains 150Ã—150 versions of IT_HQ, IT_3HQ and IT_4HQ.
Using the full-size variants throughout the shared catalog and recruitment
mileage bar is an operator choice. Client rendering awaits live verification.

## Guild chat fuel requests

| Claim | Assessment | Evidence or reasoning |
|---|---|---|
| One request daily, up to five helpers, 60 total fuel, zero cost to helpers | Confirmed | Original in-game help in all five languages, article `CONTENTS13_4` (Fuel Requests and Helping), `HELP_DATA` in `UI_CSV.jet`. |
| 12 fuel for each individual helper | Strong inference | The native guild constructor initializes `GetMaxSupportCount` and `GetSupportFuelCount` backing fields to 5 and 12. Five equal credits account for the documented 60. No original server transaction confirms how it split the total. |
| Immediate credit, Local 08:00 expiry and reset, credit beyond passive regeneration capacity | Operator choice | The help does not establish settlement timing, time zone, request lifetime or overflow behavior. |

The recovered client analysis is recorded in the community server notes
`docs/guild-fuel-help-and-refresh-native-2026-10-23.md` and
`docs/guild-fuel-constructor-defaults-native-2026-10-13.md`.
The 10 contribution points awarded to a helper are separate from the
requester's fuel credit.

## Guild entry thresholds

The contribution **denominator** on the guild information screen gives the
target for entering the next level. The separate Contribution Rewards bar
tracks another goal. For example, the level 4 screen shows 15,620,000 for
advancement and 10,000,000 for rewards.

| Enter level | minimum_contribution | Assessment | Evidence or reasoning |
|---:|---:|---|---|
| 0 | 0 | Strong inference | A newly created guild shows level 0 at 3,150 points. Zero is the assumed starting floor. |
| 1 | 20,000 | Confirmed | Legends level 0, 3,150 / 20,000. |
| 2 | 120,000 | Moderate inference | Assumes a 100,000 step followed by 500,000. Legends was already level 2 at 150,775, so the entry threshold can be no higher than that. |
| 3 | 620,000 | Confirmed | Two Legends level 2 screenshots show 150,775 / 620,000 and 185,500 / 620,000. |
| 4 | 3,120,000 | Moderate inference | Assumes a 2,500,000 step followed by 12,500,000. Level 4 is visible at 9,994,250. |
| 5 | 15,620,000 | Confirmed | Legends level 4 shows the same target at 9,994,250 and 10,000,050 lifetime contribution. |
| 6 | 35,620,000 | Confirmed | Legends level 5, 32,319,276 / 35,620,000. |
| 7 | 75,620,000 | Weak inference | A provisional 40 million step followed by 60 million. The level 7 screenshot only bounds this threshold from above at about 100 million. |
| 8 | 135,620,000 | Strong inference | Partially obscured Canadian guild level 7 denominator. The visible digits and earlier 620,000 suffix agree. |

The level 2 and 4 estimates assume successive increments grow fivefold through
level 5. The observed step into level 6 is 20,000,000, so this pattern
already breaks there. Level 8 is the end of our table. The original
maximum remains unknown. Level 1 and 3 information screens would directly
resolve both estimates.

## Guild benefits

The table shows observed benefits where available and otherwise the values in
[guild-benefits.json](../config/balance/guild-benefits.json). Equipment
and gem discounts are independently configurable and currently equal.

| Level | Equipment | Gem | Training | Dispatch | Fuel | Assessment | Evidence or reasoning |
|---:|---:|---:|---:|---:|---:|---|---|
| 0 | 0% | 0% | 0% | 0% | 0 | Operator choice | Neutral starting tier. The creation screenshot does not show bonuses. |
| 1 | 0% | 0% | 0% | 0% | 0 | Unconfirmed | Kept neutral pending evidence. |
| 2 | 1% | 1% | 1% | 1% | 1 | Weak inference | Assumed gradual progression toward level 3. |
| 3 | 2% | 2% | 3% | 2% | 2 | Confirmed | Guild Level Up screen for level 3. The truncated labels match the order on the level 4 and 5 screens. |
| 4 | 2.5% | 2.5% | 3% | 3% | 4 | Confirmed | Guild Level Up screen for level 4. |
| 5 | 3% | 3% | 4% | 3% | 4 | Confirmed | Guild Level Up screen for level 5. |
| 6 | 3% | 3% | 4% | 3% | 4 | Unconfirmed | Repeats level 5 until a level 6 benefit screen is available. |
| 7â€“8 | 3% | 3% | 4% | 3% | 4 | Unconfirmed | Hold level 5 benefits pending more evidence. |

The configured level 3 training discount is still 2%. The screen shows 3%.

**Strong inference** â€” each row shows the total benefit in effect.
Levels 3 and 4 both show a 3% training discount.
The level 4 and 5 screens both show four fuel and 3% dispatch reduction.
A separate Activity Supply screen for Legends also shows four guild fuel,
and the collection screen separates four fuel from base and veteran fuel.
That collection screen does not independently establish a guild level.
A before-and-after price comparison across a level change would further
test the interpretation.

## Gem gacha

**Operator decision.** All five ranks must be obtainable without a
guaranteed high rank. The [default percentages](../config/balance/gem-gacha.json)
of 45, 30, 18, 6 and 1 are provisional server tuning. Applying the same
curve to free, paid, bonus and mileage gems is a design choice. The
original odds are unknown. The local reference catalog covers all five
ranks for each of 12 families and three equipment slots. Its pool art
does not establish the original odds.

**Client evidence.** The gem mileage popup dispatches literal thresholds
5, 12 and 25. It checks the status entry for that exact key before opening
the effect selector. A missing entry returns silently. The reported button
looked available but tapping it did nothing. The former 10, 30 and 50 keys were server assumptions.
The selector sends the threshold as `mile` and the selected family as
`effect_id`. The client derives cycle progress by subtracting the maximum
milestone times the smallest claim count from lifetime mileage.

## Gem polishing

The following applies to every destination level from 2 through 15 in
[gem-polishing.json](../config/balance/gem-polishing.json).

| Field or rule | Assessment | Evidence or reasoning |
|---|---|---|
| level, success_percent | Confirmed | The client polishing table (ANVILHEATED) gives the destination levels and base rates, from 100% to 5.5%. |
| failure_bonus | Confirmed | The same table gives fractional increments, including 0.6 percentage points at level 15. |
| rupees | Unconfirmed | The provisional price is 250 times the destination level before discounts. Original undiscounted prices would help verify each row. |
| bonus_percentage_points | Operator choice | Zero by default. Add the event bonus to each attempt and cap the result at 100%. |
| Fractional compensation | Operator choice | Preserve tenths even where the client truncates the displayed increment. Original server rounding is unknown. |

## Updating this record

When a setting changes, update its assessment in the same change. Identify
the screen, table or measurement, the client build if known, and what the
observation establishes. Split a grouped row if confidence differs for one
field or level. If evidence conflicts, record both observations and explain
which value was chosen. Keep private screenshots and client files outside Git.

## Veteran progression and icon

- **Confirmed in the client.** The daily sign-in reward preview sets 20 Veteran XP.
  The response parser reads the absolute current balance. The preview can still
  show 20 when a second world returns no increase.
- **Chosen for this project.** The 15 thresholds in veteran-days.json follow a
  five-year schedule at 40 XP per full day. The observed 20 XP for earning
  the daily goal bonus complements the 20 XP sign-in award. The resulting
  73,000 XP target is a project choice. The full original curve remains unknown. A player who
  reported 1,400 sign-ins and some purchases never advanced beyond Guru 3,
  which argues against the former flat 1,000 XP steps.
- **Confirmed artwork, high confidence in the sprite mapping.** Original gameplay
  footage shows a silver fleur-de-lis beside 20 Veteran XP on the same receipt
  as 3,000 rupees. The artwork matches GL_VIP1, the 100 by 100 emblem configured
  for VIP1. The footage does not reveal the original sprite ID. ICON_VE is a
  14 by 17 shop glyph and IT_RK_VIP is an empty frame. After deployment, check
  the emblem's size and alignment in the stock client's reward popup.

### Professional 3 progress

**Confirmed display.** An original Veteran Level screenshot shows
Professional 3 at 670 / 1,280 Veteran Points. The recovered client
(`CSRSceneVIP::SetCurVipInfo`, 0x148c13c to 0x148c160) displays the
absolute XP balance and the next rank's threshold. The progress bar uses
the same ratio. This supports 1,280 cumulative XP to enter Expert 1,
with 610 remaining in the screenshot. Professional 3 began at or below
670 in that version. Its exact starting threshold remains unknown.

**Applied.** Expert 1 now begins at 1,280 XP (32 full days). Professional
3 begins at 640 XP, the highest whole-day threshold consistent with 670.
The preceding thresholds of 1, 2, 4, 7 and 11 days are provisional. Expert
2 onward and the five-year target are unchanged. Existing balances carry over.

### Guru 3 benefits

The historical Guru 3 Current Level screenshot confirms the five labels and
amounts below. The recovered client explains how it consumes benefit parameters.
The screenshot alone does not establish the original server's parameter values,
lower ranks, prices, or reset schedule.

| Displayed benefit | Client evidence and confidence |
| --- | --- |
| Get Hidden Hunter | Label confirmed. The veteran screen renders supplied titles. No separate unlock, reward, or hunter identity confirmed. |
| Abyss Reset +1 | High confidence. The retry popup adds `UPGRADE_NUMBER_ABYSS_RESET` (type 5) to the reset limit. Missing Hunter Search reads the same key for retry capacity and remaining attempts. |
| Fuel Recharge +16 | High confidence. The fuel shop adds `UPGRADE_NUMBER_AP_CHARGE` to the purchase limit. |
| Rupee Exchange +16 | High confidence. The gold shop adds `UPGRADE_NUMBER_GOLD_EXCHANGE` to the purchase limit. |
| Invitations Recharge +16 | High confidence. The Fight Club shop checks the base buy limit plus `UPGRADE_NUMBER_BP_CHARGE` against purchases across payment methods. |

The three shop lookups use type 5 and the current rank. Activity Supply uses
a separate `UPGRADE_REWARD_ACTIVITY_SUPPLY_AP` benefit. Its observed Guru 3
bonus remains +15 fuel. The Abyss allowance below uses this shared client key.
Check Missing Hunter Search on a Guru 3 device too. Its server retry rules
remain independent and the client may display an extra attempt.

## Abyss Excavation

| Setting | Assessment | Evidence |
| --- | --- | --- |
| Weekly rotation | Moderate inference | The original gameplay recording around 03:03â€“03:12 informed the selector and weekday labels. Mapping the first weekday to Sunday and using local 08:00 are working assumptions. |
| One free entry and two base resets per open map per day | Operator choice | Requested defaults for this server. |
| Displayed cost of 30 Fuel | Confirmed | A playerâ€™s 2019 battle preparation screenshot shows 30 beside the Fuel icon on Begin Battle. The map and stage number are outside the frame. |
| Flat 30 Fuel across all 40 stages | Operator choice | The screenshot supports one price. Applying it across all difficulties is a balance choice. Each map can override fuel_cost. |
| Refunding fuel on defeat in Cruise and Abyss | Operator choice | Full refunds match player recollection. The screenshot confirms a displayed cost only. Both modes have independent switches. |
| Returning an entry on defeat | Operator choice | Matches a playerâ€™s recollection of the original service. Applies to free and purchased entries independently of fuel reimbursement. |
| Reset limit | Unconfirmed | The player described pricing only. The number of allowed resets remains unknown. |
| First reset | Player report | 30,000 rupees or 30 Manda. |
| Second and all later resets | Player report | 60,000 rupees or 60 Manda each. The price stays flat after the second reset. |
| Golden Abyss stage 8 victory | Player report | 60,000 rupees. |
| Golden Abyss stages 1–7 | Operator choice | Increase by 7,500 rupees per stage, preserving the existing linear progression. The original intermediate payouts are unknown. |
| Veteran allowance | Confirmed at Guru 3, provisional elsewhere | The Guru 3 screenshot shows +1. Apply +1 from Guru 3 through Legendary and zero below Guru 3 until earlier ranks are documented. |
| Switching payment methods | Strong client evidence | The retry popup selects prices using each currency’s count plus one. Its request check adds both counts against the base plus the current Veteran benefit. |

The first rupee reset leaves 30,000 rupees after a stage 8 victory.
Later rupee resets break even on a win before considering fuel and materials.

## Rupee and Mirage shops

The original player's [Rupee footage](https://www.youtube.com/watch?v=N-xEYKR6GUg&t=48s)
and [Mirage footage](https://www.youtube.com/watch?v=N-xEYKR6GUg&t=55s)
show these bundles. Prices are per bundle. A second source is the community
[market evidence table](https://github.com/The-Blustone-Revival-Project/Blustone-Server/blob/main/docs/market-price-evidence-2026-11-23.md)
for 2018-08-19 and 2019-04-03.

| Shop | Observed quantity and item | Price |
| --- | --- | ---: |
| Rupee | 1 Elite Request | 20,000 |
| Rupee | 1 Special Request (second source) | 60,000 |
| Rupee | 3 Evaluation Requests | 6,000 |
| Rupee | 60 fuel or 2 Challenge Invitations | 5,000 each bundle |
| Rupee | 10 Metron Fragments | 3,000 |
| Rupee | 5 Rusty Metal Pieces or 5 Withered Herbs | 1,000 each bundle |
| Rupee | 5 Unscathed Shells or 5 Burning Flamestones | 5,000 each bundle |
| Mirage | 3 Harley traces | 300 |
| Mirage | 3 Octavia or Natalia traces, also Nene or Dumble in the second source | 150 each bundle |
| Mirage | 1 Special Request | 3,000 |
| Mirage | 1 Metron Crystal | 500 |
| Mirage | 10 Unusual Metal Pieces, Invincible Shells, Scorching Flamestones or Fruit-Bearing Herbs | 500 each bundle |
| Mirage | 30 Toolboxes | 300 |
| Mirage | 5 Advanced Toolboxes or 2 Lightning Boxes | 500 each bundle |
| Mirage | 1 Shiny Critical Jewel and 1 Radiant Element Jewel in separate slots | Cropped, both omitted |

- **Confirmed by player recollection.** Rupee stock was random and refreshed
  every eight hours. Mirage refreshed daily. The footage shows countdowns
  consistent with those intervals.
- **Operator choices.** Local 08:00 alignment, 12 equal-weight Rupee draws
  per player without replacement, the six retained extra Rupee offers and
  alternating Mirage trace pairs are provisional. Historical stock size,
  probabilities, slot restrictions and per-player variation remain unknown.
- **Provisional substitutions.** GC2 and GC7 give usable regular and two-star
  recruitment tickets for Elite and Special respectively. The old scrolls
  do not prove these IDs or odds. Evaluation Request has no redemption flow,
  so its historical bundle stays disabled.

## Fight Club invitations

- **Confirmed by player review of multiple historical screenshots** across
  dates and team levels. Natural regeneration caps at six invitations.
  Additional invitations can take the balance above six. The player reports
  six regenerated invitations per 24 hours.
- **Derived timing.** 86,400 seconds divided by six gives 14,400 seconds
  per invitation. The client uses a single interval and the next recharge time.
- **Operator choice.** New saves start at the regeneration cap. The historical
  starting gift is unknown. No existing balance is reduced on upgrade.

## Pending reward and inventory evidence

- Two contribution reward receipts show individual milestones worth 60 fuel,
  5,000 rupees and one ticket, or 120 fuel, 10,000 rupees and two tickets.
  Their order and ticket ID remain unknown. Both Legends level 2 screenshots
  show a separate contribution reward target of 750,000 at 150,775 and
  185,500 progress. The four stars suggest 750,000,
  2,250,000, 5,000,000 and 10,000,000. Only the second lacks a matching
  observed denominator.
- **Confirmed rollover at 10,000,000.** Legends stayed at level 4 as its
  reward counter went from 9,994,250 / 10,000,000 (three stars lit) to
  50 / 750,000 (no stars lit) at 10,000,050 lifetime contribution. The
  excess 50 carried into the next cycle. A repeating ten-million cycle fits
  32,319,276 lifetime with 2,319,276 progress and about 100,331,034 with
  331,034 progress. These are separate from guild advancement. The current
  individual donation simulation does not implement shared guild milestones.
- The player identifies Mandarin as the highest Fight Club tier. Two
  Previous League Results screenshots show different payouts within it.
  Keep these observations separate from the simulated standings. The
  numeric tier mapping, reward bracket boundaries and whether the Manda
  was free or paid remain unverified.

  | Mandarin rank | Fight Chips | Manda |
  | ---: | ---: | ---: |
  | 1 | 2,500 | 800 |
  | 1,212 | 800 | 175 |

- The 104/153 screen counts hunter instances. The player recalls the plus
  button and the client reads a type 9 expansion item and a purchase limit.
  Starting capacity, increment, maximum, currency and prices remain unknown.

## Fourth transcendence

The player identifies the screenshot as the first transcendence after
awakening (fourth overall). The screen requires two identical partners,
40,000 rupees and material quantities of 40 and 400. The icons strongly
suggest Metron Crystals and Metron Fragments respectively. The numerators
174 and 1,392 are owned amounts. The displayed strength changes from
44,608 to 48,972 for this hunter only.

The server addresses this step as AwakenOvercome count 1 following three
ordinary steps. The current reference has multiple recipes at that count.
The player identified Vincent (base reference 010) and the green substitute
as a 4-star Transcendence Ticket (914). The screenshot confirms Vincentâ€™s costs. Applying them to
all partner-based first awakened steps is provisional, based on the playerâ€™s
recollection that natural rank did not affect costs. The four material-only
recipes and later steps remain unverified. Subsequent steps currently cost
less. The screenshot does not establish a per-attempt ticket limit.

The player confirmed that a 4-star ticket cannot replace a naturally
3-star hunter. We use exact natural rank matching for ordinary and awakened
transcendence. The reverse direction is inferred.

## Challenge Invitation purchases

The Guru 1 screenshot shows 659/6 invitations, 15/15 purchases available
and two invitations for 5,000 rupees, five Manda or one coupon. This also
supports the quantity and rupee price observed separately in the market.
Subsequent prices, event modifiers and the split between base allowance and
veteran bonus remain unknown. These are direct refill observations, separate
from passive regeneration and rotating market stock.

## Ornithopter fuel purchases

**Confirmed from the Guru 2 screenshot.** The shop shows 13/17 daily
purchases remaining, 1,786/148 fuel held and 60 fuel offered for 5,000
rupees, one fuel coupon or five Manda. The UI mentions a possible bonus.
Its probability and amount are unknown.

**Strong inference.** Four purchases have been used and the fifth offer
still shows those prices. The payment history is unknown. A flat price is
plausible, but this does not confirm the first four prices, per-payment
escalation rules or later offers. The 17 is the combined allowance, with
the split between the base limit and veteran benefit unconfirmed.

**Implementation gap.** Direct refills currently grant 60 for 100 rupees,
one coupon or five Manda, with a shared limit of three fuel purchases.
The catalog and server checks must change together. Fight Club invitations
share the price constants and fishing bait shares the limit constant.

## Rare purchase bonuses

**Confirmed client capability.** The `BuyGlobalItemCB` callbacks in
`CSRPopUpShopFuel`, `CSRPopUpShopGold` and `CSRPopUpShopFCTicket` all pass
a list of `CSRSyncShop::BONUS_ITEM` entries to the result popup. The shared
purchase handler can add inventory items. The callbacks do not establish
the original reward tables.

**Guru 1 rupee exchange offer.**
The original Rupee screen shows 0/17 daily purchases, a 5,000-rupee
offer, one coupon or seven Manda, and a possible bonus. The total of 17
matches the configured five plus twelve. The seven-Manda display differs
from our flat five. With no purchases remaining, the screen does not
establish the price actually charged on any purchase or when it changes.
Keep the five-Manda rate until a purchase at another price is observed.
The 17-exchange limit is covered by a transaction test.

**Guru 3 rupee exchange offer.** The Rupee
purchase screenshot confirms 21/21 daily purchases and a standard payout
of 5,000 rupees for one coupon or five Manda. These are the displayed
first-purchase prices. Later prices are unverified. The observed total
supersedes the estimate of 19 based on fuel and invitation allowances.
**Balance decision.** Use five daily rupee
exchanges as the base allowance. Adding the documented Guru 3 bonus of
16 gives the observed total of 21. The historical base is inferred,
assuming no other bonuses. This decision applies only to rupee exchanges.
The gold popup selects use type 11. Later purchases retain the same price.
The Guru 1 total supports +12 given the assumed base. Guru 2 at +14
and Legendary at +16 remain provisional. The coupon and Manda share one quota.

**Confirmed rupee exchange outcome.** The "Very Successful Purchase"
screen shows 1,600%, 80,000 rupees and a separate extra bonus of three
Veteran Point Gift Certificates. The player identifies the payment as
gold tickets. The receipt does not show the number of tickets spent.
The payout is exactly 16 times the confirmed standard offer.
One receipt cannot establish the multiplier formula, odds or whether
the certificates always accompany that payout.

| Purchase | Other possibilities from player recollection, unverified |
| --- | --- |
| Ornithopter fuel | Fuel ticket or veteran ticket |
| Rupees | Rupee ticket |
| Fight Club invitations | Fight Club ticket for more entries or a veteran ticket |

Exact ticket IDs and eligibility across payment methods remain unknown.
The server's direct refill offers cover fuel and invitations only, with
no bonus items. Gold ticket exchange is absent from that path.

## Cruise dispatch batches

**Confirmed observation.** The Team Level 109 completion screenshot shows
50 dispatches, 7,757 rupees and four visible item quantities of 12, 27, 11
and 4. The player identifies the first and fourth as helium and gold
tickets and remembers four tickets as exceptionally lucky. The two ore
icons are identified below. The left edge of the item row is cropped.
One batch does not establish drop rates, stage, or guaranteed quantities.
Ordinary dispatch settlement currently awards rupees and experience only.

**Second observed batch, 18 battles.** The player reports random items
and quantities. Exclude the limited-event pink stamps. Each mean divides
the entire observed quantity by 18, including battles with no such item.
These are sample averages, not drop probabilities or guaranteed rewards.

| Reward | Total | Units per battle | Identification |
| --- | ---: | ---: | --- |
| Rupees | 2,812 | 156.222 | Labeled |
| Magnifying glasses | 8 | 0.444 | Possible Trace Magnifiers. The generic STP1 chest thumbnail is overridden with IT_LQ. The dispatch item identity remains inferred. |
| Blue fragments | 13 | 0.722 | Likely Metron Fragments |
| Rusty Metal Pieces | 9 | 0.500 | UI_ITEM sprite 198 |
| Sharp Metal Pieces | 16 | 0.889 | UI_ITEM sprite 199 |
| Helium Capsules | 6 | 0.333 | UI_ITEM sprite 354 |
| Green branch | 1 | 0.056 | UI_ITEM sprite 254 (EV33). Name and permanent availability unknown. |
| Unusual Metal Piece | 1 | 0.056 | UI_ITEM sprite 200 |

### Cruise Area 465

**Confirmed.** The original Prepare for Battle screen for Deep in the
Silent Forest, Area 465 shows opponent team strength **157,000** against
ally strength 161,510. Top to bottom, two identical yellow-maned opponents
each show Lv. 5 and a yellow badge. The player identifies the third
opponent as Harley (blue and black mask, cyan badge, Lv. MAX). Individual
strengths, numeric maximum level and lineup variability remain unknown.

**Cruise timer (client behavior).** CSRMStage::InitBeforeOpen loads
`leveling_m` at 0xf3c31c. CSRLevelData reads `play_time` at 0xdabd40.
MakeStageInst copies that field into the battle timeout (0xf3c900) and
OpenMission uses it for the countdown (0xd4ed98). The LEVELING resource
04c48abc contains 60, a strong match for the mission profile based on
the mode suffixes. No per-area timer is required from the game server.

**Corroboration.** The same screen repeats the four available item icons
described below. It supplies no quantities or drop rates. The existing
reward list predates this checkpoint.

**Area 465 correction, original versus Test.** The original opponent crop
and player confirmation establish **5★, third transcendence** for all
three opponents. Both lightning beasts show level **5**. Harley (C046,
ice) shows **Lv.MAX**, represented as level 30 under the current cap.
The player confirms **10 fuel per battle** in the original. The original
crop omits the cost button. The Test phone capture shows 12 fuel,
two white rams (levels 25 and 1), and gold-framed level 1 Harley.
The Test total of 11,473 belongs to the deliberately easier playtest curve.

**Resource inference.** Both M013 (image 0035) and M014 (image 0029)
contain the yellow-maned portrait. Use M014 provisionally for the rounded
portrait. The previous server specified M013 yet the phone showed rams.
The recovered StageMonster parser reads `show_thumbnail` and wave `ref_id`
values. AddMonster reads `res_prefix`, `attr`, `rank`, `level` and `overcome`
and preserves the first record for a duplicate ID. This makes stale references
a possible explanation, not a confirmed cause. Use separate IDs for both
copies and verify the rendered preview and enemies on a fresh client launch.
The screenshot does not identify a pack ID, wave timing or individual power.
Classic uses the confirmed 157,000 total. The configured split assigns
18,149 to the first beast, 35,231 to the second and 103,620 to Harley.

**Project rule for all Cruise encounters.** Allocate 66% of the remaining
power in reverse spawn order across all waves, rounding to nearest with
halves up and leaving the balance to the first enemy. Each enemy must be
stronger than the previous one. Use the existing hunter power calculation
with final monster stats and zero trained skill levels. The original enemy
formula and individual HP, attack and defense are unknown.

**Provisional role weights.** The HP, attack and defense percentages in
`cruise-enemies.json` approximate the median rank-five unawakened stats
for each role relative to the full local hunter catalog. These templates
are reconstruction inputs. They do not establish historical enemy values.
Named hunters use the catalog role (Harley is a defender). Imported beast
rows all specify attacker. To give the other roles representation, the
default overrides use M046 and M052 as defenders, M048, M049 and M051
as gunners and M050 as a supporter. These are design choices based on
relative template attack and defense. They do not grant new skills.

### Cruise team power curve

The [Cruise evidence file](../references/cruise-power-evidence.json) records
verified opponent totals. [Classic tuning](../config/stage-profiles/classic.json)
provides the provisional estimates. Independent server profiles do not
read these observations after initialization.
Follow the [rebuild instructions](balance.md#rebuild-after-a-new-observation)
for new screenshots.

**Confirmed** at the initial checkpoint for stage 465 (157,000). The requirement that each higher
stage display greater team strength is a project rule. Stages 1–40 retain
the previous tutorial values, ending at 23,000. The estimate for stage 500
is 168,000, extending the average increase from stages 40–465 and rounding
to the nearest thousand. Intermediate strengths are linear estimates.
Tests check both the defaults and the published table against each recorded
observation independently of the configured milestones.

### Temporary Test tuning

**Project choice.** The playtest curve targets fast progression. It uses
the pre-rebuild server (c7229a3) as a reference for practical difficulty.
These are estimates from game server templates, separate from original
game evidence. The 500-stage comparison included the stage HP and attack
multipliers. Early monsters often computed to zero despite having positive
stats, so the tutorial retains its raw combat stats. Later regions reused
prior enemies after 190 and dropped sharply in difficulty at some boundaries.

At 465 the five old spawns totaled 15,344, including a 7,572 boss. The
playtest budget of 11,473 yields 1,326, 2,575 and 7,572 for the new lineup.
This matches the old boss power with the 66% allocation. The last stage
targets 11,550 for the team. These values deliberately smooth the prior
swings and do not establish original stats or combat outcomes.

### Other generated encounter settings

**Provisional.** The five Abyss maps inherit the previous stage 11–18
strength estimates as independent defaults. Applying Cruise role weights
and the 66% allocation to their waves is a project tuning decision.
Missing Hunters preserves the previous tutorial and four tier powers and
wave modifiers. Mirage preserves the previous 5,000 starting balance,
40 per floor and 100 per additional stair, with rank increasing every
80 floors from three to a maximum of five. The relationship between
Mirage balance and actual team power remains unconfirmed. The
[stage evidence file](../references/stage-evidence.json) contains only new observations.
The initial estimates live in the Classic profile.

### Earlier Area 465 reward evidence

**Area 465, Deep in the Silent Forest.** The Available Items panel
shows the same four icons as the 18-battle sample's Rusty, Sharp and
Unusual Metal Pieces and blue fragments, in that order. The sample
contains 9, 16, 1 and 13 respectively. The player reports that the
available materials vary by area. This is a strong match for the pool,
but the reward crops alone do not identify the dispatched area.
The panel omits the magnifiers, helium and branch. Whether those use
a shared bonus pool remains unknown. Keep the earlier Flamestone
observations separate when estimating area-specific yields.

The 50-battle batch averaged 155.14 rupees. Across both batches the
weighted mean is 10,569 / 68 = 155.43 rupees per battle. The preview
shows no rupee amounts. The mean describes only these samples. Whether
rupees scale by area remains unknown. The player confirmed that dispatches
count toward the Clear Areas daily goal.

**Player-reported maximum.** The player recalls 50 as the cap. The image
confirms a completed batch of that size. Applying this to every veteran
rank is a server choice. Historical limits by rank remain unknown.

**Confirmed client behavior.** `CSRSceneMStageEntrust::SetSlideView`
reads veteran benefits and sets the selectable limit separately from the
slider range. It takes the smaller of the applicable count and whole runs
affordable with current fuel. The previous GetLevel data supplied 20 for
`UNLOCK_ENTRUST_RELAY` at every rank and the server enforced 20 independently.

## Mirage Ruins floor 250, last stage

**Confirmed observation.** The player identifies this Received screen as
the last stage of floor 250. The visible quantities and icons match the
following recovered UI_ITEM sprites. The item names are catalog inferences.

| Qty | Reward | Evidence |
| ---: | --- | --- |
| 1 | Metron Crystal | Strong match to sprite 197, UI_ITM_41 |
| 16 | Advanced Toolboxes | Strong match to sprite 236, UI_ITM_96 |
| 2 | Red boxes with a flame emblem | Sprite 240, resource ID 58d2749c. Exact item name and reference unconfirmed. |
| 1 | Level 1 gem | Purple square gem in this sample. Player reports random rarity and slot. |

One result cannot establish guaranteed quantities, gem weights, or which
other floors share this table. The popup does not establish whether separate
rupee or fragment payouts occurred. The current floor 250 stage 9 claim
pays 900 rupees and 1,745 Mirage Fragments with no gem or other items.

The earlier dispatch image also matches UI_ITEM sprites 205 and 206,
identified in the local catalog as Burning Flamestone (27) and Scorching
Flamestone (11). These are visual matches, not verified drop rates.

## Lottery Mouse hunter release

The original release confirmations show the following payouts. The server
uses the hunter's catalog base rank even after promotion. GetExtra publishes
the same rates that SellCard awards.

| Base stars | Payout | Evidence |
| --- | --- | --- |
| 1 | 1,000 rupees | Provisional balance decision pending a screenshot |
| 2 | 4,000 rupees | Scar, max level |
| 3 | 8 Lottery Mouse coins (LCOIN) | Dino, level 1 |
| 4 | 70 Lottery Mouse coins (LCOIN) | Vincent, level 1 |

The fifth reference row remains for compatibility. A promotion to five
stars does not change the payout. The original confirmation warns that
equipped jewels disappear. The server discards them on confirmed release. See [hunter locks](hunter-locks.md).

## Secret Shop hearts

**Confirmed from the player’s screenshot.** Three separate offers each
cost 799 units of the same pink, gold-framed currency for one heart.

| Heart | Icon | Quantity | Price |
| --- | --- | ---: | ---: |
| Burning Heart | Red | 1 | 799 |
| Frozen Heart | Cyan | 1 | 799 |
| Sparkling Heart | Yellow | 1 | 799 |

**Strong inference.** The price icon matches the IT_RC sprite family.
The recovered HUNTER_SHOP and HUNTER_SALE layouts use IT_RC_S and the
[client currency trace](https://github.com/The-Blustone-Revival-Project/Blustone-Server/blob/main/docs/episode-reward-item-join-boundary-2026-10-23.md)
links that counter to LCOIN (Chu-Coin). The screenshot does not name the
currency or establish refresh times, purchase limits or stock rotation.

## Hunter draw eligibility (firsthand evidence)

The project owner played during the original service and reports the
following exceptions to general recruitment. This is a partial list.
An entry in Trace Hunter establishes catalog membership only. It does
not establish eligibility for a general draw.

| ID | Server name | Reported original availability |
|---|---|---|
| 047 | Lily & Lyla | Never in general draws |
| 097 | Christmas Lily & Lyla | Christmas banner |
| 051 | Beckhen | Never in general draws |
| 010 | Vincent | Discovery trigger. Gifted to the player at veteran rank Legend 1 |
| 093 | Summer Bella | Summer banner |
| 086 | Valentine Genovia | Valentine's banner |
| 082 | Christmas Mary | Christmas banner |
| 038 | Christmas Rebecca | Christmas banner only, per owner correction after a general ticket draw on Test. Ordinary Rebecca (021) remains unrestricted. |
| 046 | Harley | Never in general draws |
| 088 | Florist Harley | Reported as “Spring Harley” on the “Sprint banner”. Variant mapping inferred, banner spelling unresolved |
| 095 | Summer Lawrence | Summer banner |
| 034 | Halloween Riko | Halloween banner |
| 098 | Valentine Selene | Valentine's banner |
| 087 | Florist Judith | Spring banner. “Spring Judith” is inferred to be the florist variant |
| 059 | Jack O’Lantern | Halloween, per owner decision and Halloween group news artwork |
| 094 | Summer Leon | Summer banner |
| 085 | Lunar New Year Alia | New Year's banner |
| 078 | Halloween Teresa | Halloween banner |
| 060 | Halloween Denali | Halloween banner |
| 022 | Sunny | Discovery trigger. Gifted for playing White Island |
| 026 | Wonderland Tyltyl | Discovery trigger. Gifted through an event whose name is unknown |

Christmas Apollon is an outfit. It imposes no Christmas banner restriction
on Apollon (055).

“Never” refers only to the general pool. The report does not establish
whether discovery through a seasonal banner permanently unlocks later
general draws. Keep banner eligibility and post-discovery eligibility
separate until confirmed. The gift at Legend 1 is a specific report for
Vincent. Do not infer other veteran gifts from it.

**Project decisions.** [Recruitment settings](../config/balance/recruitment.json)
treat the reported Sprint banner as Spring, group Jack O’Lantern with
Halloween and use collection book discovery for the three gifted hunters.
Seasonal hunters remain exclusive to their banner. The owner chose
30 Manda per single and 300 per 10+1. The original Test offer of one free
single per banner per local day is disabled pending a layout fix.
The 3× weight per featured hunter within its rarity is provisional.
No original rate or guarantee was established. Vincent’s Legendary 1 gift is based on player recollection. The delivery
method is a project choice. Lobby entry, village notification polling or
an inbox refresh creates a permanent special supply once per save. Only
collection grants the four-star hunter and records discovery. The client
reads the card preview as a string containing an array of ID and quantity
pairs. A zero expiry has a separate display path. Check that display on device. No White Island verification or
historical event trigger is available for Sunny or Wonderland Tyltyl.

**Type banners.** Owner decision. Attack, Defense, Gunner and Support
filter the general pool by GetCard role 1, 2, 3 and 4 respectively. The
client packs contain matching sprite IDs for `E_JOB_ATT`, `E_JOB_DEF`,
`E_JOB_GUN`, `E_JOB_SUP` and `E_SPRING`. CreateEventCell uses the
local sprite branch for non-HTTP identifiers (ARM64 0x1368bcc–0x1368bec).
Spring and Attack screenshots confirm native rendering.

**Banner layout.** The Valentine screenshot shows about 1,195 pixels
between card tops at roughly 1.57 pixels per layout unit. The 760-unit
pitch agrees with the 600-unit EVENT row, 150-unit free panel and 10-unit
table padding in SR_SELECT. CreateEventCell adds panel height after
SetData (ARM64 0x136a244–0x136a26c). The free panel begins at 663 in
UI_GACHA_EVENT_CELL. The next centered 665-unit image can therefore
cover about 86 units of the panel. This is a layout inference, not a
measured hit box. No row height field was identified in the response.
Check the bottom edge of paid buttons on device after disabling the panel.
Spring shows the target portraits hiding the timer. Attack has an
unobstructed timer with empty targets. Use empty display targets on all
cards and keep the featured weights in the draw pool.

**Paid event card spacing.** The stock Recruiting Hunters screenshot
has a 932 px wide card and about 15 px clear space below it. In
`SR_SELECT/1_UI_SE_MN`, EVENT and EVENT_ORI measure 600 × 600 and
SPR_EVENT is centered. With the free panel off, the inferred pitch is
610. The 663–665 tall backgrounds overlap adjacent rows. Use 600 × 600
URL backgrounds across all ten banners for a predicted gap of 10 units
(about 15.5 px at the reference width). Confirm on a device after rollout.

**Selection tickets.** The owner excludes discovery and event hunters
permanently. The recovered ARM64 client reads `gacha_specific` and
`gacha_specific_only_4` in `CSRPlayData::ParseUserInfo` (0xf86730–0xf86784).
`CSRPopUpCardBook::Create` retrieves the first list via `GetSelectGachaList`
(0xfbd6bc) and the second via `GetMarker` (0xfbdaf4). The supply refresh
callback updates the first list (0x154702c–0x1547040). Validate ticket
redemptions against the same permanent exclusions as the advertised lists.

**Artwork search.** The recovered EV_BANNER, UI_GACHA and package images
include currency offers and seasonal package promotions. No complete set
of matching recruitment cards was verified. Use the project's generated
event cards for now. The eight recovered 612 × 560 seasonal images are
News posts. The Halloween post shows Jack O’Lantern with other hunters.
It supports the grouping but does not establish the original pool odds.

## Hunter collection bonuses

The client reads integer effect fields and divides by 10,000 for percentage
display. Each distinct discovery in the save contributes once, including
Captain. Offense adds critical damage points. Other roles add percentages
of base stats alongside jewel and Fate multipliers. Stacking is inferred.
Untouched base previews exclude these player-specific bonuses.

**Discovery counter (confirmed).** Another player's original "Find a hunter"
Defense screenshot shows six distinct cards, four in color and two gray.
The counter reads 4/5, the bar is about 80% full and Defense Bonus reads
4.0% to 5.0%. Five therefore represents the next bonus threshold. The
client uses the current and next target counts for both the fraction and
the bar. Count the roster independently. The display at full collection
remains unverified in original footage.

**Offense.** The Trace Hunter screenshot shows 28/29 on the Offense tab,
with Critical Damage Bonus at 28.0% and a preview of 29.0% for the next
discovery. The player reports that each distinct Offense hunter
discovered adds one percentage point to critical damage for all hunters.
The 28 to 29 step is confirmed. Applying that rate across the full count
range is a strong inference. The screen does not establish a permanent
cap of 29 or independently show which hunters receive the bonus.

**Defense.** The Trace Hunter screenshot shows 24/25 on the Defense tab
and a Defense Bonus of 24.0%, with 25.0% previewed for the next
discovery. This confirms a one percentage point increase for the 25th
hunter. The player reports the same increase for each distinct Defense
hunter discovered. Applying it across the full range is a strong
inference. This preview does not establish a bonus cap.

**Bomber.** The Trace Hunter screenshot shows 20/21 on the Bomber tab
and an Attack Bonus of 20.0%, with 21.0% previewed for the next discovery.
The 21st Bomber adds one percentage point. The player reports this rate
for each distinct Bomber discovered. Applying it across the full range
is a strong inference. The screenshot does not establish a bonus cap.

**Support (healers).** The Trace Hunter screenshot shows 22/23 on the
Support tab and a Health Bonus of 22.0%, with 23.0% previewed for the
next discovery. This confirms a one percentage point increase for the
23rd Support hunter. The player reports a health bonus for each distinct
Support hunter discovered. Applying the same rate across the full range
is a strong inference.

## Hunter trace recruitment

| Hunter rarity | Traces | Evidence |
| --- | ---: | --- |
| 4 stars | 160 | The Support screenshot shows Leon at 202/160 and Alia at 175/160. The Bomber screenshot shows Selene at 255/160. Anemone appears at 0/160 in the collection screenshot and 4/160 in archived capture 699. |
| 3 stars | 80 | Confirmed for Lantern (80/80, capture 586) and Dino (0/80, capture 3383). |
| 2 stars | 40 | The Offense Trace Hunter screenshot shows Mowgli at 42/40 and Rebecca at 94/40. |
| 1 star | 20 | The same screenshot shows Balian at 27/20 and Lapis at 30/20. |

The [archived search captures](https://github.com/The-Blustone-Revival-Project/Blustone-Server/blob/main/docs/search-original-help-art-2026-11-19.md#L151-L153)
confirm the named examples. Applying one threshold to every hunter of the
same rarity remains an assumption. Some local item records match the 20,
40, 80, 160 progression, but others contain placeholder quantities.
The guided victory and exchange use the same 20 traces as the catalog. The former ten-trace grant left some players below the displayed requirement even after victory. This is a compatibility decision.

### Gameplay 3 catalog audit

Source: owner-supplied *Gameplay 3.mp4*, 5:24–6:30, Trace Hunter.
All 98 entries appear across Offense (29), Defense (25), Bomber (21) and
Support (23). These totals come from the individual entries in the
footage. Base stars are inferred with high confidence from those costs
and portrait borders. Each timestamp identifies a readable frame. IDs and
variant names come from the server, matched by portrait, role and element
where visible. Bold entries differ from the effective base ranks at
`54cc751`.

**Display order (strong inference for the examined ARM64 build).**
After selecting a role, `CSRCardBookPageDraw::SetRole` first sorts by
minimum rank (0xb6b4e0 calling 0xb70288). Equal ranks can change order
when the roster changes. The later comparison at 0xb71290 multiplies
rank by combat points, but the preview passes through a card copy after
validation and before that sort. In an isolated replay of the copy
constructor at 0xb5db8c with empty collections and stubbed string and
stat constructors, rank 4 survived and combat points at offset 0x6b8
went from 5260.9 to zero.

**Local reproduction.** Run the two sort routines (0xb70288, 0xb711a4)
on ascending reference IDs per role, using minimum ranks and zero copied
combat points. With the extra awakened IDs the first 15 Offense positions
match the two Test phone screenshots, including Katrina, Summer Bella,
Valentine Genovia and Vincent in that order. Without aliases, partition
each sorted role by the footage's Recruit eligibility, preserving order
within both groups (client trace check at 0xb6bb40). All 98 positions in
the eight groups match Gameplay 3. This is an isolated replay. Verify the
clean catalog on a device after deployment.

**Awakened forms.** The Test phone screenshot showed seven extra Offense
portraits at 0/1. These match the seven standalone awakened Offense IDs in
the resource export. Exclude all 15 awakened aliases and their placeholder
traces from the published catalog. Preserve awakening steps on the original
hunter. Verify the published roster against all 98 entries in the footage.

**Directory comparison.** Preserve
the observed sequence within each role, observed base rarity and trace
eligibility group. Read each rarity column below from top to bottom and
each cell left to right. Split each role at these observed boundaries,
even where the scroll crosses a frame. Use the recorded groups regardless
of the test player's current inventory.

| Role | Last Recruit entry | First Items Collected entry |
|---|---|---|
| Offense | 006 Sylvester | 097 Christmas Lily & Lyla |
| Defense | 011 Hecate | 046 Harley |
| Bomber | 007 Metis | 098 Valentine Selene |
| Support | 016 Bruce Bang | 094 Summer Leon |

The directory provides no reliable same-rarity power constraints.
[Strength tests](../internal/world/strength_test.go) use independent
level-one observations, the current Teddy Bomber projection and promotion
checks. Do not tune stats to correct display order.

**Current implementation.** The [catalog test](../internal/world/trace_catalog_test.go)
checks all 98 entries by role and rarity regardless of order. Including
Captain in the rank catalog gives 12/11/34/41. Halloween Riko borrows Riko’s missing two-star curve.
[Balance overrides](../config/balance/hunter-ranks.json) approximate the
observed level-one strengths for Riko, Rebecca, Sunny, Denali and Lapis.
For conflicting or tied sequences, nearby ratings were pooled and separated
by small provisional gaps, retaining similar stat proportions. These are
tuning choices, not recovered individual stats. Lapis and Balian also have
estimated two-star values to avoid losing power on promotion. Teddy Bomber’s
measured stats take priority over the unexplained power difference.

**Historical comparison at 54cc751.** Checked the loaded card reference, birth ranks,
ordinary draw pools and trace exchange offers after rank overrides.
Of 97 recruitable hunters, 93 agree. All four discrepancies originally
start at 3★ and cost 80 traces. The footage supports 2★ and 40 for 034,
and 4★ and 160 for 088, 095 and 085. Applying only these changes would
move the 1★ through 4★ counts from 11/10/38/38 to 11/11/34/41.

| Time | Role | 20 / 1★ | 40 / 2★ | 80 / 3★ | 160 / 4★ |
|---|---|---|---|---|---|
| 5:26 | Offense | | | 040 Bibi, 042 Santa Clauster, 044 Heidi, 045 Yuri, 038 Christmas Rebecca, 051 Beckhen, 037 Natalia, 012 Karl Steiner | 047 Lily & Lyla |
| 5:30 | Offense | 019 Balian, 017 Lapis | 021 Rebecca, 002 Mowgli | 028 Octavia, 023 Hermes | |
| 5:32 | Offense | 006 Sylvester | | | 097 Christmas Lily & Lyla, 096 Estelle, 010 Vincent, 093 Summer Bella, 090 Katrina |
| 5:36 | Offense | | | | 086 Valentine Genovia, 082 Christmas Mary, 075 Bella, 066 Mary, 056 Genovia, 052 Windblade |
| 5:38 | Offense | | 032 Scar | 061 Chichi | |
| 5:42 | Defense | 018 Robin | 024 Riko | 041 Edward, 043 Papillon, 048 Dumble, 053 Calibur, 003 Nene, 029 Kain, 027 Athena | |
| 5:44 | Defense | 011 Hecate | | | 046 Harley, 091 Kid Anemone |
| 5:48 | Defense | | | | **088 Florist Harley**, 083 Kamala, 081 Monica, 079 Lawrence, 076 Junia, 071 Anemone |
| 5:52 | Defense | | | 036 Bear | 063 Erise, **095 Summer Lawrence** |
| 5:54 | Defense | | 005 Gerard, **034 Halloween Riko** | 062 Juno | |
| 5:56 | Defense | 009 Captain | | | |
| 6:04 | Bomber | 020 Sienna, 007 Metis | | 054 Dino, 001 Lantern, 039 Gullveig, 033 Patrone, 031 Diana, 055 Apollon | 068 Selene |
| 6:10 | Bomber | | | | 098 Valentine Selene, 092 Themis, 087 Florist Judith, 084 Lottery Mouse, 077 Blondie, 072 Audrey |
| 6:14 | Bomber | | | 059 Halloween Lantern | 067 Judith, 064 Geranium |
| 6:16 | Bomber | 014 Locke | 015 Levi, 025 Teddy Bomber | | |
| 6:20 | Support | 016 Bruce Bang | | 057 Pansy, 058 Crocus, 050 Therapy, 049 Bright, 035 Joy, 008 Akasha | 074 Leon, 070 Alia |
| 6:24 | Support | | | | 094 Summer Leon, 089 Clara, **085 Lunar New Year Alia** |
| 6:26 | Support | | | 060 Halloween Denali | 080 Westfield, 078 Halloween Teresa, 073 Sofia, 069 Celine, 065 Teresa |
| 6:29 | Support | 026 Wonderland Tyltyl, 004 Tyltyl | 030 Acerola, 022 Sunny, 013 Denali | | |

**Variant matching.** At 5:26 the costumed Sylvester (80) corresponds
to Santa Clauster by portrait, distinct from regular Sylvester (20).
At 5:42 regular Riko has yellow hair tips and 102/40. At 5:54 the
blue-eyed Halloween variant has 0/40. The unmasked Harley shows 30/160,
the flower-wearing Lawrence 20/160 and the grayscale Alia with a floral
headpiece 20/160. Both versions of each of those three hunters cost 160.

**Captain.** The last Defense portrait shows the player's name and 6/20.
Its likeness, role and element strongly support Captain 009. The server
lists Captain at one star with 20 traces in the library. By operator decision,
Captain is eligible for ordinary recruitment. Trace exchange remains excluded
because the footage does not show a successful Captain exchange.

## Hunter trace sale prices

**Confirmed for the displayed one-star traces.** The original Sell screen
(Hunter Traces tab, sorted by ascending rank) shows 50 rupees per trace
for Lapis, Hecate, Metis, Sylvester, Bruce Bang, Sienna, Balian, TylTyl
and My Trace. The different inventory quantities all show the same price.

The local GetItem reference lists 10 rupees for the eight named hunters
and 0 for Captain Traces. Verify the My Trace mapping before changing that
special case. The screenshot gives no prices for higher rarities.

## Historical dates

- **September 27, 2020** — Blustone’s third anniversary, as recalled by a player.

## Skill Training — Teddy Bomber (025), RIP-Teddy

Four consecutive original English client captures, skill slot 1, displayed
cap 20, target Enemy, effect Strike. The earlier cropped level 4 preview
is the same observation. The blue pile is likely a Metron Fragment
(icon match, no item label visible).

| Upgrade | Damage preview | Gain | Rupees before | Material before | Shown fee (rupees + units) |
|---|---|---|---|---|---|
| 1 → 2 | 938 → 951 | 13 | 136,927 | 16,625 | 100 + 1 |
| 2 → 3 | 951 → 963 | 12 | 136,827 | 16,624 | 100 + 1 |
| 3 → 4 | 963 → 976 | 13 | 136,727 | 16,623 | 100 + 1 |
| 4 → 5 | 976 → 989 | 13 | 136,627 | 16,622 | 100 + 1 |

- Confirmed for the first three purchases by successive balances, totaling
  300 rupees and 3 units. The fourth is a preview only. The generated role 3
  price rows agree on rupees but currently require no material here.
- Inferred: a constant fractional gain with rounding fits all five displayed
  damage values. For example, round(938 + (level − 1) × 38/3) fits. This
  does not establish the rounding rule, base stats, or a universal growth rate.
- A shared price schedule is the intended design. Other hunters, skill slots,
  later levels and any guild discount remain unverified by this sequence.

## Fight Club individual victory

An original match result screenshot shows **+15 Victory Points** and
**10 Fight Chips** for one win the player described as typical. These
are separate from weekly league rewards. The capture does not establish
whether either amount varies by tier, opponent, or streak.

The win branch in `internal/world/arena_match.go` now awards the observed
15 points and 10 Fight Chips. No loss or defense payout is established
by this image.

### Fight Club event — Cumulative Victory Reward

The project will treat these ten milestones as an optional event.
Track progress and claims separately for each event run. Leave permanent
league progression and weekly rank rewards unchanged.

The original Event screen shows ten milestones, each with a separate
Receive button. Two partially visible buttons above the heading are
outside this table.

| Wins | Reward |
| ---: | --- |
| 5 | 1 Recruitment Request |
| 10 | 1 Metron Crystal |
| 15 | 200 fuel |
| 20 | 30,000 rupees |
| 30 | 3 Metron Crystals |
| 40 | 1 two-to-four-star Recruitment Request |
| 50 | 50 Manda |
| 65 | 50,000 rupees |
| 80 | 5 Metron Crystals |
| 100 | 1 three-to-four-star Recruitment Request |

The player recalls an uninterrupted sequence of wins. The heading says
“Cumulative Victory Reward” and does not establish what happens after a
loss. The screenshot also leaves the event window, eligible battle types,
claim expiry and repeatability open. The existing season win counter
survives defeats. No event milestone claims are implemented at this
checkpoint.

### Silver Tier progress toward the next rank reward

The player confirms the paired Silver Tier captures span one +15 Victory
Point win. The cyan fill measures approximately 143 px before and 190 px
after, relative to each bar's own start. The 47 px increase is consistent
with 3/6 to 4/6 on a roughly 285 px gauge. The following screen
explicitly shows 2 wins remaining with the same two-thirds fill. Together
these confirm a six-win target for this Silver reward. Other tiers and
the effect of defeats remain unverified.

The client tracks league_win separately from rating_point. SetLeagueInfo
divides the prior and current progress by the league target. The server
currently supplies max_win 6 and advances league_win once per victory.
Six identical +15 wins would earn 90 points. This does not establish a
90-point threshold or establish when tier promotion occurs.

### Season rank reward preview

The same Silver screen shows 1,748 Winning Points and current rank 186.
The displayed Season Rank Reward is 1,400 Fight Chips and 325 Manda.
This is a preview at the current rank. The screenshot does not show a
settled payout, the contents of the next win chest, or rank bracket limits.

### Fight Club tier and rank independence

Player recollection, supported by the separate client counters and reward
displays. Players competed on a shared leaderboard across tiers. Tier
rewards recognized participation through win milestones. Season rank
rewards recognized competitive placement. Under this interpretation,
reaching a higher tier would not itself change a player's rank or the
season payout for a given rank.

The Silver rank 186 preview exceeds the Mandarin rank 1,212 payout in
both currencies, consistent with this interpretation. These observations
do not compare equal ranks across tiers or establish the scoring formula.

### Fight Club seasons and real opponents

**Player recollection.** Starting points carried over from the prior
season. Inactive players appeared to lose points between seasons. The
carryover formula, inactivity threshold and deduction are unknown. A
defensive loss probably left the defender's score intact. This says
nothing about points lost by a defeated attacker. Revenge existed.
Players suggested nickname order or battle start time for tied scores,
but neither rule is verified.

**Design decisions for real competition.** Use real opponents only, even
when the population is small. Matchmaking proximity is a server design
choice. No battle may complete at or after the UTC season boundary,
including one started before it. Preserve final standings by season
separately from the next season's starting points. Keep the immediately
preceding season available to the client.

**Carryover hypothesis.** A common reduction to every player's score at
each rollover could explain the apparent inactivity penalty. Active players
can earn points back. A proportional reduction alone preserves ordering
apart from rounding ties. Test against before/after scores from active and
inactive players. No rate, rounding rule or zero-score exclusion is confirmed.

**Cutoff experiment.** Try refunding one spent invitation exactly once for
an unfinished battle at rollover, subject to client verification. Check
the displayed balance after /scheduler/RefreshFuel and reconnect, including
over-cap balances and retries. A rejected late completion rolls back player
changes, so refund settlement must survive independently of that rejection.

**Still open.** Tie ordering, initial points for new entrants, carryover
adjustments, reward eligibility for inactive players, revenge limits
and invitation handling for expired battles need explicit rules before
launch. The current simulated rankings are not historical evidence.

## Cruise area 47 chest rewards

**Confirmed observation.** The Deep in the Silent Forest map for stages
461–470 shows 14/30 stars and a Manda icon above the 30-star chest.
The amount is unknown. This screenshot does not establish a Manda reward
for clearing stage 470 alone or for other areas. The separate Major Goal
below shows 7,000 rupees. The current 30-star chest retains its provisional 30 Manda and ticket. A regression test checks single collection.

## Cruise Major Goal

**Confirmed observation.** The list shows “Clear Stage 470”, progress
465/470, Move, 7,000 rupees and “You need to do more expeditions!”
The portrait matches Lana (N001_TH). Stage 470 ends area 47 in our
map. The screenshot alone does not establish recurrence or category.

**Project decision pending further evidence.** Use a permanent sequence
of 50 Major Goals, one per ten-stage area. Each claim advances to the
next target. This series is independent of daily rewards. Use the observed
7,000 rupees provisionally for every milestone. The Move shortcut uses
MISSION_CLEAR. Verify navigation on the stock client.

The series replaces the provisional stage 8 goal. Existing saves start at
the next unfinished area, without retroactive payouts. Players who already
finished stage 500 have no new goal. For active goals the Test rewind
preserves outstanding claims. Collecting the stage 500 reward permanently
retires the series for that save.

## Daily goals

Nine daily goals are documented so far.
The original quest IDs and whether all nine appear together remain unverified.

**Shared reset time (player recollection, unconfirmed).** Daily goals,
sign-in rewards and a Rupee shop refresh may have coincided with the first
fuel window at 08:00. The original time zone is unknown. An eight-hour
shop cycle anchored there would also refresh at 16:00 and midnight on
the same clock. This does not establish the paid refresh allowance reset.

**Operator decision based on player recollection.** Goals, sign-in and daily
allowances reset at 08:00 on the player's PV clock, alongside the first
fuel window. Rupee stock rotates at 00:00, 08:00 and 16:00 local time.
The exact historical reset remains unverified. Fight Club seasons and
Guild Blitz phases stay coordinated in UTC.

| Displayed goal | Progress | Requirement | Displayed reward | Evidence |
| --- | --- | --- | --- | --- |
| Challenge | 1/1, Receive Reward | Take part in one challenge. The dialogue explicitly says winning is unnecessary. | 50 Fight Chips | High confidence Fight Club from the reward icon and dialogue. Practice eligibility and the exact credit trigger are unknown. |
| Recruit Hunters | 0/1, Shortcut | Recruit one hunter. | 3 magnifying glasses | The full-size magnifying glass is confirmed in UI_ITEM as `IT_LQ` (0255cf04, 150 × 150). The configured Trace Magnifier (`STP1`) is inferred from the icon, item catalog and client terminology. The screenshot does not name the item or establish which recruitment sources count. |
| Train Skills | 0/3, Shortcut | Train skills three times. | 10 blue fragments | Likely Metron Fragments by visual match with the RIP-Teddy training material. The panel does not establish how repeated upgrades of one skill count. |
| Clear Areas | 0/15, Shortcut | Clear expedition areas 15 times. | 30 fuel | Target and reward confirmed. The player confirmed that dispatches count. The exact credit timing is unverified. |
| Fishing | 0/1, Shortcut | One qualifying Ice Fishing action. | 1,000 rupees | The panel does not establish whether an attempt, a catch or a Great Success is required. |
| Clear Mirage Ruins | Complete | Clear one floor at any depth. | 10 Advanced Toolboxes | The screenshot shows ×10 and the player confirmed Advanced Toolboxes (UI_ITM_96). The one-floor target is provisional. The original credit trigger remains unverified. |
| Explore the Abyss | Complete, Receive | Explore the Abyss. Count and whether a victory is required are unknown. | 1,000 rupees | Quantity visible. Currency inferred from the coin icon. Metron Crystals appear in the description as a reason to visit. |
| Hunter Search | Complete, Receive | Win one Missing Hunter search battle (working rule). | 1,000 rupees | Quantity visible. Currency inferred from the coin icon. Victory requirement chosen by the player, original trigger unverified. |
| Receive Supplies | Complete, Receive | Collect scheduled Activity Supply fuel. | 30 fuel | The player identified the supply type. The completed screen shows the payout but omits the required claim count. |

**Missing Hunter defeat.** The player recalls a helium refund on defeat.
The server now returns the original capsule cost once on a reported loss,
separately from cleared-wave rewards. Free tutorial attempts have no cost
to refund. Attempt limits and helper usage still apply. The player recalls
switching to an easier hunter after defeat. The Test client also allowed selecting Joy after
a different hunter was cleared, but the server rejected the switch.
We allow switching after settlement and count attempts per hunter.
This is a compatibility decision. Original daily restrictions are unconfirmed.

**Bonus Goal Reward.** The player recalls that completing any seven
daily goals may qualify even when more are offered. The panel says
“Finish all goals” without a number. Treat seven as a provisional
threshold independent of the number of available goals.
The screenshot confirms the quantities and the player
identified the items as 5 Manda, 20 Veteran points and 1 high-quality
fishing bait. The local catalog calls the bait LU003. The bonus does
not count toward the seven. The panel also states that major goals do
not reset. The original server's exact eligibility rule remains unconfirmed.

**Collection timing (strong inference).** On 30 December 2026 a player
reported an automatic claim after the sixth collection. Test rejected
the early bonus and accepted it after the seventh. Both recovered
client paths (popup and full list) capture the pre-claim TODAY_QUEST
value and preview an increase of one when collecting a daily reward.
Count each paid daily goal once for both the counter and eligibility.
A completed activity still shows as ready to collect immediately.

All nine goals appear together. Working triggers are a ranked
Fight Club result (win or loss), a recruitment draw or trace exchange,
each skill level purchased, manual victories and completed dispatch runs,
a successful non-tutorial catch, the final victory on any Mirage floor,
a settled Abyss attempt, a Search win and one scheduled fuel collection.
Treat these rules as provisional where the table above leaves them open.
The ARM64 client calls ParseLobbyEnter after Mirage Parse_End (0xc7cf5c).
The chest callback calls ParseRewardInfo (0xc80e58) without that goal refresh.
Credit the victory day even when the chest is collected after the reset.
PV credits the 20 XP once per account per local reward day independently of
login XP. Other rewards belong to the world save.

The client enables the bonus Receive button when current progress reaches
the target. After collection the server sets TODAY_QUEST progress to zero
and keeps its claimed flag set until daily rollover. Individual goal
progress remains intact. This display workaround does not change payouts.

### Daily goal order

Gameplay 3.mp4 at 04:23 through 04:32 shows the bonus, the active Cruise
milestone and nine completed dailies. In order they are Fishing, Clear
Areas, Train Skills, Recruit Hunters, Challenge, Clear Mirage Ruins,
Explore the Abyss, Hunter Search and Receive Supplies. The inspected ARM64 client sorts in
CSRSceneAchieveList::SetData (helper 0x1315c04). Claimed rows lose
69,905 points, an unclaimed row at target gains 4,096, the bonus gains
65,536 and non-linear rows gain 256. Serial breaks ties only. Thus an
unclaimed bonus leads. At equal status ordinary daily goals precede
Clear Stage. A claimed bonus follows all unclaimed rows and precedes
claimed dailies. ParseDailyQuest2 assigns type 1 to TODAY_QUEST and
type 2 to other dailies. ParseLinearQuest2 assigns type 3. Changing
response order or serial cannot pin either row.

CSRCellAchieveBonus::SetData (0x131163c) switches between progress and
Receive using current versus target alone. Only the normal cell checks
the rewarded flag to display completion (0x13121cc). Keep is_rewarded=1
and cur_val=0 after bonus collection to suppress Receive. Reporting 7/7
would show Receive again even though the click handler checks the flag.

Keep TODAY_QUEST present through reset. ParseDailyQuest2 updates matching
cached entries by ID. Omitting a row does not delete it. GetDataList
copies the cached list once daily goals are unlocked. Removing the
underlying entry would also risk a crash on later claims. The full
list calls GetQuestByID (0x1312cac) and reads the bonus target and
count without checking for a missing result (0x1312cd0). GetQuestByID
returns a null pointer on a miss (0xb33394).

The player confirmed the bottom row was first and the top daily was last.
Send Receive Supplies through Fishing in ascending serial order (1 to 9).
This keeps the completed list in the observed reverse order. Players may
still complete activities in any order. The bonus keeps type 1 and serial 10. The displayed 6/7
alongside nine completed rows does not establish the original counting
rule. Keep the chosen any-seven policy.

### Daily goal portraits and dialogue

The stock client reads the goal definitions from dailyquest/GetRefList.
CSRAchieve::ParseReference and CSRPopUpAchieve::SetQuestInfo confirm that
`desc` fills the speech bubble (TX_Q_POP0), `title` supplies the objective
(TX_Q_POP1), and the portrait (UI_MA_CHA) uses `npc_id` with `_TH` appended
by the client. Send the bare ID and localized dialogue. No separate story
file or image upload is needed for this popup. `desc_noti` is a separate
field. The runtime table uses the portraits below and N003 for Challenge. Shortcut names are provisional.

| Goal | Portrait evidence | English dialogue evidence |
| --- | --- | --- |
| Challenge | Both N003_TH and N013_TH show the rooster. The screenshot alone cannot establish the original ID. | Begins “You don't have to win, just go at it 1” and ends “he says.” The wrap obscures the exact wording between them. |
| Recruit Hunters | N004_TH matches the hooded animal. Use N004. | “Just bring 1 of 'em in!” |
| Train Skills | N002_TH matches the portrait. Use N002. | “Don’t forget about training your skills!” |
| Clear Areas | N001_TH matches Lana. Use N001. | “Clear Expedition Areas 15times!” |
| Fishing | N001_TH matches Lana. Use N001. | “Aim for a great success at Ice Fishing!” |
| Clear Mirage Ruins | The player confirmed Gullveig. Use N006 (N006_TH). | Completed list entry reads “Make sure to constantly collect Equipment Upgrade Items and Mirage Fragments.” Popup dialogue unverified. |
| Explore the Abyss | Portrait matches Gullveig (N006_TH) in the Mirage entry. | Completed list entry reads “Come and visit the Abyss if you need Metron Crystals!” Popup dialogue unverified. |
| Hunter Search | Portrait matches Gullveig (N006_TH) in the Mirage entry. | Completed list entry reads “Hunter Search is a Must to Find a New Teammate.” Popup dialogue unverified. |
| Receive Supplies | Portrait matches Schumann (N007_TH). | Completed list entry reads “Don't forget to load up your supplies!” Popup dialogue unverified. |

Portrait matches are visual comparisons with the local client resources.
The original placeholder syntax and other languages remain unverified.

## Level 1 hunter power benchmarks

One original inventory screenshot shows nine level 1 hunters. Use the
lowest observed rating per portrait as the working baseline. These are
displayed power values. Equipment, skill levels and other modifiers are
unknown, so the underlying stats cannot be inferred uniquely.

| Hunter (portrait match) | Historical baseline | Server comparison |
| --- | ---: | ---: |
| Riko (024) | 1,574 | 636 |
| Rebecca (021) | 1,475 | 612 |
| Teddy Bomber (025) | 1,297 | 550 |
| Sunny (022) | 1,288 | 506 |
| Denali (013A, pink rabbit) | 1,275 | 500 (base 013) |
| Lapis (017) | 622 | 13 |

Rebecca and Sunny each appear twice with identical ratings. The other
pink Denali reads 1,305 and is excluded from the baseline. The portrait
alone does not establish awakening status. Server comparisons use the
local references at 77f5b6f, birth rank, default equipment and skills,
no jewels and no collection bonuses. These are comparison points only.

### Teddy Bomber (025), two stars, level 1/30

The original detail panel independently matches the 1,297 inventory
benchmark. These are displayed stats and may include modifiers.

| Value | Original display | Local starting hunter at 77f5b6f |
| --- | ---: | ---: |
| HP | 349 | 256 |
| ATK | 428 | 268 |
| DEF | 289 | 182 |
| Strength | 1,297 | 550 |

The player confirmed both unlocked skills at level 1. Each contributes
10 power. With the observed stats and skill levels [1, 1, 0, 0, 0], the
synthetic projection gives 1,251, leaving 46 unexplained. The local
starting hunter above has only the first skill at level 1. The projection
retains unverified local values of 14% critical chance, 180% critical
damage, 14% block chance and 42% block damage reduction. Do not use
the residual as a flat bonus.

### Starting skill policy

The level 1 Teddy Bomber observation supports starting both available
skills at level 1. Applying that minimum to every unlocked skill at
recruitment and advancement is an inference. Use each skill's target_rank
from GetCard, including Dino's fourth and fifth skills at rank 4. Keep
locked slots at zero until unlocked. The historical server comparisons
above predate this correction. Teddy Bomber now starts at 560 with local
stats, while the projection using the observed stats remains 1,251.

## Ice Fishing sale values

| Displayed catch | Length | Sale proceeds | Evidence |
| --- | ---: | ---: | --- |
| Odd / Claw Crab | 65.32 cm | 10,000 rupees | Confirmed for this single catch on the Success sale screen. |

The screen shows “Odd” above “Claw Crab”. Whether “Odd” is a separate
grade or part of the name is unconfirmed. This sale alone cannot establish
a price for other sizes or grades. The practice fish remains available for tutorial settlement and older saves. The sale proceeds are separate from the
1,000-rupee Fishing daily goal reward.


## Implementation decisions after the evidence review

These decisions supersede earlier descriptions of the placeholder economy.
Only the matching observations above have direct historical support.

- **Fishing.** FISH_LIST has eleven FS entries. FS001 and FS003 through
  FS011 have visible sprites. FS002 has zero visible pixels and is excluded.
  FS009 visually matches the crab. At 65.32 cm it falls in our middle band
  and sells for 10,000. The mapping assumes hundredths of a cm. All other
  prices, names, weights, size bands and reel settings are provisional.
  Grades use successive thirds of each length range. Longer casts are
  harder and improve silver and gold chances. Each species keeps its
  longest catch and corresponding grade. Verify timing and units on device.
- **Skill training.** Levels 2 through 5 cost 100 rupees and one Metron
  Fragment per level for every role. Two-star Teddy Bomber now projects
  HP 349, ATK 428 and DEF 289 at level one. Power computes to 1,251.
  The residual 46 points and damage scaling remain open. Power alone
  does not establish the other hunters' individual stats.
- **Fight Club.** A ranked win grants 15 points and 10 chips. The weekly
  payout uses placement only. Rank 1 pays 2,500 chips and 800 free Manda.
  Ranks 2 through 200 use the 186 observation and later ranks use the
  1,212 observation. The 200 boundary is a guess. The local standings
  still contain only three contenders.
- **Purchases.** 60 fuel or two invitations cost 5,000 rupees, five Manda
  or one matching coupon. A shared base limit of three per resource plus
  12, 14 or 16 at Guru 1, 2 or 3 reproduces the observed totals.
  Legendary retains +16. Bait is unchanged. Rupee exchange grants 5,000 per coupon or five Manda.
  Ticket jackpots remain deferred. See Abyss Excavation for paid resets.
- **Dispatch.** New jobs pay the lower of the stage rate and 155 rupees
  per completed battle. Each run independently rolls listed low, middle
  and high skill materials at 50%, 75% and 6%, plus Metron Fragments
  at 72%, STP1 at 44%, helium at 28% and a rupee coupon at 1%.
  All rates are estimates. No event stamps or uncertain branch drops.
  Stage 465 lists the four observed materials. Existing jobs retain terms.
- **Mirage.** The last floor adds a crystal, 16 Advanced Toolboxes and
  a random level-one jewel to existing rewards. Rarity, slot and family
  are uniform estimates. The two unidentified red boxes are deferred.
- **Guilds.** Repeat at 750,000, 2,250,000, 5,000,000 and 10,000,000.
  The first two pay the smaller bundle and the last two the larger.
  The grouping and GC2 ticket are guesses. Paid steps persist within
  the simulated membership. Contributions are still local.
- **Traces and hearts.** Ordinary trace targets follow 20, 40, 80, 160
  for base ranks 1 through 4. The guided Lapis exchange consumes a full one-star stack. A successful guided replay may supply the shortfall once before recruitment, based on the unlocked stack.
  Ordinary one-star traces sell for 50, excluding Captain pending identity
  verification. All three Secret Shop hearts cost 799 LCOIN each.

## Hunter base rank corrections

The project owner specified Florist Judith (087) at four stars and all
recruitable Tyltyl variants at one star. These are confirmed project
settings. The pinned reference previously started both 087 and Wonderland
Tyltyl (026) at three stars. Regular Tyltyl (004) already started at one.
Gameplay 3 supports these settings. Florist Judith shows 30/160 at 6:10
and the two Tyltyls show 0/20 and 10/20 at 6:29.

Wonderland Tyltyl uses ordinary Tyltyl's one- and two-star stats as a
provisional estimate. Their higher-rank stats are similar. All existing
higher-rank and awakening rows remain intact. The three-star Florist
Judith row remains available for existing copies. The 97 recruitable hunters now split 11/10/38/38 across
one through four stars. Draw probabilities by rarity are unchanged.

## Cruise Quick Finish

A player reported 7 Manda for 50 runs and 6 for 48. One Manda per eight
unfinished runs, rounded up, fits both reports. The intermediate prices
are inferred. Counting the active run until completion is a project rule.

The client divides remaining seconds by entrust_second_per_cost, rounds
down and adds one. At an exact multiple the server adds one second to the
preview divisor so a refreshed quote agrees with the actual run count.
A client still using an earlier divisor can briefly disagree near a price
change. The server rejects mismatches without charging Manda.

## Recruitment slingshot

- **Confirmed** in client 2.8.0.1 and the local Android 9 lab. Two positive
  bonus levels enable the slingshot for paid Manda recruitment, including
  10+1, single and paid event pulls. The ticket bundle bypasses it. A
  direct repeat sends level 0. See [reproduction notes](diagnostics.md#first-response-and-slingshot-experiment).
- **Confirmed** in the client logic and layout. The two hit areas select
  Good (1) and Great (2). The reference values supply the displayed Rupee
  amounts. Lab misses reported 0. Positive credits were tested with
  synthetic requests, not a recorded successful shot.
- **Unconfirmed** historical payouts. The project defaults of 300 and
  1,000 Rupees are provisional. Perfect is a requested third tier with
  a provisional value of 3,000. No third hit area or level-3 sender was
  found in this build. Its setting is disabled and level 3 is rejected
  by default.

- **Observed** on Test. A player reported Good when aiming at the small
  triangular flag. The screenshot confirms the flag. The failed event
  request did not log a shot grade, so this does not establish a third
  scoring zone or a reward for hitting the flag.

## Hunter capacity during recruitment

- **Confirmed** for client 2.8.0.1. Event Manda recruitment counts cards
  excluding resource cards (the seven trainer references). Singles check
  current capacity. Bundles use `Check10GatchOverRecruitLimit`, which
  includes additional headroom and remaining inventory expansion options.
- **Confirmed** in the recovered settings and native client. The value of
  `gacha10_over_recruit_limit` is 100. Regular and event Manda bundles
  check the post-draw hunter count. With Test's 100 base slots and no
  expansion offer, 189 hunters can become 200 and 190 cannot become 201.
  `OnClickRequestGachaByCoupon` checks current occupancy against ordinary
  capacity, including for a bundle. Trainers are excluded from both counts.
- **Observed** on Test. At 95 cards including three trainers the old
  server rejected a banner bundle before evaluating the shot. After a
  successful bundle the temporary one-bundle policy hid the event menu at
  103 hunters. Show events while a Manda bundle fits, keeping singles
  subject to the ordinary limit.
