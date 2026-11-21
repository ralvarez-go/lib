# email

A reusable Go module for sending email: the `Mailer` port, the `Message` and `Address` types, and adapters for SMTP, in-memory capture and logging. Email delivery is infrastructure any service needs, not the domain of one app.

The root package declares the port; a consumer wires whichever adapter fits its environment and depends only on `email.Mailer` elsewhere.

---

## Packages

- **`email`** (root) — `Mailer` interface, `Message`, validated `Address` (`NewAddress`) and `Message.Validate`. Its only third-party import is `golang.org/x/net/idna`, used to validate internationalised domains.
- **`smtp/`** — production delivery over SMTP (STARTTLS on 587 or implicit TLS on 465) via go-mail; `Config.From` is the default sender.
- **`memory/`** — captures sent messages (`Sent`, `Reset`) for assertions in tests.
- **`logmailer/`** — logs metadata via `slog` instead of delivering (local dev, staging). **Local development only:** it logs from, to, subject and a 200-rune text preview, which may contain reset tokens and magic links. `logmailer.WithPreviewRunes(n)` changes the preview length; a negative `n` disables it.

## Usage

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

Every adapter calls `Message.Validate` first: `To` must be non-empty and at least one of `HTML` or `Text` must be set (`ErrNoRecipients`, `ErrNoBody`). Only `smtp` substitutes a default sender for a zero `Message.From`; `memory` and `logmailer` record it as is.

---

## SMTP configuration

- **`Host`, `Port`** — server address; `Port` must be 1..65535.
- **`Username`, `Password`** — credentials; AUTH is attempted only when `Username` is set.
- **`From`** — default sender, used only when `Message.From` is the zero value.
- **`TLS`** — transport security mode (below); zero is `TLSAuto`.
- **`TLSConfig`** — optional `*tls.Config` (custom roots, minimum version); cloned, `ServerName` defaults to `Host`.
- **`Timeout`** — dial and overall per-`Send` bound; zero means `smtp.DefaultTimeout` (30s).
- **`LocalName`** — name announced in EHLO; zero means `localhost`.

`Config.Validate()` reports misconfiguration (host, port range, `From`, credentials unless `TLSNone`, TLS mode, negative timeout) as joined sentinel errors. `NewMailer` does not call it, so call it at startup. `Config.Warnings()` returns advisory strings (for example `TLSAuto` with credentials on a non-465 port) and `NewMailer` logs them via `Config.Logger` (default `slog.Default()`).

### TLS modes (`smtp.TLSMode`)

- **`TLSAuto`** (zero) — port 465 uses implicit TLS; any other port uses opportunistic STARTTLS. Without credentials it falls back to plaintext if the server does not offer STARTTLS; with credentials it refuses to authenticate unencrypted and fails with the permanent `smtp.ErrTLSRequired`.
- **`TLSStartTLSRequired`** — plaintext connect, then STARTTLS; `Send` fails if the server does not offer it.
- **`TLSImplicit`** — TLS from the first byte (SMTPS), on any port.
- **`TLSNone`** — no TLS at all; local development only, and the only mode that authenticates in cleartext.

**Use `TLSStartTLSRequired` (port 587) or `TLSImplicit` (port 465) in production.** `TLSAuto` is opportunistic and downgradable: without credentials the message is sent in cleartext when STARTTLS is stripped or unavailable. With credentials, no `AUTH` byte is sent unless the connection is encrypted. Leaving the zero value works but logs a warning.

### Context and timeouts

`Send` honors `ctx` for the dial and the entire SMTP exchange: cancelling it or hitting its deadline closes the connection and returns promptly. `Config.Timeout` additionally caps each call. The result is a `*SendError` wrapping `context.Canceled` or `context.DeadlineExceeded`, so `errors.Is` works. A context that is already done fails without dialing. Each `Send` uses its own connection, so a `Mailer` is safe for concurrent use.

---

## Errors

`smtp.Mailer.Send` wraps transmission failures in `*smtp.SendError`. Message validation errors (`ErrNoRecipients`, `ErrNoBody`, `ErrInvalidMessageID`) are wrapped (`smtp: validation failed: ...`); match them with `errors.Is`.

