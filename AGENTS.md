# Repository conventions

## Product language

- In code, contracts and documents, say **estimated sleep-wake phase**, **predicted sleep window**, **predicted waking window**, and **confidence/uncertainty**.
- On a screen, say **forecast**, **likely asleep**, **likely awake** and **could go either way**, and never the project's own words for its parts. An error is a sentence for the person reading, saying what happened and what to do ([ADR-0081](docs/decisions/0081-screens-speak-to-the-person-reading.md); `core/codequality` checks it).
- Say on a screen only what the reader needs to act or to choose ([ADR-0085](docs/decisions/0085-screens-say-only-what-is-needed.md)). A sentence that repeats a label, says what the page is for, explains how ZeitBoard works or reassures is left out. What a choice sends, shares or deletes is always said before it.
- One thing is one row, with what can be done to it as words at its end, and what a row holds opens under it. In every chart sleep that happened is the strong colour, forecast sleep is the faint one, and hatched could go either way ([ADR-0086](docs/decisions/0086-one-row-for-one-thing.md)).
- Never claim that device activity identifies exact circadian phase or DLMO.
- Do not add diagnosis, treatment, medication, light, meal, or exercise recommendations.

## Architecture

- The Go core must not import Wails.
- Platform code belongs behind interfaces and OS build tags.
- Imported observations are append-only. Corrections are a separate layer.
- Every inferred value carries provenance, creation time, confidence, and algorithm version.
- Fixed calendar events are immutable inputs. Scheduling returns proposals.
- Android consumes observations and estimates through repositories/contracts; it does not reimplement estimation.
- Sharing uses explicit allowlisted projection DTOs. Never serialize the private domain model directly.

## Accessibility

- The product is **visual-first** for its primary audience (people with *sighted* Non-24); visual feedback is never sacrificed for accessibility. But make every element accessible where it can reasonably be done **without compromising aesthetics or functionality**. See `docs/accessibility.md`.
- Give every control an accessible name; never convey meaning by color alone; keep the UI keyboard-operable; target WCAG 2.2 AA on desktop and Android (TalkBack). Provide a text/table equivalent for charts where it doesn't degrade the visual design.
- Don't gate shipping a visual feature on full non-visual parity; add the accessible equivalents that don't cost aesthetics or functionality.
- The **primary non-visual path is an agent + live voice**, not a transcription of the visuals: every feature must expose an agent-operable, non-visual interface — structured readable state + allowlisted *propose-only* actions through the approval gate — so an MCP client or assistant can drive it. Cloud agents are opt-in, off by default, and gated like any connected backend. See `docs/decisions/0006-agent-accessible-interface.md`.

## Privacy

- **Connected, self-hosted, BYOK (ADR-0007 + ADR-0008):** the backend is **entirely self-hostable** (the project runs no service and collects no telemetry); the user's data syncs to *their own* instance over TLS, encrypted at rest. The assistant LLM is **bring-your-own-key, multi-provider** (OpenCode Zen / OpenRouter / OpenAI / Anthropic, modeled on OpenCode) — ship **no keys**; send only minimized/redacted context to the user's chosen provider and disclose it. No advertising, data brokerage, or third-party tracking SDKs. Legal scope **US / North Carolina** (compliance elsewhere is the user's); make honest privacy representations; provide export + deletion.
- Never collect keystrokes, typed content, screenshots, browser history, or active-window titles; collection is permission-gated and user-initiated.
- Do not log health payloads, notes, medication names, calendar content, tokens, or exact behavioral timestamps.
- Fixtures, screenshots, static web assets, and tests must contain synthetic data only.

## Engineering

- **Pre-release simplification (owner direction, 2026-09-08):** there are no packaged releases or deployed users. Maintain one current contract per capability; change it in place with its producers, consumers and fixtures. Do not add backward-compatibility routes, dual-format exports, old-client negotiation or historical development-schema migrations. Establish upgrade guarantees against the first packaged release. Current-data durability, explicit erasure, external import formats and retry integrity still apply.
- Pin tool and dependency versions.
- Format Go with `gofmt`, Kotlin with the configured formatter, and TypeScript with Prettier.
- Add focused tests for time-zone behavior, provenance/corrections, estimation refusal, scheduling constraints, and permission projection.
- Keep changes scoped and document architecture changes with an ADR.
