# Provider engineering quality and performance

Review date: 2026-12-19. Baseline revision:
`defd3ded755b7a940235dbdd66412dbf2d085ace` (development).
The comparison applies to persistent cloud infrastructure and configuration.
Catalyst's runtime APIs and platform-specific availability determine the scope.

## Comparison with established providers

The following practices provide observable criteria for the Catalyst provider.
Provider size and cloud service scope differ, so resource totals and synthetic
latencies cannot establish a ranking across the providers.

| Criterion | Established practice | Catalyst evidence and remaining work |
| --- | --- | --- |
| API scope and lifecycle | AWS documents API prerequisites and resource ownership; Google Magic Modules describes resource models. | Source-reviewed operation audit for 60 areas. Supported subsets have defined ownership; 20 tracked areas remain unimplemented. |
| Terraform behavior | HashiCorp recommends predictable naming, stable plans, import and state compatibility. | Real Terraform harnesses exercise supported lifecycles; newer experimental resources need live acceptance. |
| Failure recovery | AWS documents bounded retries, waiters and handling eventual consistency. | AppSail confirmation reads, SmartTrain delayed creation recovery, guarded deletion and context cancellation. Vendor idempotency and response-loss behavior remain dependencies. |
| Authentication and routing | Provider configuration and API transport must enforce the intended account and region. | Eight regional routes, environment and organization binding, scoped OAuth and TLS validation have offline tests. [India Development](live_testing.md) passed selected CLI OAuth reads and mutations. Independent regional and refresh-token tests remain open. |
| State and diagnostics | HashiCorp documents sensitive state, write-only values and explicit state upgrade paths; AzureRM requires state migration review. | Existing state compatibility, redacted diagnostic tests and routing state. Continue evaluating appropriate write-only arguments and state upgrades. |
| Timeouts | HashiCorp documents resource timeouts; AWS documents waiters and retry policies. | Project and Function expose configurable timeouts. Review other long-running resources against supported API behavior. |
| Performance | Measure API interactions, transfer size, waits and allocations on reproducible workloads. | AppSail unchanged refresh results below. Larger scale and live latency measurements remain open. |
| Release distribution | Terraform Registry requires provider packaging, versioning and signing. | The signed GitHub preview passed all 14 archive checks and a downloaded Linux amd64 mirror installation with a live read-only plan. Direct Registry installation remains open. |
| Usability | HashiCorp documents import, examples and schema-derived documentation. | Resource and data-source examples, guided preview, provider guardrails and generated documentation. Independent tester feedback remains open. |
| Maintainability | AWS, AzureRM and Google document acceptance test and contributor requirements. | Go race tests, real Terraform tests through local API fixtures, audit validation, CI compatibility and release tooling. Live fixture coverage needs expansion. |

Primary engineering references:

- [HashiCorp provider design principles](https://developer.hashicorp.com/terraform/plugin/best-practices/hashicorp-provider-design-principles), [testing patterns](https://developer.hashicorp.com/terraform/plugin/testing/testing-patterns), [state upgrades](https://developer.hashicorp.com/terraform/plugin/framework/resources/state-upgrade), [sensitive data](https://developer.hashicorp.com/terraform/plugin/best-practices/sensitive-state), [write-only arguments](https://developer.hashicorp.com/terraform/plugin/framework/resources/write-only-arguments), [resource timeouts](https://developer.hashicorp.com/terraform/plugin/framework/resources/timeouts), and [Registry publishing](https://developer.hashicorp.com/terraform/registry/providers/publishing).
- [AWS resource contribution guide](https://hashicorp.github.io/terraform-provider-aws/add-a-new-resource/), [acceptance tests](https://hashicorp.github.io/terraform-provider-aws/running-and-writing-acceptance-tests/), and [retries and waiters](https://hashicorp.github.io/terraform-provider-aws/retries-and-waiters/).
- [AzureRM test guide](https://github.com/hashicorp/terraform-provider-azurerm/blob/main/contributing/topics/running-the-tests.md) and [state migration review](https://github.com/hashicorp/terraform-provider-azurerm/blob/main/.github/pull_request_template.md).
- [Google Magic Modules resource models](https://googlecloudplatform.github.io/magic-modules/reference/resource/) and [resource tests](https://googlecloudplatform.github.io/magic-modules/test/test/).

## Capability progress

| Measure | Baseline | Current implementation |
| --- | ---: | ---: |
| Registered resource types | 15 | 15 |
| Registered data source types | 26 | 28 |
| Tracked capability areas | 59 | 60 |
| Managed subsets | 18 | 18 |
| Discovery-only areas | 20 | 22 |
| Unimplemented areas | 21 | 20 |

The new inventory reads pre-defined and dynamic schedules. Circuit planning now
requires a US Development project. Existing Japan and Saudi Arabia state can
still be refreshed and deleted using its original routing. Unsupported null-valued
Circuit job parameters fail validation before they reach Terraform state. Search
configuration discovery
recognizes the existing searchable-column flag. Circuit schedules expand to
calendar, periodic and one-time modes with string job parameters. Data Store
and Slate discovery expose additional configuration fields. See the
[operation audit](audit.json) for API sources, blockers and field mappings.

## AppSail unchanged refresh benchmark

The workload uses a local synthetic HTTP transport, a 1 MiB ZIP-like artifact,
a fully populated saved deployment and an instrumented wait function. It measures
one unchanged deployment refresh. Environment: Linux amd64, Intel Core Ultra 5
125H, Go 1.26.11, three one-second runs. The baseline was measured before
changing refresh. The optimized measurement was repeated on the final verified
development working tree derived from the revision above. The first optimized
run recorded a median of 701,846 ns/op; the final repeat is shown below.

| Metric (median) | Baseline | Optimized |
| --- | ---: | ---: |
| Nanoseconds/operation | 2,397,248 | 619,576 |
| Allocated bytes/operation | 145,190 | 48,979 |
| Allocations/operation | 478 | 165 |
| HTTP requests/operation | 6 | 2 |
| Artifact downloads/operation | 3 | 1 |
| Artifact bytes/operation | 3,145,728 | 1,048,576 |
| Scheduled confirmation waits/operation | 2 | 0 |

The measured synthetic elapsed time fell by approximately 74.2%. The optimized
path requires a previously verified deployment state, verifies downloaded bytes
against the saved SHA-256 and checks deployment identity and configuration.
Changed or incomplete observations, unverified deployments, and legacy or
imported state retain confirmation reads. When an eventually consistent replica returns the complete
saved snapshot, an external change may first appear on a subsequent refresh.
Real-network latency, service-side contention and propagation require separate
measurements.

Reproduce the benchmark:

```sh
go test -run '^$' -bench '^BenchmarkAppSailRefreshUnchanged$' -benchmem -benchtime=1s -count=3 ./internal/catalyst
```

## Completion criteria

Use the [coverage manifest](capabilities.json), [operation audit](audit.json) and
[roadmap](../docs/guides/provider_roadmap.md) to close the remaining ten quality
criteria. Each supported management contract needs schema coverage, real create,
read, update, import, drift and delete evidence where applicable, isolated
authorization, failure recovery and a stable plan. Discovery contracts need
exact identity and live response verification. Publish the supported service
and regional matrix with the release.

Extend performance tests with 100/1,000-item paginated inventories, concurrent
OAuth refresh and throttling at 1/10/50 requests, unchanged plans at 1/10/50
resources, and 1/20/100 MiB artifact transfers. Record the revision, environment,
workload, HTTP calls, downloaded bytes, waits, allocations and elapsed time before
claiming improvements. Verify clean-checkout signed installation and independent
tester feedback before calling the distribution generally available.
