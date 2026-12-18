# Third-Party Notices

EnvDrift is licensed under the MIT License (see [LICENSE](LICENSE)).
It incorporates the third-party software below. Licenses were read from the
`LICENSE` file shipped inside each dependency at the pinned version; the list
reflects the dependency set recorded in `go.mod` at the v0.1.5 tag.

## Modules linked into the release binary

Dependency set recorded in `go.mod` at the v0.1.5 tag.

| Module | Version | License | Used for |
|---|---|---|---|
| github.com/compose-spec/compose-go/v2 | v2.17.0 | Apache-2.0 | `compose` profile (upstream `dotenv` parser) |
| github.com/docker/cli | v29.10.1+incompatible | Apache-2.0 | `docker-cli` profile (upstream `pkg/kvfile`) |
| github.com/sirupsen/logrus | v1.10.2 | MIT | structured logging inside docker/cli adapter |
| golang.org/x/sys | v0.44.0 | BSD-3-Clause | platform support for logrus |

## Other module dependencies used by tests and tooling

Not linked into the release binary.

| Module | Version | License | Used for |
|---|---|---|---|
| github.com/santhosh-tekuri/jsonschema/v6 | v6.0.3 | Apache-2.0 | validating report JSON against schema v1 in tests |
| go.yaml.in/yaml/v3 | v3.0.6 | Apache-2.0 | transitive dependency |
| golang.org/x/text | v0.41.0 | BSD-3-Clause | transitive dependency |

## Certified upstream implementations

The four certified profiles reproduce the behavior of the following
implementations. Two are linked as Go modules (above); two are source-ported
from their language ecosystems and never executed at runtime. Exact commits,
APIs, options, and known limitations are recorded in
[profiles/manifest.json](profiles/manifest.json) and
[docs/profiles.md](docs/profiles.md).

| Upstream | Release | License | Certified profile |
|---|---|---|---|
| docker/cli `pkg/kvfile` | v29.10.1 | Apache-2.0 | `docker-cli` |
| compose-spec/compose-go `dotenv` | v2.17.0 | Apache-2.0 | `compose` |
| motdotla/dotenv (npm) | v18.0.10 | BSD-2-Clause | `node-dotenv` |
| theskumar/python-dotenv | v1.2.4 | BSD-3-Clause | `python-dotenv` |

## Oracle-only tooling

`oracle/` is a separate Go module used to generate golden expectations from the
real upstream implementations. It is test tooling, is never imported by the
EnvDrift binary, and is not distributed in a release.