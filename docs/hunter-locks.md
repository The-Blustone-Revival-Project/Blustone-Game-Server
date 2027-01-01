# Hunter availability

Use `Player.hunterLock(card, use)` before removing any player-selected
hunter or choosing material automatically. An empty reason means that the
instance passed the lock checks. The caller must still validate ownership,
duplicates, training recipes, balances and the entire batch before calling
`consumeHunters`. Upgrading a hunter in place is a separate operation.

## What the client checks

The thumbnail records several labels at once. The direct Sell button
checks a subset of those labels before adding an instance to the confirmation
list. The separate, stricter sale status routine also checks Mirage and
deployed Blitz defenders. No call to it was found on the observed tap or
confirmation path. The direct path governs explicit sales.

| Condition | Explicit release | Explicit training source | Automatic group source |
| --- | --- | --- | --- |
| Current leader | Block | Block | Block |
| Exploration deck (1), dispatch deck (2), Fight Club offense (4) or defense (5), including reserves | Block | Block | Block |
| Manual or temporary tutorial padlock | Block | Block | Block |
| Active battle or dispatch participant, even with a different saved deck | Block | Block | Block |
| Mirage entry, including a selected combatant | Allow | Allow | Skip |
| Blitz registration, deployment or prior attack | Allow | Allow | Allow |
| Equipped jewels | Discard with the hunter | Discard with the hunter | Skip |
| Awakened or transcended | Allow | Subject to recipe | Skip |
| Trainer | Block | Subject to recipe | Skip |

Only the padlock is encoded in the card lock field. A deck label applies
even between battles. Changing the leader or one deck cannot remove
protection from a second deck. All ordinary reservations are by instance,
so an unassigned duplicate stays available. A timed dispatch reserves
its actual participants through collection or cancellation. Saved deck
membership can continue after collection.

## Combat during a timed dispatch

Dispatch blocks all Cruise battles until collection or cancellation, even
with a separate lineup. Other modes check the actual party for dispatched
hunters, including reserve slots. Players can change exploration and Fight Club
offense to a free lineup while the dispatch runs. Fight Club defense and
friendly previews do not reserve attackers. The guided dispatch lesson
retains its scripted sequence.

Mirage keeps the floor roster and HP intact. Hide dispatched entries
and filter the selected lineup for the duration of the job. Validate
registration, revival and battle results against the available hunters.
Collection or cancellation restores visibility without healing anyone.

The tutorial reserves its issued trainers, first recruit until the dispatch
lesson releases it, and original captain until promotion. Guided training
uses its own exact trainer and target checks. A former captain has no
permanent exemption. Group advancement receives counts, so the server
chooses the individual copies. The group screen also checks deck 3 and
the device's saved `episode` deck. This world does not accept a type 3
deck, and the client sends no Episode roster in its group request. The
server cannot exclude a hunter solely because of that local preference.

## Removal and recovery

Apply cleanup in the same transaction as the removal. Keep the discovery
book, other copies, loose jewels and frozen Blitz data. Remove the selected
instances from the Mirage roster and formation. The player can register a
new formation. If no entry survives, carry the best remaining HP from the
departing entries to the protected leader, including zero. This is a
server recovery rule. Keep first aid usage, enemy damage, floor progress
and pending victory receipts unchanged.

## Verification on a disposable account

1. Assign one of two identical hunters to the last slot of each deck.
   Check each label and attempt to select both copies.
2. Overlap a manual lock, leadership and a formation. Remove them one
   at a time and check when selection becomes available.
3. During a timed dispatch, sell a spare and verify that rewards settle
   for the original participants. Check the saved deck after collection.
4. Compare Mirage selection in Sell, manual training and group advancement.
   Reopen Mirage after a sale and verify the roster and reward state.
5. Release a disposable hunter wearing a jewel. Reopen the inventory and
   verify that loose jewels and the second copy's equipment remain.
6. Reopen Blitz after selling a deployed hunter and check the frozen team.