- **Permanent (do not retry)** — SMTP 5xx replies (bad mailbox, rejected content, bad credentials); certificate verification failures; `ErrTLSRequired`; no supported or refused authentication mechanism.
- **Transient** — SMTP 4xx replies, network errors, refused connections, context cancellation or deadline.

The `Permanent` field is kept for compatibility. Because a method cannot share its name, use `IsPermanent()` / `Temporary()` or depend on the adapter-neutral `email.Classified` interface:

```go
var c email.Classified
if errors.As(err, &c) && !c.IsPermanent() {
    // retry with backoff
}
```

### Retries and duplicate sends

A connection reset or timeout after the DATA terminator is classified transient, but the server may already have accepted the message, so a blind retry can deliver a duplicate. Without `Message.MessageID` a fresh `Message-ID` is generated on every `Send`. Set `MessageID` (`<id@domain>`, no whitespace) once per logical message and reuse it on every retry so receivers can deduplicate. `Message.Validate` rejects a malformed one with `email.ErrInvalidMessageID`.

### Addresses

`email.NewAddress` does not support SMTPUTF8: an internationalized domain is converted to punycode (`a@bücher.de` becomes `a@xn--bcher-kva.de`) and a non-ASCII local part is rejected with `email.ErrNonASCIIAddress`.

---

## Architecture

`email` is delivery only: the root package declares the `Mailer` port and the
payload types, and sibling packages are adapters. There is no template engine,
no retry loop and no provider SDK in this module; rendering and retry belong to
the caller (see `docs/designs/2026-06-19-email-architecture-spec.md`).

### Packages and dependencies

Every adapter depends on the root package; the root depends on nothing but
`golang.org/x/net/idna`. Consumers depend on `email.Mailer` only.

```mermaid
flowchart LR
    consumer["Consumer service<br/>(renders templates, owns retry)"]
    subgraph core["email (root package)"]
        mailer["Mailer port"]
        types["Message, Address,<br/>Classified, sentinel errors"]
    end
    subgraph adapters["Adapters"]
        smtp["smtp<br/>(production)"]
        memory["memory<br/>(test double)"]
        logmailer["logmailer<br/>(local dev)"]
    end
    gomail["go-mail client"]
    idna["golang.org/x/net/idna"]
    slog["log/slog"]

    consumer --> mailer
    smtp --> core
    memory --> core
    logmailer --> core
    smtp --> gomail
    core --> idna
    logmailer --> slog
```

*Figure 1: package dependencies; adapters point inward at the root, which declares the port.*

### Domain types

`Address` fields are unexported so the only way to build one is `NewAddress`.

```mermaid
classDiagram
    class Message {
        +Address From
        +Address[] To
        +Address[] CC
        +Address[] BCC
        +Address* ReplyTo
        +string Subject
        +string HTML
        +string Text
        +string MessageID
        +Validate() error
    }
    class Address {
        -string name
        -string email
        +String() string
        +IsZero() bool
    }
    class Classified {
        <<interface>>
        +IsPermanent() bool
    }
    class Errors {
        <<sentinels>>
        ErrNoRecipients
        ErrNoBody
        ErrInvalidMessageID
        ErrNonASCIIAddress
    }
    Message "1" o-- "*" Address : From, To, CC, BCC, ReplyTo
    Message ..> Errors : Validate returns joined
    Address ..> Errors : NewAddress may return ErrNonASCIIAddress
```

*Figure 2: root-package payload types; `NewAddress(addr, name)` is the constructor for `Address`, `Classified` is the adapter-neutral error contract.*

### SMTP configuration and errors

