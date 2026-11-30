# Contributing to Inari

Thank you for contributing. Keep changes focused, follow the repository's existing conventions, and read `AGENTS.md` when present.

## Contribution Gate

Inari's hard gate G1 requires an approved Contributor License Agreement (CLA), an active CLA check, a security policy, a license, and the required trademark filing before external contributions are accepted.

**Current CLA status:** the agreement texts are drafts pending 7K Group owner and counsel approval. CLA assistant is not enabled, and external contributions remain paused until activation and completion of the other G1 items. Do not send signed agreements by email or attach them to issues or pull requests.

## How to Contribute

1. Search existing issues and pull requests. Discuss significant or hard-to-reverse changes before implementing them.
2. Create a focused branch and keep the diff reviewable.
3. Follow existing formatting and license-header conventions. Do not rewrite files solely to add license headers.
4. Add or update tests and documentation appropriate to the change.
5. Use Conventional Commits; release-please derives releases from commit messages. Do not edit generated changelogs or version numbers by hand.
6. Open a pull request targeting `main` and complete the required checks and review.

## Contributor License Agreement

Inari uses a CLA rather than a Developer Certificate of Origin (DCO). Contributors retain copyright. The CLA grants 7K Group broad non-exclusive rights, including sublicensing and future re-licensing rights; it is not a copyright assignment. A DCO `Signed-off-by` line does not replace the CLA.

The canonical agreements live only in `inari-docs`:

