# Releasing the Catalyst provider

A release must describe the capabilities actually supported. Passing offline checks does not establish broad Catalyst service coverage or successful public installation.

## Public source preview

Source access and Terraform Registry publication are separate milestones. After
reviewing tracked files and the complete Git history for credentials, the source
repository can be public while Registry signing and registration remain pending.
Keep the README explicit that the provider is under development and unpublished.
Do not represent source installation as a signed binary release or Registry install.

The [guided quick-start](examples/quickstart/README.md) builds the checkout locally,
verifies the provider schema without account access, and offers separate read-only
and opt-in AppSail trial commands. Run `python3 scripts/try-provider.py check`
before sharing it. The default command only plans the read-only example; deployment
and deletion require explicit commands and Terraform's normal confirmation.

For an independent live preview check, use the [Stratus tester walkthrough](examples/quickstart/STRATUS.md).
Record the tester's commit, region, and create, update, stable-plan and deletion results.

Before changing visibility, scan history and the current source with Gitleaks
8.30.1 (the version pinned in CI) using the checked-in `.gitleaks.toml`, inspect every finding and review the diff.
The sole exception recognizes a fixed public `all` enum in GNUmakefile; it must
not be expanded into a file-wide exclusion. Do not publish `.trial/`, state,
credentials, debug logs or local build artifacts as source.

## Before the first public release

1. Obtain successful main-branch checks for the intended commit. Use the manual Full verification workflow on `main` to inspect the complete compatibility/package suite before tagging; it runs again as a required release gate.
2. Review tracked files and history before making the intended source repository public. Keep account credentials and state private.
3. Enable and test private vulnerability reporting, or publish a working private reporting contact.
4. Confirm the signing fingerprint against the maintainer's trusted copy and register the [public key](release-signing-key.asc) with the Terraform Registry. Keep the private key, passphrase and recovery information outside the source tree. This repository supports local signing and hosted signing. Choose the signing mode before tagging.
5. Verify the documented resource lifecycle with an isolated Development project. Report the tested region and any untested behavior in the release notes.
6. Run `make check`, `make lint`, `make generate` and `make release-check`. Review and include generated-document changes. Confirm dependency files and documentation remain unchanged after checks.

The release and test workflows pin GoReleaser v2.18.3 and golangci-lint v2.15.0. Documentation/package verification uses Terraform 1.16.5. Update these versions deliberately and repeat local checks.

## Build a candidate

Prepare a versioned changelog entry and ensure the exact intended commit passes checks. Use a semantic version tag such as `v0.1.0-alpha.1` (use lowercase prerelease identifiers) for the first limited preview. Do not tag an unreviewed working tree.

A tag starts the release workflow. It first verifies that the tagged commit is
contained in `main`, then calls the shared test workflow with `full: true`,
including lint, dependency checks, generated-document checks, Terraform 1.13–1.16
tests, native Windows/macOS tests and unsigned package verification. These full
checks bypass the fast workflow's changed-file skips and test-result cache. The
hosted signing job runs only after all those jobs succeed. It then verifies required
inputs and creates a **draft** GitHub release with signed checksums. The workflow
verifies the checksum signature after uploading the draft; a draft is not a public
announcement.

The build uses the tagged source without running `go mod tidy` to rewrite dependencies. `go mod tidy -diff` checks both modules, and release builds use read-only dependency resolution. Actions use fixed commit SHAs.

## Signing modes

Set the GitHub Actions repository variable `CATALYST_RELEASE_SIGNING` to
`local` when the maintainer holds the signing key locally. The Release workflow
then verifies the public key against the pinned fingerprint after the full
tag checks. Wait for the exact tagged commit to pass. From a clean checkout
of that tag, use the pinned GoReleaser version and the verified local key.

```sh
export GPG_FINGERPRINT=3674046BAE61DBB29FDF8BD42A15CFFF4B1D80DE
goreleaser release --clean --skip=publish --parallelism 2
```

Make the signing key available to GnuPG before the build. Stage a copy of
`terraform-registry-manifest.json` under the exact versioned name in the
checksum file alongside the archives, checksums and detached signature.
Run the signed verifier below on these files before creating a GitHub draft.
Upload only those verified files. Repeat the verification on the downloaded draft.

