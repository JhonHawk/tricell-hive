---
title: Create design
description: Design work in four entries, which draw a new screen in your Figma file before the plan, correct frames you name, review a design someone else drew, or create or refresh DESIGN.md.
---

Create design has four entries; the first two make up an optional stage before the plan:

- **Draw** a new or recomposed screen as frames in your Figma file, before the work is planned.
- **Correct** frames that a request names as the target.
- **Review** a design someone else drew, given as a Figma link or an image. One reviewer agent, in a thread of its own, returns the findings by priority, the states the design lacks, each business rule it leaves unsettled as a question, and a verdict. It draws, moves and changes nothing; an image needs no Figma connection, and a Figma link needs one that can read, not write. A measurement that needs the file's nodes, which an image cannot give, is reported as not run.
- **Create or refresh `DESIGN.md`**, the app's verified record of its component library, customization layer and decisions, which draws nothing.

The rest of this page describes drawing and correcting. It settles what a screen looks like before the work is planned. The agent draws one example of each screen as frames in your Figma file, following the screens your app already has, a reviewer agent checks it before you see it, you approve or correct it, and the approved frame becomes the reference that [Plan](/flows/plan/), [Build](/flows/build/) and [Verify](/flows/verify/) compare against. The stage is optional: nothing forces you through it.

## When to use

[Hive mode](/flows/hive-mode/) recommends this stage in its next-step block, naming your Figma file, when the host has a connection that can write to Figma, that file is known (you named it in the conversation, your app's `DESIGN.md` declares it, or the project's memory records it), and the work brings a new screen, even one whose layout your existing screens already set and even when the change would otherwise go straight to Build, or changes an existing screen by adding, removing or moving a region whose composition nothing fixes. That holds after assessing a ticket too. A change that keeps the screen's layout, such as a button, a copy, a field or a column, gets no recommendation, and neither does work that runs [unattended](https://github.com/JhonHawk/tricell-hive/blob/master/content/skills/unattended-delegation/SKILL.md). You can also type the command yourself, or ask for a design as the deliverable, such as replicating a screen in Figma. The [design stage rule](https://github.com/JhonHawk/tricell-hive/blob/master/content/skills/hive-core/ui/design-stage.md) sets the connection check, the offer, the file and one example per screen.

Without a Figma connection, or without a known Figma file, Hive mode does not offer the stage: the work goes from Hive mode to [Plan](/flows/plan/), which draws its sketches in text. Typing the command yourself still runs it, and it asks you for the file.

Example requests:

```text wrap
Design the new billing summary screen in Figma before we plan it.
Replicate the checkout screen in our Figma file.
```

## What it asks you

Typing the command, or choosing the stage in the next-step block, is your instruction for the agent to write to the Figma file what this work creates. A write that spends money or paid quota still gets its own question.

