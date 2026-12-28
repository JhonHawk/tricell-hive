# Design library

Read when [resolving the file](../SKILL.md#resolve-the-file), before listing manual work, whatever the app's `DESIGN.md` declares. This file is the only home of five rules: which records of the sibling screens to read, which Figma library the frames are drawn with, the inventory written before the first drawing, how each piece is drawn, and how a yes to recording the file and the library is kept for the plan. [Design record](design-record.md) defines the two fields.

## Sibling records

Search the plan files and the `examples.md` files of the work folders under `_support/workspace/` for the file's location together with each sibling's frame node, since node identifiers repeat across files; use a filtered read. When a sibling has a record, read it for decisions and corrections. Apply [coverage](../../hive-core/ui/ui-example.md#coverage) before reusing an approval.

## Which library binds

Bind one Figma library when resolving the file. Choose the one that holds the app's components and variables. A library of another design tool does not count. Take the first of these that gives one:

1. **The conversation.** The library the user named or shared in this conversation as the place of the app's components, by name or link. For a link to a Figma file other than the resolved file: it is that library when the user presents it as a library, kit, design system or source of the components; it is not when the user links it as the screen to replicate or a reference to follow; with no stated purpose, it is only when the connection lists it among the libraries the resolved file has enabled. When the user gave more than one library, take none and no other source yet: ask once, as an open question in the text, which holds the app's components, and bind the one they name.
2. **The design record.** The library the app's `DESIGN.md` declares in its `**Design library:**` field.
3. **Detection.** With neither, gather the libraries these three sources show:
   - the libraries whose components the sibling frames instance or whose variables they bind, read from the siblings' node trees: an instance whose main component, or a binding whose variable, lives outside the file comes from a library;
   - the library that the example record of a sibling names, in the records «Sibling records» finds;
   - the libraries the file has enabled, as the connection lists them; skip this source when the connection cannot list them.

   One library: bind it. Several: bind the one the sibling frames instance components from; when that leaves none or more than one, ask once, as an open question in the text, which holds the app's components, and bind the one named. No library shown, or none named: bind none.

Binding none changes only where new pieces come from: the frames still reuse what the siblings use, as «Draw with it» sets.

When [listing manual work](../SKILL.md#list-manual-work), name the bound library and its source from the three above, or say none was found. If the file lacks the bound library, include adding it to the file.

## Inventory

Before the first drawing, write the inventory in `examples.md` in the work's folder, alongside the [example record](example-record.md). When that file does not exist, create it with the tool, the file's location, the bound library and its origin. When it exists, as when the stage runs again for this work, keep every line it holds and add the inventory lines it lacks, with one exception: when the bound library is not the one the file names, replace that line and write every `searched:` line again. Add the frames, statuses and remaining lines when [recording the drawings](../SKILL.md#draw-and-record).

- `uses: <piece> · <component or variable> · <its library, or local> · <sibling node>`: one line per distinct component the sibling frames instance and per variable they bind, read from their node trees, whatever its origin: any library, or the file itself.
- `searched: <piece> · <terms> · found <component>`, or `· not found`: one line per piece the work's screens need, except a piece whose `uses:` line already names the bound library, such as a table header, a table cell, a card, a badge, a date picker, tabs or a chart. Search the bound library through the connection with two terms before writing `not found`: the piece's kind, and the name the app's code gives its component. With no bound library, write no `searched:` lines.

## Draw with it

Each piece and variable comes from the first of these that gives it, as an instance of the component or a binding to the variable:

1. the bound library, when the piece's `uses:` line names that library or its `searched:` line reads `found`;
2. the component or variable its `uses:` line names, from another library or from the file itself, whether or not a library is bound.

Define a piece or a variable in the file only when neither gives it, place the piece in the section [canvas sections](sections.md) sets for them, and record it as a `candidate: <piece> · <node>` line. List these candidates when [asking for approval](../SKILL.md#choose-examples). If the file still cannot use the bound library after the listed manual work, draw with your own pieces and disclose that in the same message.

## Record it

In the first applicable [approval round](approval.md#choose), ask once per work whether to record the file and library in the app's `DESIGN.md`. Cover every applicable case in one decision.

- it has no `**Design file:**` field, or one that names a Figma file other than the resolved file;
- a library is bound, and it has no `**Design library:**` field, or one that names a Figma library other than the bound one;
- a file was resolved or a library bound, and the app has no `DESIGN.md`, or it has no `## Hive` section.

A field that names a file or a library of another design tool stays as it is: ask nothing about it. Show in the decision each value exactly as it will be written, beside the value it replaces when the field already holds one.

A yes writes nothing in the repository and asks no delivery question, whether or not the app has a `DESIGN.md` with a `## Hive` section: write `record: <the fields asked> · pending` in `examples.md`, with each value as the decision showed it, and name it as pending in the report. The plan that follows adds the task that writes those fields, or the record with them when the app has none, as [UI decisions](../../hive-core/ui/ui-plan.md) sets; a request whose deliverable is the design has no plan, and its close names the yes as pending.

On a no, write `record: <the fields asked> · declined <date>` in `examples.md`, so the work does not ask again.

While [unattended delegation](../../unattended-delegation/SKILL.md) is active, ask none of the questions of this file: bind the library the conversation, the design record or detection gives without asking, bind none when the conversation gives more than one or detection leaves none or more than one, do not write `DESIGN.md`, and report as unresolved a file or library that `DESIGN.md` does not declare or declares differently.
