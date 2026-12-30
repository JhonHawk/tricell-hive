---
name: create-report
description: Create a printed PDF laid out for its type of document, such as a quote, a short commercial proposal, a status or delivery report, an architecture document, an audit report or a requirement document (PRD) already written, with the issuer's brand when it has one; create a visual HTML report, printable paper, comparison, explainer, or deck when the requested deliverable needs presentation layout; or scaffold, extend or audit a Starlight documentation site, such as a user manual or a spec site. Not for routine verification evidence, status questions in chat, research notes, plans or Markdown findings.
---

# Durable reports

When documentation should live as a maintained, searchable Starlight site, read [docs site](references/docs-site.md) instead of the steps below.

Before writing the support deliverable, read [layout and retention](../project-layout/references/layout.md).

For verification evidence, check [delivery](../hive-core/close/close-report.md#delivery) before choosing a document. Use this skill for a requested visual or printable deliverable. A request to save findings for later does not by itself call for a document: keep resumable research in a Markdown work record, placed where that reference puts research records. Preserve an explicitly requested format. What the user asks in the chat, such as how the work is going, a status update or a handoff, is answered in the chat as text; a separate report they request as a document follows its requested or required format. Viewer publication belongs to [walkthrough](../hive-core/ui/walkthrough.md), not these assets.

Put the deliverable in the destination the workspace guidance resolves; do not invent one or overwrite a retained record without authorization.

## Printed documents

A document of one of these types prints as a PDF from a content file:

| The reader receives | Guide |
| --- | --- |
| A quote for a project, or a short commercial proposal | [quote](references/formats/quote.md) |
| The progress of a plan, and whether its date holds | [status report](references/formats/status-report.md) |
| Finished work to review and accept | [delivery report](references/formats/delivery-report.md) |
| How a system is built, what it costs and how it goes live | [architecture document](references/formats/architecture-document.md) |
| The findings of a review of code, security or a process | [audit report](references/formats/audit-report.md) |

A requirement document in PRD format prints from its own Markdown, without a content file or the steps below: read [requirement documents](references/formats/prd-document.md) instead.

1. Read the guide of the type, [printed documents](references/print-documents.md), which holds the markup, the components and how to compose a page to be read, and the sources the guide names. When the issuer has a brand, or the user asks for one, read [brand profile](references/brand-profile.md).
2. Ask, in one round, as [asking a round](../hive-core/messages/questions.md) sets, what the guide needs and the sources and the profile leave open: what none of them says, and what two sources say differently. The reader, the issuer, the signer, the currency and the validity of an offer are asked whenever the document uses them and they are missing, in place of criteria a to f of [what to ask](../hive-core/messages/questions.md#what-to-ask), since the reader takes them as a commitment.
3. Copy the guide's example and write the document in its reader's language, keeping the order of the blocks. Name the file `<type>-<subject>-<date>` in that language, unless the project has its own convention.
4. Print it with `python3 -I <skill-dir>/scripts/print_report.py <content.html> --source <source>`, one `--source` per source, whole, since what an extract omits is not reported, `--rules <prd.md>` when it cites rules of a requirement document by their code, and `--forbid <word>` for each word this reader must not see, such as another client's name or an internal cost. Correct the content until it exits with 0: it writes no PDF while a check fails. With `--source` it also lists, without stopping, each figure and date of the document that no source says: name where each one comes from, such as a sum or a page you read, and correct the one that comes from nowhere. It reads no digit alone, such as 3 teams: check those yourself. After codes 3 and 4, for no browser or one that failed, it leaves a printable page instead: tell the user where it is and how to print it, as its message says, and never install a browser or a converter for this.
5. Look at every page, with the host's image or PDF viewer or an installed tool such as `pdftoppm`, for what the checks do not measure, such as a chart that contradicts the text beside it. When you could not see the pages, say so.
6. Deliver the PDF, the content file beside it, a message the user can send with it, and what step 4 lists: the figures and dates that no source says, with where they come from, and the figures, codes and dates of the sources that the document leaves out.

## HTML reports

For any other deliverable, choose the asset that matches what the reader receives:

| Need | Asset |
| --- | --- |
| Operational report or findings | [template](assets/baseline.html) |
| Formal printable document | [template](assets/skeleton-paper.html) |
| Concept or research explanation | [template](assets/skeleton-explainer.html) |
| Code-review verdict | [template](assets/skeleton-review.html) |
| Unresolved option comparison | [template](assets/skeleton-comparison.html) |
| Guided presentation | [template](assets/skeleton-deck.html) |

Copy an asset and replace its placeholders with accurate content in the session language, keeping its responsive and print behavior unless the report needs a deliberate alternative.

Reports are offline by default: keep styles, scripts, images and diagrams in the file. If an external asset is necessary, add `<meta name="flow-report-assets" content="external">`, name the dependency in the report, and make the readable content work without it. Include a short provenance footer with the date, inputs and relevant paths.

Run [the self-check](scripts/self_check.py) with `python3 <skill-dir>/scripts/self_check.py <report.html>` after writing and fix failures. For inline SVG diagrams, also run [the geometry check](scripts/verify_geometry.py) with `python3 <skill-dir>/scripts/verify_geometry.py <report.html>`. Read [the diagram grammar](references/diagram-grammar.md) before drawing or modifying an SVG diagram, and [the SVG construction rules](references/diagram-svg-construction.md) before writing or changing SVG markup.
