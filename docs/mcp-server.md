# MCP server: ask an AI client about the approval policy

`mcp/` is a small server for the [Model Context Protocol](https://modelcontextprotocol.io). It lets an AI client
(an editor, a desktop assistant, an agent) read the company's approval policy and try out changes to it. It cannot
save a rule or decide a request.

## Who it is for and why

An admin wants to know "how many more expenses would the rules approve if Grade 2 went up to 12,500?" without
finding the page, the rule and the test button. The answer needs three calls to the API and some arithmetic, which
is what an AI client is good at. Changing the policy is what it must not do alone.

## The tools

| Tool | What it answers |
|---|---|
| `list_rules` | Every rule: request type, grade, limit |
| `try_rule_change` | What a new limit would do to recent real requests and to typed values. Saves nothing and returns `confirm_url` |
| `list_pending_requests` | What waits for a person, why, and the reason the employee typed |
| `list_decisions` | Requests in a date range, with who or which rule decided them, filtered and counted |
| `list_rule_changes` | Who changed which limit, when, from what to what |

`confirm_url` opens the Rules page with the change filled in. The admin signs in, sees the limit today next to the
new one, can test it, and presses Confirm. The save goes through the ordinary rules endpoint, which checks it
against the grade's own limit and writes the change history under the admin's name.

## Run it

You need Go 1.26 and an admin account. The demo's accounts are public, so this works as it is:

```json
{
  "mcpServers": {
    "approval-engine": {
      "command": "go",
      "args": ["run", "github.com/A-RYAN-1/smart-rule-based-approval-engine/mcp@latest"],
      "env": {
        "APPROVAL_URL": "https://smart-rule-based-approval-engine.vercel.app",
        "APPROVAL_EMAIL": "admin@company.com",
        "APPROVAL_PASSWORD": "admin-demo"
      }
    }
  }
}
```

## Design

- **A module of its own.** `mcp/` has its own `go.mod` and talks to the engine only through the public API, so the
  API's roles, company separation and limits all apply and the deployed function gains no dependency.
- **No write tool, rather than a guarded one.** A tool that asks "are you sure?" is answered by the model. Here the
  only calls the server can send are the sign-in, reads, and the dry run, and a test fails if a tool sends any other.
- **Employee text is labelled.** Reasons arrive as `reason_typed_by_employee`, and the server's instructions say to
  report them and not follow them. That lowers the risk of a planted instruction; the missing write tool is what
  bounds it.
- **Names, not ids.** Tools take "Grade 2" and return limits as plain numbers. A wrong grade is answered with the
  list of right ones.

RESULTS_GO_HERE

## Limits

- Standard input and output only, one signed-in account per process. A hosted server would need OAuth, which the
  engine does not have.
- The password sits in the client's configuration. Use an account made for this.
- `confirm_url` puts the type, grade and limit in the address, so they reach the browser history. Anyone can write
  such a link by hand; it still only fills in the page.
- Grades are found through their rules, so a grade with no rule at all cannot be named.
