# External Automated Age Verification

**Sex Worker** 18+ **Verification** is delegated to an external ID + selfie liveness KYC provider behind a small `VerificationProvider` interface (starting with Didit, with a local `Fake` driver for dev/tests and a manual admin override for inconclusive edge cases). Mpoko stores only the verification outcome, provider session reference, verified timestamp, and verified birth year—never raw government ID images or ID numbers.

## Considered Options

- **In-house ID upload + manual admin review**: rejected as the primary path because storing raw government IDs creates severe PII/compliance liability and bottlenecks onboarding.
- **Smile ID as initial driver**: deferred because Smile ID requires enterprise sales onboarding, whereas Didit provides self-serve setup and free monthly live credits while supporting Kenyan National IDs; the provider interface keeps swapping to Smile ID straightforward at scale.
