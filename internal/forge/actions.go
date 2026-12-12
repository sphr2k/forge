package forge

import (
	"errors"
	"regexp"
	"strings"
)

const (
	ociAudience   = "forge-oci"
	actionsIssuer = "https://token.actions.githubusercontent.com"
	actionsUsage  = "github-actions"
	apiUsage      = "cloudflare-api"
	r2Usage       = "cloudflare-r2"
)

// One Actions issuer may back several domains. The endpoint chooses the
// verifier before any principal is evaluated.
var actionsDomains = map[string]string{
	"forge-github": githubUsage, ociAudience: "oci",
	"forge-cloudflare-api": apiUsage, "forge-cloudflare-r2": r2Usage,
}

type ActionsBinding struct {
	Commit       string `yaml:"commit,omitempty"`
	OwnerID      string `yaml:"ownerId"`
	RepositoryID string `yaml:"repositoryId"`
	Repository   string `yaml:"repository"`
	Event        string `yaml:"event"`
	Ref          string `yaml:"ref"`
	Workflow     string `yaml:"workflow"`
	Environment  string `yaml:"environment,omitempty"`
	Reusable     string `yaml:"reusable,omitempty"`
}

var (
	revision         = regexp.MustCompile("^[0-9a-f]{40}$")
	numericID        = regexp.MustCompile("^[1-9][0-9]*$")
	repositoryName   = regexp.MustCompile(`^[a-zA-Z0-9_.-]+/[a-zA-Z0-9_.-]+$`)
	workflowName     = regexp.MustCompile(`^[a-zA-Z0-9_.-]+\.ya?ml$`)
	reusableWorkflow = regexp.MustCompile(`^[a-zA-Z0-9_.-]+/[a-zA-Z0-9_.-]+/\.github/workflows/[a-zA-Z0-9_.-]+\.ya?ml@[0-9a-f]{40}$`)
)

func (b *ActionsBinding) validate(issuer IssuerConfig) error {
	if issuer.Usage != actionsUsage {
		if b != nil {
			return errors.New("actions binding requires GitHub Actions issuer")
		}
		return nil
	}
	if b == nil || (b.Commit != "" && (!revision.MatchString(b.Commit) || b.Event != "workflow_dispatch")) || !numericID.MatchString(b.OwnerID) || !numericID.MatchString(b.RepositoryID) ||
		!repositoryName.MatchString(b.Repository) || !workflowName.MatchString(b.Workflow) ||
		!strings.HasPrefix(b.Ref, "refs/heads/") || len(b.Ref) == len("refs/heads/") || strings.ContainsAny(b.Ref, "*?[] ") ||
		(b.Event != pushAction && b.Event != "workflow_dispatch") ||
		(b.Reusable != "" && !reusableWorkflow.MatchString(b.Reusable)) {
		return errors.New("invalid or missing GitHub Actions binding")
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

func (c IssuerConfig) allows(usage string) bool {
	if c.Usage != actionsUsage {
		return c.Usage == usage
	}
	for _, aud := range c.Audiences {
		if actionsDomains[aud] == usage {
			return true
		}
	}
	return false
}

func (c IssuerConfig) forAudience(aud string) IssuerConfig {
	c.Audiences = []string{aud}
	if c.Usage == actionsUsage {
		c.Usage = actionsDomains[aud]
	}
	return c
}

// A pinned manual job must execute the exact reviewed workflow and source.
// A push to an unprotected branch cannot change either under an existing pin.
func (b *ActionsBinding) trustedRevision(c map[string]any) bool {
	if b.Commit == "" {
		return c["ref_protected"] == "true" || c["ref_protected"] == true
	}
	return c["workflow_sha"] == b.Commit && c["sha"] == b.Commit && c["repository_visibility"] == "private"
}
