# IMAP plugin

The IMAP plugin reads mail from an account. It is disabled by default. Set `imap.enable: true` in `configs/plugins/imap.yml` (or your user plugin configuration) and configure the server and credentials. Use `$env:IMAP_PASSWORD` for the password to avoid storing it in the configuration file.

```yaml
imap:
  enable: true
  host: imap.example.com
  port: 993
  username: user@example.com
  password: $env:IMAP_PASSWORD
  encryption: tls
  folder: INBOX
```

The plugin registers three tools. Message reading runs sequentially:

| Tool | Arguments | Result |
|---|---|---|
| `imap_list_folders` | None | Mailbox names |
| `imap_search` | Optional `folder`, `from`, `to`, `subject`, `since`, `before`, `unseen`, `flagged`, `query` | Matching message UIDs |
| `imap_read` | Optional `folder` and exactly one of `sequence` or `uid` | Sender, recipients, subject, date, Markdown body, and attachment filenames |

Dates use `YYYY-MM-DD`. `since` is inclusive and `before` is exclusive. Search filters are combined with AND. Search returns UIDs, which should be passed to `imap_read` with its `uid` argument. The plugin opens a connection for each call and selects mailboxes in read-only mode; reading a message does not mark it as seen. HTML-only messages are converted to Markdown. Attachments are listed by filename and are not downloaded to disk.

Use `tls` for implicit TLS, `starttls` to upgrade a plain connection, or `none` for a server that accepts unencrypted IMAP.
