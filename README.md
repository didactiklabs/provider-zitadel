# Provider Zitadel

`provider-zitadel` is a [Crossplane](https://crossplane.io/) provider for
[Zitadel](https://zitadel.com/). It is built with
[Upjet](https://github.com/crossplane/upjet) from the
[Terraform provider for Zitadel](https://github.com/zitadel/terraform-provider-zitadel).

## Getting Started

Install the provider with [examples/install.yaml](examples/install.yaml), and
create a secret and a `ProviderConfig` as in
[examples/providerconfig](examples/providerconfig).

There are two sets of the same resources:

| | Cluster-scoped | Namespaced (Crossplane v2) |
| --- | --- | --- |
| API groups | `*.zitadel.didactiklabs.io` | `*.zitadel.m.didactiklabs.io` |
| Configuration | `ProviderConfig` | `ProviderConfig` of the same namespace, or `ClusterProviderConfig` |

[examples-generated](examples-generated) has an example of each resource.

### Credentials

The secret contains a JSON object:

| Key | Meaning |
| --- | --- |
| `domain` | Host name of the Zitadel instance, required |
| `port` | Port, if it is not 443 (or 80 with `insecure`) |
| `insecure` | `true` to connect without TLS |
| `access_token` | Personal access token |
| `token` | Deprecated: path of a machine key file |
| `jwt_file` | Path of a file with a presigned JWT |
| `jwt_profile_file` | Path of a machine key file |
| `jwt_profile_json` | Content of a machine key file |

One of the last five is required. If several are set, the first one in the order
of the table takes effect. The provider logs in once per secret content and
reuses the token. It logs in again after a change of the secret.

### Secrets of the resources

Zitadel never returns the password of an `SmtpConfig` or the client secret of an
`InstanceGithub`, `InstanceGoogle`, `OrgGithub` or `OrgGoogle`. The provider
notices a change of the referenced Kubernetes secret at the next poll and updates
Zitadel. It cannot notice a change that was made in Zitadel. It remembers what it
has set only as long as it runs, so it sets each of these secrets once more after
a restart.

### Interrupted creation

If the provider is stopped while it creates a resource, Crossplane sets
`crossplane.io/external-create-pending` and stops reconciling it, because it
cannot know whether the resource exists. `Role`, `TriggerActions` and `Policy`
recover without help, as their IDs are known in advance. For the others, look the
resource up in Zitadel, set its ID as the `crossplane.io/external-name`
annotation if it exists, and remove the `external-create-pending` annotation.

### Flags

Run the provider with `--help` for the list. The most useful ones are `--debug`,
`--poll` (default 10m) and `--max-reconcile-rate` (default 10). Set them in the
`args` of the container `package-runtime` in a `DeploymentRuntimeConfig`.

## Developing

The provider calls the resources of the Terraform provider as a Go library. There
is no Terraform CLI in the image, and no process per reconcile. See
[internal/tfprovider](internal/tfprovider) for the way it keeps the connections of
different `ProviderConfig`s apart.

```console
make submodules       # once
make generate         # after a change in config/ or of the Terraform provider; needs goimports in the PATH
make reviewable test  # generate, lint and test
make build            # binary, image and package
make run              # run against the current kubeconfig
```

To update the Terraform provider, pass the commit of the release. Its version 3
still has the module path of version 2, so the tag does not work:

```console
go get github.com/zitadel/terraform-provider-zitadel/v2@<commit>
make generate
```

Compare the CRDs with those of the last release afterwards. Existing resources
rely on the groups, kinds, fields, external names and connection secret keys.

### Releasing

A push to `main` publishes a package with the version from `git describe`. To
publish a release, run the workflow *Tag* and then the workflow *CI* on `main`.

## Report a Bug

For filing bugs, suggesting improvements, or requesting new features, please
open an [issue](https://github.com/didactiklabs/provider-zitadel/issues).
