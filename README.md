# Gmail

## emailcopy

Writes on-brand email copy from a brief: marketing campaigns, newsletters, sales outreach and lifecycle emails. It prints copy for you to review and does not send anything.

### Set up

You need Go (the version in `go.mod` or later) and access to the Claude API:

```sh
ant auth login   # or set ANTHROPIC_API_KEY, ant CLI: https://platform.claude.com/docs/en/cli-sdks-libraries/cli/quickstart
go build -o bin/ ./cmd/emailcopy
```

### Teach it your brand

Add whatever you have to `brand/`. At least one of the first three is required.

| Path | What goes there |
|---|---|
| `guidelines.md` | Your voice and rules. Fill in the template and delete its first line. These win over the samples. |
| `examples/` | Past emails that sound right (`.md` or `.txt`) |
| `web/` | Website or other published copy (`.md` or `.txt`) |
| `banned.txt` | Phrases that must never appear, checked in every result |

No written guidelines? Add samples, then run `./bin/emailcopy guide`. It drafts `brand/guidelines.draft.md` for you to correct and save as `guidelines.md`.

### Write copy

```sh
./bin/emailcopy write briefs/example.md
./bin/emailcopy write -type outreach my-brief.md > copy.md
./bin/emailcopy write -json my-brief.md
```

Each email has three subject lines, preview text, a body and a call to action. The model is told not to invent facts: missing details should appear as `[[PLACEHOLDERS]]` and under "Open questions". Still check every claim before you send. "Warnings" lists banned phrases, text that inboxes may cut off, and unfilled placeholders.

### Use it from Go

The command is a thin wrapper around the `emailcopy` package: call `emailcopy.LoadBrand`, then `emailcopy.New().Generate`.

Briefs and brand material are sent to the Claude API. The model used, Claude Opus 5.6, requires 30-day data retention.
