# Draw the frames

Read when [drawing and recording](../SKILL.md#draw-and-record), before the first drawing. This file is the only home of five rules: the width of each frame, how a screen's states and variants are drawn, which validation frames a form gets, what the stage may change in the Figma file, and how the main thread draws.

## Width

Draw each frame at the width its platform sets:

- **An app that runs only on mobile** is drawn once, at 440 px, whatever width the file's existing frames use, with no second frame. A native app runs only on mobile, and so does an app whose shell in the code and in the sibling frames is a phone shell with no desktop layout, even when it has a viewport meta tag or breakpoints.
- **A web app** is drawn at one desktop width, the one the screen's existing frames in that file use, otherwise 1440 px. When the screen is served on mobile, as [UI verification](../../hive-core/ui/ui-verification.md) reads it, it also gets 440 px frames in the [mobile phase](approval.md#mobile-phase), after the user approves its web frames: one for the screen and one for each of its states whose layout changes on mobile, such as a dialog that becomes a drawer or a table that becomes a list of cards, drawn as a crop when its web state is one. A state that changes only its text, values or messages gets none.

Determine the platform from the evidence gathered when [resolving the file](../SKILL.md#resolve-the-file). With neither code nor sibling frames, the platform the request or the ticket names decides; with none, draw it as a web app served on mobile and say so when [asking for approval](../SKILL.md#choose-examples). The main width of a screen is 440 px for an app that runs only on mobile and its desktop width for a web app.

## States and variants

Draw each state or variant of a screen, such as an error, an empty list, an open menu, an edit mode or another role's view, by what it changes against the screen's frame, so a reader sees each state without comparing two near-identical full screens:

- **Structural:** it adds, removes or rearranges regions beyond one region of the screen, such as an edit mode that turns the page into a form, sections that open or another role's view with other actions. Draw it as a full frame.
- **Region:** what changes fits in one region and the rest of the screen stays as it is, such as a form in error, an open row menu, an empty table, a dialog over the unchanged screen, or a status that changes a badge and the values of one panel. Draw it as a crop: a frame holding only that region at its real size, with the element that opens it when it has one, such as the row a menu opens from, named `<screen> · <state>`.
- **Component:** only one element changes, such as a button disabled or loading. Draw nothing: its rule is placed as [rule cards](rule-cards.md#which-rules-go-on-the-canvas) sets, an annotation on that element once settled.

When in doubt between structural and region, a state whose crop would cover most of the screen is structural. [Canvas sections](sections.md) sets where full frames and crops go.

## Prototype

No step of the stage, the plan or the build reads prototype interactions: they read the frames, their annotations and the record. Draw interactions only when the user asks for a prototype, and only for the flows the user names, such as the steps of an offer for a demo, recording each as `prototype: <flow>` in the example's record, where it stays until the user drops that flow:

- Wire the screens and structural frames of those flows. A dialog or a menu opens as an overlay: a frame holding only the dialog or the menu, taken from its crop without the opener, positioned where the app shows it, recorded as `prototype overlay: <flow> · <state> · <node>`. Any other region state stays a crop, outside the click-through: draw no full frame for it.
- The reviews, the plan and the build read the crop, not its overlay, and the frame review leaves the overlays out. A correction of a crop redraws its overlay in the same edit. After any redraw or removal, point each interaction at the current frame or overlay, update its record line's node, and check that every interaction reaches a frame that exists.

Without that request, add no interaction. Remove with a frame this work removes the interactions that lead to it, and name them in the report. When the record lists `prototype copy:` lines, or overlays of a flow no `prototype:` line names, remove those frames, their lines and their interactions, keeping the frames of the recorded flows, and remove the Prototype section when it is left empty, renumbering no other section.

## Validation frames of a form

A form, on a page or in a dialog, gets one invalid input crop among its states: the form with one or two of its fields in error, each showing its message as [criteria «Forms»](criteria.md#forms) sets, and, when the form submits to a server, the message the form shows for an error response that names no field. It gets one more crop for each field whose value shows or hides other fields or changes the form's layout, such as a company field that appears when the account type is business: that crop shows the layout the value produces, with the fields it reveals in error when they have limits; a value that changes the screen beyond the form gets a full frame, as «States and variants» sets. A field's limits, such as a maximum length or an end date after its start, get no crop of their own: they are rules, placed as [rule cards](rule-cards.md#which-rules-go-on-the-canvas) sets. A crop per field or per message would differ from the invalid input crop only in which field is marked, adding crops to review and no decision.

## What the stage may change in the file

- Create frames and sections on the app's page, so the work's sections continue that page's own. The app's page is the first that applies: the page holding the most frames of the screen's siblings, the frames measured when resolving the file; the page holding the most of that app's other screens; a page this work creates, named after the app, never after the work or its ticket. A work whose flows belong to two apps, such as a mobile app and a web portal, draws each app's section on that app's page, and its Assets and Moodboard sections on the page of its first flow.
- Create local components and variables when the frames need them.
- Change or delete only what this work created.
- Never change or delete an existing variable, style, component or page, nor anything of a shared library: return each such change to the user as a decision, as the precedence of [UI criteria](ui-criteria.md#precedence) sets. Adding this work's sections to the app's page does not change that page; renaming, reordering or deleting it, or editing a node on it this work did not create, does.

## How the frames are drawn

Draw only the [current selection](approval.md#before-repeating-a-pattern), including in a script. The main thread draws the frames, never a child, since a child starts without the conventions and corrections this session holds. When the connection runs scripts in the file, draw by script: each write defines once the pieces its frames use, such as a container on the tool's automatic layout, a button, a field, a table row and a badge, bound to the file's variables, with the app shell cloned from an existing screen, and composes the frames from them. Each piece comes from the bound library or the siblings' components, as [design library](design-library.md#draw-with-it) «Draw with it» sets. Correct a frame by changing a piece or its data and drawing that frame again, never by moving or resizing its nodes one by one: separate fixes drift from each other and from the siblings.
