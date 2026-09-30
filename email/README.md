# email

A reusable Go module for sending email — the `Mailer` port, the `Message` and
`Address` types, and adapters for SMTP, in-memory capture and logging. Reused
across every project in `../` the same way [`webpush`](../webpush) is: email
delivery isn't a domain of any one app, it's infrastructure any service needs.

## Packages

| Package | Owns |
|---|---|
| `email` (root) | `Mailer` interface, `Message`, validated `Address` (`NewAddress`), `Message.Validate` — no third-party imports |
| `smtp/` | adapter: production delivery over SMTP (STARTTLS on 587 or implicit TLS on 465) via gomail; `Config.From` is the default sender |
| `memory/` | adapter: captures sent messages (`Sent`, `Reset`) for assertions in tests |
| `logger/` | adapter: logs metadata via `slog` instead of delivering (local dev, staging); the text preview is cut to 200 runes |

The root package declares the port; a consumer wires whichever adapter fits
its environment and depends only on `email.Mailer` elsewhere.

## Quick start

```go
to, err := email.NewAddress("user@example.com", "User")
from, err := email.NewAddress("noreply@example.com", "Example")

var mailer email.Mailer = smtp.NewMailer(smtp.Config{
    Host: "smtp.example.com", Port: 587,
    Username: "...", Password: "...",
    From: from, // used only when Message.From is the zero value
})

err = mailer.Send(ctx, email.Message{
    From:    from,
    To:      []email.Address{to},
    Subject: "Welcome",
    HTML:    "<p>Hello</p>",
    Text:    "Hello", // plaintext fallback
})
```

Every adapter calls `Message.Validate` first: `To` must be non-empty and at
least one of `HTML` or `Text` must be set (`ErrNoRecipients`, `ErrNoBody`).

Only `smtp` substitutes a default sender for a zero `Message.From`; `memory`
and `logger` record it as-is.

## Errors: `SendError.Permanent`

`smtp.Mailer.Send` wraps transmission failures in `*smtp.SendError`.
`Permanent` is true for SMTP 5xx replies, which must not be retried (bad
mailbox, rejected content); 4xx replies and network failures are transient
and may be retried.

```go
var se *smtp.SendError
if errors.As(err, &se) && !se.Permanent {
    // retry with backoff
}
```

## Testing

Use `memory.NewMailer()` in unit tests and assert on `Sent()`. The `smtp/`
tests run without a network.

```bash
go test -race ./...
```
