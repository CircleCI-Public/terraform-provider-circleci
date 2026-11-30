## 0.1.0 (Unreleased)

FEATURES:

* **New Resource:** `circleci_forgejo_connection` connects a standalone organization to a Forgejo instance through the V3 API, and exposes the webhook to create in Forgejo.
* **New Resource:** `circleci_group`, `circleci_group_member` and `circleci_group_project_role` manage an organization's groups, their members, and the roles they hold on projects.
* **New Resource:** `circleci_project_slack_notification` sends a project's notifications to a Slack channel through the V3 API, replacing restapi provider workarounds. A configuration deleted outside Terraform is planned for re-creation instead of failing the plan.
* **New Resource:** `circleci_project_notification_preferences` authoritatively sets which notifications a project sends; destroying it turns every user-configurable preference off.
* **New Data Source:** `circleci_notification_preferences` lists a project's notification preferences, so their IDs can be looked up by name.
* resource/circleci_pipeline, resource/circleci_trigger: `forgejo` is a supported provider.

BUG FIXES:

* resource/circleci_pipeline: a pipeline deleted outside Terraform is removed from state and planned for creation, instead of failing the refresh. Destroying a pipeline that is already gone succeeds.
* resource/circleci_pipeline: changing `description` or `config_source_file_path` on a GitHub pipeline that has triggers no longer fails. Updates only send the checkout source when `checkout_source_provider` or `checkout_source_repo_external_id` changes, because CircleCI rejects any checkout source on a pipeline with triggers ([#156](https://github.com/CircleCI-Public/terraform-provider-circleci/issues/156)).
* resource/circleci_trigger: destroying a trigger that is already gone succeeds.
* resource/circleci_trigger: changing `pipeline_id` replaces the trigger, so replacing a pipeline also replaces its triggers. The update kept the trigger on its old pipeline, and replacing a pipeline failed because CircleCI refuses to delete a pipeline that still has triggers.
* resource/circleci_webhook: the `url` documentation states that CircleCI pings the URL on create and when `url` or `verify_tls` changes, and that the URL must answer with a 2xx status.
* resource/circleci_project: updating a project in place no longer plans `id`, `slug`, `organization_name`, `organization_slug`, and the `vcs_info_*` attributes as "known after apply". Resources that reference them, such as `circleci_context_restriction`, `circleci_project_environment_variable`, and `circleci_webhook`, were planned for replacement, which dropped context access, project secrets, and webhooks.
* resource/circleci_project: updating one advanced setting no longer writes `false` for toggles the configuration leaves unset. Unknown values were encoded as false, which could disable settings such as `forks_receive_secret_env_vars`.
* resource/circleci_project: creating a project no longer writes `false` for `auto_cancel_builds`, `setup_workflows`, and `write_settings_requires_admin` when the configuration leaves them out. CircleCI's defaults apply to them instead. `forks_receive_secret_env_vars` is still created as `false`, because CircleCI defaults it to `true` and a new project must not hand a forked pull request its secrets.
* resource/circleci_project: setting `oss` succeeds when CircleCI's v1.1 settings API returns an empty JSON string. The provider reads the flag back instead of failing the apply.
* resource/circleci_project: `oss` is only written when it has to change, so `oss = false` applies to a project whatever the visibility of its repository.

ENHANCEMENTS:

* resource/circleci_pipeline: `config_source_repo_full_name` and `checkout_source_repo_full_name` can be set for `forgejo` pipelines, which then need no repository ID. `config_source_repo_external_id` and `checkout_source_repo_external_id` are still required for GitHub.
* resource/circleci_project: `oss` can be set so a project's builds can use free open source credits. CircleCI only applies `true` when the underlying repository is open source; otherwise the apply fails and the flag is left unchanged. `false` applies to any project ([#30](https://github.com/CircleCI-Public/terraform-provider-circleci/issues/30)).
* resource/circleci_trigger: `parameters` now accepts typed values (strings, booleans, and numbers) instead of only strings, so scheduled triggers can supply boolean and numeric pipeline parameters ([#122](https://github.com/CircleCI-Public/terraform-provider-circleci/issues/122)).
* data-source/circleci_trigger: `parameters` now reports typed values (strings, booleans, and numbers).
