# Form validation

Read when a change adds or changes a form field, or an endpoint input that a user types. Read it in any flow, also for a change to the endpoint alone.

A field without limits passes every test written for its normal values and breaks only when real data arrives: an unbounded text copied into a token or a header can lock an account out of every later request, and a range whose order nobody checks reaches the server and comes back to the user as an unrelated error.

- **Decide each field's limits in the plan.** For each field the change adds or changes, write whether it is required, its type and format, the maximum length of a text field, the range of a number or a date, and the order between related fields, such as an end after its start. Every text field gets a maximum, since the storage, tokens and headers that carry its value have one even when the form does not. Reuse a limit that the ticket, a spec or an existing field holding the same data already sets; any other limit is a business rule the user decides, as criterion c of [questions](../messages/questions.md) sets.
- **Enforce the same values on the server.** The server validates every field it receives against those limits, those the client already checks included, since a request can skip the client. When the project shares a schema or a contract between client and server, both read each limit from it.
- **Reject with the field's name.** The server answers an invalid field with a validation error in the project's error format that names the field and what to change, and stores nothing.
- **The client** behaves as the checks of [UI criteria «Forms»](../../create-design/references/criteria.md#forms) measure, which the UX review judges.
- **Tests.** For each limit, the server's owner test accepts the value at the limit and rejects the next one, as [tests](tests.md) sets for a boundary value.