- The Figma file, only when the project's `DESIGN.md` does not declare it and you have not named it. The agent asks once, in the text; without a file, the work goes on to Plan.
- Which Figma library holds your app's components, only when you gave more than one in the conversation, or you gave none, `DESIGN.md` declares none, and the agent finds several without your existing screens pointing to one of them. A library you name or share in the conversation as the place of your components counts without being declared; a file you link as the screen to replicate does not.
- Before the first drawing, a list of the steps only you can take in Figma, such as publishing a library the frames need, or a statement that there are none, and the library the agent will draw with and where it found it. Then, before it draws, one line naming the sections it expects to create on the canvas. The agent does not wait for an answer; a later reply makes it regroup what it drew.
- One decision to approve or correct the completed set of screens. A web app is drawn at its desktop width; an app that runs only on mobile is drawn once, at 440 px, whatever width the file's existing frames use. The agent reads the platform from your code and the existing frames, and says so when it has to assume a web app. The agent names its recommended example for each screen with alternatives; you can name a different one with your corrections. Corrections name the affected screens, leave the others approved, and return only the affected screens for approval.
- When a web app is served on mobile, a second approval for its 440 px frames, which the agent draws only after you approve the desktop set: one for each screen and for each state whose layout changes on mobile, such as a dialog that becomes a drawer; a state that changes only its text gets none. They go through their own review before the question. A desktop correction you ask for at this point redraws that screen's mobile frames too, and both come back for approval. The [approval reference](https://github.com/JhonHawk/tricell-hive/blob/master/content/skills/create-design/references/approval.md) holds this mobile phase.
- Once per work, in the same round, whether to record the Figma file and the library in the app's `DESIGN.md` when they are not declared there or it declares another Figma file or library, with each value shown as it will be written beside the one it replaces. A yes stays pending: the stage writes nothing to the repository, and the plan writes the two fields as it writes any other `DESIGN.md` change.
- Once per convention, in the same round, whether to record in `DESIGN.md` a convention your correction set for more screens than this one, such as the row actions of every list, so later screens follow it.
- In the same round, each business rule the frames decide that nothing settled yet, such as whether a rejection needs a comment or who may approve, as a decision of its own: approving the set does not approve its rules. What your request, the ticket, research, the decisions recorded in `DESIGN.md` or the existing screens and their code already settle is not asked, and a rule that meets none of the [criteria for asking](https://github.com/JhonHawk/tricell-hive/blob/master/content/skills/hive-core/messages/questions.md) is listed among the decisions taken, which your reply can change. The reviewer agent looks for these rules too, without seeing the drawer's list.

## What it produces

- Frames on the page of your Figma file that holds the screen's sibling screens, or else your app's other screens, one per screen unless you asked for alternatives for a screen you named, drawn with the project's design system, real labels and data of realistic volume. Nothing the work creates is left loose on the page: it sits in named, numbered sections, by default one for the pieces the work defines, one for reference material and one per app, each created only when it has content, or the grouping you asked for. An app's section carries the work's ticket in its name, such as `03 · ABC-123 · Check-in`, and holds one child section per view of a module, or per user flow when its screens follow one another on one task, named `N · <view or flow>` so you find it in the layers panel: its screens in a row, each desktop screen with its rule card beside it and the same step between screens, then its states after a «States and variants» label, which share their screen's card. Sections are filled light gray, or with the colors your page's sections already use, a child section lighter than its parent, so white frames stand out. The mobile frames of a web app go in a twin section, `03 · ABC-123 · Check-in (mobile)`, beside the desktop one, with the same child sections and numbers and no cards of their own. The sections continue the page's numbering and its direction: below everything on the page, aligned with the existing sections, when the page stacks them in a column, and to the right otherwise; a twin always sits to the right of its desktop section. The [canvas sections reference](https://github.com/JhonHawk/tricell-hive/blob/master/content/skills/create-design/references/sections.md) holds the measures. A new page, named after the app, appears only when the file has none for that app's screens; a work for two apps puts each app's flow on that app's page. Frames that already existed are not moved into a section without asking you, and a rule card for one of them stays beside it. The main agent draws them itself, by script from shared pieces on the tool's automatic layout with your app's shell, so spacing stays the same across screens. The agent draws with a Figma library when you named or shared one, your app's `DESIGN.md` declares one, or your existing screens already use one: before drawing it lists the components those screens use, from any library or the file itself, and searches the library for each piece the new screens need, so those pieces are instances of the same components, and the record lists any piece the library lacks as a candidate to add to it. When the work has more than one screen, the agent draws one first, has it reviewed, fixes it and gives you its location without stopping, then draws the rest from its pieces. A reviewer agent compares the frames with your request, your existing screens, that library and your recorded decisions before you see them, and the message names anything it left open. The agent changes or deletes only what this work created, and returns any change to an existing style, variable, component or shared library to you as a decision.
- For a form, one invalid input frame among its states, with one or two fields in error and the form's message for a server error that names no field, plus a frame for each field whose value shows or hides other fields or changes the layout; a field's limits get no frame of their own, and the card leaves off the limits reused from the ticket, a spec, the storage or an existing field, which reach the plan from their source. Details are in the [draw reference](https://github.com/JhonHawk/tricell-hive/blob/master/content/skills/create-design/references/draw.md).
- A rule card beside each screen that has business rules its frames' own text does not say: a separate annotation, outside the frame and not part of the interface, opening with a line that counts its rules by origin. The rows come in blocks by origin, in this order: still to decide, numbered so you can point to one, each keeping its number; assumptions; your decisions with their date; the specification, each row ending with its identifiers; and cancelled, each with its reason. Each row opens in bold with the part of the screen it governs, marked on mobile when it holds only on the 440 px frames, followed by the rule in one or two sentences. The mobile frames share their screen's card, which gains its on-mobile rows when they are drawn. The agent draws the cards after it reconciles the reviewer's first pass, and the reviewer's second pass covers them; when you answer a rule, its row is updated in the same turn. When the agent later draws on, corrects or regroups a page, it rewrites in this format each card the work drew earlier in another one and folds a second card of the same screen, such as one for its buttons, into that screen's card. Details are in the [rule cards reference](https://github.com/JhonHawk/tricell-hive/blob/master/content/skills/create-design/references/rule-cards.md).
- When you approve an example and the work names a ticket, the business rules the work adopted, which the ticket does not already state, are written to that ticket without asking: a section in its description, which leaves the rest of the text as it was, and a comment saying what was added or cancelled. A rule that a later decision replaces is marked cancelled with its reason, never deleted. The same write happens when the [build](/flows/build/) starts and at the [close](/flows/close/); the [business rules reference](https://github.com/JhonHawk/tricell-hive/blob/master/content/skills/hive-core/business/business-rules.md) holds the record and the write.
- A record of the approved example, kept with the work's files under `_support/workspace/` and copied into the plan: the file's location, the node of each frame, a local image of it, and its status. The stage publishes nothing to the [viewer](/viewer/).
- When you say yes to recording the Figma file and the library, a pending entry in the record for the plan to write; a field that already holds another Figma file or library is replaced only after the question showed you both values. The stage edits no repository file. Details are in the [design library reference](https://github.com/JhonHawk/tricell-hive/blob/master/content/skills/create-design/references/design-library.md).

## How it ends

When a rule would add a capability you did not ask for, change data or settings other screens use, or change a permission, the agent stops drawing the screens it shapes, asks the approval of the others, and ends with the command to start [Hive mode](/flows/hive-mode/) for those rules; when the stage runs again, it picks up its record and draws only the stopped screens.

Once every screen is approved, together with its mobile frames when the app is served on mobile, the agent ends with the command to start [Plan](/flows/plan/), naming the approved example; it offers [Build](/flows/build/) instead only when Hive mode had offered Build too, the approved screens add no region you had not asked for, no `DESIGN.md` entry is still waiting to be written, and no rule is still waiting for your answer. If you said yes to recording a convention, the Figma file or the library in `DESIGN.md`, the plan includes the task that writes it, delivered with the change. When the design itself was the deliverable, the work is not reported as done before you approve the example, and it then runs [Close](/flows/close/), which closes it as an operational task and names each `DESIGN.md` entry still pending.

## What it does not do

- It does not draw in text or offer examples without a Figma connection.
- It does not draw alternatives unless you ask for them, and then only for the screen you name.
- It does not edit the repository, or change existing variables, styles, components or pages in Figma.
- Its review entry does not draw, correct or approve anything.
- It does not plan or build the screen.

## Related flows

- [Hive mode](/flows/hive-mode/) recommends the stage, and continues into it in the same turn when your request's deliverable is the design.
- [Plan](/flows/plan/) follows and takes the approved example as the screen's reference.
- [Build](/flows/build/) and [Verify](/flows/verify/) compare the built screen against that example.

## FAQ

### Do I need Figma to use Hive?
No. Without a connection that can write to Figma the stage does not run, and Plan draws text sketches instead.

### Can I skip the stage?
Yes. Reply that you want to go straight to Plan; the recommendation is one reply among others.

### Where is the exact rule?
Source: [content/skills/create-design/SKILL.md](https://github.com/JhonHawk/tricell-hive/blob/master/content/skills/create-design/SKILL.md)
