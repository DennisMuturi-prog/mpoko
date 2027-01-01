# Immutable Service Bundles

Multi-**Service** selections are stored as immutable **Service Bundles** (`service_bundles` + `service_bundle_items`) referenced by `service_bundle_id` from **Pokes** (optional) and **Link-Ups** (required), rather than via separate join tables or a mutable record shared between a **Poke** and its **Link-Ups**. Each bundle snapshots the **Sex Worker**'s active **Services** and listed **Rates** at creation time (summing them for the calculated total), while **Link-Up** negotiation stays a single freely editable lump-sum agreed **Rate** so **Poke** history, withdrawn counter-proposals, and confirmed **Link-Ups** never overwrite each other or shift when profile **Rates** change later.

## Considered Options

- **Shared mutable record across Poke and Link-Up**: rejected because editing **Services** during **Conversation** negotiation would retroactively alter what the original **Poke** asked for and collapse **Link-Up** counter-proposal history.
- **Separate join tables per model (`poke_services`, `link_up_services`)**: rejected to keep a single canonical **Service Bundle** concept and calculation model across **Pokes** and **Link-Ups**.
- **Per-line-item negotiated Rates on Link-Ups**: rejected because off-platform negotiation in a **Conversation** naturally settles on a single total **Rate** rather than haggling over individual line items.
