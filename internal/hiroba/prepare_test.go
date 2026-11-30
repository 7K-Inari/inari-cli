package hiroba

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestChartlessKROHasHostedLifecycleCoverage(t *testing.T) {
	data, err := os.ReadFile("../../.github/workflows/stack-scaffold.yml")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, expected := range []string{
		"permissions: {contents: read}",
		"timeout-minutes: 45",
		"hiroba init qa-kro",
		"--type catalog --archetype stack --with-observability",
		"run-stack-lifecycle.sh",
		WorkflowSHA,
		"generated-kro-lifecycle-evidence",
	} {
		if !strings.Contains(text, expected) {
			t.Errorf("chartless KRO hosted lifecycle is missing %q", expected)
		}
	}
}

func TestExternalMatrixDocumentsExplicitTimeout(t *testing.T) {
	data, err := os.ReadFile("../../CONTRIBUTING.md")
	if err != nil {
		t.Fatal(err)
	}
	if count := strings.Count(string(data), "-timeout=30m"); count < 2 {
		t.Fatalf("external matrix commands must include an explicit 30m timeout; found %d", count)
	}
}

func replaceFixtureText(t *testing.T, fixture, name, old, new string) {
	t.Helper()
	path := filepath.Join(fixture, filepath.FromSlash(name))
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if count := strings.Count(string(data), old); count != 1 {
		t.Fatalf("%s contains %q %d times, want exactly once", name, old, count)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(data), old, new, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

func assertSyncRejectedWithoutWrites(t *testing.T, workflows, python, fixture, expectedError string) {
	t.Helper()
	before := readTree(t, fixture)
	command := exec.Command(python, filepath.Join(workflows, "scripts", "sync-release-please-config.py"), "--root", fixture)
	output, err := command.CombinedOutput()
	if err == nil {
		t.Fatalf("unsafe release identities unexpectedly synchronized:\n%s", output)
	}
	if !strings.Contains(string(output), expectedError) {
		t.Fatalf("release identity error does not contain %q:\n%s", expectedError, output)
	}
	if after := readTree(t, fixture); !reflect.DeepEqual(after, before) {
		t.Fatal("rejected release identities partially rewrote the generated repository")
	}
}

func verifyReleaseIdentityNegatives(t *testing.T, workflows, python string) {
	t.Helper()
	for _, collision := range []string{"legacy-chart-package", "explicit-package-template"} {
		for _, differentVersions := range []bool{false, true} {
			t.Run(fmt.Sprintf("negative-release-identity/%s/different-versions=%t", collision, differentVersions), func(t *testing.T) {
				opts := matrixOptions("app", 15, "non-stack")
				fixture := filepath.Join(t.TempDir(), opts.Name)
				if err := Scaffold(fixture, opts); err != nil {
					t.Fatal(err)
				}
				switch collision {
				case "legacy-chart-package":
					replaceFixtureText(t, fixture, ".hiroba.yaml", "  packages/matrix-app: package-matrix-app\n", "")
					replaceFixtureText(t, fixture, ".hiroba.yaml", "  charts/matrix-app: chart-matrix-app\n", "")
				case "explicit-package-template":
					replaceFixtureText(t, fixture, ".hiroba.yaml", "packages/matrix-app: package-matrix-app", "packages/matrix-app: shared")
					replaceFixtureText(t, fixture, ".hiroba.yaml", "templates/matrix-app: template-matrix-app", "templates/matrix-app: shared")
				}
				if differentVersions {
					versionedFile := "charts/matrix-app/Chart.yaml"
					if collision == "explicit-package-template" {
						versionedFile = "templates/matrix-app/template.yaml"
					}
					replaceFixtureText(t, fixture, versionedFile, "version: 0.1.0", "version: 0.2.0")
				}
				assertSyncRejectedWithoutWrites(t, workflows, python, fixture, "duplicate release components")
			})
		}
	}

	t.Run("negative-release-identity/explicit-delimiter", func(t *testing.T) {
		opts := matrixOptions("app", 3, "non-stack")
		fixture := filepath.Join(t.TempDir(), opts.Name)
		if err := Scaffold(fixture, opts); err != nil {
			t.Fatal(err)
		}
		replaceFixtureText(t, fixture, ".hiroba.yaml", "packages/matrix-app: package-matrix-app", "packages/matrix-app: package--components--bad")
		assertSyncRejectedWithoutWrites(t, workflows, python, fixture, "--components--")
	})
}

// TestVerifyWorkflowMatrix checks every generated tree against an external candidate or exact production checkout.
func TestVerifyWorkflowMatrix(t *testing.T) {
	if os.Getenv("HIROBA_VERIFY_MATRIX") != "1" {
		t.Skip("set HIROBA_VERIFY_MATRIX=1 to verify against a workflows checkout")
	}
	workflows := os.Getenv("HIROBA_WORKFLOWS_DIR")
	if workflows == "" {
		t.Fatal("HIROBA_WORKFLOWS_DIR must name the workflows checkout")
	}
	if os.Getenv("HIROBA_REQUIRE_PRODUCTION_PIN") == "1" {
		command := exec.Command("git", "-C", workflows, "rev-parse", "HEAD")
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("resolve workflows HEAD: %v\n%s", err, output)
		}
		if got := strings.TrimSpace(string(output)); got != WorkflowSHA {
			t.Fatalf("production verification requires %s, got %s", WorkflowSHA, got)
		}
	}
	python := filepath.Join(workflows, ".venv", "bin", "python")
	for _, kind := range []string{"app", "extension", "catalog", "template"} {
		for _, archetype := range []string{"non-stack", "stack"} {
			for mask := 0; mask < 32; mask++ {
				t.Run(fmt.Sprintf("%s/%s/%02d", kind, archetype, mask), func(t *testing.T) {
					opts := matrixOptions(kind, mask, archetype)
					fixture := filepath.Join(t.TempDir(), opts.Name)
					if err := Scaffold(fixture, opts); err != nil {
						t.Fatal(err)
					}
					if output, err := exec.Command("git", "init", "-q", fixture).CombinedOutput(); err != nil {
						t.Fatalf("initialize fixture: %v\n%s", err, output)
					}
					commands := [][]string{
						{filepath.Join(workflows, "scripts", "check-workflow-pins.py"), "--root", fixture, "--require-rendered"},
						{filepath.Join(workflows, "scripts", "validate-repository.py"), "--root", fixture},
						{filepath.Join(workflows, "scripts", "build-indexes.py"), "--root", fixture, "--check"},
						{filepath.Join(workflows, "scripts", "sync-release-please-config.py"), "--root", fixture, "--check"},
						{filepath.Join(workflows, "scripts", "discover-components.py"), "--root", fixture, "--all"},
						{filepath.Join(workflows, "scripts", "stack-test-config.py"), "--root", fixture},
						{filepath.Join(workflows, "scripts", "prepare-release-plan.py"), "--root", fixture, "--source-sha", strings.Repeat("a", 40), "--rehearsal"},
					}
					if opts.WithObservability {
						commands = append(commands, []string{filepath.Join(workflows, "scripts", "render-observability.py"), "--root", fixture, "--check"})
					}
					for _, args := range commands {
						command := exec.Command(python, args...)
						if output, err := command.CombinedOutput(); err != nil {
							t.Fatalf("%s: %v\n%s", filepath.Base(args[0]), err, output)
						}
					}
				})
			}
		}
	}
	verifyReleaseIdentityNegatives(t, workflows, python)
}

// TestPrepareCanonicalMatrix regenerates embedded generated outputs with the
// canonical workflows scripts. It is intentionally manual and never runs in CI.
func TestPrepareCanonicalMatrix(t *testing.T) {
	if os.Getenv("HIROBA_PREPARE_MATRIX") != "1" {
		t.Skip("set HIROBA_PREPARE_MATRIX=1 to regenerate canonical matrix outputs")
	}
	workflows := os.Getenv("HIROBA_WORKFLOWS_DIR")
	if workflows == "" {
		t.Fatal("HIROBA_WORKFLOWS_DIR must name the reviewed workflows checkout")
	}
	python := filepath.Join(workflows, ".venv", "bin", "python")
	for _, kind := range []string{"app", "extension", "catalog", "template"} {
		for _, archetype := range []string{"non-stack", "stack"} {
			for mask := 0; mask < 32; mask++ {
				opts := matrixOptions(kind, mask, archetype)
				fixture := filepath.Join(t.TempDir(), opts.Name)
				if err := Scaffold(fixture, opts); err != nil {
					t.Fatal(err)
				}
				for _, script := range []string{"build-indexes.py", "sync-release-please-config.py"} {
					command := exec.Command(python, filepath.Join(workflows, "scripts", script), "--root", fixture)
					if output, err := command.CombinedOutput(); err != nil {
						t.Fatalf("%s mask %d %s: %v\n%s", kind, mask, script, err, output)
					}
				}
				if opts.WithObservability {
					command := exec.Command(python, filepath.Join(workflows, "scripts", "render-observability.py"), "--root", fixture)
					if output, err := command.CombinedOutput(); err != nil {
						t.Fatalf("%s mask %d observability render: %v\n%s", kind, mask, err, output)
					}
					canonicalOutputs := []string{"packages/observability-pack/rgd.yaml"}
					if opts.Type == "app" || opts.Type == "catalog" {
						canonicalOutputs = append(canonicalOutputs, "packages/matrix-app/observability.yaml")
					}
					if opts.WithChart {
						canonicalOutputs = append(canonicalOutputs,
							"charts/matrix-app/templates/observability/dashboards.yaml",
							"charts/matrix-app/templates/observability/rules.yaml",
							"charts/matrix-app/inari/observability.yaml",
						)
					}
					for _, outputPath := range canonicalOutputs {
						data, err := os.ReadFile(filepath.Join(fixture, outputPath))
						if err != nil {
							t.Fatal(err)
						}
						text := strings.ReplaceAll(string(data), opts.Name, "__HIROBA_NAME__")
						text = strings.ReplaceAll(text, pascalName(opts.Name), "__HIROBA_NAME_PASCAL__")
						var templatePath string
						switch outputPath {
						case "packages/observability-pack/rgd.yaml":
							templatePath = "templates/components/observability/pack/rgd.yaml"
						case "packages/matrix-app/observability.yaml":
							templatePath = "templates/components/observability/manifest/observability.yaml"
						default:
							templatePath = "templates/components/observability/chart/" + strings.TrimPrefix(outputPath, "charts/matrix-app/")
						}
						if err := os.WriteFile(templatePath, []byte(text), 0o644); err != nil {
							t.Fatal(err)
						}
					}
					command = exec.Command(python, filepath.Join(workflows, "scripts", "render-observability.py"), "--root", fixture, "--check")
					if output, err := command.CombinedOutput(); err != nil {
						t.Fatalf("%s mask %d observability drift: %v\n%s", kind, mask, err, output)
					}
				}
				matrixDir := filepath.Join("templates", "matrix", matrixKey(opts))
				if err := os.MkdirAll(matrixDir, 0o755); err != nil {
					t.Fatal(err)
				}
				for _, name := range []string{"catalog.yaml", "templates.yaml", "release-please-config.json", ".release-please-manifest.json"} {
					data, err := os.ReadFile(filepath.Join(fixture, name))
					if err != nil {
						t.Fatal(err)
					}
					text := string(data)
					text = strings.ReplaceAll(text, opts.Name, "__HIROBA_NAME__")
					if err := os.WriteFile(filepath.Join(matrixDir, name), []byte(text), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				fmt.Printf("prepared %s\n", matrixKey(opts))
			}
		}
	}
}
