package cmd

import (
	"context"
	"fmt"
	"os"

	"github.com/7K-Inari/inari-api/gen/go/oas"
	"github.com/google/uuid"
	"github.com/spf13/cobra"
	"sigs.k8s.io/yaml"

	"github.com/7K-Inari/inari-cli/internal/api"
)

func newIAMCmd(opts *GlobalOptions) *cobra.Command {
	c := &cobra.Command{Use: "iam", Short: "Plan and inspect resource-oriented access"}
	plan := &cobra.Command{
		Use:   "plan --file BUNDLE",
		Short: "Review an atomic IAM bundle",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			file, _ := cmd.Flags().GetString("file")
			expected, _ := cmd.Flags().GetInt64("expected-revision")
			_, cc, err := opts.resolveContext()
			if err != nil {
				return err
			}
			if err := requireTenant(cc); err != nil {
				return err
			}
			if file == "" {
				return fmt.Errorf("--file is required")
			}
			client, err := newAPIClient(cmd, opts, cc)
			if err != nil {
				return err
			}
			orgID, err := resolveIAMOrgID(cmd.Context(), client, cc.Tenant)
			if err != nil {
				return err
			}
			var request oas.IAMPlanRequest
			if err := loadIAMFile(file, &request); err != nil {
				return err
			}
			if request.OrgId != "" && request.OrgId != orgID {
				return fmt.Errorf("bundle organization %q does not match context organization %q", request.OrgId, orgID)
			}
			request.OrgId = orgID
			if cmd.Flags().Changed("expected-revision") {
				request.ExpectedRevision = &expected
			}
			rsp, err := client.OAS.PlanIAMWithResponse(cmd.Context(), cc.Tenant, request)
			if err != nil {
				return err
			}
			if rsp.JSON200 == nil {
				return iamResponseError(rsp.Status(), rsp.ApplicationproblemJSON400, rsp.ApplicationproblemJSON401, rsp.ApplicationproblemJSON403, rsp.ApplicationproblemJSON404, rsp.ApplicationproblemJSON409, rsp.ApplicationproblemJSON422, rsp.ApplicationproblemJSON500)
			}
			return printIAMPlan(opts, rsp.JSON200)
		},
	}
	plan.Flags().StringP("file", "f", "", "IAM bundle file (YAML or JSON)")
	plan.Flags().Int64("expected-revision", 0, "Expected organization policy-set revision")

	apply := &cobra.Command{
		Use:   "apply --file PLAN",
		Short: "Apply a reviewed IAM plan",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			file, _ := cmd.Flags().GetString("file")
			key, _ := cmd.Flags().GetString("idempotency-key")
			_, cc, err := opts.resolveContext()
			if err != nil {
				return err
			}
			if err := requireTenant(cc); err != nil {
				return err
			}
			if file == "" {
				return fmt.Errorf("--file is required")
			}
			if key == "" {
				key = uuid.NewString()
			}
			client, err := newAPIClient(cmd, opts, cc)
			if err != nil {
				return err
			}
			orgID, err := resolveIAMOrgID(cmd.Context(), client, cc.Tenant)
			if err != nil {
				return err
			}
			var plan oas.IAMPlan
			if err := loadIAMFile(file, &plan); err != nil {
				return err
			}
			if plan.OrgId != orgID {
				return fmt.Errorf("plan organization %q does not match context organization %q", plan.OrgId, orgID)
			}
			rsp, err := client.OAS.ApplyIAMWithResponse(cmd.Context(), cc.Tenant, oas.ApplyInputBody{Plan: plan, IdempotencyKey: key})
			if err != nil {
				return err
			}
			if rsp.JSON200 == nil {
				return iamResponseError(rsp.Status(), rsp.ApplicationproblemJSON400, rsp.ApplicationproblemJSON401, rsp.ApplicationproblemJSON403, rsp.ApplicationproblemJSON404, rsp.ApplicationproblemJSON409, rsp.ApplicationproblemJSON422, rsp.ApplicationproblemJSON500)
			}
			return printIAMApply(opts, rsp.JSON200)
		},
	}
	apply.Flags().StringP("file", "f", "", "Reviewed IAM plan file (YAML or JSON)")
	apply.Flags().String("idempotency-key", "", "Idempotency key for safe retry (default: generated UUID)")

	simulate := &cobra.Command{
		Use:   "simulate --action ACTION --resource-irn IRN",
		Short: "Explain current or proposed access to one exact resource",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			action, _ := cmd.Flags().GetString("action")
			resourceIRN, _ := cmd.Flags().GetString("resource-irn")
			subject, _ := cmd.Flags().GetString("subject-user-id")
			cluster, _ := cmd.Flags().GetString("cluster-id")
			proposedPath, _ := cmd.Flags().GetString("proposed")
			_, cc, err := opts.resolveContext()
			if err != nil {
				return err
			}
			if err := requireTenant(cc); err != nil {
				return err
			}
			if action == "" || resourceIRN == "" {
				return fmt.Errorf("--action and --resource-irn are required")
			}
			client, err := newAPIClient(cmd, opts, cc)
			if err != nil {
				return err
			}
			orgID, err := resolveIAMOrgID(cmd.Context(), client, cc.Tenant)
			if err != nil {
				return err
			}
			request := oas.IAMSimulationRequest{OrgId: orgID, Action: action, ResourceIrn: resourceIRN}
			if subject != "" {
				request.SubjectUserId = &subject
			}
			if cluster != "" {
				request.ClusterId = &cluster
			}
			if proposedPath != "" {
				var proposed oas.IAMPlan
				if err := loadIAMFile(proposedPath, &proposed); err != nil {
					return err
				}
				if proposed.OrgId != orgID {
					return fmt.Errorf("proposed plan organization %q does not match context organization %q", proposed.OrgId, orgID)
				}
				request.Proposed = &proposed
			}
			rsp, err := client.OAS.SimulateIAMWithResponse(cmd.Context(), cc.Tenant, request)
			if err != nil {
				return err
			}
			if rsp.JSON200 == nil {
				return iamResponseError(rsp.Status(), rsp.ApplicationproblemJSON400, rsp.ApplicationproblemJSON401, rsp.ApplicationproblemJSON403, rsp.ApplicationproblemJSON404, rsp.ApplicationproblemJSON409, rsp.ApplicationproblemJSON422, rsp.ApplicationproblemJSON500)
			}
			return printIAMExplanation(opts, rsp.JSON200)
		},
	}
	simulate.Flags().String("action", "", "Canonical IAM action ID (required)")
	simulate.Flags().String("resource-irn", "", "Exact canonical resource IRN (required)")
	simulate.Flags().String("subject-user-id", "", "Subject user ID (default: caller)")
	simulate.Flags().String("cluster-id", "", "Exact cluster ID")
	simulate.Flags().String("proposed", "", "Proposed IAM plan file (YAML or JSON)")

	effective := &cobra.Command{
		Use:     "effective-access",
		Aliases: []string{"effective"},
		Short:   "Inspect one bounded page of effective access and provenance",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			subject, _ := cmd.Flags().GetString("subject-user-id")
			action, _ := cmd.Flags().GetString("action")
			resourceIRN, _ := cmd.Flags().GetString("resource-irn")
			cluster, _ := cmd.Flags().GetString("cluster-id")
			limit, _ := cmd.Flags().GetInt64("limit")
			after, _ := cmd.Flags().GetString("after")
			_, cc, err := opts.resolveContext()
			if err != nil {
				return err
			}
			if err := requireTenant(cc); err != nil {
				return err
			}
			if limit < 1 || limit > 200 {
				return fmt.Errorf("--limit must be between 1 and 200")
			}
			client, err := newAPIClient(cmd, opts, cc)
			if err != nil {
				return err
			}
			if _, err := resolveIAMOrgID(cmd.Context(), client, cc.Tenant); err != nil {
				return err
			}
			params := &oas.EffectiveIAMParams{Limit: &limit}
			if subject != "" {
				params.SubjectUserId = &subject
			}
			if action != "" {
				params.Action = &action
			}
			if resourceIRN != "" {
				params.ResourceIrn = &resourceIRN
			}
			if cluster != "" {
				params.ClusterId = &cluster
			}
			if after != "" {
				params.After = &after
			}
			rsp, err := client.OAS.EffectiveIAMWithResponse(cmd.Context(), cc.Tenant, params)
			if err != nil {
				return err
			}
			if rsp.JSON200 == nil {
				return iamResponseError(rsp.Status(), rsp.ApplicationproblemJSON400, rsp.ApplicationproblemJSON401, rsp.ApplicationproblemJSON403, rsp.ApplicationproblemJSON404, rsp.ApplicationproblemJSON409, rsp.ApplicationproblemJSON422, rsp.ApplicationproblemJSON500)
			}
			return printIAMEffective(opts, rsp.JSON200)
		},
	}
	effective.Flags().String("subject-user-id", "", "Subject user ID (default: caller)")
	effective.Flags().String("action", "", "Filter by canonical IAM action ID")
	effective.Flags().String("resource-irn", "", "Filter by exact canonical resource IRN")
	effective.Flags().String("cluster-id", "", "Filter by exact cluster ID")
	effective.Flags().Int64("limit", 50, "Maximum entries in this bounded page (1-200)")
	effective.Flags().String("after", "", "Cursor from a previous nextCursor response")
	c.AddCommand(plan, apply, simulate, effective)
	return c
}

