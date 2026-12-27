# FAQ

## Why do we only support OpenAI?

We only support OpenAI because of their dominant position in the market, model quality, and open API specification. OpenAI provides:

1. **High-quality models** — GPT-4 and other models are set as the industry standard
2. **Stable API** — OpenAI API has well-documented and stable interfaces
3. **Wide compatibility** — Many other providers (Groq, Together AI, Groq, etc.) offer OpenAI-compatible APIs
4. **Ecosystem** — Large user base and tooling for OpenAI API

In your configuration, you can specify `base_url` for any OpenAI-compatible API:

```yaml
llm:
  api_key: $env:OPENAI_API_KEY
  base_url: https://api.openai.com/v1  # or any other compatible endpoint
```

This allows you to use any compatible provider without code changes — just specify a different `base_url` in the configuration.

## How does ACP authentication work?

When go-magnetar runs in ACP mode (`go-magnetar --acp`), it can require terminal authentication if the active profile has no usable LLM API key. If your ACP client supports terminal authentication (`clientCapabilities.auth.terminal`), the client will be offered the `terminal-setup` method and can run the interactive `--setup` wizard on your behalf.

If your client **does not support** terminal authentication, you need to configure go-magnetar manually before using it in ACP mode:

1. Run the interactive setup wizard in your terminal:

   ```bash
   go-magnetar --setup
   ```

   The wizard configures the default profile (including your LLM API key) in `~/.go-magnetar/config.yml`.

   Alternatively, you can configure the files in `~/.go-magnetar` manually to fit your needs — at minimum, set a usable `llm.api_key` in the default profile's configuration.

2. After the wizard completes successfully (or the configuration is set up manually), start the ACP server:

   ```bash
   go-magnetar --acp
   ```

   Since the default profile now has a usable API key, `go-magnetar --acp` will not require authentication and will treat it as already completed — `session/new` and `session/load` will work immediately without any `AUTH_REQUIRED` errors.

## How to run downloaded binary on macOS?

If macOS blocks the downloaded release binary with the error "cannot be opened because the developer cannot be verified", you need to remove the quarantine attribute.

### Using Terminal (command line method)

Remove the quarantine extended attribute using `xattr`:

```bash
xattr -d com.apple.quarantine go-magnetar
```

After running this command, the binary should execute normally:

```bash
./go-magnetar
```
