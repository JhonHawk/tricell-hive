# Migrate callers, then delete the legacy API

Read when replacing an internal API whose callers still exist, or when planning or carrying out retirement of a public or persisted contract.

Use these steps only for a non-persisted internal API when every caller is in the repository and all can migrate in one change:

1. Find every caller of the old API, including tests, scripts and generated code, and move them to the new one in the same change.
2. Delete the old API and the tests that only pinned its internals. Update the tests that stay to assert the new contract.
3. Do not leave a compatibility wrapper, alias or fallback for callers inside the repository: it keeps two ways to do one thing.

For a public or persisted contract, such as a published API, a file format, a stored value or a schema other systems read, obtain the user's authorization for a compatibility plan with a migration and removal date. When you cannot tell who calls the old API, treat it as such a contract and ask.

In the plan, specify what evidence will establish that consumers have migrated and which consumers it covers. Before removal, check the evidence and report any consumers it leaves unverified, including gaps where consumers are unknown. Retire the contract only when the evidence meets the authorized plan's removal criterion. For example, a week of traffic cannot establish migration for a monthly client. For an offline reader, confirmation from its owner can cover that reader.
