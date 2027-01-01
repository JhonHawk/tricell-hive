# UI criteria

Criteria for screens, ranked below the project's own design system. Follow the steps in order.

1. **Find the design record.** Look for `DESIGN.md` at the root of the app that owns the UI, next to its package manifest; in a monorepo, the app whose screens the change touches. When it exists, read it first, then check it for staleness as [design record](design-record.md#staleness) sets.
2. **Detect when the record is missing or stale.** Follow [design record](design-record.md#detection): library, installed version, customization layer, library tools. Write or refresh the record only as [design record](design-record.md#writing) «Writing» sets; until then, use what you detected without saving it.
3. **Apply the precedence below** to every design choice.
4. **Pick a mode for each area of the app** as [criteria](criteria.md#screen-modes) sets; its screens share it. Default to operate in an app with a component library.
5. **Load what the task needs:**

   | Situation | Read |
   | --- | --- |
   | Create or change a screen, or review one | [criteria](criteria.md) |
   | Create or refresh `DESIGN.md`, or detect the library | [design record](design-record.md) |

6. **Report** as the output contract sets.

## Precedence

This section is the only home of the rule. When two sources disagree, the earlier one wins:

1. an accessibility requirement the project declares (in `DESIGN.md` or the project guide) or the ticket states;
2. the project's recorded decisions (the `## Hive` «Decisions» list of the record);
3. the customization layer (theme or preset, CSS variables, wrapper components, copied component code);
4. the library's defaults;
5. the defaults of these criteria: the guide values in [criteria](criteria.md) that are not accessibility floors, such as the 44 px touch target.

For contrast apply [its scope](#contrast) first, including before collecting evidence of a library default or token pairing. The following classification applies to the remaining checks.

- A library default that is below a default of these criteria holds. A 36 px library button is not a deviation from the 44 px guide value.
- The accessibility floors in criteria sit outside levels 2 to 5: a recorded decision, the customization layer or a library default never excuses a floor failure in what the change builds or customizes, meaning its own elements and compositions and each value it sets or overrides; a design-system token used in its documented role and pairing, as the design-system token bullet sets, is not such a value. Using a library component as the library publishes it is not building it.
- A library default is a value inside a library component used as the library publishes it: a token value, a variant or a style that neither the project's customization layer ([design record](design-record.md#detection) step 3) nor the change sets or overrides.
  Show that from those files before recording it; a value you cannot show unchanged counts as customized.
- A design-system token, from the library or the project's customization layer, that the change applies to its own element in the role its design system documents for it and on a surface the design system pairs it with, carries that system's decision: a library token counts as a library default, and a project token whose definition and role already exist on the base branch counts as an earlier customization; a project token the change adds or redefines is something it builds. Show the role and the pairing from the **Token roles** of `DESIGN.md` when it names the token, otherwise from the design system's documentation, theme files or library tools. A token used outside its documented role or on a surface the design system does not pair it with, and a value the change sets itself, are something the change builds, and so is a token whose role or pairing you cannot show.
- Without a declared accessibility requirement (level 1), a check that measures a library default itself, such as its size, spacing or radius, records `not applicable: library default` with the measured value, including when:
  - the value misses a WCAG threshold;
  - an automated audit flags it;
  - the change is the first to use that component.
- That result is neither a finding nor a defect already there: it takes no priority and no suggested fix, it is not asked to the user, and it appears only among the checks the output contract lists. Layout integrity, states, keyboard order, a missing focus indicator and accessible names stay applicable.
- A component or token the project customized earlier, which the change reuses without modifying it and which fails a floor, is not a defect of the change: list it among the defects already there, with its reason.
- With a declared accessibility requirement (level 1), a library default or an earlier customization that fails it is listed among the defects already there, also when the change is the first to use it, with its priority and marked as failing that requirement, so it reaches the user as a finding; the change's verdict still covers only what it introduced.
- Any change, whether a fix or a design choice, that alters a token, the size, radius, spacing or motion of a library component, or edits an installed component, returns to the user as a pending decision unless the brief or a recorded decision already names it. Do not apply it on your own.

### Contrast

In design and review, decide separately for each foreground and background pair in every affected state. Apply all matching requirements. Rules 1 and 2 override the exemption in rule 3. In a dialog, skipping a stock button leaves custom warning text in scope.

1. For explicit requirements covering contrast, check the scope the project or ticket requires or the user requests, including library defaults when covered. A generic instruction to check contrast in a reviewer brief supplies no such requirement.
2. Check a regression or an observed legibility problem affecting text, a control, its state or its focus indicator. An automated flag alone does not establish a regression.
3. Skip routine contrast checks for stock components and existing tokens in their intended roles and pairings only while their definitions, opacity and effective surfaces stay as designed. This includes first use and explicitly applying both tokens of a standard pair. Skip proof of origin, ratio measurements, manual follow-up and reporting for these pairs, including incidental automated results.
4. Check custom colors, new or redefined color tokens and changed combinations. Include changes to backgrounds, images, overlays and opacity even when the component itself is untouched. For a new composition, resolve an uncertain pairing from the design record or theme. If still unclear, check that combination.

Keep checking readability, visible focus and cues beyond color. For an applicable check use rendered colors or the design's actual values. Use 4.5:1 for normal text and 3:1 for large text, essential control boundaries, focus and state indicators unless the applicable requirement says otherwise. Report missing evidence. Attribute changed combinations to the change and inherited failures to the base. Prefer supported variants or correct the surrounding composition. A finding grants no permission to override a component or change a token.

## Output contract

Return:

- the decisions made and the source that justifies each, by precedence level;
- what you detected, with the file path of each item;
- the checks you actually ran, and the ones you could not run, with the reason;
- the defects already there, and each pending decision.

Never state a library API or token you did not read in that version's documentation, as [design record](design-record.md#detection) step 4 sets.
