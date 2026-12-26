# Live acceptance matrix

A disposable India Development project was created through the Catalyst console
on November 24, 2026. Set its project ID, organization ID, data center and
environment locally. The first test needs project read access. Individual tests
require additional scopes and fixtures, and mutation tests use separate opt-ins.
See the [provider credentials guide](../docs/index.md) and
[contributor fixture instructions](../CONTRIBUTING.md).

## December 26, 2026 preview results

The [signed GitHub prerelease](https://github.com/Edson-Edwin/terraform-provider-catalyst/releases/tag/v0.1.0-alpha.1) is commit `91780c6ff958`.
The first checks ran on the development candidate. Subsequent runs verified
the corrected current-user and Gateway behavior. A clean mirror install of
the downloaded Linux amd64 package passed a live read-only project plan
with zero changes. Direct Registry installation remains pending. The tests used the CLI OAuth
access token in memory and a disposable India Development project.
Only explicitly listed cases were verified.

| Terraform acceptance checks | Result |
| --- | --- |
| `project`, `projects`, `job_pools` | Passed read and plan checks. No job pool was present. |
| `datastore_tables`, `nosql_tables`, `functions`, `stratus_buckets`, `cache_segments`, `filestore_folders` | Passed inventory checks. A successful empty list does not verify writes or populated fields. |
| `organizations`, `project_environments`, `slate_apps`, `crons`, `auth_users`, `current_user` | Passed. The CLI identity returned explicit null for the current application user. The provider now reports `user_available = false` and the rerun passed. Cron inventory was empty. |
| `web_client_versions` | Passed list and plan checks. A specific live history record was not tested. |
| `datastream_channels`, `browser_grids` | Data Streams returned HTTP 401 `OAUTH_SCOPE_MISMATCH` and Browser Grid returned HTTP 404 `INVALID_ID`. Neither response is evidence of an empty collection. |
| AppSail | Passed Node 22 deployment, import, application and configuration changes, stable plans and cleanup. |
| AppSail runtime matrix | Across the lifecycle and website checks, deployments passed on Node 16, 18, 20, 22 and 24, Python 3.9 through 3.13 and Java 8, 11, 17, 21 and 25. Node 24, Python 3.13 and Java 25 each served the expected HTTP 200 body three consecutive times before and after an update. |
| Function | Passed BasicIO Node 22 deployment, Node 24 update, import, code, memory and environment changes, stable plans and cleanup. Node 24 Advanced I/O, Event, Cron and Job lifecycles also passed without invocation. |
| Gateway and ruleset | All ten steps passed on rerun, including both imports, authenticated rules, Advanced I/O, stable plans, last-rule removal and restoration of the disabled Gateway and Function baselines. The first run rejected a completed zero-rule report with no operation counts. |
| Managed project creation | Failed twice, including HTTP 500 on retry. No generated project appeared in the follow-up organization list. |

TLS checks passed for the API and OAuth hosts across eight regions. Those
checks establish connectivity only. No Production operations ran. Additional
cases below need separate fixtures or scopes, including a private Stratus
bucket, job pool, populated tables and a disposable application user.

For repeat runs, record the exact revision, date, region, environment,
authentication mode, result and cleanup. Omit account identifiers and secrets.

## Read-only gates

All Terraform type names below use the `catalyst_` prefix.

| Data sources | Existing test target | Additional prerequisites |
| --- | --- | --- |
| `datastream_channels`, `browser_grids`, `web_client_versions` | `make testacc-service-inventory` | Read the three lists, or select one with e.g. `SERVICE_TEST=web_client_versions`. Exact-ID checks remain separate. |
| `project` | `make testacc` | Project read scope and exact project ID. Start here. |
| `projects`, `job_pools` | `make testacc-discovery` | Accessible organization and project plus job pool read scope. |
| `datastore_tables`, `nosql_tables`, `functions`, `stratus_buckets`, `cache_segments`, `filestore_folders` | `make testacc-inventory` | Service-specific access. Record the File Store result separately as legacy compatibility. |
| `datastore_table`, `nosql_table` | `make testacc-database-schema` | Existing isolated tables with the fixture names in the test. Supply both IDs to exercise both branches. |
| `job_pool`, `stratus_bucket`, `stratus_bucket_cors` | `make testacc-infrastructure-details` | Existing pool and bucket. Use a bucket with known CORS rules to verify the reported values. |
| `stratus_object_versions` | `make testacc-stratus-versions` | Existing versioned bucket, object key and expected latest version ID. A multi-version fixture checks the complete collection. |
| `auth_user` | `make testacc-auth-user` | Existing disposable user, user read scope and the user's expected role ID as `CATALYST_TEST_AUTH_FALLBACK_ROLE_ID`. |
| `current_user` | `make testacc-extended-discovery DISCOVERY_TEST=current_user` | Project read access and `ZohoCatalyst.projects.users.READ`. An explicit null application user can be valid for administrative credentials. |
| `auth_users` | `make testacc-extended-discovery DISCOVERY_TEST=auth_users` | Existing project and `ZohoCatalyst.projects.users.READ`. Returns one page of user access metadata. |
| `web_client_versions` | `make testacc-web-client-versions` | Existing hosted client, `ZohoCatalyst.webapp.ALL` and the expected live `CATALYST_TEST_WEB_CLIENT_LIVE_HISTORY_ID`. |
| `project_environments`, `slate_apps`, `pipeline`, `smarttrain_materials` | `make testacc-extended-discovery DISCOVERY_TEST=TYPE` | Substitute one type name from this row. Pipeline and SmartTrain need `CATALYST_TEST_PIPELINE_ID` and `CATALYST_TEST_SMARTTRAIN_BOT_ID` respectively. SmartTrain also requires Development and an explicit organization. Use the scope from the relevant data-source docs. |
| `organizations` | `make testacc-extended-discovery DISCOVERY_TEST=organizations` | OAuth access to organization discovery in the configured data center. Unset `CATALYST_ORGANIZATION_ID` for account-wide testing. |
| `datastream_channels` | `make testacc-extended-discovery DISCOVERY_TEST=datastream_channels` | An existing channel ID as `CATALYST_TEST_DATASTREAM_CHANNEL_ID`, plus `ZohoCatalyst.datastreams.channel.READ`. |
| `browser_grids` | `make testacc-extended-discovery DISCOVERY_TEST=browser_grids` | An existing grid ID as `CATALYST_TEST_BROWSER_GRID_ID`, explicit organization, and `ZohoCatalyst.grid.read`. |
| `crons` | `make testacc-extended-discovery DISCOVERY_TEST=crons` | Existing Development project with pre-defined and, if available, dynamic schedules and `ZohoCatalyst.cron.READ`. Compare the returned IDs, execution classifications, target types and enabled status to the console. |
| `project_import_job` | [Standalone Terraform example](../examples/data-sources/catalyst_project_import_job/) | Existing manually confirmed IaC import job ID in Development, explicit organization, and `ZohoCatalyst.project.import.READ`. For a completed job, compare the returned project ID to the console. |

## Managed lifecycle gates

Run one fixture group at a time. After an interrupted write, reconcile only IDs
created by the current run. Keep borrowed fixtures and unrelated projects.

| Resources | Existing test targets | Additional prerequisites or coverage gaps |
| --- | --- | --- |
| `project` | `make testacc-project` | Separate project-creation eligibility and explicit create/delete opt-in. Creation in the console establishes the fixture, while this test measures whether the API supports unattended creation. |
| `function` | `make testacc-function`, `make testacc-function-variants`, `make testacc-function-background` | Generated packages for the advertised Node/runtime types. Use the Function execution test separately for runtime evidence. |
| `appsail` | `make testacc-appsail`, `make testacc-appsail-languages`, `make testacc-appsail-health` | Generated deployment packages and supported runtimes. Node 24 has an additional `TestAccAppSailNode24` case. |
| `webhook_cron`, `function_cron`, `appsail_cron` | `make testacc-cron`, `make testacc-webhook-cron-schedules`, `make testacc-function-cron`, `make testacc-function-cron-schedules`, `make testacc-appsail-cron` | Existing job pools for the target type and generated Functions or AppSail services. Recheck disabled, timezone, calendar and periodic variants as advertised. |
| `circuit_cron` | `CATALYST_TEST_ALLOW_CIRCUIT_CRON_CREATE=1 make testacc-circuit-cron` | Eligible Development data center, existing Circuit and Circuit Job Pool in the disposable project. Set `CATALYST_TEST_CIRCUIT_ID` and `CATALYST_TEST_CIRCUIT_POOL_ID`. Verify expression, calendar, periodic and one-time schedules, import, string parameters and clearing, stable plans and confirmed deletion while the schedule stays disabled. |
| `smarttrain_material` | `CATALYST_TEST_ALLOW_SMARTTRAIN_MATERIAL_CREATE=1 make testacc-smarttrain-material` | Set `CATALYST_TEST_SMARTTRAIN_BOT_ID` to an empty disposable SmartTrain-enabled Development bot and `CATALYST_TEST_SMARTTRAIN_URL` to a public HTTPS document you control, without query or fragment. Use an explicit organization and scoped OAuth. Test apply, import using the reported URL, replace the title, verify a stable plan and check exact-ID absence after destroy. |
| `api_gateway`, `api_gateway_ruleset` | `make testacc-gateway` | Dedicated project for full ruleset ownership. Separately verify client routes with a hosted client. |
| `stratus_object` | `make testacc-stratus-object`, `make testacc-stratus-multipart` | Private unversioned bucket for generated keys. Check bytes and metadata after repair, then verify exact-key cleanup. |
| `datastore_row`, `nosql_item` | `make testacc-datastore-row`, `make testacc-nosql-item` | Isolated existing schemas and test rows/items. |
| `auth_user_role` | `make testacc-auth-user-role` | Existing disposable user and appropriate primary/fallback roles. The test does not invite or delete a user. |
| `filestore_file` | `make testacc-file` | Existing legacy service and folder. Record availability separately. |

Run `make testacc-full-stack` after the supporting service gates. It uses an
isolated AppSail application and existing table and bucket fixtures.

### Recover a SmartTrain material with unconfirmed visibility

An acknowledged material ID is retained when an API inventory response cannot
confirm it. Legacy state without a visibility marker receives the same protection.
Refresh with the original organization, data center and Development bot. If the
record becomes visible, verify the exact material ID, source URL and title before
continuing. If an independent Catalyst inventory check confirms the exact record
is absent, remove only that Terraform binding with `terraform state rm ADDRESS`;
a subsequent apply can then create a replacement. If it exists outside the current
binding, import the exact `project_id/bot_id/material_id`. Never retry or remove
state solely because a transient inventory response omits an acknowledged ID.