```mermaid
classDiagram
    class Config {
        +string Host
        +int Port
        +string Username
        +string Password
        +Address From
        +TLSMode TLS
        +tls.Config* TLSConfig
        +Duration Timeout
        +string LocalName
        +slog.Logger* Logger
        +Validate() error
        +Warnings() string[]
    }
    class TLSMode {
        <<enum>>
        TLSAuto
        TLSStartTLSRequired
        TLSImplicit
        TLSNone
        +String() string
    }
    class SendError {
        +error Err
        +bool Permanent
        +Error() string
        +Unwrap() error
        +IsPermanent() bool
        +Temporary() bool
    }
    class ConfigErrors {
        <<sentinels>>
        ErrNoHost
        ErrInvalidPort
        ErrNoFrom
        ErrNoCredentials
        ErrInvalidTLSMode
        ErrInvalidTimeout
        ErrTLSRequired
    }
    Config --> TLSMode
    Config ..> ConfigErrors : Validate returns joined
    SendError ..> ConfigErrors : wraps ErrTLSRequired
```

*Figure 3: `smtp.Config`, its TLS modes and the error types; `ErrTLSRequired` is returned at send time, the other sentinels by `Config.Validate`.*

### Ports and adapters

```mermaid
classDiagram
    class Mailer {
        <<interface>>
        +Send(ctx, msg Message) error
    }
    class SmtpMailer["smtp.Mailer"] {
        +Send(ctx, msg Message) error
    }
    class MemoryMailer["memory.Mailer"] {
        +Send(ctx, msg Message) error
        +Sent() Message[]
        +Reset()
    }
    class LogMailer["logmailer.Mailer"] {
        +Send(ctx, msg Message) error
    }
    class Option {
        <<func>>
        WithPreviewRunes(n int)
    }
    class Classified {
        <<interface>>
        +IsPermanent() bool
    }
    class SendError["smtp.SendError"]

    Mailer <|.. SmtpMailer : NewMailer(Config)
    Mailer <|.. MemoryMailer : NewMailer()
    Mailer <|.. LoggerMailer : NewMailer(log, opts...)
    LoggerMailer ..> Option
    Classified <|.. SendError
    SmtpMailer ..> SendError : returns
```

*Figure 4: the `Mailer` port, its three adapters (each constructor shown on the arrow) and the `Classified` implementation.*

### Sending through SMTP

The module has no template or retry component. The consumer renders its own
template into `Message.HTML`/`Text` and decides whether to retry using
`email.Classified`; `smtp.Mailer.Send` itself makes exactly one attempt.

```mermaid
sequenceDiagram
    participant C as Consumer
    participant T as Consumer template (html/template)
    participant M as smtp.Mailer
    participant G as go-mail client
    participant S as SMTP server

    C->>T: render(data)
    T-->>C: HTML, Text
    C->>C: NewAddress for From/To
    C->>M: Send(ctx, Message)
    M->>M: Message.Validate()
    alt invalid message
        M-->>C: smtp: validation failed wrapping ErrNoRecipients / ErrNoBody / ErrInvalidMessageID
    end
    alt ctx already done
        M-->>C: *SendError (transient)
    end
    M->>M: build MIME multipart/alternative, default From from Config
    M->>M: ctx = WithTimeout(ctx, Config.Timeout or 30s)
    M->>G: DialAndSendWithContext
    G->>S: connect, TLS per TLSMode, AUTH if Username set
    alt STARTTLS required but not offered
        G-->>M: error
        M-->>C: *SendError (permanent, ErrTLSRequired)
    else 5xx reply or cert failure
        S-->>M: 5xx
        M-->>C: *SendError (permanent)
    else 4xx, network error, ctx cancel or deadline
        M-->>C: *SendError (transient)
        C->>C: errors.As Classified, retry with backoff, reuse MessageID
    else accepted
        S-->>M: 250 OK
        M-->>C: nil
    end
```

*Figure 5: one `Send` call, including error classification; any retry loop lives in the consumer.*

## Development

Use `memory.NewMailer()` in unit tests and assert on `Sent()` (a copy; `Reset()` clears it). The `smtp/` tests run against an in-process scripted SMTP server and need no network.

```bash
go test -race ./...
```

Tasks (build, test, lint, fmt) are defined in `Taskfile.yml`, with tool versions pinned in `mise.toml`. Design notes are in `docs/`;

## License

MIT.