- [CLA policy and approval status](https://github.com/7K-Inari/inari-docs/blob/main/docs/legal/cla/README.md)
- [Individual Contributor License Agreement](https://github.com/7K-Inari/inari-docs/blob/main/docs/legal/cla/icla.md)
- [Corporate Contributor License Agreement](https://github.com/7K-Inari/inari-docs/blob/main/docs/legal/cla/ccla.md)

Use the individual agreement when you own the contribution yourself. If your employer or another legal entity owns it, an authorized representative must complete the corporate agreement on that entity's behalf.

### Digital Sign-off After Activation

1. Open a pull request. CLA assistant will comment when an agreement is required and provide a status check.
2. Follow the comment's link, authenticate with GitHub, review the applicable individual or corporate agreement, and select the click-through acceptance option.
3. Return to the pull request and confirm that the CLA status passes. All pull-request authors covered by the check must complete this flow.
4. When a materially revised CLA is published, follow the prompt to review and accept the new version.

No PDF, email, or manual `Signed-off-by` workflow is required. Maintainers can use the CLA assistant dashboard to review agreement versions and signing records without accepting signatures in repository files.

## Hiroba scaffold verification

Run the complete 256-combination golden matrix (four types × two required archetypes × 32 component masks) and all CLI tests:

```sh
go test ./internal/hiroba
go test ./...
```

Golden files contain every path, mode, and byte. Update all 256 only after an intentional contract change and canonical matrix preparation; never hand-edit generated JSON:

```sh
HIROBA_UPDATE_GOLDEN=1 go test ./internal/hiroba -run TestScaffoldFullMatrixGolden
```

To regenerate embedded index/release metadata with the canonical workflows implementation, set `HIROBA_WORKFLOWS_DIR` to a clean reviewed checkout containing a prepared `.venv` and run the command below. The P1 identity migration pins signed producer `4c3bc67f00b05025c55c0ca9efee0aa01f3afef5` (`v2.2.0`); confirm `git -C "$HIROBA_WORKFLOWS_DIR" rev-parse HEAD` prints exactly that commit before preparation. Preparation materializes all 256 matrix directories, including the 128 stack-specific directories; do not hand-delete them or selectively rewrite generated files.

```sh
HIROBA_PREPARE_MATRIX=1 HIROBA_WORKFLOWS_DIR=/path/to/workflows go test ./internal/hiroba -run TestPrepareCanonicalMatrix
```

Verify all 256 generated trees (four types × two required archetypes × 32 component masks) against a reviewed candidate checkout, including pins, schemas, generated drift, stack declarations, discovery, and release planning:

```sh
HIROBA_VERIFY_MATRIX=1 HIROBA_WORKFLOWS_DIR=/path/to/workflows go test ./internal/hiroba -run TestVerifyWorkflowMatrix -count=1 -timeout=30m
```

Before merging a production-pin update, check out the exact signed target commit and additionally require that it equals the CLI constant:

```sh
HIROBA_VERIFY_MATRIX=1 HIROBA_REQUIRE_PRODUCTION_PIN=1 HIROBA_WORKFLOWS_DIR=/path/to/workflows go test ./internal/hiroba -run TestVerifyWorkflowMatrix -count=1 -timeout=30m
```

The workflows checkout must support the reviewed `releaseComponents` candidate contract. Run its separate 128-case release-plan matrix and workflow-contract tests from that checkout; this producer-128 evidence is distinct from, and not a substitute for, the CLI's 256-tree verification:

```sh
cd "$HIROBA_WORKFLOWS_DIR"
.venv/bin/python -m unittest tests.unit.test_full_matrix_release_plan tests.unit.test_workflow_contracts
cd -
```

Run the producer's dedicated legacy/global-collision tests and its real non-publishing release-please 17.6.0 contract suite as additional evidence. The locked npm install disables scripts and the harness uses only local files and injected read-only APIs:

```sh
cd "$HIROBA_WORKFLOWS_DIR"
.venv/bin/python -m unittest tests.unit.test_legacy_release_identity
npm ci --prefix tests/release-please-contract --ignore-scripts --no-audit --no-fund
make test-release-please
cd -
```

Generate clean fixtures with no server configuration:

```sh
go build -o "$TMP/inari" .
mkdir -p "$TMP/home"
HOME="$TMP/home" "$TMP/inari" hiroba init hiroba-full --dir "$TMP" --type app --archetype stack --with-plugin --with-ui --with-chart --with-observability --with-runtime-smoke
HOME="$TMP/home" "$TMP/inari" hiroba init hiroba-chartless-obs --dir "$TMP" --type catalog --archetype non-stack --with-observability
HOME="$TMP/home" "$TMP/inari" hiroba init hiroba-nonplugin-smoke --dir "$TMP" --type catalog --archetype non-stack --with-chart --with-runtime-smoke
HOME="$TMP/home" "$TMP/inari" hiroba init hiroba-chartless-smoke --dir "$TMP" --type template --archetype non-stack --with-runtime-smoke
HOME="$TMP/home" "$TMP/inari" hiroba init hiroba-stack-chart --dir "$TMP" --type app --archetype stack --with-chart
HOME="$TMP/home" "$TMP/inari" hiroba init hiroba-stack-kro --dir "$TMP" --type catalog --archetype stack --with-observability
HOME="$TMP/home" "$TMP/inari" hiroba init hiroba-stack-fixture --dir "$TMP" --type template --archetype stack
```

For each fixture, initialize a temporary git repository, then run the following with `WF` set to the reviewed workflows checkout and `REGISTRY` set to a temporary app-registry fixture:

```sh
python3 "$WF/scripts/check-workflow-pins.py" --root "$FIXTURE" --require-rendered
python3 "$WF/scripts/validate-repository.py" --root "$FIXTURE" --registry "$REGISTRY"
python3 "$WF/scripts/build-indexes.py" --root "$FIXTURE" --check
python3 "$WF/scripts/sync-release-please-config.py" --root "$FIXTURE" --check
python3 "$WF/scripts/discover-components.py" --root "$FIXTURE" --all
python3 "$WF/scripts/stack-test-config.py" --root "$FIXTURE"
python3 "$WF/scripts/prepare-release-plan.py" --root "$FIXTURE" --source-sha "$(git -C "$FIXTURE" rev-parse HEAD)" --rehearsal >/dev/null
```

For observability fixtures also run `render-observability.py --check` and `test-offline-observability.sh --root "$FIXTURE"`. Run applicable package, Go, UI, chart, compatibility, and runtime lanes with the exact commands in the pinned reusable workflows. Runtime verification uses only local kind/CI profiles; never run real stage/prod from this change.

## License

Inari code, documentation, and community catalog content are currently distributed under [Apache License 2.0](LICENSE), unless a file explicitly states otherwise. The CLA preserves 7K Group's ability to use different outbound terms in the future; versions already distributed under Apache-2.0 remain available under that license.

See [SECURITY.md](SECURITY.md) for private vulnerability reporting. Never disclose a vulnerability through a public contribution.
