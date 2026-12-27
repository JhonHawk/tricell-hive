# Delivery reports

Read before writing the report that hands over finished work, after [printed documents](../print-documents.md), which holds the markup and what every format shares. Work still in progress is a [status report](status-report.md).

The reader decides whether to accept, and with it whether to release a payment. They hold the quote or the scope in the other hand, so the report follows its items and its words.

Start from [delivery-report](../../assets/print/examples/delivery-report.html), with `pages: 3`.

## Sources

- The quote or the scope the work answers to, item by item, with the changes agreed on the way.
- The version that was delivered and where it runs, and the record of its tests.
- The payments agreed, with what triggers each one.

## Ask when missing

Who accepts and by when, which payment the acceptance triggers, and whether the hours and amounts may appear.

## Blocks, in this order

1. **Cover.** The title says what the reader can do now, not that something was finished. The score counts the quoted items delivered, and one line names what is missing, with its page.
2. **What changed since the version you read**, from the second version on.
3. **What was delivered.** One row per quoted item, with its name in the quote, one line on what it does, and its hours and amount when the quote had them. When one of them is not final, every row has its state in a `status` column at the right, and the line under the name says where that one was reviewed.
4. **How this delivery is accepted**, in the `panel`: who reviews, in how long, what to check and what happens next. Give 3 to 5 checks the reader can do alone, or in a call when they have no access to the system, each an action and the result to expect.
5. **Payments of the quote**, only when there are any: a solid part for a milestone that was reached, an outline for one that was not. Say that they are the agreed amounts, not the payments received, unless a source confirms them.
6. **What is missing**, only when something is.
7. **Beyond the scope**, only when there is something: what the scope left out and what it did not list, and whether it changes the amount.
8. **How it connects**, only when it exchanges data with other systems: one drawing and what each connection carries.
9. **Acceptance**: accepted or with remarks, name, signature and date.
10. **Sources**, with their date and the version that was read.

## Check before printing

- The items delivered and the missing ones add up to those of the quote, and each amount is the one of the quote.
- “Delivered” means it was seen working in the version the sources name. What was only read in the code, or tested in another environment or an earlier version, says so in its row.

## Leave out

- How it was built: commits, number of tests, structure of the code.
- Defects found and fixed on the way, unless the reader reported them.
- Plans for later. They belong to a quote.
