# email

A reusable Go module for sending email — the `Mailer` port, the `Message` and
`Address` types, and adapters for SMTP, in-memory capture and logging. Reused
across every project in `../` the same way [`webpush`](../webpush) is: email
delivery isn't a domain of any one app, it's infrastructure any service needs.

## Packages

| Package | Owns |
|---|---|
| `email` (root) | `Mailer` interface, `Message`, validated `Address` (`NewAddress`), `Message.Validate` — no third-party imports |
| `smtp/` | adapter: production delivery over SMTP (STARTTLS on 587 or implicit TLS on 465) via go-mail; `Config.From` is the default sender |
| `memory/` | adapter: captures sent messages (`Sent`, `Reset`) for assertions in tests |
| `logger/` | adapter: logs metadata via `slog` instead of delivering (local dev, staging); **local development only: logs the subject and a text preview, which may contain secrets**; preview length configurable |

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

## SMTP configuration

| Field | Meaning |
|---|---|
| `Host`, `Port` | server address; `Port` must be 1..65535 |
| `Username`, `Password` | credentials; AUTH is attempted only when `Username` is set |
| `From` | default sender, used only when `Message.From` is the zero value |
| `TLS` | transport security mode (below); zero is `TLSAuto` |
| `TLSConfig` | optional `*tls.Config` (custom roots, minimum version); cloned, `ServerName` defaults to `Host` |
| `Timeout` | dial and overall per-`Send` bound; zero means `smtp.DefaultTimeout` (30s) |
| `LocalName` | name announced in EHLO; zero means `localhost` |

TLS modes (`smtp.TLSMode`):

| Mode | Behaviour |
|---|---|
| `TLSAuto` (zero) | port 465 uses implicit TLS; any other port uses opportunistic STARTTLS. Without credentials it falls back to plaintext if the server does not offer STARTTLS; **with credentials it refuses to authenticate unencrypted** and fails with the permanent `smtp.ErrTLSRequired` |
| `TLSStartTLSRequired` | plaintext connect, then STARTTLS; `Send` fails if the server does not offer it |
| `TLSImplicit` | TLS from the first byte (SMTPS), on any port |
| `TLSNone` | no TLS at all; local development only |

**Use `TLSStartTLSRequired` (port 587) or `TLSImplicit` (port 465) in production.**
`TLSAuto` is opportunistic and downgradable: without credentials the message is
sent in cleartext when STARTTLS is stripped or unavailable. Before this fix, with
credentials a STARTTLS-stripping attacker also got a `SCRAM-SHA-*`/`CRAM-MD5`
exchange in cleartext (an offline dictionary-attack transcript) followed by the
message; now no `AUTH` byte is sent unless the connection is encrypted, and Send
fails with the permanent `smtp.ErrTLSRequired`. `TLSNone` is the only mode that
authenticates in cleartext, explicitly. `Config.Warnings()` returns advisory
strings (e.g. `TLSAuto` with credentials on a non-465 port) and `NewMailer` logs
them via `Config.Logger` (default `slog.Default()`).

**Phase-5 consumers (finance):** set `TLS: smtp.TLSStartTLSRequired` for a
submission port such as 587, or `TLS: smtp.TLSImplicit` for 465, and call
`Config.Validate()` and `Config.Warnings()` at startup. Leaving the zero value
works but logs a warning.

`Config.Validate()` reports misconfiguration (host, port range, `From`,
credentials unless `TLSNone`, TLS mode, negative timeout) as joined sentinel
errors. `NewMailer` does not call it; call it at startup.

### Context and timeouts

`Send` honors `ctx` for the dial and the entire SMTP exchange: cancelling it or
hitting its deadline closes the connection and returns promptly. `Config.Timeout`
additionally caps each call. The result is a `*SendError` wrapping
`context.Canceled` or `context.DeadlineExceeded`, so `errors.Is` works. A
context that is already done fails without dialing. Each `Send` uses its own
connection, so a `Mailer` is safe for concurrent use.

## Errors: `SendError`

`smtp.Mailer.Send` wraps transmission failures in `*smtp.SendError`. Message
validation errors (`ErrNoRecipients`, `ErrNoBody`) are returned unwrapped.

| Failure | Classification |
|---|---|
| SMTP 5xx reply (bad mailbox, rejected content, bad credentials) | permanent: do not retry |
| SMTP 4xx reply | transient |
| certificate verification failure, `ErrTLSRequired` (STARTTLS required but not offered), no supported / refused authentication mechanism (configuration errors) | permanent |
| network errors, refused connections | transient |
| context cancellation or deadline | transient |

The `Permanent` field is kept for compatibility; because a method cannot share
its name, use `IsPermanent()` / `Temporary()` or depend on the adapter-neutral
`email.Classified` interface:

```go
var c email.Classified
if errors.As(err, &c) && !c.IsPermanent() {
    // retry with backoff
}
```

## Retries and duplicate sends

A connection reset or timeout after the DATA terminator is classified transient,
but the server may already have accepted the message, so a blind retry can deliver
a duplicate. Without `Message.MessageID` a fresh `Message-ID` is generated on every
`Send`. Set `MessageID` (`<id@domain>`, no whitespace) once per logical message and
reuse it on every retry so receivers can deduplicate. `Message.Validate` rejects a
malformed one with `email.ErrInvalidMessageID`.

## Addresses

`email.NewAddress` does not support SMTPUTF8: an internationalized domain is converted
to punycode (`a@bücher.de` becomes `a@xn--bcher-kva.de`) and a non-ASCII local part
is rejected with `email.ErrNonASCIIAddress`.

## Other adapters

- `memory.NewMailer()` records every message; `Sent()` returns a copy and
  `Reset()` clears it. Use it in unit tests.
- `logger.NewMailer(*slog.Logger, ...logger.Option)` logs from, to, subject and a 200-rune text
  preview (at Info level) via `slog` instead of delivering. **Local development only: real
  bodies contain reset tokens and magic links, and this adapter writes them to your logs.**
  `logger.WithPreviewRunes(n)` changes the preview length; a negative `n` disables it.

Both validate the message like `smtp` does and keep `Message.From` as given.

## Testing

Use `memory.NewMailer()` in unit tests and assert on `Sent()`. The `smtp/`
tests run against an in-process scripted SMTP server (STARTTLS, AUTH, error
replies, delays) and need no network.

```bash
go test -race ./...
```
