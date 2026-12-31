# Single-Role Accounts

Each Mpoko user account is permanently assigned one role at registration—either **Sex Worker** or **Sex Enjoyer**—rather than allowing a single account to switch between roles. This keeps authorization policies, profile schemas, **Verification** requirements, and **Worker Availability** state machines cleanly separated and avoids accidental cross-role leakage.

## Considered Options

- **Dual-role mode switching** (like Uber/Airbnb): rejected because **Sex Workers** and **Sex Enjoyers** have different verification gates, privacy surfaces, and concurrency constraints; someone who wants both roles can register a separate account.
