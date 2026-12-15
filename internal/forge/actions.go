package forge

import (
	"errors"
	"regexp"
	"strings"
)

const (
	ociAudience        = "forge-oci"
	actionsIssuer      = "https://token.actions.githubusercontent.com"
	actionsUsage       = "github-actions"
	apiUsage           = "cloudflare-api"
	r2Usage            = "cloudflare-r2"
	privateMainMode    = "private-main"
	manualEvent        = "workflow_dispatch"
	scheduledEvent     = "schedule"
	githubHostedRunner = "github-hosted"
	selfHostedRunner   = "self-hosted"
)

// One Actions issuer may back several domains. The endpoint chooses the
// verifier before any principal is evaluated.
var actionsDomains = map[string]string{
	"forge-github": githubUsage, ociAudience: "oci",
	"forge-cloudflare-api": apiUsage, "forge-cloudflare-r2": r2Usage,
	"forge-doppler": dopplerUsage,
}

type ActionsBinding struct {
	Mode               string   `yaml:"mode,omitempty"`
	Commit             string   `yaml:"commit,omitempty"`
	OwnerID            string   `yaml:"ownerId"`
	RepositoryID       string   `yaml:"repositoryId"`
	Repository         string   `yaml:"repository"`
	Event              string   `yaml:"event"`
	Ref                string   `yaml:"ref"`
	Workflow           string   `yaml:"workflow"`
	Environment        string   `yaml:"environment,omitempty"`
	Reusable           string   `yaml:"reusable,omitempty"`
	RunnerEnvironments []string `yaml:"runnerEnvironments,omitempty"`
}

var (
	revision         = regexp.MustCompile("^[0-9a-f]{40}$")
	numericID        = regexp.MustCompile("^[1-9][0-9]*$")
	repositoryName   = regexp.MustCompile(`^[a-zA-Z0-9_.-]+/[a-zA-Z0-9_.-]+$`)
	workflowName     = regexp.MustCompile(`^[a-zA-Z0-9_.-]+\.ya?ml$`)
	reusableWorkflow = regexp.MustCompile(`^[a-zA-Z0-9_.-]+/[a-zA-Z0-9_.-]+/\.github/workflows/[a-zA-Z0-9_.-]+\.ya?ml@[0-9a-f]{40}$`)
)

func (b *ActionsBinding) validate(issuer IssuerConfig) error {
	if !issuer.actions() {
		if b != nil {
			return errors.New("actions binding requires GitHub Actions issuer")
		}
		return nil
	}
	if b == nil || (b.Commit != "" && (!revision.MatchString(b.Commit) || b.Event != manualEvent)) || !numericID.MatchString(b.OwnerID) || !numericID.MatchString(b.RepositoryID) ||
		!repositoryName.MatchString(b.Repository) || !workflowName.MatchString(b.Workflow) ||
		!strings.HasPrefix(b.Ref, "refs/heads/") || len(b.Ref) == len("refs/heads/") || strings.ContainsAny(b.Ref, "*?[] ") ||
		(b.Event != pushAction && b.Event != manualEvent && b.Event != scheduledEvent) ||
		(b.Reusable != "" && !reusableWorkflow.MatchString(b.Reusable)) {
		return errors.New("invalid or missing GitHub Actions binding")
	}
	switch b.Mode {
	case privateMainMode:
		if b.Ref != "refs/heads/main" || b.Reusable == "" || b.Commit != "" {
			return errors.New("private-main binding requires main and a pinned reusable workflow")
		}
	case "":
	default:
		return errors.New("invalid GitHub Actions binding mode")
	}
	if b.RunnerEnvironments == nil {
		if b.Mode == privateMainMode || b.Event == scheduledEvent {
			return errors.New("explicit runnerEnvironments required for private-main and schedule")
		}
		return nil
	}
	// GitHub's signed runner_environment identifies a class, and gives Forge
	// no runner or runner-group identity to verify for self-hosted jobs. A
	// policy that names self-hosted accepts every self-hosted runner of the
	// repository.
	if len(b.RunnerEnvironments) != 1 ||
		(b.RunnerEnvironments[0] != githubHostedRunner && b.RunnerEnvironments[0] != selfHostedRunner) {
		return errors.New("runnerEnvironments must list exactly one of github-hosted or self-hosted")
	}
	return nil
}

func (b *ActionsBinding) matches(c map[string]any) bool {
	if b == nil {
		return true
	}
	if c["repository_owner_id"] != b.OwnerID || c["repository_id"] != b.RepositoryID ||
		c["repository"] != b.Repository || c["ref"] != b.Ref || c["event_name"] != b.Event ||
		!b.trustedRevision(c) ||
		(b.Environment != "" && c["environment"] != b.Environment) {
		return false
	}
	if b.RunnerEnvironments != nil {
		runner, _ := c["runner_environment"].(string)
		if !contains(b.RunnerEnvironments, runner) {
			return false
		}
	}
	caller := b.Repository + "/.github/workflows/" + b.Workflow + "@" + b.Ref
	if c["workflow_ref"] != caller {
		return false
	}
	job, present := c["job_workflow_ref"]
	if b.Reusable == "" {
		return !present || job == caller
	}
	return job == b.Reusable && c["job_workflow_sha"] == b.Reusable[len(b.Reusable)-40:]
}

func (c IssuerConfig) actions() bool {
	return len(c.Usages) == 1 && c.Usages[0] == actionsUsage
}

func (c IssuerConfig) allows(usage string) bool {
	if !c.actions() {
		return contains(c.Usages, usage)
	}
	for _, aud := range c.Audiences {
		if actionsDomains[aud] == usage {
			return true
		}
	}
	return false
}

// validUsage requires distinct known usages. OCI stands alone because registry tokens pass through
// container clients, and GitHub Actions selects the credential type by audience.
func (c IssuerConfig) validUsage() bool {
	for i, usage := range c.Usages {
		switch usage {
		case "oci", actionsUsage:
			if len(c.Usages) != 1 {
				return false
			}
		case githubUsage, r2Usage, apiUsage, dopplerUsage:
		default:
			return false
		}
		if contains(c.Usages[:i], usage) {
			return false
		}
	}
	return len(c.Usages) > 0
}

func (c IssuerConfig) forAudience(aud string) IssuerConfig {
	c.Audiences = []string{aud}
	if c.actions() {
		c.Usages = []string{actionsDomains[aud]}
	}
	return c
}

func (b *ActionsBinding) trustedRevision(c map[string]any) bool {
	if b.Mode == privateMainMode {
		// matches also authenticates the pinned reusable workflow. This mode
		// grants no assurance about the caller's source revision or inputs.
		return c["repository_visibility"] == "private"
	}
	if b.Commit == "" {
		return c["ref_protected"] == "true" || c["ref_protected"] == true
	}
	// A pinned manual job must execute the exact reviewed workflow and source.
	return c["workflow_sha"] == b.Commit && c["sha"] == b.Commit && c["repository_visibility"] == "private"
}
