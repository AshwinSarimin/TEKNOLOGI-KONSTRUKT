# Documentation

Konstrukt is a self-service platform: teams request a namespace, a Key Vault, a Storage Account, a resource group or a whole team onboarding, and Kratix Promises turn each request into Kubernetes and Azure resources. It runs as two k3d clusters on a MacBook, managed by Flux.

| Page | Answers |
|---|---|
| [INSTALLATION.md](./INSTALLATION.md) | How do I get it running on a MacBook, from nothing? |
| [OPERATIONS.md](./OPERATIONS.md) | How do I check it, change it, renew things, fix things? |
| [GETTING-STARTED.md](./GETTING-STARTED.md) | How do I request something, as a platform user? |
| [ARCHITECTURE.md](./ARCHITECTURE.md) | How does it work, and why? |
| [DECISIONS.md](./DECISIONS.md) | Why did we choose this? |

## How the documentation works

The structure follows [Diátaxis](https://diataxis.fr), the same way as TEKNOLOGI-AGENTS: a page teaches, guides, describes or explains, never all at once.

### Rules

1. **Documents link to code, code never links to documents.** Scripts, tests, manifests and pipelines work and explain themselves without this folder. A document can be renamed without breaking anything.
2. **An installation is followed by a person.** Complete `bash` blocks, variables at the top, the expected result after each step.
3. **No history in a guide.** What was true before goes in the decisions.
4. **One fact, one place.** Link to it.
5. **Say what is not tested:** `(verify)`.
6. **No secret values and no IDs,** only the name and where it lives. This repository is public.

A feature's design and plan go in `superpowers/` in its plan PR, and are removed when the feature is built.
