# Architecture documents

Read before writing how a system is built, or how it goes live, after [printed documents](../print-documents.md), which holds the markup and what every format shares. A drawing on its own, or an explanation for someone who will not act on it, is an HTML report.

The reader decides whether to authorize the work, what it costs each month and what is still open. Development and infrastructure then work from the same pages, so every piece, task and decision keeps one code, the same in the drawing, the tables and their own tools.

Start from [architecture-document](../../assets/print/examples/architecture-document.html), with `pages: 7` for one environment and `pages: 12` for two in full.

## Sources

- What runs today: the code, its versions from the lock files, and the configuration of each environment. A README says what someone meant.
- The provider's account or inventory, and its price page, each with the date it was read.
- The decisions, tickets and earlier documents, with their codes.
- Measurements, with where they were taken from, when and how many samples.

## Ask when missing

Which environments it covers and which one is decided first; who authorizes the opening and the monthly cost; how much data can be lost and how long the service can be down; and whether the provider or the region is already chosen. What the user leaves open goes to what is left to decide. Never assume a price: a piece without a source prints as to quote.

## Blocks of an environment, in this order

Each environment is a `part` with its own cover, map and codes, such as `P01` in production and `Q01` in test, with a letter that no code of the sources uses. The first one is the one the reader decides on.

1. **Cover.** The title says what happens, such as “How Room Booking goes live”. The strip has 3 or 4 `facts`: the known cost a month, the cost of each release, the pieces still to quote and the tasks.
2. **Map**, on white, under the cover. Each box says its code and name, what it is, and its cost or its state. The path of a visit is a `main` wire and the rest are `soft`. The legend names only the treatments used.
3. **What is left to decide**, up to 4 `steps`. The number is the one on the box it stops: `bad` for a decision, `warn` for a datum to quote or confirm.
4. **Risks**: the risk, its effect, and what answers it with its task.
5. **Pieces and cost**: code, piece, provider, what raises its cost when the source says it, and the cost a month. The total adds the monthly amounts that are known and its label says what it leaves out; with none known there is no total. A cost by the hour, by use or per release keeps its unit in the cell. A `note` under the table lists what is still to quote and is not a piece, such as traffic.
6. **What each piece must meet**: one `requirements` section per piece, with its tasks and 1 to 3 conditions someone can check.
7. **Public routes**: who uses each one, the route and what to check.
8. **How a version is released**, or how the change of system is done: a `schedule lanes` with a row per server, or per version when the provider runs the servers, the `phases` under it, and one line with what happens if it fails after the switch.
9. **Tasks**: their order as a drawing, then what is done, what it delivers and what it depends on.
10. **When to open**: two lists of conditions seen from outside, one to open and one to call it stable.

What enters this release, how it is tested and what gets measured go, when the source has them, as an `h2` with text, a list or two `columns`, after the block they complete.

## Sections for the whole system

They go after the environments, each only when the source has it, and each on what the reader has to know:

- **What it is built with**: layer, technology, version and why.
- **What happens when** someone does the main action: up to 6 `steps`.
- **What was measured** to choose, as `bars` with the median and the 95th percentile. A note says where, when and how many samples, and what it does not prove.
- **Alternatives that were compared**: what each one gives, what it costs, its price and the result.
- **Decisions already taken**: code, decision, why, what it closes and its date.
- **Where everything lives**: the folders someone needs to find first.
- **How sure each fact is**: where it was seen, and `Confirmed`, `Estimated` or `Not tested`.

Last, the sources, with their date and what was not read.

## Blocks only this format has

- `<section class="part" data-name="Test" id="test">` holds one environment. It starts a page with its own `cover`, and its name goes beside the page number. Only the first cover has a `masthead`. What follows the last part belongs to the whole system.
- `requirements` fills two columns with a `section` per piece: `<h3><span class="key">P03</span>Load balancer<small>T3, T6</small></h3>` and its list.
- `schedule lanes` has a row for what runs today and one for what replaces it, without a name and each in its own color: every block of today's is `closing` and the new one's are not. A filled block receives the visits, `optional` is stopped, and `later`, dashed, runs in private or only for a while. `phases` is the numbered list under it, with `data-cols` equal to its steps, and `data-periods` is twice that number, so a line marks where each step starts.

## Check before printing

- Every code of the map is in the table of pieces and in the requirements, and the other way around.
- The total is the sum of the known costs, and the cover, the open decisions and the table with its note name the same number of things to quote.
- Each risk names a task that exists, and the drawing of the tasks says the same as the column of dependencies.
- What runs today and what is proposed are never told in the same tense.
- A task or a piece of this document is cited in plain text, such as (T6); `<code>` is for what lives in another tool.

## Leave out

- Code, configuration files and commands. Name the file instead.
- Addresses of private machines, account numbers and names of users.
- Virtues of a technology that would hold for any project.