func loadIAMFile(path string, target any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read IAM file: %w", err)
	}
	if err := yaml.Unmarshal(raw, target); err != nil {
		return fmt.Errorf("decode IAM file %s: %w", path, err)
	}
	return nil
}

func resolveIAMOrgID(ctx context.Context, client *api.Client, tenant string) (string, error) {
	rsp, err := client.OAS.GetTenantWithResponse(ctx, tenant)
	if err != nil {
		return "", err
	}
	if rsp.JSON200 == nil {
		return "", apiError(rsp.Status(), rsp.ApplicationproblemJSONDefault)
	}
	if rsp.JSON200.Organization.Id == "" {
		return "", fmt.Errorf("tenant %q returned an empty organization ID", tenant)
	}
	return rsp.JSON200.Organization.Id, nil
}

func iamResponseError(status string, models ...*oas.ErrorModel) error {
	for _, model := range models {
		if model != nil {
			return apiError(status, model)
		}
	}
	return apiError(status, nil)
}

func printIAMPlan(opts *GlobalOptions, plan *oas.IAMPlan) error {
	if opts.Output == "json" || opts.Output == "yaml" {
		return printStructured(opts, plan)
	}
	fmt.Fprintf(opts.Out, "Organization: %s\n", plan.OrgId)
	fmt.Fprintf(opts.Out, "Expected revision: %d\n", plan.ExpectedPolicySetRevision)
	fmt.Fprintf(opts.Out, "Plan hash: %s\n", plan.PlanHash)
	fmt.Fprintf(opts.Out, "Approval required: %t\n", plan.ApprovalRequired)
	return nil
}