Hosted signing is available when local mode is unset. It requires the
repository's `GPG_PRIVATE_KEY` and `PASSPHRASE` Actions secrets. The workflow
checks the imported identity against the pinned fingerprint before signing.
The `signing_secret_names` preflight check measures hosted signing only.
For local signing, require a successful signature verification with the trusted
fingerprint before publication. During rotation, update the Registry public
key, the public key file and the workflow pin together.

## Verify and publish the draft

Download the draft's files into an empty directory. Verify that the release points to the intended commit and that its notes match the supported feature set. Check the public signing-key fingerprint independently, then run:

```sh
gpg --verify terraform-provider-catalyst_VERSION_SHA256SUMS.sig terraform-provider-catalyst_VERSION_SHA256SUMS
go run ./internal/cmd/provider-tools verify-release -version VERSION -signer-fingerprint FULL_TRUSTED_FINGERPRINT /path/to/downloaded-artifacts
```

Replace `VERSION` with the version without the leading `v`. The Go verifier checks SHA-256 hashes, the protocol-6 Registry manifest, all 14 configured platform archives, consistent version and executable names, local-mirror installation through `terraform init`, and the native provider's Terraform schema handshake. It needs Go and Terraform. Foreign platform binaries are cross-compiled and inspected, not executed by this check.

Only publish the draft after signature, artifact and lifecycle checks succeed. Complete provider registration at the Terraform Registry using the public repository and signing key. From a fresh directory with no development override, test `terraform init` using `Edson-Edwin/catalyst` pinned to the released version, then inspect its schema and run a read-only plan with test credentials. A successful local-mirror installation is not proof of public Registry installation or signature verification by the Registry.

## Failed or withdrawn releases

If checks fail, leave the draft unpublished and fix the problem in a new reviewed commit. Do not overwrite a version tag or replace already-published binaries. Use a new version for corrections and document affected behavior. Preserve old state compatibility or provide an explicit migration with tests. Follow GitHub/Registry procedures if a published release must be withdrawn.

The offline snapshot format uses lowercase `-dev.COMMIT` versions because Terraform filesystem-mirror discovery normalizes filename case. The snapshot manifest is staged under the upload name before checking its checksum. Windows/macOS native CI jobs are defined, but their runtime success must be established by hosted runs.

Local follow-up validation on 2026-10-23 exercised GoReleaser signing with a disposable test key, verified the checksum signature and mirror installation, and removed the key and signature afterward. This validates the local signing mechanics, not the maintainer identity, GitHub secrets or Registry trust setup. Filesystem-mirror layout follows the [Terraform CLI documentation](https://developer.hashicorp.com/terraform/cli/config/config-file#explicit-installation-method-configuration).

## Preparation without hosted CI

If hosted CI is unavailable, continue local implementation and validation with
`make check`, `make lint`, `make generate`, and `make release-check`. This does not
require a GitHub run. The release workflow still requires hosted full checks
before signing; local verification does not bypass that gate.

The draft verification step now downloads the actual GitHub draft assets into a temporary directory, validates the detached signature against the imported maintainer fingerprint, checks every archive/manifest/version, and performs a native local-mirror install and schema handshake. It verifies the files a maintainer would publish, rather than just the build-directory signature.

For a manually downloaded candidate, import the maintainer public key from a trusted source and supply its full independently verified fingerprint to `provider-tools verify-release`. The verifier disables automatic key retrieval and rejects missing, invalid or wrong-key signatures before launching Terraform.

After the public repository, maintainer signing identity and Registry registration are ready, run:

```sh
go run ./internal/cmd/provider-tools verify-registry 0.1.0-alpha.1
```

Use the actual published version. This creates a fresh temporary Terraform directory with only direct Registry installation, strips inherited Terraform overrides/caches and Catalyst credentials, initializes the exact version, checks the lock file and validates the expected schema. It creates no cloud resources. No successful public installation is claimed until that check runs against a real release.

Optional read-only account preflight is available as `go run ./internal/cmd/provider-tools release-readiness`. It reports local changes, repository visibility, the local public key against the workflow fingerprint or hosted signing secret names, private reporting and exact-HEAD hosted tests. Do not run it when intentionally deferring hosted checks. It cannot prove secret contents, signing-key ownership, Registry publication, or service coverage.

Use a dedicated release key. Maintain its backup and revocation certificate independently of the repository.
