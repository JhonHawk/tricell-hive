# Test accounts

Read before a check that signs in or uses existing records. It applies in any flow or outside one.

- Read the project's account index, `ACCOUNTS.md` in the secret location «Secrets» names; in a worktree, read and write the main checkout's file (when the host refuses the edit, follow [worktree](local-write/worktree.md)). When the file is missing, rebuild it from the persistent-memory entry `accounts/index` when one exists, marking each row unverified until a sign-in confirms it. Reuse an account whose environment, role and reach fit the check.
- The index holds one row per account: environment, role, identifier, secret source (a file in the secret location or a password-manager reference, never a value), the key file of its second factor when it has one (`totp-<account>-<environment>.key` in the secret location), what it reaches, and its status with the date it was last verified working or failing; mark a row stale with date and cause when its sign-in fails.
- In a local environment, one whose database and services run on this machine, create only the accounts and records the check needs that the index and the local data do not provide, and add each account you create or verify to the index.
- Read a second factor's current code with `python3 -I <hive-core-dir>/scripts/test-accounts/totp.py <key file>` ([totp](../scripts/test-accounts/totp.py)). In a local environment, when an account asks to set one up, set it up and save its key:
  - write the key the setup screen shows straight into its key file with a command whose output goes only to that file, such as `(umask 077; agent-browser get text <selector> > <file>) && chmod 600 <file> && python3 -I <totp.py> <file> > /dev/null`, whose last step fails when the file holds anything but a key, such as JSON output;
  - take the selector from the app's source code or from a snapshot taken before the key is shown;
  - take no snapshot, capture or publication of the screen that shows it;
  - add the file to the account's row.

  In any other environment, setting up a second factor changes an existing account: ask first, as the next point sets.
- In QA, a shared or cloud development database and deployed environments, create no accounts, records or mock data on your own initiative: use what exists, add each existing account you use to the index, and ask before creating anything a scope the user approved does not name under a warning ([effects round](../plan/external-effects.md)), as «Scope and authorization» sets for shared data.
- A child does not read or write the index: it uses the rows and secret sources its brief gives, never a value, and reports each account it created, found stale or needed and did not get; the main thread updates the index.
- At a work item's close, copy the index's rows, without values, to persistent memory under `accounts/index`; this is the close write «Persistent memory» allows.