func printIAMEffective(opts *GlobalOptions, page *oas.IAMEffectivePage) error {
	if opts.Output == "json" || opts.Output == "yaml" {
		return printStructured(opts, page)
	}
	fmt.Fprintln(opts.Out, "SUBJECT\tACTION\tRESOURCE\tALLOWED")
	if page.Entries != nil {
		for _, entry := range *page.Entries {
			fmt.Fprintf(opts.Out, "%s\t%s\t%s\t%t\n", entry.SubjectUserId, entry.Action, entry.ResourceIrn, entry.Explanation.Allowed)
		}
	}
	if page.NextCursor != nil && *page.NextCursor != "" {
		fmt.Fprintf(opts.Out, "Next cursor: %s\n", *page.NextCursor)
	}
	return nil
}

func printIAMExplanation(opts *GlobalOptions, explanation *oas.IAMExplanation) error {
	if opts.Output == "json" || opts.Output == "yaml" {
		return printStructured(opts, explanation)
	}
	fmt.Fprintf(opts.Out, "Allowed: %t\n", explanation.Allowed)
	fmt.Fprintf(opts.Out, "Reason: %s\n", explanation.Reason)
	return nil
}

func printIAMApply(opts *GlobalOptions, outcome *oas.IAMApplyOutcome) error {
	if opts.Output == "json" || opts.Output == "yaml" {
		return printStructured(opts, outcome)
	}
	fmt.Fprintf(opts.Out, "Revision: %d\n", outcome.Revision)
	fmt.Fprintf(opts.Out, "Plan hash: %s\n", outcome.PlanHash)
	fmt.Fprintf(opts.Out, "Projection state: %s\n", outcome.ProjectionState)
	if outcome.ApprovalId != nil && *outcome.ApprovalId != "" {
		fmt.Fprintf(opts.Out, "Approval request: %s\n", *outcome.ApprovalId)
	}
	return nil
}
